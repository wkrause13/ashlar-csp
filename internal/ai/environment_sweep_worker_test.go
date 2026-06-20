package ai

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// testSweepUUID converts a UUID string into a pgtype.UUID for test data.
func testSweepUUID(s string) pgtype.UUID {
	u, err := uuid.Parse(s)
	if err != nil {
		panic("testSweepUUID: invalid uuid: " + s)
	}
	return pgtype.UUID{Bytes: u, Valid: true}
}

// discardLogger returns a slog.Logger that writes to io.Discard.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// --- mock querier ---

type mockSweepQuerier struct {
	db.Querier
	ListEnvironmentsByCompanyFn      func(ctx context.Context, companyID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error)
	ListProductsByEnvironmentFn      func(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error)
	ListClustersByEnvironmentFn      func(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error)
	ListTeamsByCompanyFn             func(ctx context.Context, companyID pgtype.UUID) ([]db.ListTeamsByCompanyRow, error)
	ListInteractionsByCompanySinceFn func(ctx context.Context, arg db.ListInteractionsByCompanySinceParams) ([]db.ListInteractionsByCompanySinceRow, error)
	GetArchitectureDocFn             func(ctx context.Context, companyID pgtype.UUID) (db.GetArchitectureDocRow, error)
	CheckDuplicateSuggestionFn       func(ctx context.Context, arg db.CheckDuplicateSuggestionParams) (db.CheckDuplicateSuggestionRow, error)
	CreateSuggestionFn               func(ctx context.Context, arg db.CreateSuggestionParams) (db.EnvironmentSuggestion, error)
	UpsertSweepStatusFn              func(ctx context.Context, arg db.UpsertSweepStatusParams) error
	UpsertSweepStatusErrorFn         func(ctx context.Context, arg db.UpsertSweepStatusErrorParams) error
}

func (m *mockSweepQuerier) ListEnvironmentsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error) {
	if m.ListEnvironmentsByCompanyFn != nil {
		return m.ListEnvironmentsByCompanyFn(ctx, companyID)
	}
	return nil, nil
}

func (m *mockSweepQuerier) ListProductsByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
	if m.ListProductsByEnvironmentFn != nil {
		return m.ListProductsByEnvironmentFn(ctx, envID)
	}
	return nil, nil
}

func (m *mockSweepQuerier) ListClustersByEnvironment(ctx context.Context, envID pgtype.UUID) ([]db.EnvironmentCluster, error) {
	if m.ListClustersByEnvironmentFn != nil {
		return m.ListClustersByEnvironmentFn(ctx, envID)
	}
	return nil, nil
}

func (m *mockSweepQuerier) ListTeamsByCompany(ctx context.Context, companyID pgtype.UUID) ([]db.ListTeamsByCompanyRow, error) {
	if m.ListTeamsByCompanyFn != nil {
		return m.ListTeamsByCompanyFn(ctx, companyID)
	}
	return nil, nil
}

func (m *mockSweepQuerier) ListInteractionsByCompanySince(ctx context.Context, arg db.ListInteractionsByCompanySinceParams) ([]db.ListInteractionsByCompanySinceRow, error) {
	if m.ListInteractionsByCompanySinceFn != nil {
		return m.ListInteractionsByCompanySinceFn(ctx, arg)
	}
	return nil, nil
}

func (m *mockSweepQuerier) GetArchitectureDoc(ctx context.Context, companyID pgtype.UUID) (db.GetArchitectureDocRow, error) {
	if m.GetArchitectureDocFn != nil {
		return m.GetArchitectureDocFn(ctx, companyID)
	}
	return db.GetArchitectureDocRow{}, pgx.ErrNoRows
}

func (m *mockSweepQuerier) CheckDuplicateSuggestion(ctx context.Context, arg db.CheckDuplicateSuggestionParams) (db.CheckDuplicateSuggestionRow, error) {
	if m.CheckDuplicateSuggestionFn != nil {
		return m.CheckDuplicateSuggestionFn(ctx, arg)
	}
	return db.CheckDuplicateSuggestionRow{}, pgx.ErrNoRows
}

