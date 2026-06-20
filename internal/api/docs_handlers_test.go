package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

// MockQuerier embeds db.Querier to satisfy the interface,
// allowing us to override only the methods we need.
type DocsMockQuerier struct {
	db.Querier
	ListDocArticlesFunc            func(ctx context.Context) ([]db.ListDocArticlesRow, error)
	GetDocArticleBySlugFunc        func(ctx context.Context, slug string) (db.DocArticle, error)
	ListDocArticlesForNavFunc      func(ctx context.Context) ([]db.ListDocArticlesForNavRow, error)
	SearchDocChunksByEmbeddingFunc func(ctx context.Context, params db.SearchDocChunksByEmbeddingParams) ([]db.SearchDocChunksByEmbeddingRow, error)
}

func (m *DocsMockQuerier) ListDocArticles(ctx context.Context) ([]db.ListDocArticlesRow, error) {
	if m.ListDocArticlesFunc != nil {
		return m.ListDocArticlesFunc(ctx)
	}
	return nil, nil
}

func (m *DocsMockQuerier) GetDocArticleBySlug(ctx context.Context, slug string) (db.DocArticle, error) {
	if m.GetDocArticleBySlugFunc != nil {
		return m.GetDocArticleBySlugFunc(ctx, slug)
	}
	return db.DocArticle{}, nil
}

func (m *DocsMockQuerier) ListDocArticlesForNav(ctx context.Context) ([]db.ListDocArticlesForNavRow, error) {
	if m.ListDocArticlesForNavFunc != nil {
		return m.ListDocArticlesForNavFunc(ctx)
	}
	return nil, nil
}

func (m *DocsMockQuerier) SearchDocChunksByEmbedding(ctx context.Context, params db.SearchDocChunksByEmbeddingParams) ([]db.SearchDocChunksByEmbeddingRow, error) {
	if m.SearchDocChunksByEmbeddingFunc != nil {
		return m.SearchDocChunksByEmbeddingFunc(ctx, params)
	}
	return nil, nil
}

func TestDocsAuth(t *testing.T) {
	mockDB := &DocsMockQuerier{
		ListDocArticlesFunc: func(ctx context.Context) ([]db.ListDocArticlesRow, error) {
			return []db.ListDocArticlesRow{}, nil
		},
		GetDocArticleBySlugFunc: func(ctx context.Context, slug string) (db.DocArticle, error) {
			return db.DocArticle{Slug: slug, Title: "Test"}, nil
		},
		ListDocArticlesForNavFunc: func(ctx context.Context) ([]db.ListDocArticlesForNavRow, error) {
			return []db.ListDocArticlesForNavRow{}, nil
		},
	}
	// Setup Auth
	jwtManager := auth.NewJWTManager("secret", time.Hour)
	authConfig := AuthConfig{
		JWTSecret: "secret",
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithQueries(mockDB), WithJWTManager(jwtManager), WithAuthConfig(authConfig))

	testCases := []struct {
		name     string
		path     string
		method   string
		wantCode int
	}{
		{"ListDocs_NoAuth", "/api/docs", "GET", http.StatusUnauthorized},
		{"GetDoc_NoAuth", "/api/docs/some-slug", "GET", http.StatusUnauthorized},
		{"GetNav_NoAuth", "/api/docs/nav", "GET", http.StatusUnauthorized},
		{"SearchDocs_NoAuth", "/api/docs/search?q=test", "GET", http.StatusUnauthorized},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.path == "/api/docs/some-slug" {
				req.SetPathValue("slug", "some-slug")
			}
			rr := httptest.NewRecorder()
			server.ServeHTTP(rr, req)
			assert.Equal(t, tc.wantCode, rr.Code)
		})
	}

	// Case 2: Valid Auth
	token, _, _ := jwtManager.GenerateToken("user@example.com", "User", "", "user", "solo-io")

	authTestCases := []struct {
		name     string
		path     string
		method   string
		wantCode int
	}{
		{"ListDocs_Auth", "/api/docs", "GET", http.StatusOK},
		{"GetDoc_Auth", "/api/docs/some-slug", "GET", http.StatusOK},
		{"GetNav_Auth", "/api/docs/nav", "GET", http.StatusOK},
		{"SearchDocs_Auth", "/api/docs/search?q=test", "GET", http.StatusServiceUnavailable}, // 503 because AI not configured
	}

	for _, tc := range authTestCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.path == "/api/docs/some-slug" {
				req.SetPathValue("slug", "some-slug")
			}
			req.AddCookie(&http.Cookie{Name: authCookieName, Value: token})
			rr := httptest.NewRecorder()
			server.ServeHTTP(rr, req)
			assert.Equal(t, tc.wantCode, rr.Code)
		})
	}
}

