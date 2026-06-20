package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/db"
)

// SearchResult represents a single search result
type SearchResult struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	Subtitle      *string `json:"subtitle,omitempty"`
	CompanyName   *string `json:"companyName,omitempty"`
	CompanyID     *string `json:"companyId,omitempty"`
	SfAccountType *string `json:"sfAccountType,omitempty"`
}

// companyToSearchResult maps a db.Company to a SearchResult for the company
// branch of the global search response. SfAccountType is extracted from the
// raw Salesforce payload so the UI can render an Ex-Customer marker.
func companyToSearchResult(c db.Company) SearchResult {
	name := c.SourceID
	if c.Name.Valid {
		name = c.Name.String
	}
	result := SearchResult{
		ID:   uuidToString(c.ID),
		Name: name,
		Type: "company",
	}
	if c.Raw != nil {
		var raw map[string]interface{}
		if err := json.Unmarshal(c.Raw, &raw); err == nil {
			if val, ok := raw["Type"]; ok {
				if typeVal, ok := val.(string); ok && typeVal != "" {
					result.SfAccountType = &typeVal
				}
			}
		}
	}
	return result
}

// InteractionSearchResult represents a search result from hybrid search
type InteractionSearchResult struct {
	ID            string  `json:"id"`
	InteractionID string  `json:"interactionId"`
	CompanyID     string  `json:"companyId"`
	CompanyName   string  `json:"companyName"`
	SourceType    string  `json:"sourceType"`
	Title         string  `json:"title"`
	Preview       string  `json:"preview"`
	OccurredAt    string  `json:"occurredAt"`
	Score         float32 `json:"score"`
}

// SearchResults contains grouped search results
type SearchResults struct {
	Companies     []SearchResult            `json:"companies"`
	Contacts      []SearchResult            `json:"contacts"`
	Opportunities []SearchResult            `json:"opportunities"`
	Interactions  []InteractionSearchResult `json:"interactions,omitempty"`
}

// GlobalSearchResponse is the response for the global search endpoint
type GlobalSearchResponse struct {
	Query      string        `json:"query"`
	Results    SearchResults `json:"results"`
	TotalCount int           `json:"totalCount"`
	SearchMode string        `json:"searchMode,omitempty"`
}

const (
	searchLimit         = 10
	interactionLimit    = 5
	hybridSearchTimeout = 5 * time.Second
)

// hybridSearchTriggers are words that suggest the user wants content search
var hybridSearchTriggers = []string{
	"ticket", "call", "email", "issue", "meeting",
	"about", "regarding", "problem", "discussion",
}

// shouldRunHybridSearch determines if the query warrants hybrid search
func shouldRunHybridSearch(query string) bool {
	words := strings.Fields(query)
	if len(words) >= 4 {
		return true
	}
	queryLower := strings.ToLower(query)
	for _, trigger := range hybridSearchTriggers {
		if strings.Contains(queryLower, trigger) {
			return true
		}
	}
	return false
}

// runHybridSearch performs semantic search and returns interaction results
func (s *Server) runHybridSearch(ctx context.Context, query string) []InteractionSearchResult {
	s.logger.Info("hybrid search starting", "query", query)

	// Get embedding client
	embeddingClient, err := getEmbeddingClient()
	if err != nil {
		s.logger.Warn("hybrid search skipped: embedding client error", "error", err)
		return nil
	}
	if embeddingClient == nil {
		s.logger.Info("hybrid search skipped: VERTEX_PROJECT_ID not configured")
		return nil
	}

	// Create timeout context
	searchCtx, cancel := context.WithTimeout(ctx, hybridSearchTimeout)
	defer cancel()

	// Generate embedding
	embResult, err := embeddingClient.Embed(searchCtx, query)
	if err != nil {
		s.logger.Warn("hybrid search embedding failed", "error", err)
		return nil
	}
	s.logger.Info("hybrid search embedding generated", "dimensions", len(embResult.Embedding))

	// Execute hybrid search (no company filter for global search)
	embedding := pgvector.NewVector(embResult.Embedding)
	results, err := s.queries.HybridSearchChunks(searchCtx, db.HybridSearchChunksParams{
		WebsearchToTsquery: query,
		Embedding:          embedding,
		Column3:            pgtype.UUID{},        // No company filter
		Column4:            nil,                  // No source type filter
		Column5:            pgtype.Timestamptz{}, // No date filter
		Limit:              interactionLimit,
	})
	if err != nil {
		s.logger.Warn("hybrid search query failed", "error", err)
		return nil
	}
	s.logger.Info("hybrid search query completed", "rawResults", len(results))

	// Convert to response format
	interactions := make([]InteractionSearchResult, 0, len(results))
	skippedCount := 0
	for _, r := range results {
		// Skip results without valid interaction ID (required for deep linking)
		if !r.InteractionID.Valid {
			skippedCount++
			s.logger.Info("hybrid search skipping result: no interaction ID", "chunkID", r.ID)
			continue
		}

		interaction := InteractionSearchResult{
			ID:            fmt.Sprintf("%d", r.ID),
			InteractionID: uuidToString(r.InteractionID),
			CompanyID:     uuidToString(r.CompanyID),
			SourceType:    r.SourceType,
			Score:         r.Score,
		}
		if r.CompanyName.Valid {
			interaction.CompanyName = r.CompanyName.String
		}
		if r.Title.Valid {
			interaction.Title = r.Title.String
		} else {
			interaction.Title = truncateForTitle(r.Content)
		}
		if r.OccurredAt.Valid {
			interaction.OccurredAt = r.OccurredAt.Time.Format(time.RFC3339)
		}
		interaction.Preview = truncateString(r.Content, 100)

		interactions = append(interactions, interaction)
	}

	s.logger.Info("hybrid search returning", "interactions", len(interactions), "skipped", skippedCount)
	return interactions
}