func (m *mockSweepQuerier) CreateSuggestion(ctx context.Context, arg db.CreateSuggestionParams) (db.EnvironmentSuggestion, error) {
	if m.CreateSuggestionFn != nil {
		return m.CreateSuggestionFn(ctx, arg)
	}
	return db.EnvironmentSuggestion{}, nil
}

func (m *mockSweepQuerier) UpsertSweepStatus(ctx context.Context, arg db.UpsertSweepStatusParams) error {
	if m.UpsertSweepStatusFn != nil {
		return m.UpsertSweepStatusFn(ctx, arg)
	}
	return nil
}

func (m *mockSweepQuerier) UpsertSweepStatusError(ctx context.Context, arg db.UpsertSweepStatusErrorParams) error {
	if m.UpsertSweepStatusErrorFn != nil {
		return m.UpsertSweepStatusErrorFn(ctx, arg)
	}
	return nil
}

// --- test constants ---

const (
	testCompanyUUID = "11111111-1111-1111-1111-111111111111"
	testEnvUUID1    = "22222222-2222-2222-2222-222222222222"
	testEnvUUID2    = "33333333-3333-3333-3333-333333333333"
	testTeamUUID    = "44444444-4444-4444-4444-444444444444"
	testInterUUID   = "55555555-5555-5555-5555-555555555555"
	testClusterUUID = "66666666-6666-6666-6666-666666666666"
	testProductUUID = "77777777-7777-7777-7777-777777777777"
	testArchDocUUID = "88888888-8888-8888-8888-888888888888"
	testTargetUUID  = "99999999-9999-9999-9999-999999999999"
	testSourceUUID  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
)

// --- TestGatherAccountContext ---

