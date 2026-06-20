package mcp

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/mcp/tools"
)

func TestRegisterTools_IncludesActivityLogTools(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &Server{
		logger: logger,
		mcpServer: sdkmcp.NewServer(
			&sdkmcp.Implementation{Name: ServerName, Version: ServerVersion},
			&sdkmcp.ServerOptions{Logger: logger},
		),
	}

	if err := server.RegisterTools(); err != nil {
		t.Fatalf("RegisterTools() error = %v", err)
	}

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
	serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
	if _, err := server.mcpServer.Connect(context.Background(), serverTransport, nil); err != nil {
		t.Fatalf("server Connect() error = %v", err)
	}
	session, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("client Connect() error = %v", err)
	}
	defer session.Close()

	toolsResult, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}

	var foundListTypes bool
	var foundCreateLog bool
	for _, tool := range toolsResult.Tools {
		switch tool.Name {
		case "list_activity_types":
			foundListTypes = true
		case "create_activity_log":
			foundCreateLog = true
		}
	}

	if !foundListTypes {
		t.Fatal("list_activity_types was not registered")
	}
	if !foundCreateLog {
		t.Fatal("create_activity_log was not registered")
	}
}

type mockQuerierForActivityTypeTool struct {
	db.Querier
	types []db.ActivityType
}

func (m *mockQuerierForActivityTypeTool) ListActivityTypes(ctx context.Context) ([]db.ActivityType, error) {
	return m.types, nil
}

type mockQuerierForCreateActivityLogTool struct {
	db.Querier
	user db.User
	arg  *db.CreateActivityLogParams
}

func (m *mockQuerierForCreateActivityLogTool) CreateActivityLog(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error) {
	copy := arg
	m.arg = &copy
	return db.CreateActivityLogRow{
		ID:                parseUUIDOrPanic("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"),
		CompanyID:         arg.CompanyID,
		ActivityTypeID:    arg.ActivityTypeID,
		Subject:           arg.Subject,
		Content:           arg.Content,
		ActivityDate:      arg.ActivityDate,
		CustomFieldValues: arg.CustomFieldValues,
		CreatedByUserID:   arg.CreatedByUserID,
		CreatedAt:         pgtype.Timestamptz{Time: arg.ActivityDate.Time, Valid: arg.ActivityDate.Valid},
		UpdatedAt:         pgtype.Timestamptz{Time: arg.ActivityDate.Time, Valid: arg.ActivityDate.Valid},
	}, nil
}

func (m *mockQuerierForCreateActivityLogTool) AddInternalAttendee(ctx context.Context, arg db.AddInternalAttendeeParams) error {
	return nil
}

func (m *mockQuerierForCreateActivityLogTool) AddExternalAttendee(ctx context.Context, arg db.AddExternalAttendeeParams) error {
	return nil
}

func (m *mockQuerierForCreateActivityLogTool) CreateInteractionJob(ctx context.Context, arg db.CreateInteractionJobParams) (db.InteractionJob, error) {
	return db.InteractionJob{}, nil
}

func (m *mockQuerierForCreateActivityLogTool) CompleteInteractionJob(ctx context.Context, arg db.CompleteInteractionJobParams) error {
	return nil
}

func (m *mockQuerierForCreateActivityLogTool) FailInteractionJob(ctx context.Context, arg db.FailInteractionJobParams) error {
	return nil
}

func (m *mockQuerierForCreateActivityLogTool) UpsertInteraction(ctx context.Context, arg db.UpsertInteractionParams) (db.Interaction, error) {
	return db.Interaction{ID: parseUUIDOrPanic("cccccccc-cccc-cccc-cccc-cccccccccccc")}, nil
}

func (m *mockQuerierForCreateActivityLogTool) UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error) {
	return db.UpsertInteractionChunkRow{ID: 101}, nil
}

func (m *mockQuerierForCreateActivityLogTool) CreateChunkJob(ctx context.Context, arg db.CreateChunkJobParams) (db.InteractionChunkJob, error) {
	return db.InteractionChunkJob{}, nil
}

func (m *mockQuerierForCreateActivityLogTool) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	return m.user, nil
}

func TestListActivityTypes_CallToolSupportsStructuredCustomFields(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &Server{
		logger: logger,
		queries: &mockQuerierForActivityTypeTool{
			types: []db.ActivityType{
				{
					ID:           mustParseUUIDForToolTest(t, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
					Name:         "Technical Review",
					CustomFields: json.RawMessage(`[{"name":"Time Allocated","label":"Time Allocated (min)","type":"number"}]`),
				},
			},
		},
		mcpServer: sdkmcp.NewServer(
			&sdkmcp.Implementation{Name: ServerName, Version: ServerVersion},
			&sdkmcp.ServerOptions{Logger: logger},
		),
	}

	if err := server.RegisterTools(); err != nil {
		t.Fatalf("RegisterTools() error = %v", err)
	}

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
	serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
	if _, err := server.mcpServer.Connect(context.Background(), serverTransport, nil); err != nil {
		t.Fatalf("server Connect() error = %v", err)
	}
	session, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("client Connect() error = %v", err)
	}
	defer session.Close()

	result, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name:      "list_activity_types",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool() returned tool error: %+v", result)
	}
}