func TestDocsAuthDisabled(t *testing.T) {
	mockDB := &DocsMockQuerier{
		ListDocArticlesFunc: func(ctx context.Context) ([]db.ListDocArticlesRow, error) {
			return []db.ListDocArticlesRow{}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithQueries(mockDB), WithAuthDisabled(true))

	req := httptest.NewRequest("GET", "/api/docs", nil)
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestHandleListDocs(t *testing.T) {
	mockDB := &DocsMockQuerier{
		ListDocArticlesFunc: func(ctx context.Context) ([]db.ListDocArticlesRow, error) {
			return []db.ListDocArticlesRow{
				{
					Slug:        "article-1",
					Title:       "Article 1",
					Category:    "general",
					Description: pgtype.Text{String: "Desc 1", Valid: true},
					NavOrder:    pgtype.Int4{Int32: 1, Valid: true},
				},
			}, nil
		},
	}

	// Create server with mock DB
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithQueries(mockDB))

	req := httptest.NewRequest("GET", "/api/docs", nil)
	rr := httptest.NewRecorder()

	server.handleListDocs(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var response []DocListItem
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Len(t, response, 1)
	assert.Equal(t, "article-1", response[0].Slug)
	assert.Equal(t, "Desc 1", response[0].Description)
}

func TestHandleGetDoc(t *testing.T) {
	mockDB := &DocsMockQuerier{
		GetDocArticleBySlugFunc: func(ctx context.Context, slug string) (db.DocArticle, error) {
			if slug == "article-1" {
				return db.DocArticle{
						Slug:        "article-1",
						Title:       "Article 1",
						Category:    "general",
						Description: pgtype.Text{String: "Desc 1", Valid: true},
						Content:     "## Heading 2\nContent",
						NavOrder:    pgtype.Int4{Int32: 1, Valid: true},
					},
					nil
			}
			return db.DocArticle{}, assert.AnError
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithQueries(mockDB))

	// Note: In a real request, mux handles path params.
	// Since we are calling handleGetDoc directly, we might need to rely on how the handler extracts params.
	// If it uses r.PathValue("slug"), we need Go 1.22+ httptest support or manually set it.
	// Given the project uses Go 1.25 (per go.mod), r.PathValue works.

	req := httptest.NewRequest("GET", "/api/docs/article-1", nil)
	req.SetPathValue("slug", "article-1") // Go 1.22+ feature

	rr := httptest.NewRecorder()

	server.handleGetDoc(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var response DocDetail
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Equal(t, "article-1", response.Slug)
	assert.Equal(t, "Article 1", response.Title)
	assert.Len(t, response.TOC, 1)
	assert.Equal(t, "Heading 2", response.TOC[0].Text)
}

func TestHandleGetDoc_NotFound(t *testing.T) {
	mockDB := &DocsMockQuerier{
		GetDocArticleBySlugFunc: func(ctx context.Context, slug string) (db.DocArticle, error) {
			return db.DocArticle{}, pgx.ErrNoRows
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithQueries(mockDB))

	req := httptest.NewRequest("GET", "/api/docs/missing-article", nil)
	req.SetPathValue("slug", "missing-article")

	rr := httptest.NewRecorder()

	server.handleGetDoc(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

// TestHandleGetDoc_NoAIDependency verifies that the docs content endpoint
// has no AI dependencies and returns content successfully even when AI is unavailable.
// This is critical for graceful degradation per Story 5.4 (NFR10-NFR12).
func TestHandleGetDoc_NoAIDependency(t *testing.T) {
	// Setup mock that returns article content
	mockDB := &DocsMockQuerier{
		GetDocArticleBySlugFunc: func(ctx context.Context, slug string) (db.DocArticle, error) {
			return db.DocArticle{
				Slug:        slug,
				Title:       "Test Article",
				Category:    "general",
				Description: pgtype.Text{String: "Test description", Valid: true},
				Content:     "# Title\n\nThis is markdown content with no AI processing required.",
			}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Create server WITHOUT any AI configuration - this simulates AI being unavailable
	// The key assertion is that docs still work without AI
	server := NewServer(nil, logger, WithQueries(mockDB))

	req := httptest.NewRequest("GET", "/api/docs/test-article", nil)
	req.SetPathValue("slug", "test-article")

	rr := httptest.NewRecorder()
	server.handleGetDoc(rr, req)

	// Docs endpoint should return 200 OK even without AI
	assert.Equal(t, http.StatusOK, rr.Code)

	var response DocDetail
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Equal(t, "test-article", response.Slug)
	assert.Equal(t, "Test Article", response.Title)
	assert.Contains(t, response.Content, "markdown content")
}

// TestErrorResponseWithCode verifies the structured error response format
// used for graceful degradation when AI services are unavailable.
func TestErrorResponseWithCode(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	rr := httptest.NewRecorder()
	server.errorResponseWithCode(rr, http.StatusServiceUnavailable, "AI search temporarily unavailable", "AI_UNAVAILABLE")

	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.Equal(t, "application/json", rr.Header().Get("Content-Type"))

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Equal(t, "AI search temporarily unavailable", response["error"])
	assert.Equal(t, "AI_UNAVAILABLE", response["code"])
}

// TestHandleGetDocsNav tests the navigation endpoint
func TestHandleGetDocsNav(t *testing.T) {
	mockDB := &DocsMockQuerier{
		ListDocArticlesForNavFunc: func(ctx context.Context) ([]db.ListDocArticlesForNavRow, error) {
			return []db.ListDocArticlesForNavRow{
				{Slug: "getting-started", Title: "Getting Started", Category: "onboarding", Description: pgtype.Text{String: "Intro", Valid: true}, NavOrder: pgtype.Int4{Int32: 1, Valid: true}},
				{Slug: "dashboard-overview", Title: "Dashboard Overview", Category: "onboarding", Description: pgtype.Text{String: "Dashboard desc", Valid: true}, NavOrder: pgtype.Int4{Int32: 2, Valid: true}},
				{Slug: "activity-timeline", Title: "Activity Timeline", Category: "features", Description: pgtype.Text{String: "Activity desc", Valid: true}, NavOrder: pgtype.Int4{Int32: 1, Valid: true}},
				{Slug: "field-mappings", Title: "Field Mappings", Category: "admin", Description: pgtype.Text{String: "Admin desc", Valid: true}, NavOrder: pgtype.Int4{Int32: 1, Valid: true}},
			}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithQueries(mockDB))

	req := httptest.NewRequest("GET", "/api/docs/nav", nil)
	rr := httptest.NewRecorder()

	server.handleGetDocsNav(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var response map[string][]map[string]interface{}
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)

	// Check onboarding category
	assert.Len(t, response["onboarding"], 2)
	assert.Equal(t, "getting-started", response["onboarding"][0]["slug"])

	// Check features category
	assert.Len(t, response["features"], 1)
	assert.Equal(t, "activity-timeline", response["features"][0]["slug"])

	// Check admin category
	assert.Len(t, response["admin"], 1)
	assert.Equal(t, "field-mappings", response["admin"][0]["slug"])
}

func TestHandleGetDocsNav_Empty(t *testing.T) {
	mockDB := &DocsMockQuerier{
		ListDocArticlesForNavFunc: func(ctx context.Context) ([]db.ListDocArticlesForNavRow, error) {
			return []db.ListDocArticlesForNavRow{}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger, WithQueries(mockDB))

	req := httptest.NewRequest("GET", "/api/docs/nav", nil)
	rr := httptest.NewRecorder()

	server.handleGetDocsNav(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var response map[string][]map[string]interface{}
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)

	// All categories should be empty arrays
	assert.Len(t, response["onboarding"], 0)
	assert.Len(t, response["features"], 0)
	assert.Len(t, response["admin"], 0)
}

// TestHandleSearchDocs_EmptyQuery tests that an empty query returns 400 Bad Request
func TestHandleSearchDocs_EmptyQuery(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	// Test with no query parameter
	req := httptest.NewRequest("GET", "/api/docs/search", nil)
	rr := httptest.NewRecorder()
	server.handleSearchDocs(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Equal(t, "query is required", response["error"])

	// Test with empty query parameter
	req2 := httptest.NewRequest("GET", "/api/docs/search?q=", nil)
	rr2 := httptest.NewRecorder()
	server.handleSearchDocs(rr2, req2)

	assert.Equal(t, http.StatusBadRequest, rr2.Code)

	// Test with whitespace-only query (URL encoded)
	req3 := httptest.NewRequest("GET", "/api/docs/search?q=%20%20%20", nil)
	rr3 := httptest.NewRecorder()
	server.handleSearchDocs(rr3, req3)

	assert.Equal(t, http.StatusBadRequest, rr3.Code)
}

// TestHandleSearchDocs_NoEmbeddingClient tests graceful degradation when AI is unavailable
func TestHandleSearchDocs_NoEmbeddingClient(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	// Server without AI configuration
	server := NewServer(nil, logger)

	req := httptest.NewRequest("GET", "/api/docs/search?q=sentiment%20analysis", nil)
	rr := httptest.NewRecorder()
	server.handleSearchDocs(rr, req)

	// Should return 503 with AI_UNAVAILABLE code
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Equal(t, "AI service temporarily unavailable", response["error"])
	assert.Equal(t, "AI_UNAVAILABLE", response["code"])
}

// TestDedupeDocSearchResults tests the deduplication logic
func TestDedupeDocSearchResults(t *testing.T) {
	// Create test chunks - same article appears multiple times
	chunks := []db.SearchDocChunksByEmbeddingRow{
		{DocSlug: "article-1", DocTitle: "Article 1", Content: "Content 1", Distance: float64(0.1), Heading: pgtype.Text{String: "Heading 1", Valid: true}, HeadingAnchor: pgtype.Text{String: "heading-1", Valid: true}},
		{DocSlug: "article-1", DocTitle: "Article 1", Content: "Content 2", Distance: float64(0.15), Heading: pgtype.Text{String: "Heading 2", Valid: true}, HeadingAnchor: pgtype.Text{String: "heading-2", Valid: true}},
		{DocSlug: "article-1", DocTitle: "Article 1", Content: "Content 3", Distance: float64(0.2), Heading: pgtype.Text{String: "Heading 3", Valid: true}, HeadingAnchor: pgtype.Text{String: "heading-3", Valid: true}}, // Should be excluded (> maxPerArticle)
		{DocSlug: "article-2", DocTitle: "Article 2", Content: "Content 4", Distance: float64(0.25), Heading: pgtype.Text{String: "Heading 4", Valid: true}, HeadingAnchor: pgtype.Text{String: "heading-4", Valid: true}},
		{DocSlug: "article-2", DocTitle: "Article 2", Content: "Content 5", Distance: float64(0.3), Heading: pgtype.Text{String: "Heading 5", Valid: true}, HeadingAnchor: pgtype.Text{String: "heading-5", Valid: true}},
	}

	results := dedupeDocSearchResults(chunks, 10, 2)

	// Should have 4 results: 2 from article-1 and 2 from article-2
	assert.Len(t, results, 4)

	// Check article-1 appears exactly twice
	article1Count := 0
	for _, r := range results {
		if r.DocSlug == "article-1" {
			article1Count++
		}
	}
	assert.Equal(t, 2, article1Count)

	// Check results are in order by score
	assert.Equal(t, "article-1", results[0].DocSlug)
	assert.Equal(t, float64(0.1), results[0].Score)
}

// TestDedupeDocSearchResults_SnippetTruncation tests snippet truncation
func TestDedupeDocSearchResults_SnippetTruncation(t *testing.T) {
	longContent := "This is a very long piece of content that should be truncated because it exceeds the maximum snippet length of 200 characters. " +
		"Adding more text here to ensure we hit the limit and test the truncation logic properly. " +
		"Even more text to go beyond the limit for sure now."

	chunks := []db.SearchDocChunksByEmbeddingRow{
		{DocSlug: "article-1", DocTitle: "Article 1", Content: longContent, Distance: float64(0.1), Heading: pgtype.Text{Valid: false}, HeadingAnchor: pgtype.Text{Valid: false}},
	}

	results := dedupeDocSearchResults(chunks, 10, 2)

	assert.Len(t, results, 1)
	// Snippet should be truncated and end with "..."
	assert.True(t, len(results[0].Snippet) <= 203) // 200 chars + "..."
	assert.Contains(t, results[0].Snippet, "...")
}

// TestDedupeDocSearchResults_NilHeading tests handling of nil heading
func TestDedupeDocSearchResults_NilHeading(t *testing.T) {
	chunks := []db.SearchDocChunksByEmbeddingRow{
		{DocSlug: "article-1", DocTitle: "Article 1", Content: "Content", Distance: float64(0.1), Heading: pgtype.Text{Valid: false}, HeadingAnchor: pgtype.Text{String: "anchor", Valid: true}},
	}

	results := dedupeDocSearchResults(chunks, 10, 2)

	assert.Len(t, results, 1)
	assert.Nil(t, results[0].Heading)
	assert.Equal(t, "anchor", results[0].HeadingAnchor)
}

// TestDedupeDocSearchResults_MaxResults tests that maxResults is respected
func TestDedupeDocSearchResults_MaxResults(t *testing.T) {
	chunks := make([]db.SearchDocChunksByEmbeddingRow, 20)
	for i := 0; i < 20; i++ {
		chunks[i] = db.SearchDocChunksByEmbeddingRow{
			DocSlug:       "article-" + string(rune('a'+i)),
			DocTitle:      "Article " + string(rune('A'+i)),
			Content:       "Content",
			Distance:      float64(i) * 0.1,
			Heading:       pgtype.Text{Valid: false},
			HeadingAnchor: pgtype.Text{Valid: false},
		}
	}

	results := dedupeDocSearchResults(chunks, 5, 2) // Max 5 results

	assert.Len(t, results, 5)
}

// TestHandleSearchDocs_QueryExecution verifies that the pgvector similarity
// search query is called correctly when a valid embedding is provided.
func TestHandleSearchDocs_QueryExecution(t *testing.T) {
	queryCalled := false
	var receivedParams db.SearchDocChunksByEmbeddingParams

	mockDB := &DocsMockQuerier{
		SearchDocChunksByEmbeddingFunc: func(ctx context.Context, params db.SearchDocChunksByEmbeddingParams) ([]db.SearchDocChunksByEmbeddingRow, error) {
			queryCalled = true
			receivedParams = params
			// Return mock search results
			return []db.SearchDocChunksByEmbeddingRow{
				{
					DocSlug:       "sentiment-analysis",
					DocTitle:      "Understanding Sentiment Analysis",
					Content:       "Sentiment scores range from -100 (very negative) to +100 (very positive)",
					Distance:      float64(0.15),
					Heading:       pgtype.Text{String: "How Scores Are Calculated", Valid: true},
					HeadingAnchor: pgtype.Text{String: "how-scores-are-calculated", Valid: true},
				},
			}, nil
		},
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Create a mock embedding client that returns a fixed embedding
	mockEmbeddingClient := &mockEmbeddingClient{
		embedding: make([]float32, 1536), // Vertex AI gemini-embedding-001 returns 1536 dimensions
		err:       nil,
	}

	server := NewServer(nil, logger, WithQueries(mockDB), WithEmbeddingClient(mockEmbeddingClient))

	req := httptest.NewRequest("GET", "/api/docs/search?q=sentiment%20analysis", nil)
	rr := httptest.NewRecorder()

	server.handleSearchDocs(rr, req)

	// Verify the query was called
	assert.True(t, queryCalled, "SearchDocChunksByEmbedding should have been called")
	assert.Equal(t, int32(20), receivedParams.Limit, "Query should use docsSearchLimit")

	// Verify response
	assert.Equal(t, http.StatusOK, rr.Code)

	var response DocsSearchResponse
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)
	assert.Len(t, response.Results, 1)
	assert.Equal(t, "sentiment-analysis", response.Results[0].DocSlug)
	assert.Equal(t, float64(0.15), response.Results[0].Score)
}

// mockEmbeddingClient is a test double for ai.RetryableEmbeddingClient
type mockEmbeddingClient struct {
	embedding []float32
	err       error
}

func (m *mockEmbeddingClient) Embed(ctx context.Context, text string) (*ai.EmbeddingResult, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &ai.EmbeddingResult{
		Embedding: m.embedding,
	}, nil
}