func TestEnvironmentSweepGatherAccountContext(t *testing.T) {
	companyID := testSweepUUID(testCompanyUUID)
	envID1 := testSweepUUID(testEnvUUID1)
	envID2 := testSweepUUID(testEnvUUID2)

	mock := &mockSweepQuerier{
		ListEnvironmentsByCompanyFn: func(_ context.Context, cID pgtype.UUID) ([]db.ListEnvironmentsByCompanyRow, error) {
			if cID != companyID {
				t.Errorf("ListEnvironmentsByCompany called with wrong companyID: got %v, want %v", cID, companyID)
			}
			return []db.ListEnvironmentsByCompanyRow{
				{
					ID:            envID1,
					CompanyID:     companyID,
					Name:          "production",
					CloudProvider: pgtype.Text{String: "aws", Valid: true},
					Platform:      pgtype.Text{String: "kubernetes", Valid: true},
				},
				{
					ID:        envID2,
					CompanyID: companyID,
					Name:      "staging",
				},
			}, nil
		},
		ListProductsByEnvironmentFn: func(_ context.Context, eID pgtype.UUID) ([]db.ListProductsByEnvironmentRow, error) {
			if eID == envID1 {
				return []db.ListProductsByEnvironmentRow{
					{
						ID:             testSweepUUID(testProductUUID),
						EnvironmentID:  envID1,
						ProductName:    "Istio",
						ProductVersion: pgtype.Text{String: "1.28", Valid: true},
						IsSoloProduct:  true,
						Features:       []string{"ambient", "waypoint"},
					},
				}, nil
			}
			return nil, nil
		},
		ListClustersByEnvironmentFn: func(_ context.Context, eID pgtype.UUID) ([]db.EnvironmentCluster, error) {
			if eID == envID1 {
				return []db.EnvironmentCluster{
					{
						ID:            testSweepUUID(testClusterUUID),
						EnvironmentID: envID1,
						Name:          "prod-us-east",
						Region:        pgtype.Text{String: "us-east-1", Valid: true},
					},
				}, nil
			}
			return nil, nil
		},
		ListTeamsByCompanyFn: func(_ context.Context, _ pgtype.UUID) ([]db.ListTeamsByCompanyRow, error) {
			return []db.ListTeamsByCompanyRow{
				{
					ID:        testSweepUUID(testTeamUUID),
					CompanyID: companyID,
					Name:      "Platform Engineering",
					Function:  pgtype.Text{String: "platform", Valid: true},
				},
			}, nil
		},
		ListInteractionsByCompanySinceFn: func(_ context.Context, _ db.ListInteractionsByCompanySinceParams) ([]db.ListInteractionsByCompanySinceRow, error) {
			return []db.ListInteractionsByCompanySinceRow{
				{
					ID:         testSweepUUID(testInterUUID),
					CompanyID:  companyID,
					SourceType: "gong_call",
					Title:      pgtype.Text{String: "Weekly Sync", Valid: true},
					Preview:    pgtype.Text{String: "Discussed upgrading Istio to 1.29", Valid: true},
					OccurredAt: pgtype.Timestamptz{Time: time.Now().Add(-24 * time.Hour), Valid: true},
				},
			}, nil
		},
		GetArchitectureDocFn: func(_ context.Context, _ pgtype.UUID) (db.GetArchitectureDocRow, error) {
			return db.GetArchitectureDocRow{
				ID:        testSweepUUID(testArchDocUUID),
				CompanyID: companyID,
				Content:   "# Architecture\nRuns Istio ambient mesh on AWS EKS.",
			}, nil
		},
	}

	w := &EnvironmentSweepWorker{
		queries: mock,
		logger:  discardLogger(),
	}

	ctx := context.Background()
	accountCtx, err := w.gatherAccountContext(ctx, companyID)
	if err != nil {
		t.Fatalf("gatherAccountContext returned error: %v", err)
	}

	// Verify environments
	if len(accountCtx.Environments) != 2 {
		t.Errorf("expected 2 environments, got %d", len(accountCtx.Environments))
	}
	if accountCtx.Environments[0].Name != "production" {
		t.Errorf("expected first environment name 'production', got %q", accountCtx.Environments[0].Name)
	}
	if accountCtx.Environments[1].Name != "staging" {
		t.Errorf("expected second environment name 'staging', got %q", accountCtx.Environments[1].Name)
	}

	// Verify products (keyed by env UUID string)
	env1IDStr := uuid.UUID(envID1.Bytes).String()
	env2IDStr := uuid.UUID(envID2.Bytes).String()

	if products, ok := accountCtx.Products[env1IDStr]; !ok || len(products) != 1 {
		t.Errorf("expected 1 product for env1, got %d", len(accountCtx.Products[env1IDStr]))
	} else if products[0].ProductName != "Istio" {
		t.Errorf("expected product name 'Istio', got %q", products[0].ProductName)
	}

	if products, ok := accountCtx.Products[env2IDStr]; ok && len(products) != 0 {
		t.Errorf("expected 0 products for env2, got %d", len(products))
	}

	// Verify clusters
	if clusters, ok := accountCtx.Clusters[env1IDStr]; !ok || len(clusters) != 1 {
		t.Errorf("expected 1 cluster for env1, got %d", len(accountCtx.Clusters[env1IDStr]))
	} else if clusters[0].Name != "prod-us-east" {
		t.Errorf("expected cluster name 'prod-us-east', got %q", clusters[0].Name)
	}

	// Verify teams
	if len(accountCtx.Teams) != 1 {
		t.Errorf("expected 1 team, got %d", len(accountCtx.Teams))
	} else if accountCtx.Teams[0].Name != "Platform Engineering" {
		t.Errorf("expected team name 'Platform Engineering', got %q", accountCtx.Teams[0].Name)
	}

	// Verify interactions
	if len(accountCtx.Interactions) != 1 {
		t.Errorf("expected 1 interaction, got %d", len(accountCtx.Interactions))
	} else if accountCtx.Interactions[0].SourceType != "gong_call" {
		t.Errorf("expected source type 'gong_call', got %q", accountCtx.Interactions[0].SourceType)
	}

	// Verify architecture doc
	if accountCtx.ArchitectureDoc == "" {
		t.Error("expected architecture doc content, got empty string")
	}
	if !strings.Contains(accountCtx.ArchitectureDoc, "Istio ambient mesh") {
		t.Errorf("expected architecture doc to contain 'Istio ambient mesh', got %q", accountCtx.ArchitectureDoc)
	}

	// Verify company ID is preserved
	if accountCtx.CompanyID != companyID {
		t.Errorf("expected companyID %v, got %v", companyID, accountCtx.CompanyID)
	}
}

