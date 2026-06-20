package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"

	"github.com/solo-io/customer360/internal/ai"
	apidocs "github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/docs"
)

// swagger type reference
var _ = apidocs.ErrorResponse{}

// DocListItem represents a documentation article in list view
type DocListItem struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Description string `json:"description"`
	NavOrder    int    `json:"nav_order"`
}

// TOCItemResponse represents a table of contents entry for API responses
type TOCItemResponse struct {
	Level  int    `json:"level"`
	Text   string `json:"text"`
	Anchor string `json:"anchor"`
}

// DocDetail represents a full documentation article
type DocDetail struct {
	Slug        string            `json:"slug"`
	Title       string            `json:"title"`
	Category    string            `json:"category"`
	Description string            `json:"description"`
	Content     string            `json:"content"`
	TOC         []TOCItemResponse `json:"toc"`
}

// NavArticleResponse represents an article in the navigation API response
type NavArticleResponse struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Order       int    `json:"order"`
	Description string `json:"description"`
}

// NavResponse represents the navigation API response grouped by category
type NavResponse struct {
	Onboarding []NavArticleResponse `json:"onboarding"`
	Features   []NavArticleResponse `json:"features"`
	Admin      []NavArticleResponse `json:"admin"`
}

// handleListDocs returns a list of documentation articles
//
//	@Summary		List documentation articles
//	@Description	Returns a list of all documentation articles with metadata
//	@Tags			documentation
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{array}		DocListItem
//	@Failure		500	{object}	apidocs.ErrorResponse
//	@Router			/docs [get]
func (s *Server) handleListDocs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	articles, err := s.queries.ListDocArticles(ctx)
	if err != nil {
		s.logger.Error("failed to list doc articles", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to list documentation")
		return
	}

	response := make([]DocListItem, len(articles))
	for i, a := range articles {
		navOrder := 0
		if a.NavOrder.Valid {
			navOrder = int(a.NavOrder.Int32)
		}

		response[i] = DocListItem{
			Slug:        a.Slug,
			Title:       a.Title,
			Category:    a.Category,
			Description: textToString(a.Description),
			NavOrder:    navOrder,
		}
	}
	s.jsonResponse(w, http.StatusOK, response)
}

// handleGetDoc returns a single documentation article
//
//	@Summary		Get documentation article
//	@Description	Returns a single documentation article with full content and table of contents
//	@Tags			documentation
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			slug	path		string	true	"Article slug"
//	@Success		200		{object}	DocDetail
//	@Failure		400		{object}	apidocs.ErrorResponse
//	@Failure		404		{object}	apidocs.ErrorResponse
//	@Failure		500		{object}	apidocs.ErrorResponse
//	@Router			/docs/{slug} [get]
func (s *Server) handleGetDoc(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		s.errorResponse(w, http.StatusBadRequest, "Slug is required")
		return
	}

	ctx := r.Context()
	article, err := s.queries.GetDocArticleBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.errorResponse(w, http.StatusNotFound, "Article not found")
			return
		}
		s.logger.Error("failed to get doc article", "slug", slug, "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to get article")
		return
	}

	// Strip frontmatter for display and TOC extraction
	_, markdownContent := docs.ParseFrontmatter(article.Content)
	markdownContent = stripFirstH1(markdownContent)

	// Extract TOC
	tocItems, err := docs.ExtractTOC(markdownContent)
	if err != nil {
		s.logger.Error("failed to extract TOC", "slug", slug, "error", err)
		// Non-fatal, return empty TOC
		tocItems = []docs.TOCItem{}
	}

	// Convert to API response type
	toc := make([]TOCItemResponse, len(tocItems))
	for i, item := range tocItems {
		toc[i] = TOCItemResponse{
			Level:  item.Level,
			Text:   item.Text,
			Anchor: item.Anchor,
		}
	}

	response := DocDetail{
		Slug:        article.Slug,
		Title:       article.Title,
		Category:    article.Category,
		Description: textToString(article.Description),
		Content:     markdownContent,
		TOC:         toc,
	}
	s.jsonResponse(w, http.StatusOK, response)
}

func stripFirstH1(content string) string {
	lines := strings.Split(content, "\n")
	removed := false
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !removed && strings.HasPrefix(line, "# ") && !strings.HasPrefix(line, "## ") {
			removed = true
			// Skip any immediate blank line after the H1
			if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) == "" {
				i++
			}
			continue
		}
		out = append(out, lines[i])
	}
	return strings.Join(out, "\n")
}

