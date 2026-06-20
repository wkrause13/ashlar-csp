package processors

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// GmailEmailProcessor processes gmail_emails into interactions
type GmailEmailProcessor struct {
	*BaseProcessor
}

// NewGmailEmailProcessor creates a new gmail email processor
func NewGmailEmailProcessor(pool *pgxpool.Pool, logger *slog.Logger) *GmailEmailProcessor {
	return &GmailEmailProcessor{
		BaseProcessor: NewBaseProcessorWithPool(pool, logger),
	}
}

// SourceType returns the source type
func (p *GmailEmailProcessor) SourceType() interactions.SourceType {
	return interactions.SourceTypeGmailEmail
}

// Count returns the total number of records to process
func (p *GmailEmailProcessor) Count(ctx context.Context, opts interactions.ProcessOptions) (int, error) {
	params := ConvertProcessOptions(opts)
	count, err := p.GetStore().CountGmailEmailsForBackfill(ctx, db.CountGmailEmailsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
	})
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

// ProcessBatch processes a batch of gmail emails
func (p *GmailEmailProcessor) ProcessBatch(ctx context.Context, opts interactions.ProcessOptions) (*interactions.SourceResult, error) {
	result := &interactions.SourceResult{
		SourceType: interactions.SourceTypeGmailEmail,
	}

	params := ConvertProcessOptions(opts)

	// Fetch batch
	limit, err := checkedInt32("limit", opts.Limit)
	if err != nil {
		return result, err
	}
	offset, err := checkedInt32("offset", opts.Offset)
	if err != nil {
		return result, err
	}

	emails, err := p.GetStore().ListGmailEmailsForBackfill(ctx, db.ListGmailEmailsForBackfillParams{
		Column1: params.CompanyID,
		Column2: params.Since,
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		return result, fmt.Errorf("fetching emails: %w", err)
	}

	if err := p.GetStore().WithinTx(ctx, func(ctx context.Context, tx InteractionTx) error {
		for i, email := range emails {
			result.RecordsProcessed++

			savepointName := fmt.Sprintf("sp_%d", i)
			if _, err := tx.Exec(ctx, "SAVEPOINT "+savepointName); err != nil {
				p.GetLogger().Error("failed to create savepoint", "error", err)
				result.Errors++
				continue
			}

			if err := p.processOne(ctx, tx, email, result); err != nil {
				p.GetLogger().Warn("failed to process email",
					"id", email.ID,
					"error", err)
				if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+savepointName); rbErr != nil {
					p.GetLogger().Error("failed to rollback savepoint", "error", rbErr)
				}
				result.Errors++
				continue
			}

			if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT "+savepointName); err != nil {
				p.GetLogger().Warn("failed to release savepoint", "error", err)
			}
		}
		return nil
	}); err != nil {
		return result, fmt.Errorf("processing emails: %w", err)
	}

	return result, nil
}

func (p *GmailEmailProcessor) processOne(
	ctx context.Context,
	w InteractionWriter,
	email db.ListGmailEmailsForBackfillRow,
	result *interactions.SourceResult,
) error {
	// Build content from subject and body_text (prefer text over HTML)
	var contentParts []string

	if email.Subject.Valid && email.Subject.String != "" {
		contentParts = append(contentParts, email.Subject.String)
	}

	if email.BodyClean.Valid && email.BodyClean.String != "" {
		contentParts = append(contentParts, email.BodyClean.String)
	} else if email.BodyText.Valid && email.BodyText.String != "" {
		contentParts = append(contentParts, email.BodyText.String)
	} else if email.Snippet.Valid && email.Snippet.String != "" {
		// Fallback to snippet if no body text
		contentParts = append(contentParts, email.Snippet.String)
	}

	content := strings.Join(contentParts, "\n\n")
	normalized := interactions.NormalizeContent(content)
	if len(normalized) < interactions.MinChunkLength {
		result.SkippedEmptyContent++
		return nil
	}

	// Build participants list for metadata
	// Determine direction (inbound if from_address domain differs from internal domains)
	direction := inferEmailDirection(email.FromAddress)

	// Build interaction
	inter := &interactions.Interaction{
		CompanyID:       email.CompanyID,
		SourceType:      interactions.SourceTypeGmailEmail,
		SourceRecordID:  email.ID,
		ConversationKey: email.ThreadID,
		OccurredAt:      email.ReceivedAt.Time,
		Title:           email.Subject.String,
		Preview:         interactions.ExtractPreview(normalized),
		Metadata: map[string]interface{}{
			"thread_id":    email.ThreadID,
			"from_address": email.FromAddress,
			"to_addresses": email.ToAddresses,
			"direction":    direction,
			"label_ids":    email.LabelIds,
		},
	}

	// Chunk the content
	chunks := p.GetTextChunker().Chunk(normalized, inter.Title)
	if len(chunks) == 0 {
		result.SkippedEmptyContent++
		return nil
	}

	return p.SaveInteractionWithChunks(ctx, w, inter, chunks, result)
}

// inferEmailDirection tries to determine if email is inbound or outbound
// This is a heuristic based on known internal domains
func inferEmailDirection(fromAddress string) string {
	fromDomain := extractDomain(fromAddress)

	// Known internal domains - emails FROM these domains are outbound
	// TODO: Make this configurable in a future iteration
	internalDomains := []string{"solo.io"}
	for _, domain := range internalDomains {
		if strings.HasSuffix(fromDomain, domain) {
			return "outbound"
		}
	}

	return "inbound"
}

func extractDomain(email string) string {
	parts := strings.Split(email, "@")
	if len(parts) != 2 {
		return ""
	}
	return strings.ToLower(parts[1])
}