// --- TestStoreSuggestions (no duplicates) ---

func TestEnvironmentSweepStoreSuggestions(t *testing.T) {
	companyID := testSweepUUID(testCompanyUUID)

	var createCalls int
	mock := &mockSweepQuerier{
		CheckDuplicateSuggestionFn: func(_ context.Context, _ db.CheckDuplicateSuggestionParams) (db.CheckDuplicateSuggestionRow, error) {
			// No duplicate found
			return db.CheckDuplicateSuggestionRow{}, pgx.ErrNoRows
		},
		CreateSuggestionFn: func(_ context.Context, arg db.CreateSuggestionParams) (db.EnvironmentSuggestion, error) {
			createCalls++
			// Validate key fields are set correctly
			if arg.CompanyID != companyID {
				t.Errorf("CreateSuggestion: wrong companyID: got %v, want %v", arg.CompanyID, companyID)
			}
			if arg.SuggestionType == "" {
				t.Error("CreateSuggestion: empty suggestion type")
			}
			if !arg.TargetID.Valid {
				t.Error("CreateSuggestion: target ID is not valid")
			}
			if len(arg.ProposedData) == 0 {
				t.Error("CreateSuggestion: empty proposed data")
			}
			if arg.Confidence <= 0 {
				t.Errorf("CreateSuggestion: confidence should be > 0, got %f", arg.Confidence)
			}
			return db.EnvironmentSuggestion{
				ID:             testSweepUUID(uuid.New().String()),
				CompanyID:      arg.CompanyID,
				SuggestionType: arg.SuggestionType,
				TargetID:       arg.TargetID,
				ProposedData:   arg.ProposedData,
				Reasoning:      arg.Reasoning,
				SourceType:     arg.SourceType,
				SourceID:       arg.SourceID,
				Confidence:     arg.Confidence,
				Status:         "pending",
			}, nil
		},
	}

	w := &EnvironmentSweepWorker{
		queries: mock,
		logger:  discardLogger(),
	}

	proposals := []SuggestionProposal{
		{
			SuggestionType: "create_environment",
			TargetID:       testCompanyUUID, // company ID for creates
			ProposedData:   map[string]interface{}{"name": "dev", "cloud_provider": "gcp"},
			Reasoning:      "Mentioned new dev environment in call",
			SourceType:     "gong_call",
			SourceID:       testSourceUUID,
			Confidence:     0.85,
		},
		{
			SuggestionType: "update_product",
			TargetID:       testTargetUUID,
			ProposedData:   map[string]interface{}{"product_version": "1.29"},
			Reasoning:      "Discussed upgrade in email",
			SourceType:     "gmail_email",
			SourceID:       testSourceUUID,
			Confidence:     0.7,
		},
	}

	ctx := context.Background()
	created, err := w.storeSuggestions(ctx, companyID, proposals)
	if err != nil {
		t.Fatalf("storeSuggestions returned error: %v", err)
	}
	if created != 2 {
		t.Errorf("expected 2 suggestions created, got %d", created)
	}
	if createCalls != 2 {
		t.Errorf("expected CreateSuggestion called 2 times, got %d", createCalls)
	}
}

// --- TestStoreSuggestionsDuplicate ---