// handleGetDocsNav returns the navigation structure grouped by category
//
//	@Summary		Get documentation navigation
//	@Description	Returns the documentation navigation structure grouped by category for sidebar rendering
//	@Tags			documentation
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200	{object}	NavResponse
//	@Failure		500	{object}	apidocs.ErrorResponse
//	@Router			/docs/nav [get]
func (s *Server) handleGetDocsNav(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Fetch all articles from the database
	dbArticles, err := s.queries.ListDocArticlesForNav(ctx)
	if err != nil {
		s.logger.Error("failed to list doc articles for navigation", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Failed to load navigation")
		return
	}

	// Convert db rows to NavArticle format
	articles := make([]docs.NavArticle, len(dbArticles))
	for i, a := range dbArticles {
		order := 0
		if a.NavOrder.Valid {
			order = int(a.NavOrder.Int32)
		}
		articles[i] = docs.NavArticle{
			Slug:        a.Slug,
			Title:       a.Title,
			Category:    a.Category,
			Order:       order,
			Description: textToString(a.Description),
		}
	}

	// Try to load nav.yaml for custom ordering
	var navConfig *docs.NavConfig
	navPath := findNavYamlPath()
	if navPath != "" {
		config, err := docs.LoadNavConfig(navPath)
		if err != nil {
			s.logger.Warn("failed to load nav.yaml, using frontmatter fallback", "error", err)
		} else {
			navConfig = config
		}
	}

	// Build navigation with config or fallback to nav_order
	docsNavResponse := docs.BuildNavigation(navConfig, articles)

	// Convert to API response type
	navResponse := NavResponse{
		Onboarding: convertNavArticles(docsNavResponse.Onboarding),
		Features:   convertNavArticles(docsNavResponse.Features),
		Admin:      convertNavArticles(docsNavResponse.Admin),
	}

	s.jsonResponse(w, http.StatusOK, navResponse)
}

// convertNavArticles converts docs.NavArticle slice to NavArticleResponse slice
func convertNavArticles(articles []docs.NavArticle) []NavArticleResponse {
	result := make([]NavArticleResponse, len(articles))
	for i, a := range articles {
		result[i] = NavArticleResponse{
			Slug:        a.Slug,
			Title:       a.Title,
			Category:    a.Category,
			Order:       a.Order,
			Description: a.Description,
		}
	}
	return result
}

// findNavYamlPath searches for nav.yaml in common locations
func findNavYamlPath() string {
	// Check common paths for nav.yaml
	paths := []string{
		"docs/user-docs/nav.yaml",
		"./docs/user-docs/nav.yaml",
	}

	// Try to find the project root from current working directory
	cwd, err := os.Getwd()
	if err == nil {
		paths = append([]string{filepath.Join(cwd, "docs/user-docs/nav.yaml")}, paths...)
	}

	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}

	return ""
}

// DocsSearchResult represents a single documentation search result
type DocsSearchResult struct {
	DocSlug       string  `json:"doc_slug"`
	DocTitle      string  `json:"doc_title"`
	Heading       *string `json:"heading"`
	HeadingAnchor string  `json:"heading_anchor"`
	Snippet       string  `json:"snippet"`
	Score         float64 `json:"score"` // cosine distance, lower is more similar
}

// DocsSearchResponse is the response for documentation semantic search
type DocsSearchResponse struct {
	Results []DocsSearchResult `json:"results"`
}

const (
	docsSearchLimit         = 20 // Fetch more to allow for deduplication
	docsSearchResultLimit   = 10 // Final result limit after deduplication
	docsSearchSnippetLimit  = 200
	docsSearchMaxPerArticle = 2   // Maximum chunks per article after deduplication
	docsSearchMaxQueryLen   = 500 // Maximum query length to prevent abuse
)

