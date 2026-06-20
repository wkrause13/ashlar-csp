package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/db"
)

// AcctSearchQuerier defines the database interface for account interaction search
type AcctSearchQuerier interface {
	HybridSearchChunks(ctx context.Context, arg db.HybridSearchChunksParams) ([]db.HybridSearchChunksRow, error)
}

// AcctSearchInput is the input for get_account_interactions
type AcctSearchInput struct {
	CompanyID   string   `json:"company_id"`
	Query       string   `json:"query"`
	SourceTypes []string `json:"source_types,omitempty"`
	Limit       int      `json:"limit,omitempty"`
}

// AcctSearchChunk represents a single search result chunk.
//
// SourceRecordID and ConversationKey are the fields to pass to
// attribute_goal_activity when linking the chunk's underlying interaction to
// a goal. Use SourceRecordID for non-gmail source types and ConversationKey
// for gmail_email.
type AcctSearchChunk struct {
	SourceType      string  `json:"sourceType"`
	SourceRecordID  string  `json:"sourceRecordId,omitempty"`
	ConversationKey string  `json:"conversationKey,omitempty"`
	Content         string  `json:"content"`
	Title           string  `json:"title,omitempty"`
	Date            string  `json:"date,omitempty"`
	Company         string  `json:"company,omitempty"`
	Score           float32 `json:"score,omitempty"`
}

// AcctSearchOutput is the output for get_account_interactions
type AcctSearchOutput struct {
	Results    []AcctSearchChunk `json:"results"`
	TotalCount int               `json:"totalCount"`
	Query      string            `json:"query"`
}

// AcctSearchHandler handles the get_account_interactions MCP tool
type AcctSearchHandler struct {
	queries   AcctSearchQuerier
	embedding EmbeddingService
	logger    *slog.Logger
}

// NewAcctSearchHandler creates a new handler for account interaction search
func NewAcctSearchHandler(queries AcctSearchQuerier, embedding EmbeddingService, logger *slog.Logger) *AcctSearchHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctSearchHandler{
		queries:   queries,
		embedding: embedding,
		logger:    logger,
	}
}

// Execute runs the get_account_interactions tool
func (h *AcctSearchHandler) Execute(ctx context.Context, input *AcctSearchInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}
	if input.Query == "" {
		return NewToolError("query is required"), nil
	}

	h.logger.Info("executing get_account_interactions",
		"company_id", input.CompanyID,
		"query", input.Query)

	var companyUUID pgtype.UUID
	if err := companyUUID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid company_id format: %v", err)), nil
	}

	limit := input.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 20 {
		limit = 20
	}

	// Check embedding client
	if h.embedding == nil {
		return NewToolError("Embedding service not available"), nil
	}

	// Get embedding for the query
	embedCtx, embedCancel := context.WithTimeout(ctx, 30*time.Second)
	defer embedCancel()

	embResult, err := h.embedding.Embed(embedCtx, input.Query)
	if err != nil {
		h.logger.Error("embedding failed", "error", err, "query", input.Query)
		return NewToolError(fmt.Sprintf("Failed to process query: %v", err)), nil
	}

	embedding := pgvector.NewVector(embResult.Embedding)

	queryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	results, err := h.queries.HybridSearchChunks(queryCtx, db.HybridSearchChunksParams{
		WebsearchToTsquery: input.Query,
		Embedding:          embedding,
		Column3:            companyUUID,
		Column4:            input.SourceTypes,
		Column5:            pgtype.Timestamptz{},
		Limit:              int32(limit),
	})
	if err != nil {
		h.logger.Error("search failed", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Search failed: %v", err)), nil
	}

	if len(results) == 0 {
		output := &AcctSearchOutput{
			Results:    []AcctSearchChunk{},
			TotalCount: 0,
			Query:      input.Query,
		}
		return NewToolResult(output), nil
	}

	// Build response
	chunks := make([]AcctSearchChunk, 0, len(results))
	for _, r := range results {
		chunk := AcctSearchChunk{
			SourceType: r.SourceType,
			Content:    r.Content,
			Score:      r.Score,
		}
		if r.SourceRecordID.Valid {
			chunk.SourceRecordID = uuidToString(r.SourceRecordID)
		}
		if r.ConversationKey.Valid {
			chunk.ConversationKey = r.ConversationKey.String
		}
		if r.Title.Valid {
			chunk.Title = r.Title.String
		}
		if r.OccurredAt.Valid {
			chunk.Date = r.OccurredAt.Time.Format("2006-01-02")
		}
		if r.CompanyName.Valid {
			chunk.Company = r.CompanyName.String
		}
		chunks = append(chunks, chunk)
	}

	output := &AcctSearchOutput{
		Results:    chunks,
		TotalCount: len(chunks),
		Query:      input.Query,
	}

	h.logger.Info("get_account_interactions completed",
		"query", input.Query,
		"results_count", output.TotalCount,
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