func TestEnvironmentSweepStoreSuggestionsDuplicate(t *testing.T) {
	companyID := testSweepUUID(testCompanyUUID)

	tests := []struct {
		name               string
		existingConfidence float32
		proposalConfidence float64
		expectCreated      int
	}{
		{
			name:               "lower confidence skipped",
			existingConfidence: 0.8,
			proposalConfidence: 0.7,
			expectCreated:      0,
		},
		{
			name:               "equal confidence skipped",
			existingConfidence: 0.8,
			proposalConfidence: 0.8,
			expectCreated:      0,
		},
		{
			name:               "higher confidence created",
			existingConfidence: 0.8,
			proposalConfidence: 0.9,
			expectCreated:      1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var createCalls int
			mock := &mockSweepQuerier{
				CheckDuplicateSuggestionFn: func(_ context.Context, _ db.CheckDuplicateSuggestionParams) (db.CheckDuplicateSuggestionRow, error) {
					// Duplicate exists with the specified confidence
					return db.CheckDuplicateSuggestionRow{
						ID:         testSweepUUID(uuid.New().String()),
						Confidence: tt.existingConfidence,
					}, nil
				},
				CreateSuggestionFn: func(_ context.Context, arg db.CreateSuggestionParams) (db.EnvironmentSuggestion, error) {
					createCalls++
					return db.EnvironmentSuggestion{
						ID:             testSweepUUID(uuid.New().String()),
						CompanyID:      arg.CompanyID,
						SuggestionType: arg.SuggestionType,
						TargetID:       arg.TargetID,
						ProposedData:   arg.ProposedData,
						Reasoning:      arg.Reasoning,
						Confidence:     arg.Confidence,
						Status:         "pending",
					}, nil
				},
			}

			w := &EnvironmentSweepWorker{
				queries: mock,
				logger:  discardLogger(),
			}

			proposals := []SuggestionProposal{
				{
					SuggestionType: "update_environment",
					TargetID:       testTargetUUID,
					ProposedData:   map[string]interface{}{"kubernetes_version": "1.30"},
					Reasoning:      "K8s upgrade mentioned",
					Confidence:     tt.proposalConfidence,
				},
			}

			ctx := context.Background()
			created, err := w.storeSuggestions(ctx, companyID, proposals)
			if err != nil {
				t.Fatalf("storeSuggestions returned error: %v", err)
			}
			if created != tt.expectCreated {
				t.Errorf("expected %d suggestions created, got %d", tt.expectCreated, created)
			}
			if createCalls != tt.expectCreated {
				t.Errorf("expected CreateSuggestion called %d times, got %d", tt.expectCreated, createCalls)
			}
		})
	}
}

// --- TestAnalyzeWithLLM helpers ---
// Since RetryableGeminiClient is a concrete struct, we test the helper
// functions that analyzeWithLLM depends on: buildSweepSystemPrompt,
// buildSweepUserMessage, and buildSweepSchema.

func TestEnvironmentSweepBuildSweepSystemPrompt(t *testing.T) {
	prompt := buildSweepSystemPrompt()
	if prompt == "" {
		t.Fatal("buildSweepSystemPrompt returned empty string")
	}
	// Verify the prompt contains key instruction elements
	requiredPhrases := []string{
		"environment intelligence analyst",
		"Suggestion types",
		"create_environment",
		"update_environment",
		"confidence",
		"UNTRUSTED DATA",
	}
	for _, phrase := range requiredPhrases {
		if !strings.Contains(prompt, phrase) {
			t.Errorf("system prompt missing expected phrase: %q", phrase)
		}
	}
}