// handleSearchDocs performs semantic search over documentation
//
//	@Summary		Search documentation
//	@Description	Performs semantic search over documentation using AI embeddings
//	@Tags			documentation
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			q	query		string	true	"Search query"
//	@Success		200	{object}	DocsSearchResponse
//	@Failure		400	{object}	apidocs.ErrorResponse
//	@Failure		500	{object}	apidocs.ErrorResponse
//	@Failure		503	{object}	apidocs.ErrorResponseWithCode
//	@Router			/docs/search [get]
func (s *Server) handleSearchDocs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Validate query parameter
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		s.errorResponse(w, http.StatusBadRequest, "query is required")
		return
	}

	// Limit query length to prevent abuse
	if len(query) > docsSearchMaxQueryLen {
		query = query[:docsSearchMaxQueryLen]
	}

	// Get embedding client - prefer injected client (for testability), fall back to global
	var embeddingClient *ai.RetryableEmbeddingClient
	if s.embeddingClient != nil {
		// Try to convert injected client to concrete type
		if rc, ok := s.embeddingClient.(*ai.RetryableEmbeddingClient); ok {
			embeddingClient = rc
		} else {
			// For test mocks, use the injected interface directly
			embResult, err := s.embeddingClient.Embed(ctx, query)
			if err != nil {
				s.logger.Error("failed to embed query", "error", err)
				s.errorResponseWithCode(w, http.StatusServiceUnavailable,
					"AI service temporarily unavailable", "AI_UNAVAILABLE")
				return
			}
			// Successfully embedded via injected client, continue to search
			// Execute pgvector similarity search
			embedding := pgvector.NewVector(embResult.Embedding)
			chunks, err := s.queries.SearchDocChunksByEmbedding(ctx, db.SearchDocChunksByEmbeddingParams{
				Column1: embedding,
				Limit:   docsSearchLimit,
			})
			if err != nil {
				s.logger.Error("failed to search doc chunks", "error", err)
				s.errorResponse(w, http.StatusInternalServerError, "Search failed")
				return
			}

			// Deduplicate results (max 2 chunks per article)
			results := dedupeDocSearchResults(chunks, docsSearchResultLimit, docsSearchMaxPerArticle)

			s.jsonResponse(w, http.StatusOK, DocsSearchResponse{Results: results})
			return
		}
	} else {
		// Use global client
		var err error
		embeddingClient, err = getEmbeddingClient()
		if err != nil || embeddingClient == nil {
			s.logger.Error("embedding client not configured", "error", err)
			s.errorResponseWithCode(w, http.StatusServiceUnavailable,
				"AI service temporarily unavailable", "AI_UNAVAILABLE")
			return
		}
	}

	// Generate embedding for the query
	embResult, err := embeddingClient.Embed(ctx, query)
	if err != nil {
		s.logger.Error("failed to embed query", "error", err)
		s.errorResponseWithCode(w, http.StatusServiceUnavailable,
			"AI service temporarily unavailable", "AI_UNAVAILABLE")
		return
	}

	// Execute pgvector similarity search
	embedding := pgvector.NewVector(embResult.Embedding)
	chunks, err := s.queries.SearchDocChunksByEmbedding(ctx, db.SearchDocChunksByEmbeddingParams{
		Column1: embedding,
		Limit:   docsSearchLimit,
	})
	if err != nil {
		s.logger.Error("failed to search doc chunks", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "Search failed")
		return
	}

	// Deduplicate results (max 2 chunks per article)
	results := dedupeDocSearchResults(chunks, docsSearchResultLimit, docsSearchMaxPerArticle)

	s.jsonResponse(w, http.StatusOK, DocsSearchResponse{Results: results})
}

// dedupeDocSearchResults limits chunks per article and returns top results
func dedupeDocSearchResults(chunks []db.SearchDocChunksByEmbeddingRow, maxResults, maxPerArticle int) []DocsSearchResult {
	articleCounts := make(map[string]int)
	results := make([]DocsSearchResult, 0, maxResults)

	for _, chunk := range chunks {
		if len(results) >= maxResults {
			break
		}

		// Check if we've hit the per-article limit
		if articleCounts[chunk.DocSlug] >= maxPerArticle {
			continue
		}
		articleCounts[chunk.DocSlug]++

		// Convert distance to score (the raw distance is already our score)
		var score float64
		switch v := chunk.Distance.(type) {
		case float64:
			score = v
		case float32:
			score = float64(v)
		default:
			score = 0
		}

		// Create snippet from content (first N characters)
		snippet := chunk.Content
		if len(snippet) > docsSearchSnippetLimit {
			snippet = snippet[:docsSearchSnippetLimit]
			// Try to end at a word boundary
			if lastSpace := strings.LastIndex(snippet, " "); lastSpace > docsSearchSnippetLimit/2 {
				snippet = snippet[:lastSpace]
			}
			snippet += "..."
		}

		// Get heading (may be nil)
		var heading *string
		if chunk.Heading.Valid && chunk.Heading.String != "" {
			heading = &chunk.Heading.String
		}

		// Get heading anchor
		headingAnchor := ""
		if chunk.HeadingAnchor.Valid {
			headingAnchor = chunk.HeadingAnchor.String
		}

		results = append(results, DocsSearchResult{
			DocSlug:       chunk.DocSlug,
			DocTitle:      chunk.DocTitle,
			Heading:       heading,
			HeadingAnchor: headingAnchor,
			Snippet:       snippet,
			Score:         score,
		})
	}

	return results
}
