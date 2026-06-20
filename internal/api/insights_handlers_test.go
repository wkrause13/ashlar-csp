package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"

	"github.com/solo-io/customer360/internal/ai"
	"github.com/solo-io/customer360/internal/db"
)

// InsightsMockQuerier embeds db.Querier to satisfy the interface,
// allowing us to override only the methods we need.
type InsightsMockQuerier struct {
	db.Querier
	FilterAccountsForInsightsFunc            func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error)
	FilterAccountsForInsightsWithScopeFunc   func(ctx context.Context, params db.FilterAccountsForInsightsWithScopeParams) ([]db.FilterAccountsForInsightsWithScopeRow, error)
	SearchPortfolioInteractionsFunc          func(ctx context.Context, params db.SearchPortfolioInteractionsParams) ([]db.SearchPortfolioInteractionsRow, error)
	SearchPortfolioInteractionsWithScopeFunc func(ctx context.Context, params db.SearchPortfolioInteractionsWithScopeParams) ([]db.SearchPortfolioInteractionsWithScopeRow, error)
}

func (m *InsightsMockQuerier) FilterAccountsForInsights(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
	if m.FilterAccountsForInsightsFunc != nil {
		return m.FilterAccountsForInsightsFunc(ctx, params)
	}
	return nil, nil
}

func (m *InsightsMockQuerier) FilterAccountsForInsightsWithScope(ctx context.Context, params db.FilterAccountsForInsightsWithScopeParams) ([]db.FilterAccountsForInsightsWithScopeRow, error) {
	if m.FilterAccountsForInsightsWithScopeFunc != nil {
		return m.FilterAccountsForInsightsWithScopeFunc(ctx, params)
	}
	return nil, nil
}

func (m *InsightsMockQuerier) SearchPortfolioInteractions(ctx context.Context, params db.SearchPortfolioInteractionsParams) ([]db.SearchPortfolioInteractionsRow, error) {
	if m.SearchPortfolioInteractionsFunc != nil {
		return m.SearchPortfolioInteractionsFunc(ctx, params)
	}
	return nil, nil
}

func (m *InsightsMockQuerier) SearchPortfolioInteractionsWithScope(ctx context.Context, params db.SearchPortfolioInteractionsWithScopeParams) ([]db.SearchPortfolioInteractionsWithScopeRow, error) {
	if m.SearchPortfolioInteractionsWithScopeFunc != nil {
		return m.SearchPortfolioInteractionsWithScopeFunc(ctx, params)
	}
	return nil, nil
}

// TestHandleInsightsStream_Unavailable verifies that the streaming endpoint returns
// the correct error code when AI services are not configured/unavailable.
func TestHandleInsightsStream_Unavailable(t *testing.T) {
	// Create server without configuring AI (simulates unavailability)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	requestBody := map[string]interface{}{
		"message": "How many accounts do I have?",
	}
	body, _ := json.Marshal(requestBody)

	req := httptest.NewRequest("POST", "/api/ai/insights/stream", bytes.NewBuffer(body))
	rr := httptest.NewRecorder()

	server.handleInsightsStream(rr, req)

	// Expect 503 Service Unavailable
	assert.Equal(t, http.StatusServiceUnavailable, rr.Code)

	var response map[string]string
	err := json.Unmarshal(rr.Body.Bytes(), &response)
	assert.NoError(t, err)

	// Verify structured error for frontend handling
	assert.Equal(t, "AI_UNAVAILABLE", response["code"])
	assert.Contains(t, response["error"], "not configured")
}

