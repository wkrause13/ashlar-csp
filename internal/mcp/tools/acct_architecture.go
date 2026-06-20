package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctArchitectureQuerier defines the database interface for architecture docs
type AcctArchitectureQuerier interface {
	GetArchitectureDoc(ctx context.Context, companyID pgtype.UUID) (db.GetArchitectureDocRow, error)
}

// AcctArchitectureInput is the input for get_architecture_doc
type AcctArchitectureInput struct {
	CompanyID string `json:"company_id"`
}

// AcctArchitectureOutput is the output for get_architecture_doc
type AcctArchitectureOutput struct {
	Content     string `json:"content"`
	LastUpdated string `json:"last_updated,omitempty"`
}

// AcctArchitectureHandler handles the get_architecture_doc MCP tool
type AcctArchitectureHandler struct {
	queries AcctArchitectureQuerier
	logger  *slog.Logger
}

// NewAcctArchitectureHandler creates a new handler for architecture docs
func NewAcctArchitectureHandler(queries AcctArchitectureQuerier, logger *slog.Logger) *AcctArchitectureHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctArchitectureHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute runs the get_architecture_doc tool
func (h *AcctArchitectureHandler) Execute(ctx context.Context, input *AcctArchitectureInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	h.logger.Info("executing get_architecture_doc", "company_id", input.CompanyID)

	var companyUUID pgtype.UUID
	if err := companyUUID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid company_id format: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	doc, err := h.queries.GetArchitectureDoc(queryCtx, companyUUID)
	if err != nil {
		h.logger.Info("no architecture doc found",
			"company_id", input.CompanyID,
			"duration", time.Since(start))
		return NewToolResult(&AcctArchitectureOutput{
			Content: "No architecture documentation available for this account.",
		}), nil
	}

	if doc.Content == "" {
		return NewToolResult(&AcctArchitectureOutput{
			Content: "Architecture document exists but has no content.",
		}), nil
	}

	output := &AcctArchitectureOutput{
		Content: doc.Content,
	}
	if doc.UpdatedAt.Valid {
		output.LastUpdated = doc.UpdatedAt.Time.Format("2006-01-02")
	}

	h.logger.Info("get_architecture_doc completed",
		"company_id", input.CompanyID,
		"content_length", len(doc.Content),
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
