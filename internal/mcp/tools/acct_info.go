package tools

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// AcctInfoQuerier defines the database interface for get_account_info
type AcctInfoQuerier interface {
	GetCompanyWithNextRenewal(ctx context.Context, id pgtype.UUID) (db.GetCompanyWithNextRenewalRow, error)
	GetActiveARRByCompany(ctx context.Context, companyID pgtype.UUID) (pgtype.Numeric, error)
}

// AcctInfoInput is the input for the get_account_info tool
type AcctInfoInput struct {
	CompanyID string `json:"company_id"`
}

// AcctInfoOutput is the output for the get_account_info tool
type AcctInfoOutput struct {
	Info map[string]any `json:"info"`
}

// AcctInfoHandler handles the get_account_info MCP tool
type AcctInfoHandler struct {
	queries AcctInfoQuerier
	logger  *slog.Logger
}

// NewAcctInfoHandler creates a new handler for get_account_info
func NewAcctInfoHandler(queries AcctInfoQuerier, logger *slog.Logger) *AcctInfoHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AcctInfoHandler{queries: queries, logger: logger}
}

// Execute runs the get_account_info tool
func (h *AcctInfoHandler) Execute(ctx context.Context, input *AcctInfoInput) (*ToolResult, error) {
	if input == nil || input.CompanyID == "" {
		return NewToolError("company_id is required"), nil
	}

	var companyID pgtype.UUID
	if err := companyID.Scan(input.CompanyID); err != nil {
		return NewToolError(fmt.Sprintf("invalid company_id: %v", err)), nil
	}

	start := time.Now()
	h.logger.Info("executing get_account_info", "company_id", input.CompanyID)

	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	company, err := h.queries.GetCompanyWithNextRenewal(queryCtx, companyID)
	if err != nil {
		h.logger.Error("failed to get account info", "error", err, "duration", time.Since(start))
		return NewToolError(fmt.Sprintf("Failed to retrieve account info: %v", err)), nil
	}

	info := map[string]any{
		"id":   formatUUID(company.ID),
		"name": pgTextToString(company.Name),
	}

	// Fetch ARR from opportunities
	arr, err := h.queries.GetActiveARRByCompany(queryCtx, companyID)
	if err == nil && arr.Valid {
		info["arr"] = numericToFloat(arr)
	}

	// Include next renewal date if available
	if company.NextRenewalDate != nil {
		if t, ok := company.NextRenewalDate.(time.Time); ok {
			info["nextRenewalDate"] = t.Format("2006-01-02")
		}
	}

	setIfValid := func(key string, val pgtype.Text) {
		if val.Valid {
			info[key] = val.String
		}
	}

	setIfValid("productionStatus", company.ProductionStatus)
	setIfValid("lifecyclePhase", company.LifecyclePhase)
	setIfValid("csmOwner", company.CsmOwner)
	setIfValid("accountOwner", company.OwnerName)
	setIfValid("ownerEmail", company.OwnerEmail)
	setIfValid("cseOwner", company.CseOwner)
	setIfValid("csaOwner", company.CsaOwner)
	setIfValid("region", company.Region)
	setIfValid("territoryRegion", company.TerritoryRegion)
	setIfValid("productsInProduction", company.ProductsInProduction)
	setIfValid("featuresUtilized", company.FeaturesUtilized)
	setIfValid("cloudProviders", company.CloudProviders)
	setIfValid("businessUseCases", company.BusinessUseCases)
	setIfValid("syncCadence", company.SyncCadence)
	setIfValid("accountRating", company.AccountRating)
	setIfValid("icpFireLabel", company.IcpFireLabel)
	setIfValid("propensityType", company.PropensityType)

	if company.CsTop30.Valid {
		info["csTop30"] = company.CsTop30.Bool
	}
	if company.Churn.Valid {
		info["churn"] = company.Churn.Bool
	}

	h.logger.Info("get_account_info completed",
		"company_id", input.CompanyID,
		"duration", time.Since(start))

	return NewToolResult(&AcctInfoOutput{Info: info}), nil
}
