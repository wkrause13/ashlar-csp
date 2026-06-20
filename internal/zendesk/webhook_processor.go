package zendesk

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// WebhookProcessor handles one parsed webhook event end-to-end. For ticket
// events it fetches the canonical Ticket via the Zendesk REST API and routes
// through UpsertTicketFromPayload. For comment events it uses the webhook
// payload directly (Zendesk's webhook carries enough author / body / public
// information that we don't need an extra GetUser round-trip; the periodic
// reconcile fills in email and refreshes html_body).
//
// Idempotency and inbox bookkeeping live in the HTTP handler; this layer is
// concerned only with applying a parsed event.
//
// userCache / orgCache hold recently-seen Zendesk users and organizations so
// consecutive ticket events that touch the same agent/requester/org do not
// re-hit Zendesk's /users/{id}.json and /organizations/{id}.json endpoints.
// See enrichment_cache.go for sizing rationale. The comment path does NOT
// consult these caches: it builds a partial *User from the webhook author
// block and lets the existing BackfillCommentAuthors job fill in email
// lazily.
type WebhookProcessor struct {
	syncer    *Syncer
	userCache *lruCache[int64, *User]
	orgCache  *lruCache[int64, *Organization]
}

// NewWebhookProcessor returns a processor that applies WebhookEvents using
// the given Syncer's existing upsert paths.
func NewWebhookProcessor(syncer *Syncer) *WebhookProcessor {
	return &WebhookProcessor{
		syncer:    syncer,
		userCache: newLRUCache[int64, *User](enrichmentCacheCapacity, enrichmentCacheTTL),
		orgCache:  newLRUCache[int64, *Organization](enrichmentCacheCapacity, enrichmentCacheTTL),
	}
}

// Process applies a webhook event to the database. Unknown event types
// return nil (the caller will mark them 'ignored').
func (p *WebhookProcessor) Process(ctx context.Context, e *WebhookEvent) error {
	switch e.Type {
	case EventTypeTicketCreated, EventTypeTicketUpdated:
		return p.processTicketEvent(ctx, e)
	case EventTypeTicketCommentAdded:
		return p.processCommentEvent(ctx, e)
	default:
		return nil
	}
}

// processTicketEvent fetches the canonical Ticket from Zendesk (we ignore the
// webhook's `detail` block — its shape diverges from the REST API), enriches
// referenced users/org, and routes through UpsertTicketFromPayload.
// Enrichment failures propagate so the inbox marks the event failed for
// retry — see enrich for why we must NOT proceed with partial data.
func (p *WebhookProcessor) processTicketEvent(ctx context.Context, e *WebhookEvent) error {
	if e.TicketID == 0 {
		return fmt.Errorf("ticket event %s has no ticket_id (subject missing zen:ticket: prefix?)", e.ID)
	}
	_, err := p.fetchAndUpsertTicket(ctx, e.TicketID)
	if err != nil {
		return fmt.Errorf("processing ticket %d: %w", e.TicketID, err)
	}
	return nil
}

// fetchAndUpsertTicket pulls a Ticket via client.GetTicket, enriches its
// users / organization, and dispatches to UpsertTicketFromPayload. Returns
// the resulting TicketContext so comment-event callers can chain into
// UpsertCommentFromPayload without another DB round-trip.
//
// Used by both the ticket-event happy path AND the comment-event bootstrap
// path (when a comment_added webhook lands before its parent ticket has
// been ingested).
func (p *WebhookProcessor) fetchAndUpsertTicket(ctx context.Context, zendeskTicketID int64) (TicketContext, error) {
	ticket, err := p.syncer.client.GetTicket(ctx, zendeskTicketID)
	if err != nil {
		return TicketContext{}, fmt.Errorf("fetching ticket: %w", err)
	}
	requester, assignee, org, err := p.enrich(ctx, ticket)
	if err != nil {
		return TicketContext{}, fmt.Errorf("enriching ticket %d: %w", zendeskTicketID, err)
	}
	_, ticketCtx, err := p.syncer.UpsertTicketFromPayload(ctx, *ticket, requester, assignee, org)
	if err != nil {
		return TicketContext{}, fmt.Errorf("upserting ticket: %w", err)
	}
	return ticketCtx, nil
}

// enrich fetches user/organization details referenced by the ticket. Any
// fetch failure returns an error — the caller must NOT proceed with an
// upsert against incomplete data, because UpsertTicketFromPayload's SQL
// writes user/org columns with EXCLUDED.* (no COALESCE) and would clobber
// existing rows. Returning an error lets the webhook inbox mark the event
// failed for retry / reconcile.
func (p *WebhookProcessor) enrich(ctx context.Context, t *Ticket) (requester, assignee *User, org *Organization, err error) {
	if t.RequesterID > 0 {
		u, fetchErr := p.getUserCached(ctx, t.RequesterID)
		if fetchErr != nil {
			return nil, nil, nil, fmt.Errorf("fetching requester %d: %w", t.RequesterID, fetchErr)
		}
		requester = u
	}
	if t.AssigneeID != nil && *t.AssigneeID > 0 {
		u, fetchErr := p.getUserCached(ctx, *t.AssigneeID)
		if fetchErr != nil {
			return nil, nil, nil, fmt.Errorf("fetching assignee %d: %w", *t.AssigneeID, fetchErr)
		}
		assignee = u
	}
	if t.OrganizationID != nil && *t.OrganizationID > 0 {
		o, fetchErr := p.getOrganizationCached(ctx, *t.OrganizationID)
		if fetchErr != nil {
			return nil, nil, nil, fmt.Errorf("fetching organization %d: %w", *t.OrganizationID, fetchErr)
		}
		org = o
	}
	return requester, assignee, org, nil
}