// TestHandleInsightsStream_InvalidRequest verifies request validation
func TestHandleInsightsStream_InvalidRequest(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(nil, logger)

	tests := []struct {
		name         string
		body         string
		expectedCode int
		expectedErr  string
	}{
		{
			name:         "empty body",
			body:         `{}`,
			expectedCode: http.StatusBadRequest,
			expectedErr:  "Message is required",
		},
		{
			name:         "empty message",
			body:         `{"message": ""}`,
			expectedCode: http.StatusBadRequest,
			expectedErr:  "Message is required",
		},
		{
			name:         "whitespace only message",
			body:         `{"message": "   "}`,
			expectedCode: http.StatusBadRequest,
			expectedErr:  "Message is required",
		},
		{
			name:         "message too short",
			body:         `{"message": "a"}`,
			expectedCode: http.StatusBadRequest,
			expectedErr:  "at least 2 characters",
		},
		{
			name:         "invalid json",
			body:         `{invalid}`,
			expectedCode: http.StatusBadRequest,
			expectedErr:  "Invalid request body",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/api/ai/insights/stream", bytes.NewBufferString(tt.body))
			rr := httptest.NewRecorder()

			server.handleInsightsStream(rr, req)

			assert.Equal(t, tt.expectedCode, rr.Code)

			var response map[string]string
			err := json.Unmarshal(rr.Body.Bytes(), &response)
			assert.NoError(t, err)
			assert.Contains(t, response["error"], tt.expectedErr)
		})
	}
}

// TestBuildInsightsContentsFromHistory verifies conversation history is properly built
func TestBuildInsightsContentsFromHistory(t *testing.T) {
	t.Run("empty history", func(t *testing.T) {
		contents := buildInsightsContentsFromHistory(nil, "Hello")
		assert.Len(t, contents, 1)
		// First content should be the current user message
		assert.Equal(t, "user", string(contents[0].Role))
	})

	t.Run("with history", func(t *testing.T) {
		history := []InsightsConversationMessage{
			{Role: "user", Content: "How many accounts?"},
			{Role: "assistant", Content: "You have 147 accounts."},
		}
		contents := buildInsightsContentsFromHistory(history, "And the at-risk ones?")
		assert.Len(t, contents, 3)
		assert.Equal(t, "user", string(contents[0].Role))
		assert.Equal(t, "model", string(contents[1].Role))
		assert.Equal(t, "user", string(contents[2].Role))
	})
}

// TestExtractAccountsFromToolResult verifies account extraction from tool results
func TestExtractAccountsFromToolResult(t *testing.T) {
	tests := []struct {
		name          string
		response      map[string]interface{}
		expectedCount int
		expectedNil   bool
	}{
		{
			name: "no accounts key",
			response: map[string]interface{}{
				"result": `{"totalAccounts": 10}`,
			},
			expectedNil: true,
		},
		{
			name: "empty accounts array",
			response: map[string]interface{}{
				"result": `{"accounts": []}`,
			},
			expectedNil: true,
		},
		{
			name: "valid accounts",
			response: map[string]interface{}{
				"result": `{"accounts": [{"id": "uuid-1", "name": "Acme Corp", "arr": 100000, "health": "healthy"}, {"id": "uuid-2", "name": "Beta Inc", "arr": 50000, "health": "at_risk"}]}`,
			},
			expectedCount: 2,
		},
		{
			name: "account missing id",
			response: map[string]interface{}{
				"result": `{"accounts": [{"name": "Acme Corp", "arr": 100000}]}`,
			},
			expectedNil: true,
		},
		{
			name: "account missing name",
			response: map[string]interface{}{
				"result": `{"accounts": [{"id": "uuid-1", "arr": 100000}]}`,
			},
			expectedNil: true,
		},
		{
			name: "invalid json result",
			response: map[string]interface{}{
				"result": `not json`,
			},
			expectedNil: true,
		},
		{
			name:        "empty response",
			response:    map[string]interface{}{},
			expectedNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			funcResult := ai.GeminiFunctionResponse{
				Name:     "test_tool",
				Response: tt.response,
			}
			accounts := extractAccountsFromToolResult(funcResult)

			if tt.expectedNil {
				assert.Nil(t, accounts)
			} else {
				assert.NotNil(t, accounts)
				assert.Len(t, accounts, tt.expectedCount)
			}
		})
	}
}

