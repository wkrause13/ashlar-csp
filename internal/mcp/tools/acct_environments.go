package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctEnvironmentsQuerier defines the database interface for environment queries
type AcctEnvironmentsQuerier interface {
	ListEnvironmentsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error)
	ListProductsByEnvironment(ctx context.Context, environmentID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error)
	ListClustersByEnvironment(ctx context.Context, environmentID pgtype.UUID) ([]db.EnvironmentCluster, error)
	ListTeamsByEnvironment(ctx context.Context, environmentID pgtype.UUID) ([]db.ListTeamsByEnvironmentRow, error)
}

// AcctEnvironmentsInput is the input for get_account_environments
type AcctEnvironmentsInput struct {
	CompanyID string `json:"company_id"`
}

// AcctEnvironmentsOutput is the output for get_account_environments
type AcctEnvironmentsOutput struct {
	Environments []EnvironmentDetail `json:"environments"`
}

// EnvironmentDetail represents a single environment with its nested resources
type EnvironmentDetail struct {
	ID                 string          `json:"id"`
	Name               string          `json:"name"`
	CloudProvider      *string         `json:"cloudProvider,omitempty"`
	Platform           *string         `json:"platform,omitempty"`
	KubernetesVersion  *string         `json:"kubernetesVersion,omitempty"`
	NodeCount          *int32          `json:"nodeCount,omitempty"`
	MeshSize           *int32          `json:"meshSize,omitempty"`
	CallVolumeEstimate *string         `json:"callVolumeEstimate,omitempty"`
	Notes              *string         `json:"notes,omitempty"`
	Products           []ProductDetail `json:"products"`
	Clusters           []ClusterDetail `json:"clusters"`
	Teams              []TeamLink      `json:"teams"`
}

// ProductDetail represents a product installed in an environment
type ProductDetail struct {
	ID             string   `json:"id"`
	ProductName    string   `json:"productName"`
	ProductVersion *string  `json:"productVersion,omitempty"`
	Distribution   *string  `json:"distribution,omitempty"`
	IsSoloProduct  bool     `json:"isSoloProduct"`
	Features       []string `json:"features,omitempty"`
}

// ClusterDetail represents a cluster in an environment
type ClusterDetail struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Region            *string `json:"region,omitempty"`
	KubernetesVersion *string `json:"kubernetesVersion,omitempty"`
	NodeCount         *int32  `json:"nodeCount,omitempty"`
	Notes             *string `json:"notes,omitempty"`
}

// TeamLink represents a team linked to an environment
type TeamLink struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Function     *string `json:"function,omitempty"`
	Relationship string  `json:"relationship"`
}

// pgInt4ToPtr returns a pointer to the int32 value of a pgtype.Int4, or nil if null.
func pgInt4ToPtr(n pgtype.Int4) *int32 {
	if !n.Valid {
		return nil
	}
	return &n.Int32
}

// AcctEnvironmentsHandler handles the get_account_environments MCP tool
type AcctEnvironmentsHandler struct {
	queries AcctEnvironmentsQuerier
	logger  *slog.Logger
}

// NewAcctEnvironmentsHandler creates a new handler for account environments
func NewAcctEnvironmentsHandler(queries AcctEnvironmentsQuerier, logger *slog.Logger) *AcctEnvironmentsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctEnvironmentsHandler{
		queries: queries,
		logger:  logger,
	}
}

// Execute runs the get_account_environments tool
func (h *AcctEnvironmentsHandler) Execute(ctx context.Context, input *AcctEnvironmentsInput) (*ToolResult, error) {
	start := time.Now()

	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	h.logger.Info("executing get_account_environments", "company_id", input.CompanyID)

	var companyUUID pgtype.UUID
	if err := companyUUID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("Invalid company_id format: %v", err)), nil
	}

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	envs, err := h.queries.ListEnvironmentsByCompany(queryCtx, companyUUID)
	if err != nil {
		return nil, fmt.Errorf("listing environments: %w", err)
	}

	environments := make([]EnvironmentDetail, 0, len(envs))
	for _, env := range envs {
		detail := EnvironmentDetail{
			ID:                 formatUUID(env.ID),
			Name:               env.Name,
			CloudProvider:      pgTextToPtr(env.CloudProvider),
			Platform:           pgTextToPtr(env.Platform),
			KubernetesVersion:  pgTextToPtr(env.KubernetesVersion),
			NodeCount:          pgInt4ToPtr(env.NodeCount),
			MeshSize:           pgInt4ToPtr(env.MeshSize),
			CallVolumeEstimate: pgTextToPtr(env.CallVolumeEstimate),
			Notes:              pgTextToPtr(env.Notes),
		}

		// Fetch products for this environment
		products, err := h.queries.ListProductsByEnvironment(queryCtx, env.ID)
		if err != nil {
			h.logger.Error("failed to list products for environment", "env_id", formatUUID(env.ID), "error", err)
		} else {
			detail.Products = make([]ProductDetail, 0, len(products))
			for _, p := range products {
				pd := ProductDetail{
					ID:             formatUUID(p.ID),
					ProductName:    p.ProductName,
					ProductVersion: pgTextToPtr(p.ProductVersion),
					Distribution:   pgTextToPtr(p.Distribution),
					IsSoloProduct:  p.IsSoloProduct,
				}
				if len(p.Features) > 0 {
					pd.Features = p.Features
				}
				detail.Products = append(detail.Products, pd)
			}
		}

		// Fetch clusters for this environment
		clusters, err := h.queries.ListClustersByEnvironment(queryCtx, env.ID)
		if err != nil {
			h.logger.Error("failed to list clusters for environment", "env_id", formatUUID(env.ID), "error", err)
		} else {
			detail.Clusters = make([]ClusterDetail, 0, len(clusters))
			for _, c := range clusters {
				detail.Clusters = append(detail.Clusters, ClusterDetail{
					ID:                formatUUID(c.ID),
					Name:              c.Name,
					Region:            pgTextToPtr(c.Region),
					KubernetesVersion: pgTextToPtr(c.KubernetesVersion),
					NodeCount:         pgInt4ToPtr(c.NodeCount),
					Notes:             pgTextToPtr(c.Notes),
				})
			}
		}

		// Fetch teams for this environment
		teams, err := h.queries.ListTeamsByEnvironment(queryCtx, env.ID)
		if err != nil {
			h.logger.Error("failed to list teams for environment", "env_id", formatUUID(env.ID), "error", err)
		} else {
			detail.Teams = make([]TeamLink, 0, len(teams))
			for _, t := range teams {
				detail.Teams = append(detail.Teams, TeamLink{
					ID:           formatUUID(t.ID),
					Name:         t.Name,
					Function:     pgTextToPtr(t.Function),
					Relationship: t.Relationship,
				})
			}
		}

		environments = append(environments, detail)
	}

	output := &AcctEnvironmentsOutput{
		Environments: environments,
	}

	h.logger.Info("get_account_environments completed",
		"company_id", input.CompanyID,
		"environment_count", len(environments),
		"duration", time.Since(start))

	return NewToolResult(output), nil
}