// getUserCached returns the User for id, consulting userCache first and
// falling back to the Zendesk API on miss. Successful fetches populate the
// cache so subsequent calls within the TTL window skip the network.
func (p *WebhookProcessor) getUserCached(ctx context.Context, id int64) (*User, error) {
	if u, ok := p.userCache.Get(id); ok {
		return u, nil
	}
	u, err := p.syncer.client.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	p.userCache.Put(id, u)
	return u, nil
}

// getOrganizationCached returns the Organization for id, consulting
// orgCache first and falling back to the Zendesk API on miss.
func (p *WebhookProcessor) getOrganizationCached(ctx context.Context, id int64) (*Organization, error) {
	if o, ok := p.orgCache.Get(id); ok {
		return o, nil
	}
	o, err := p.syncer.client.GetOrganization(ctx, id)
	if err != nil {
		return nil, err
	}
	p.orgCache.Put(id, o)
	return o, nil
}

// processCommentEvent resolves the parent TicketContext (bootstrapping it
// from Zendesk if necessary), builds a Comment row directly from the
// webhook payload (reconstructing html_body since webhooks don't carry it),
// and dispatches to UpsertCommentFromPayload.
//
// We deliberately do NOT call client.GetUser for the author: the webhook
// already carries author id / name / is_staff which is enough to write a
// useful row. The existing BackfillCommentAuthors / BackfillCommentRoles
// jobs fill in email and refine role to "admin" when applicable.
func (p *WebhookProcessor) processCommentEvent(ctx context.Context, e *WebhookEvent) error {
	if e.Comment == nil {
		return fmt.Errorf("comment event %s has nil Comment", e.ID)
	}
	if e.TicketID == 0 {
		return fmt.Errorf("comment event %s has no ticket_id", e.ID)
	}

	ticketCtx, err := p.ensureTicketContext(ctx, e.TicketID)
	if err != nil {
		return fmt.Errorf("resolving parent ticket %d: %w", e.TicketID, err)
	}

	// Translate webhook-shaped author to the canonical *User the existing
	// UpsertCommentFromPayload contract expects. Email is left empty —
	// BackfillCommentAuthors fills it lazily on its next pass. Role is
	// derived from is_staff per the existing taxonomy.
	author := &User{
		ID:   e.Comment.Author.ID,
		Name: e.Comment.Author.Name,
		Role: roleFromIsStaff(e.Comment.Author.IsStaff),
	}

	// Comment fields the REST shape would carry but the webhook omits:
	//   - HTMLBody is reconstructed (the periodic reconcile overwrites this
	//     with the authoritative html_body).
	//   - CreatedAt falls back to the event-level Time (best proxy; the
	//     comment was just created moments before the webhook fired).
	//   - Attachments is empty — the polling reconcile's syncCommentAttachments
	//     is the single source of truth for attachments. UpsertCommentFromPayload
	//     handles an empty attachments list as a no-op for attachment sync.
	comment := Comment{
		ID:        e.Comment.ID,
		AuthorID:  e.Comment.Author.ID,
		Body:      e.Comment.Body,
		HTMLBody:  ReconstructCommentHTMLBody(e.Comment.Body),
		Public:    e.Comment.IsPublic,
		CreatedAt: e.Time,
	}

	// commentIdx = -1 because the webhook doesn't tell us the comment's
	// position within the thread; UpsertCommentFromPayload writes the column
	// as invalid so a subsequent reconcile can fill it in.
	_, err = p.syncer.UpsertCommentFromPayload(ctx, ticketCtx, comment, author, -1)
	if err != nil {
		return fmt.Errorf("upserting comment %d: %w", e.Comment.ID, err)
	}
	return nil
}

// ensureTicketContext returns the TicketContext for a Zendesk ticket id.
// If our DB doesn't have the parent ticket yet (comment_added arrived before
// ticket.created — Zendesk does not guarantee delivery order), it fetches
// the ticket from Zendesk and upserts it first using the same canonical-fetch
// path that drives ticket.created events.
func (p *WebhookProcessor) ensureTicketContext(ctx context.Context, zendeskTicketID int64) (TicketContext, error) {
	idStr := strconv.FormatInt(zendeskTicketID, 10)
	row, err := p.syncer.queries.GetTicketByZendeskID(ctx, idStr)
	if err == nil {
		return TicketContext{
			TicketID:        row.ID,
			ZendeskTicketID: zendeskTicketID,
			TicketSubject:   row.Subject.String,
			TicketStatus:    row.Status,
			TicketPriority:  row.Priority.String,
			TicketTags:      row.Tags,
			CompanyID:       row.CompanyID,
		}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return TicketContext{}, err
	}

	// Bootstrap: comment arrived before ticket. Fetch + upsert the ticket.
	p.syncer.logger.Info("webhook: bootstrapping parent ticket from Zendesk",
		"zendesk_ticket_id", zendeskTicketID)
	return p.fetchAndUpsertTicket(ctx, zendeskTicketID)
}