func TestCreateActivityLog_CallToolSupportsObjectCustomFieldValues(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := &Server{
		logger:  logger,
		queries: &mockQuerierForCreateActivityLogTool{},
		mcpServer: sdkmcp.NewServer(
			&sdkmcp.Implementation{Name: ServerName, Version: ServerVersion},
			&sdkmcp.ServerOptions{Logger: logger},
		),
	}

	if err := server.RegisterTools(); err != nil {
		t.Fatalf("RegisterTools() error = %v", err)
	}

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test-client", Version: "v0.0.1"}, nil)
	serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
	if _, err := server.mcpServer.Connect(context.Background(), serverTransport, nil); err != nil {
		t.Fatalf("server Connect() error = %v", err)
	}
	session, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatalf("client Connect() error = %v", err)
	}
	defer session.Close()

	result, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name: "create_activity_log",
		Arguments: map[string]any{
			"company_id":          "11111111-1111-1111-1111-111111111111",
			"activity_type_id":    "22222222-2222-2222-2222-222222222222",
			"content":             "This is a sufficiently long activity log entry to trigger interaction creation.",
			"custom_field_values": map[string]any{"timeAllocated": 30},
		},
	})
	if err != nil {
		t.Fatalf("CallTool() error = %v", err)
	}
	if result.IsError {
		t.Fatalf("CallTool() returned tool error: %+v", result)
	}
}

func TestHandleCreateActivityLog_UsesRequestAuthorizationHeaderForAuthorship(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	resolvedUserID := mustParseUUIDForToolTest(t, "33192afe-c04b-413a-ac53-08795135242b")
	mockQuerier := &mockQuerierForCreateActivityLogTool{
		user: db.User{
			ID:    resolvedUserID,
			Email: "william.krause@solo.io",
			Name:  pgtype.Text{String: "Will Krause", Valid: true},
		},
	}
	server := &Server{
		logger:         logger,
		queries:        mockQuerier,
		authorResolver: NewAuthorIdentityResolver(mockQuerier, &stubAuthorIdentityVerifier{claims: &VerifiedTokenClaims{Email: "william.krause@solo.io", Name: "Will Krause"}}, logger),
	}

	req := &sdkmcp.CallToolRequest{
		Extra: &sdkmcp.RequestExtra{
			Header: http.Header{
				"Authorization": []string{"Bearer token-123"},
			},
		},
	}

	_, output, err := server.handleCreateActivityLog(context.Background(), req, tools.CreateActivityLogInput{
		CompanyID:      "299af11b-43ac-4e51-a4b2-1f26ef20c362",
		ActivityTypeID: "31f520da-98d1-4117-afaf-20d9e18a446c",
		Content:        "This is a sufficiently long activity log entry to trigger interaction creation.",
	})
	if err != nil {
		t.Fatalf("handleCreateActivityLog() error = %v", err)
	}

	if output.CreatedByUserID != "33192afe-c04b-413a-ac53-08795135242b" {
		t.Fatalf("CreatedByUserID = %q, want %q", output.CreatedByUserID, "33192afe-c04b-413a-ac53-08795135242b")
	}
	if output.CreatedByEmail != "william.krause@solo.io" {
		t.Fatalf("CreatedByEmail = %q, want %q", output.CreatedByEmail, "william.krause@solo.io")
	}
	if output.AttributionSource != AttributionSourceBearerToken {
		t.Fatalf("AttributionSource = %q, want %q", output.AttributionSource, AttributionSourceBearerToken)
	}
	if mockQuerier.arg == nil || !mockQuerier.arg.CreatedByUserID.Valid {
		t.Fatal("CreateActivityLog() did not receive created_by_user_id")
	}
	if mockQuerier.arg.CreatedByUserID != resolvedUserID {
		t.Fatalf("CreateActivityLog() created_by_user_id = %v, want %v", mockQuerier.arg.CreatedByUserID, resolvedUserID)
	}
}

func mustParseUUIDForToolTest(t *testing.T, value string) pgtype.UUID {
	t.Helper()
	return parseUUIDOrPanic(value)
}

func parseUUIDOrPanic(value string) pgtype.UUID {
	var id pgtype.UUID
	if err := id.Scan(value); err != nil {
		panic(err)
	}
	return id
}
