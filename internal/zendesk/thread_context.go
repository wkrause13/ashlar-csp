package zendesk

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/interactions"
)

// ThreadContext contains the built context for sentiment analysis
type ThreadContext struct {
	// AnalysisInput is the formatted input for the LLM, with role markers
	AnalysisInput string

	// Segments are the parsed segments for evidence anchoring (like Gong)
	Segments []interactions.ChunkSegment

	// Metadata about how context was built
	Meta ThreadContextMeta
}

// ThreadContextMeta stores metadata about the context building strategy
type ThreadContextMeta struct {
	CommentIndex      int    `json:"comment_index"`       // Position in thread (0-indexed)
	ThreadLength      int    `json:"thread_length"`       // Total comments in thread
	ContextStrategy   string `json:"context_strategy"`    // "full", "rolling_summary", "local_window"
	ContextTokenCount int    `json:"context_token_count"` // Approximate tokens used
	HasSummaryContext bool   `json:"has_summary_context"` // Whether rolling summary was used
}

// ThreadContextBuilder builds context for Zendesk comment sentiment analysis
type ThreadContextBuilder struct {
	queries db.Querier
}

// NewThreadContextBuilder creates a new thread context builder
func NewThreadContextBuilder(queries db.Querier) *ThreadContextBuilder {
	return &ThreadContextBuilder{
		queries: queries,
	}
}

// MaxFullThreadTokens is the threshold for including full thread vs rolling window
const MaxFullThreadTokens = 2000

// LocalWindowSize is the number of previous comments to always include
const LocalWindowSize = 2

// MaxContextTokens is the hard limit for thread context to prevent API issues
const MaxContextTokens = 4000

// BuildContext builds the analysis context for a comment in a ticket thread.
// It returns the formatted input for the LLM and segments for evidence anchoring.
//
// Strategy:
// - If thread is small (≤2k tokens): include full thread
// - If thread is large: include previous 2 comments + rolling summary (TODO)
//
// The raw comment content is NOT modified - context is built separately.
func (b *ThreadContextBuilder) BuildContext(
	ctx context.Context,
	ticketID pgtype.UUID,
	currentCommentID pgtype.UUID,
	currentCommentIndex int,
) (*ThreadContext, error) {
	// Fetch all comments in the thread
	comments, err := b.queries.GetThreadContextForComment(ctx, ticketID)
	if err != nil {
		return nil, fmt.Errorf("fetching thread context: %w", err)
	}

	if len(comments) == 0 {
		return nil, nil
	}

	// Find the current comment and determine context window
	var currentIdx int = -1
	for i, c := range comments {
		if c.ID.Valid && currentCommentID.Valid && c.ID.Bytes == currentCommentID.Bytes {
			currentIdx = i
			break
		}
	}

	// If we can't find the comment, use the provided index or last position
	if currentIdx == -1 {
		if currentCommentIndex >= 0 && currentCommentIndex < len(comments) {
			currentIdx = currentCommentIndex
		} else {
			currentIdx = len(comments) - 1
		}
	}

	// Estimate total thread tokens
	totalTokens := 0
	for _, c := range comments {
		if c.Body.Valid {
			totalTokens += estimateTokens(c.Body.String)
		}
	}

	// Determine strategy
	var strategy string
	var contextComments []db.GetThreadContextForCommentRow
	var contextTokens int

	if totalTokens <= MaxFullThreadTokens {
		// Full thread strategy
		strategy = "full"
		contextComments = comments[:currentIdx+1] // Include current and all previous
		contextTokens = totalTokens
	} else {
		// Local window strategy - include previous N comments
		strategy = "local_window"
		startIdx := currentIdx - LocalWindowSize
		if startIdx < 0 {
			startIdx = 0
		}
		contextComments = comments[startIdx : currentIdx+1]

		for _, c := range contextComments {
			if c.Body.Valid {
				contextTokens += estimateTokens(c.Body.String)
			}
		}

		// If still too large (single comments are very long), truncate from the start
		for contextTokens > MaxContextTokens && len(contextComments) > 1 {
			// Remove oldest comment from context
			removed := contextComments[0]
			contextComments = contextComments[1:]
			if removed.Body.Valid {
				contextTokens -= estimateTokens(removed.Body.String)
			}
		}
	}

	// Build segments and analysis input
	segments := make([]interactions.ChunkSegment, 0, len(contextComments))
	var inputBuilder strings.Builder

	for i, c := range contextComments {
		// Determine role/affiliation
		affiliation := roleToAffiliation(c.AuthorRole.String)

		// Build segment
		seg := interactions.ChunkSegment{
			SpeakerID:   c.AuthorID.String,
			Affiliation: affiliation,
			Text:        c.Body.String,
		}
		segments = append(segments, seg)

		// Build analysis input with role markers
		roleLabel := affiliationToLabel(affiliation)
		isCurrentComment := i == len(contextComments)-1

		if isCurrentComment {
			inputBuilder.WriteString(fmt.Sprintf("(%d) [%s speaker_id=%s] [CURRENT] %s\n",
				i, roleLabel, c.AuthorID.String, c.Body.String))
		} else {
			inputBuilder.WriteString(fmt.Sprintf("(%d) [%s speaker_id=%s] %s\n",
				i, roleLabel, c.AuthorID.String, c.Body.String))
		}
	}

	return &ThreadContext{
		AnalysisInput: inputBuilder.String(),
		Segments:      segments,
		Meta: ThreadContextMeta{
			CommentIndex:      currentIdx,
			ThreadLength:      len(comments),
			ContextStrategy:   strategy,
			ContextTokenCount: contextTokens,
			HasSummaryContext: false, // TODO: implement rolling summary
		},
	}, nil
}