func TestEnvironmentSweepBuildSweepUserMessage(t *testing.T) {
	companyID := testSweepUUID(testCompanyUUID)
	envID := testSweepUUID(testEnvUUID1)
	envIDStr := uuid.UUID(envID.Bytes).String()

	accountCtx := &AccountContext{
		CompanyID:   companyID,
		CompanyName: "Acme Corp",
		Environments: []db.ListEnvironmentsByCompanyRow{
			{
				ID:            envID,
				CompanyID:     companyID,
				Name:          "production",
				CloudProvider: pgtype.Text{String: "aws", Valid: true},
				Platform:      pgtype.Text{String: "kubernetes", Valid: true},
			},
		},
		Products: map[string][]db.ListProductsByEnvironmentRow{
			envIDStr: {
				{
					ID:             testSweepUUID(testProductUUID),
					EnvironmentID:  envID,
					ProductName:    "Gloo Gateway",
					ProductVersion: pgtype.Text{String: "2.0", Valid: true},
				},
			},
		},
		Clusters: map[string][]db.EnvironmentCluster{
			envIDStr: {
				{
					ID:            testSweepUUID(testClusterUUID),
					EnvironmentID: envID,
					Name:          "prod-cluster",
					Region:        pgtype.Text{String: "us-west-2", Valid: true},
				},
			},
		},
		Teams: []db.ListTeamsByCompanyRow{
			{
				ID:        testSweepUUID(testTeamUUID),
				CompanyID: companyID,
				Name:      "SRE Team",
				Function:  pgtype.Text{String: "sre", Valid: true},
			},
		},
		Interactions: []db.ListInteractionsByCompanySinceRow{
			{
				ID:         testSweepUUID(testInterUUID),
				CompanyID:  companyID,
				SourceType: "gong_call",
				Title:      pgtype.Text{String: "Quarterly Review", Valid: true},
				Preview:    pgtype.Text{String: "Discussed migration to ambient mesh", Valid: true},
				OccurredAt: pgtype.Timestamptz{Time: time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC), Valid: true},
			},
		},
		ArchitectureDoc: "Runs on AWS EKS with Gloo Gateway",
	}

	msg := buildSweepUserMessage(accountCtx)
	if msg == "" {
		t.Fatal("buildSweepUserMessage returned empty string")
	}

	// The message should contain valid JSON
	if !strings.Contains(msg, "Analyze this account") {
		t.Error("user message missing 'Analyze this account' prefix")
	}

	// Extract the JSON portion and validate it
	jsonStart := strings.Index(msg, "{")
	if jsonStart < 0 {
		t.Fatal("user message does not contain JSON")
	}
	jsonStr := msg[jsonStart:]

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(jsonStr), &parsed); err != nil {
		t.Fatalf("user message JSON is invalid: %v", err)
	}

	// Verify key fields exist in the JSON
	if parsed["company_name"] != "Acme Corp" {
		t.Errorf("expected company_name 'Acme Corp', got %v", parsed["company_name"])
	}

	envs, ok := parsed["environments"].([]interface{})
	if !ok || len(envs) != 1 {
		t.Errorf("expected 1 environment in JSON, got %v", parsed["environments"])
	}

	teams, ok := parsed["teams"].([]interface{})
	if !ok || len(teams) != 1 {
		t.Errorf("expected 1 team in JSON, got %v", parsed["teams"])
	}

	interactions, ok := parsed["recent_interactions"].([]interface{})
	if !ok || len(interactions) != 1 {
		t.Errorf("expected 1 interaction in JSON, got %v", parsed["recent_interactions"])
	}

	if parsed["architecture_doc"] != "Runs on AWS EKS with Gloo Gateway" {
		t.Errorf("expected architecture_doc content, got %v", parsed["architecture_doc"])
	}
}

func TestEnvironmentSweepBuildSweepSchema(t *testing.T) {
	schema := buildSweepSchema()
	if schema == nil {
		t.Fatal("buildSweepSchema returned nil")
		return
	}
	items := schema.Items
	if items == nil {
		t.Fatal("schema Items is nil (expected array of objects)")
		return
	}
	if items.Properties == nil {
		t.Fatal("schema Items.Properties is nil")
		return
	}

	// Verify required fields exist in the schema
	requiredProps := []string{
		"suggestion_type",
		"target_id",
		"proposed_data",
		"reasoning",
		"confidence",
	}
	for _, prop := range requiredProps {
		if _, ok := items.Properties[prop]; !ok {
			t.Errorf("schema missing required property: %q", prop)
		}
	}

	// Verify required list
	requiredSet := make(map[string]bool)
	for _, r := range items.Required {
		requiredSet[r] = true
	}
	for _, prop := range requiredProps {
		if !requiredSet[prop] {
			t.Errorf("property %q should be in Required list", prop)
		}
	}
}