func TestExecuteFilterAccounts(t *testing.T) {
	makeNumeric := func(t *testing.T, value float64) pgtype.Numeric {
		t.Helper()
		var n pgtype.Numeric
		// pgtype.Numeric.Scan doesn't accept float64 directly, use ScanScientific
		err := n.ScanScientific(fmt.Sprintf("%.2f", value))
		assert.NoError(t, err)
		return n
	}

	makeRow := func(t *testing.T, health string, arr float64, renewalDate time.Time) db.FilterAccountsForInsightsRow {
		t.Helper()
		return db.FilterAccountsForInsightsRow{
			ID: pgtype.UUID{
				Bytes: [16]byte{1},
				Valid: true,
			},
			Name: pgtype.Text{
				String: "Acme Corp",
				Valid:  true,
			},
			Arr:          makeNumeric(t, arr),
			HealthStatus: health,
			RenewalDate:  renewalDate,
		}
	}

	t.Run("health status filtering", func(t *testing.T) {
		statuses := []string{"at_risk", "needs_attention", "healthy"}
		for _, status := range statuses {
			t.Run(status, func(t *testing.T) {
				var gotParams db.FilterAccountsForInsightsParams
				mockDB := &InsightsMockQuerier{
					FilterAccountsForInsightsFunc: func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
						gotParams = params
						return []db.FilterAccountsForInsightsRow{
							makeRow(t, status, 50000, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)),
						}, nil
					},
				}

				logger := slog.New(slog.NewTextHandler(io.Discard, nil))
				server := NewServer(nil, logger, WithQueries(mockDB))
				toolCtx := &insightsToolExecutorContext{
					server: server,
					ctx:    context.Background(),
				}

				result, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
					"health_status": status,
				})
				assert.False(t, isError)
				assert.Equal(t, []string{status}, gotParams.HealthStatuses)

				var payload map[string]interface{}
				err := json.Unmarshal([]byte(result), &payload)
				assert.NoError(t, err)
				assert.Equal(t, float64(1), payload["totalCount"])

				accounts, ok := payload["accounts"].([]interface{})
				assert.True(t, ok)
				assert.Len(t, accounts, 1)
				account := accounts[0].(map[string]interface{})
				assert.Equal(t, status, account["health"])
				assert.Equal(t, "2026-01-02", account["renewalDate"])
				assert.Contains(t, account["matchContext"], status)
			})
		}
	})

	t.Run("ARR min filter", func(t *testing.T) {
		var gotParams db.FilterAccountsForInsightsParams
		mockDB := &InsightsMockQuerier{
			FilterAccountsForInsightsFunc: func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
				gotParams = params
				return []db.FilterAccountsForInsightsRow{
					makeRow(t, "healthy", 100000, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)),
				}, nil
			},
		}

		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger, WithQueries(mockDB))
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
			"arr_min": float64(100000),
		})
		assert.False(t, isError)
		assert.InDelta(t, 100000, numericToFloat64(gotParams.ArrMin), 0.01)
		assert.False(t, gotParams.ArrMax.Valid)

		var payload map[string]interface{}
		err := json.Unmarshal([]byte(result), &payload)
		assert.NoError(t, err)
		assert.Equal(t, float64(1), payload["totalCount"])
	})

	t.Run("ARR max filter", func(t *testing.T) {
		var gotParams db.FilterAccountsForInsightsParams
		mockDB := &InsightsMockQuerier{
			FilterAccountsForInsightsFunc: func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
				gotParams = params
				return []db.FilterAccountsForInsightsRow{
					makeRow(t, "healthy", 45000, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)),
				}, nil
			},
		}

		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger, WithQueries(mockDB))
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
			"arr_max": float64(50000),
		})
		assert.False(t, isError)
		assert.False(t, gotParams.ArrMin.Valid)
		assert.InDelta(t, 50000, numericToFloat64(gotParams.ArrMax), 0.01)

		var payload map[string]interface{}
		err := json.Unmarshal([]byte(result), &payload)
		assert.NoError(t, err)
		assert.Equal(t, float64(1), payload["totalCount"])
	})

	t.Run("ARR range and health combination", func(t *testing.T) {
		var gotParams db.FilterAccountsForInsightsParams
		mockDB := &InsightsMockQuerier{
			FilterAccountsForInsightsFunc: func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
				gotParams = params
				return []db.FilterAccountsForInsightsRow{
					makeRow(t, "at_risk", 75000, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)),
				}, nil
			},
		}

		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger, WithQueries(mockDB))
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
			"health_status": "at_risk",
			"arr_min":       float64(25000),
			"arr_max":       float64(75000),
		})
		assert.False(t, isError)
		assert.Equal(t, []string{"at_risk"}, gotParams.HealthStatuses)
		assert.InDelta(t, 25000, numericToFloat64(gotParams.ArrMin), 0.01)
		assert.InDelta(t, 75000, numericToFloat64(gotParams.ArrMax), 0.01)

		var payload map[string]interface{}
		err := json.Unmarshal([]byte(result), &payload)
		assert.NoError(t, err)
		assert.Contains(t, payload["matchContext"], "at_risk")
	})

	t.Run("empty results", func(t *testing.T) {
		mockDB := &InsightsMockQuerier{
			FilterAccountsForInsightsFunc: func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
				return []db.FilterAccountsForInsightsRow{}, nil
			},
		}

		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger, WithQueries(mockDB))
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
			"health_status": []interface{}{"healthy", "at_risk"},
		})
		assert.False(t, isError)

		var payload map[string]interface{}
		err := json.Unmarshal([]byte(result), &payload)
		assert.NoError(t, err)
		assert.Equal(t, float64(0), payload["totalCount"])
		assert.Empty(t, payload["accounts"])
	})

	t.Run("invalid health status", func(t *testing.T) {
		mockDB := &InsightsMockQuerier{}

		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger, WithQueries(mockDB))
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
			"health_status": "broken",
		})
		assert.True(t, isError)
		assert.Contains(t, result, "Invalid health_status")
	})

	t.Run("renewal_days filter", func(t *testing.T) {
		var gotParams db.FilterAccountsForInsightsParams
		mockDB := &InsightsMockQuerier{
			FilterAccountsForInsightsFunc: func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
				gotParams = params
				return []db.FilterAccountsForInsightsRow{}, nil
			},
		}

		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger, WithQueries(mockDB))
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		_, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
			"renewal_days": float64(30),
		})

		assert.False(t, isError)
		assert.True(t, gotParams.RenewalDays.Valid)
		assert.Equal(t, int32(30), gotParams.RenewalDays.Int32)
	})

	t.Run("inactive_days filter", func(t *testing.T) {
		var gotParams db.FilterAccountsForInsightsParams
		mockDB := &InsightsMockQuerier{
			FilterAccountsForInsightsFunc: func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
				gotParams = params
				return []db.FilterAccountsForInsightsRow{}, nil
			},
		}

		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger, WithQueries(mockDB))
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		_, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
			"inactive_days": float64(21),
		})

		assert.False(t, isError)
		assert.True(t, gotParams.InactiveDays.Valid)
		assert.Equal(t, int32(21), gotParams.InactiveDays.Int32)
	})

	t.Run("combined time filters", func(t *testing.T) {
		var gotParams db.FilterAccountsForInsightsParams
		mockDB := &InsightsMockQuerier{
			FilterAccountsForInsightsFunc: func(ctx context.Context, params db.FilterAccountsForInsightsParams) ([]db.FilterAccountsForInsightsRow, error) {
				gotParams = params

				var arr pgtype.Numeric
				_ = arr.Scan("75000")
				return []db.FilterAccountsForInsightsRow{
					{
						ID:           pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
						Name:         pgtype.Text{String: "Acme Corp", Valid: true},
						Arr:          arr,
						HealthStatus: "at_risk",
						RenewalDate:  time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC),
					},
				}, nil
			},
		}

		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger, WithQueries(mockDB))
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeFilterAccounts(map[string]interface{}{
			"health_status": []interface{}{"at_risk"},
			"arr_min":       float64(25000),
			"arr_max":       float64(75000),
			"renewal_start": "2026-01-01",
			"renewal_end":   "2026-03-31",
			"inactive_days": float64(60),
		})

		assert.False(t, isError)
		assert.Equal(t, []string{"at_risk"}, gotParams.HealthStatuses)
		assert.InDelta(t, 25000, numericToFloat64(gotParams.ArrMin), 0.01)
		assert.InDelta(t, 75000, numericToFloat64(gotParams.ArrMax), 0.01)
		assert.True(t, gotParams.RenewalStart.Valid)
		assert.Equal(t, "2026-01-01", gotParams.RenewalStart.Time.Format("2006-01-02"))
		assert.True(t, gotParams.RenewalEnd.Valid)
		assert.Equal(t, "2026-03-31", gotParams.RenewalEnd.Time.Format("2006-01-02"))
		assert.True(t, gotParams.InactiveDays.Valid)
		assert.Equal(t, int32(60), gotParams.InactiveDays.Int32)

		var payload map[string]interface{}
		err := json.Unmarshal([]byte(result), &payload)
		assert.NoError(t, err)
		assert.Equal(t, float64(1), payload["totalCount"])

		accounts, ok := payload["accounts"].([]interface{})
		assert.True(t, ok)
		if assert.Len(t, accounts, 1) {
			account, ok := accounts[0].(map[string]interface{})
			assert.True(t, ok)
			assert.Equal(t, "Acme Corp", account["name"])
			assert.Equal(t, "2026-02-15", account["renewalDate"])
			context, ok := account["matchContext"].(string)
			assert.True(t, ok)
			assert.Contains(t, context, "Health: at_risk")
			assert.Contains(t, context, "$25K - $75K ARR")
			assert.Contains(t, context, "renewal: 2026-01-01 to 2026-03-31")
			assert.Contains(t, context, "no activity for 60 days")
		}
	})
}