// BuildContextForChunk builds context for an existing chunk being re-analyzed.
// This is used during backfill when the comment is already saved.
func (b *ThreadContextBuilder) BuildContextForChunk(
	ctx context.Context,
	chunkID int64,
	sourceRecordID pgtype.UUID,
) (*ThreadContext, error) {
	// Get the interaction to find the ticket
	inter, err := b.queries.GetInteractionBySource(ctx, db.GetInteractionBySourceParams{
		SourceType:     "zendesk_comment",
		SourceRecordID: sourceRecordID,
	})
	if err != nil {
		return nil, fmt.Errorf("getting interaction: %w", err)
	}

	// Get the comment to find the ticket ID and comment index
	comment, err := b.queries.GetCommentByID(ctx, sourceRecordID)
	if err != nil {
		return nil, fmt.Errorf("getting comment: %w", err)
	}

	commentIdx := 0
	if comment.CommentIndex.Valid {
		commentIdx = int(comment.CommentIndex.Int32)
	}

	// Conversation key is the ticket ID for Zendesk comments
	ticketUUID := pgtype.UUID{}
	if inter.ConversationKey.Valid {
		// Parse UUID from conversation key string
		// The conversation key is stored as a UUID string
		if err := ticketUUID.Scan(inter.ConversationKey.String); err != nil {
			return nil, fmt.Errorf("parsing ticket ID from conversation key: %w", err)
		}
	}

	return b.BuildContext(ctx, ticketUUID, sourceRecordID, commentIdx)
}

// roleToAffiliation converts Zendesk role to interaction affiliation
func roleToAffiliation(role string) string {
	switch role {
	case "end-user":
		return interactions.AffiliationExternal
	case "agent", "admin":
		return interactions.AffiliationInternal
	default:
		return interactions.AffiliationUnknown
	}
}

// affiliationToLabel converts affiliation to display label for prompts
func affiliationToLabel(affiliation string) string {
	switch affiliation {
	case interactions.AffiliationExternal:
		return "CUSTOMER"
	case interactions.AffiliationInternal:
		return "AGENT"
	default:
		return "UNKNOWN"
	}
}

// estimateTokens provides a rough token count estimate
// Uses ~1.3 tokens per word as approximation
func estimateTokens(text string) int {
	words := len(strings.Fields(text))
	return int(float64(words) * 1.3)
}