// --- TestStoreSuggestions with invalid target ID ---

func TestEnvironmentSweepStoreSuggestionsInvalidTargetID(t *testing.T) {
	companyID := testSweepUUID(testCompanyUUID)

	var createCalls int
	mock := &mockSweepQuerier{
		CheckDuplicateSuggestionFn: func(_ context.Context, _ db.CheckDuplicateSuggestionParams) (db.CheckDuplicateSuggestionRow, error) {
			return db.CheckDuplicateSuggestionRow{}, pgx.ErrNoRows
		},
		CreateSuggestionFn: func(_ context.Context, _ db.CreateSuggestionParams) (db.EnvironmentSuggestion, error) {
			createCalls++
			return db.EnvironmentSuggestion{}, nil
		},
	}

	w := &EnvironmentSweepWorker{
		queries: mock,
		logger:  discardLogger(),
	}

	proposals := []SuggestionProposal{
		{
			SuggestionType: "update_environment",
			TargetID:       "not-a-valid-uuid",
			ProposedData:   map[string]interface{}{"name": "test"},
			Reasoning:      "Test",
			Confidence:     0.9,
		},
		{
			SuggestionType: "update_product",
			TargetID:       testTargetUUID, // valid UUID
			ProposedData:   map[string]interface{}{"product_version": "2.0"},
			Reasoning:      "Valid one",
			Confidence:     0.8,
		},
	}

	ctx := context.Background()
	created, err := w.storeSuggestions(ctx, companyID, proposals)
	if err != nil {
		t.Fatalf("storeSuggestions returned error: %v", err)
	}
	// Only the valid proposal should be created; the invalid one is skipped
	if created != 1 {
		t.Errorf("expected 1 suggestion created (invalid UUID skipped), got %d", created)
	}
	if createCalls != 1 {
		t.Errorf("expected CreateSuggestion called 1 time, got %d", createCalls)
	}
}

// --- TestStoreSuggestions with source ID ---

func TestEnvironmentSweepStoreSuggestionsSourceID(t *testing.T) {
	companyID := testSweepUUID(testCompanyUUID)

	tests := []struct {
		name        string
		sourceID    string
		expectValid bool
	}{
		{
			name:        "valid source ID",
			sourceID:    testSourceUUID,
			expectValid: true,
		},
		{
			name:        "empty source ID",
			sourceID:    "",
			expectValid: false,
		},
		{
			name:        "invalid source ID ignored gracefully",
			sourceID:    "bad-uuid",
			expectValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedArg db.CreateSuggestionParams
			mock := &mockSweepQuerier{
				CheckDuplicateSuggestionFn: func(_ context.Context, _ db.CheckDuplicateSuggestionParams) (db.CheckDuplicateSuggestionRow, error) {
					return db.CheckDuplicateSuggestionRow{}, pgx.ErrNoRows
				},
				CreateSuggestionFn: func(_ context.Context, arg db.CreateSuggestionParams) (db.EnvironmentSuggestion, error) {
					capturedArg = arg
					return db.EnvironmentSuggestion{}, nil
				},
			}

			w := &EnvironmentSweepWorker{
				queries: mock,
				logger:  discardLogger(),
			}

			proposals := []SuggestionProposal{
				{
					SuggestionType: "create_team",
					TargetID:       testCompanyUUID,
					ProposedData:   map[string]interface{}{"name": "new-team"},
					Reasoning:      "New team mentioned",
					SourceType:     "gong_call",
					SourceID:       tt.sourceID,
					Confidence:     0.75,
				},
			}

			ctx := context.Background()
			created, err := w.storeSuggestions(ctx, companyID, proposals)
			if err != nil {
				t.Fatalf("storeSuggestions returned error: %v", err)
			}
			if created != 1 {
				t.Fatalf("expected 1 suggestion created, got %d", created)
			}
			if capturedArg.SourceID.Valid != tt.expectValid {
				t.Errorf("expected SourceID.Valid=%v, got %v", tt.expectValid, capturedArg.SourceID.Valid)
			}
		})
	}
}