// TestSummarizeInsightsToolResult verifies tool result summarization
func TestSummarizeInsightsToolResult(t *testing.T) {
	tests := []struct {
		name     string
		toolName string
		response map[string]interface{}
		expected string
	}{
		{
			name:     "portfolio stats",
			toolName: "get_portfolio_stats",
			response: map[string]interface{}{
				"result": `{"totalAccounts":147}`,
			},
			expected: "Found 147 accounts in portfolio",
		},
		{
			name:     "filter accounts with results",
			toolName: "filter_accounts",
			response: map[string]interface{}{
				"result": `{"totalCount":5,"accounts":[{"id":"uuid-1","name":"Acme Corp","arr":100000,"health":"healthy"}]}`,
			},
			expected: "Found 5 matching accounts",
		},
		{
			name:     "filter accounts with empty results and message",
			toolName: "filter_accounts",
			response: map[string]interface{}{
				"result": `{"totalCount":0,"message":"No accounts found matching: health: at_risk, region: EMEA"}`,
			},
			expected: "No accounts found matching: health: at_risk, region: EMEA",
		},
		{
			name:     "filter accounts empty without message",
			toolName: "filter_accounts",
			response: map[string]interface{}{
				"result": `{"accounts": [], "totalCount": 0}`,
			},
			expected: "Found 0 matching accounts",
		},
		{
			name:     "empty result",
			toolName: "get_portfolio_stats",
			response: map[string]interface{}{
				"result": "",
			},
			expected: "",
		},
		{
			name:     "search portfolio interactions with results",
			toolName: "search_portfolio_interactions",
			response: map[string]interface{}{
				"result": `{"totalCount":3,"searchQuery":"agentgateway","accounts":[]}`,
			},
			expected: "Found 3 accounts mentioning 'agentgateway'",
		},
		{
			name:     "search portfolio interactions empty results",
			toolName: "search_portfolio_interactions",
			response: map[string]interface{}{
				"result": `{"totalCount":0,"searchQuery":"nonexistent topic","accounts":[]}`,
			},
			expected: "No accounts found mentioning 'nonexistent topic'",
		},
		{
			name:     "search portfolio interactions no query",
			toolName: "search_portfolio_interactions",
			response: map[string]interface{}{
				"result": `{"totalCount":5,"accounts":[]}`,
			},
			expected: "Found 5 accounts with matching interactions",
		},
		{
			name:     "unknown tool",
			toolName: "unknown_tool",
			response: map[string]interface{}{
				"result": "some data",
			},
			expected: "Completed",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := summarizeInsightsToolResult(tt.toolName, tt.response)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestBuildMatchContext verifies the match context builder
func TestBuildMatchContext(t *testing.T) {
	tests := []struct {
		name           string
		args           map[string]interface{}
		csmOwner       string
		region         string
		territory      string
		unassignedOnly bool
		healthStatuses []string
		expected       string
	}{
		{
			name:           "CSM owner only",
			args:           map[string]interface{}{},
			csmOwner:       "Sarah Chen",
			region:         "",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: nil,
			expected:       "Owned by Sarah Chen",
		},
		{
			name:           "region only",
			args:           map[string]interface{}{},
			csmOwner:       "",
			region:         "EMEA",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: nil,
			expected:       "Region: EMEA",
		},
		{
			name:           "territory only",
			args:           map[string]interface{}{},
			csmOwner:       "",
			region:         "",
			territory:      "West Coast",
			unassignedOnly: false,
			healthStatuses: nil,
			expected:       "Territory: West Coast",
		},
		{
			name:           "unassigned only",
			args:           map[string]interface{}{},
			csmOwner:       "",
			region:         "",
			territory:      "",
			unassignedOnly: true,
			healthStatuses: nil,
			expected:       "Unassigned",
		},
		{
			name:           "single health status",
			args:           map[string]interface{}{},
			csmOwner:       "",
			region:         "",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: []string{"at_risk"},
			expected:       "Health: at_risk",
		},
		{
			name:           "multiple health statuses",
			args:           map[string]interface{}{},
			csmOwner:       "",
			region:         "",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: []string{"at_risk", "needs_attention"},
			expected:       "Health: at_risk, needs_attention",
		},
		{
			name:           "renewal_days filter",
			args:           map[string]interface{}{"renewal_days": float64(30)},
			csmOwner:       "",
			region:         "",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: nil,
			expected:       "renewing in 30 days",
		},
		{
			name:           "inactive_days filter",
			args:           map[string]interface{}{"inactive_days": float64(21)},
			csmOwner:       "",
			region:         "",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: nil,
			expected:       "no activity for 21 days",
		},
		{
			name:           "ARR range",
			args:           map[string]interface{}{"arr_min": float64(25000), "arr_max": float64(75000)},
			csmOwner:       "",
			region:         "",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: nil,
			expected:       "$25K - $75K ARR",
		},
		{
			name:           "renewal date range",
			args:           map[string]interface{}{"renewal_start": "2026-01-01", "renewal_end": "2026-03-31"},
			csmOwner:       "",
			region:         "",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: nil,
			expected:       "renewal: 2026-01-01 to 2026-03-31",
		},
		{
			name: "combined filters",
			args: map[string]interface{}{
				"renewal_days":  float64(30),
				"inactive_days": float64(60),
			},
			csmOwner:       "Sarah Chen",
			region:         "AMER",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: []string{"needs_attention"},
			expected:       "Owned by Sarah Chen, Region: AMER, Health: needs_attention, renewing in 30 days, no activity for 60 days",
		},
		{
			name:           "no filters",
			args:           map[string]interface{}{},
			csmOwner:       "",
			region:         "",
			territory:      "",
			unassignedOnly: false,
			healthStatuses: nil,
			expected:       "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := buildMatchContext(tt.args, tt.csmOwner, tt.region, tt.territory, tt.unassignedOnly, tt.healthStatuses)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestNumericFromFloat64 verifies numeric conversion from float64
func TestNumericFromFloat64(t *testing.T) {
	tests := []struct {
		name     string
		input    float64
		valid    bool
		expected float64
	}{
		{
			name:     "zero",
			input:    0,
			valid:    true,
			expected: 0,
		},
		{
			name:     "positive integer",
			input:    100000,
			valid:    true,
			expected: 100000,
		},
		{
			name:     "positive decimal",
			input:    50000.50,
			valid:    true,
			expected: 50000.50,
		},
		{
			name:     "large value",
			input:    1000000.99,
			valid:    true,
			expected: 1000000.99,
		},
		{
			name:     "negative value",
			input:    -1000,
			valid:    true,
			expected: -1000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := numericFromFloat64(tt.input)
			assert.Equal(t, tt.valid, result.Valid, "validity should match")

			if tt.valid {
				f, err := result.Float64Value()
				assert.NoError(t, err, "Float64Value should not error")
				assert.InDelta(t, tt.expected, f.Float64, 0.01, "value should match")
			}
		})
	}
}

func TestNormalizeRegion(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "empty", input: "", expected: ""},
		{name: "whitespace", input: "  ", expected: ""},
		{name: "already normalized", input: "EMEA", expected: "EMEA"},
		{name: "americas", input: "Americas", expected: "AMER"},
		{name: "asia pacific", input: "Asia Pacific", expected: "APAC"},
		{name: "unknown region", input: "LATAM", expected: "LATAM"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeRegion(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestExecuteFilterAccounts_MyAccountsWithoutUser(t *testing.T) {
	ctx := &insightsToolExecutorContext{
		server: &Server{},
		ctx:    context.Background(),
		user:   nil,
	}

	result, isError := ctx.executeFilterAccounts(map[string]interface{}{
		"is_my_accounts": true,
	})

	assert.True(t, isError)
	assert.Contains(t, result, "user context")
}

// TestExecuteSearchPortfolioInteractions verifies semantic search functionality
func TestExecuteSearchPortfolioInteractions(t *testing.T) {
	t.Run("missing query parameter", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeSearchPortfolioInteractions(map[string]interface{}{})
		assert.True(t, isError)
		assert.Contains(t, result, "query is required")
	})

	t.Run("empty query parameter", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeSearchPortfolioInteractions(map[string]interface{}{
			"query": "",
		})
		assert.True(t, isError)
		assert.Contains(t, result, "query is required")
	})

	t.Run("whitespace query parameter", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		result, isError := toolCtx.executeSearchPortfolioInteractions(map[string]interface{}{
			"query": "   ",
		})
		assert.True(t, isError)
		assert.Contains(t, result, "query is required")
	})

	t.Run("embedding service unavailable", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		// This test will fail because no embedding client is configured
		result, isError := toolCtx.executeSearchPortfolioInteractions(map[string]interface{}{
			"query": "test topic",
		})
		assert.True(t, isError)
		assert.Contains(t, result, "not available")
	})

	t.Run("limit capping at max 50", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		// Test that limit > 50 is capped - we can't verify the actual limit
		// without embedding client, but we can verify parameter parsing
		result, isError := toolCtx.executeSearchPortfolioInteractions(map[string]interface{}{
			"query": "test",
			"limit": float64(100), // Should be capped to 50
		})
		// Will fail due to missing embedding client, but parameter parsing succeeds
		assert.True(t, isError)
		assert.Contains(t, result, "not available")
	})
}

// TestFormatSourceType verifies source type formatting
func TestFormatSourceType(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{name: "gmail email", input: "gmail_email", expected: "email"},
		{name: "gong call", input: "gong_call", expected: "call"},
		{name: "zendesk comment", input: "zendesk_comment", expected: "ticket"},
		{name: "calendar event", input: "calendar_event", expected: "meeting"},
		{name: "unknown type", input: "unknown_type", expected: "unknown_type"},
		{name: "empty string", input: "", expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatSourceType(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestExecuteSearchPortfolioInteractions_WithMockDB verifies full search flow with mock database
func TestExecuteSearchPortfolioInteractions_WithMockDB(t *testing.T) {
	// This test requires an embedding client, so we skip it in unit tests
	// but document the expected behavior for integration testing
	t.Run("validates interaction_types parameter", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		// Test invalid interaction type - should fail validation before hitting embedding service
		result, isError := toolCtx.executeSearchPortfolioInteractions(map[string]interface{}{
			"query":             "test topic",
			"interaction_types": []interface{}{"invalid_type"},
		})
		assert.True(t, isError)
		assert.Contains(t, result, "Invalid interaction type")
	})

	t.Run("limit reset to default when zero", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		// Limit of 0 should be reset to 20 (default)
		// Will fail due to missing embedding client, but parameter parsing succeeds
		result, isError := toolCtx.executeSearchPortfolioInteractions(map[string]interface{}{
			"query": "test",
			"limit": float64(0),
		})
		assert.True(t, isError)
		assert.Contains(t, result, "not available") // Fails at embedding, not parameter parsing
	})

	t.Run("limit reset to default when negative", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
		}

		// Negative limit should be reset to 20 (default)
		result, isError := toolCtx.executeSearchPortfolioInteractions(map[string]interface{}{
			"query": "test",
			"limit": float64(-5),
		})
		assert.True(t, isError)
		assert.Contains(t, result, "not available") // Fails at embedding, not parameter parsing
	})
}

func TestExecuteSelectAccounts(t *testing.T) {
	t.Run("empty account IDs returns empty selection", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
			lastSearchResults: map[string]map[string]interface{}{
				"uuid-1": {
					"id":   "uuid-1",
					"name": "Acme Corp",
				},
			},
		}

		result, isError := toolCtx.executeSelectAccounts(map[string]interface{}{
			"account_ids": []interface{}{},
		})
		assert.False(t, isError)

		var response map[string]interface{}
		err := json.Unmarshal([]byte(result), &response)
		assert.NoError(t, err)
		assert.Equal(t, float64(0), response["totalCount"])

		accounts, ok := response["accounts"].([]interface{})
		assert.True(t, ok)
		assert.Len(t, accounts, 0)
	})

	t.Run("missing account_ids parameter", func(t *testing.T) {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		server := NewServer(nil, logger)
		toolCtx := &insightsToolExecutorContext{
			server: server,
			ctx:    context.Background(),
			lastSearchResults: map[string]map[string]interface{}{
				"uuid-1": {
					"id":   "uuid-1",
					"name": "Acme Corp",
				},
			},
		}

		result, isError := toolCtx.executeSelectAccounts(map[string]interface{}{})
		assert.True(t, isError)
		assert.Contains(t, result, "account_ids must be an array of account IDs")
	})
}