// truncateForTitle creates a short title from content
func truncateForTitle(s string) string {
	if len(s) <= 60 {
		return s
	}
	truncated := s[:60]
	if lastSpace := strings.LastIndex(truncated, " "); lastSpace > 30 {
		return truncated[:lastSpace] + "..."
	}
	return truncated + "..."
}

// handleGlobalSearch performs global search across entities
//
//	@Summary		Global search
//	@Description	Searches across companies, contacts, and opportunities. For longer or semantic queries, also searches interactions using hybrid FTS+vector search.
//	@Tags			search
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			q	query		string	true	"Search query"
//	@Success		200	{object}	GlobalSearchResponse
//	@Failure		401	{object}	docs.ErrorResponse
//	@Router			/search [get]
func (s *Server) handleGlobalSearch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	if query == "" {
		s.jsonResponse(w, http.StatusOK, GlobalSearchResponse{
			Query: "",
			Results: SearchResults{
				Companies:     []SearchResult{},
				Contacts:      []SearchResult{},
				Opportunities: []SearchResult{},
			},
			TotalCount: 0,
		})
		return
	}

	response := GlobalSearchResponse{
		Query: query,
		Results: SearchResults{
			Companies:     []SearchResult{},
			Contacts:      []SearchResult{},
			Opportunities: []SearchResult{},
		},
		TotalCount: 0,
	}

	// Determine if we should run hybrid search
	runHybrid := shouldRunHybridSearch(query)

	var wg sync.WaitGroup
	var interactions []InteractionSearchResult
	var interactionsMu sync.Mutex

	// Start hybrid search in background if triggered
	if runHybrid {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results := s.runHybridSearch(ctx, query)
			interactionsMu.Lock()
			interactions = results
			interactionsMu.Unlock()
		}()
	}

	// Search companies (priority)
	companies, err := s.queries.SearchCompanies(ctx, db.SearchCompaniesParams{
		Column1: pgtype.Text{String: query, Valid: true},
		Limit:   searchLimit,
		Offset:  0,
	})
	if err != nil {
		s.logger.Error("failed to search companies", "error", err)
	} else {
		for _, c := range companies {
			response.Results.Companies = append(response.Results.Companies, companyToSearchResult(c))
		}
		response.TotalCount += len(companies)
	}

	// Search contacts (end_users)
	contacts, err := s.queries.SearchEndUsers(ctx, db.SearchEndUsersParams{
		Column1: pgtype.Text{String: query, Valid: true},
		Limit:   searchLimit,
	})
	if err != nil {
		s.logger.Error("failed to search contacts", "error", err)
	} else {
		// Get company names for contacts
		companyNames := make(map[string]string)
		for _, c := range contacts {
			if c.CompanyID.Valid {
				companyID := uuidToString(c.CompanyID)
				if _, exists := companyNames[companyID]; !exists {
					company, err := s.queries.GetCompanyByID(ctx, c.CompanyID)
					if err == nil && company.Name.Valid {
						companyNames[companyID] = company.Name.String
					}
				}
			}
		}

		for _, c := range contacts {
			var name string
			if c.FirstName.Valid && c.LastName.Valid {
				name = c.FirstName.String + " " + c.LastName.String
			} else if c.FirstName.Valid {
				name = c.FirstName.String
			} else if c.LastName.Valid {
				name = c.LastName.String
			} else if c.Email.Valid {
				name = c.Email.String
			} else {
				name = "Unknown"
			}

			result := SearchResult{
				ID:   uuidToString(c.ID),
				Name: name,
				Type: "contact",
			}

			if c.Email.Valid {
				result.Subtitle = &c.Email.String
			} else if c.Title.Valid {
				result.Subtitle = &c.Title.String
			}

			if c.CompanyID.Valid {
				companyID := uuidToString(c.CompanyID)
				result.CompanyID = &companyID
				if companyName, exists := companyNames[companyID]; exists {
					result.CompanyName = &companyName
				}
			}

			response.Results.Contacts = append(response.Results.Contacts, result)
		}
		response.TotalCount += len(contacts)
	}

	// Search opportunities
	opportunities, err := s.queries.SearchOpportunities(ctx, db.SearchOpportunitiesParams{
		Column1: pgtype.Text{String: query, Valid: true},
		Limit:   searchLimit,
	})
	if err != nil {
		s.logger.Error("failed to search opportunities", "error", err)
	} else {
		for _, o := range opportunities {
			var name string
			if o.Name.Valid {
				name = o.Name.String
			} else {
				name = "Unnamed Opportunity"
			}

			result := SearchResult{
				ID:   uuidToString(o.ID),
				Name: name,
				Type: "opportunity",
			}

			if o.StageName.Valid {
				result.Subtitle = &o.StageName.String
			}

			if o.CompanyID.Valid {
				companyID := uuidToString(o.CompanyID)
				result.CompanyID = &companyID
			}

			response.Results.Opportunities = append(response.Results.Opportunities, result)
		}
		response.TotalCount += len(opportunities)
	}

	// Wait for hybrid search to complete
	wg.Wait()

	// Add interaction results if any
	s.logger.Info("global search adding interactions", "count", len(interactions))
	if len(interactions) > 0 {
		response.Results.Interactions = interactions
		response.TotalCount += len(interactions)
		response.SearchMode = "hybrid"
	}

	s.logger.Info("global search response", "totalCount", response.TotalCount, "searchMode", response.SearchMode)
	s.jsonResponse(w, http.StatusOK, response)
}