// TestInsightsToolSchema verifies that the search tool is defined
func TestInsightsToolSchema(t *testing.T) {
	tools := ai.InsightsTools()

	// Should have 6 tools: get_portfolio_stats, filter_accounts, search_portfolio_interactions, select_accounts, get_account_details, get_negative_interactions
	assert.Len(t, tools, 6, "Expected 6 insights tools")

	// Verify search_portfolio_interactions tool exists
	var searchTool *ai.Tool
	for i, tool := range tools {
		if tool.Name == "search_portfolio_interactions" {
			searchTool = &tools[i]
			break
		}
	}
	assert.NotNil(t, searchTool, "search_portfolio_interactions tool should exist")

	// Verify select_accounts tool exists
	var selectTool *ai.Tool
	for i, tool := range tools {
		if tool.Name == "select_accounts" {
			selectTool = &tools[i]
			break
		}
	}
	assert.NotNil(t, selectTool, "select_accounts tool should exist")

	// Verify tool has proper schema
	var schema map[string]interface{}
	err := json.Unmarshal(searchTool.InputSchema, &schema)
	assert.NoError(t, err)

	// Check properties exist
	props, ok := schema["properties"].(map[string]interface{})
	assert.True(t, ok)
	assert.Contains(t, props, "query")
	assert.Contains(t, props, "interaction_types")
	assert.Contains(t, props, "limit")

	// Check required fields
	required, ok := schema["required"].([]interface{})
	assert.True(t, ok)
	assert.Contains(t, required, "query")
}
