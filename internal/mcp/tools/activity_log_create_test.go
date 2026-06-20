package tools

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockCreateActivityLogQuerier struct {
	createErr error

	createParams            db.CreateActivityLogParams
	internalAttendeeParams  []db.AddInternalAttendeeParams
	externalAttendeeParams  []db.AddExternalAttendeeParams
	interactionJobParams    []db.CreateInteractionJobParams
	completedJobParams      []db.CompleteInteractionJobParams
	failedJobParams         []db.FailInteractionJobParams
	upsertInteractionParams []db.UpsertInteractionParams
	upsertChunkParams       []db.UpsertInteractionChunkParams
	chunkJobParams          []db.CreateChunkJobParams
}

func (m *mockCreateActivityLogQuerier) CreateActivityLog(ctx context.Context, arg db.CreateActivityLogParams) (db.CreateActivityLogRow, error) {
	m.createParams = arg
	if m.createErr != nil {
		return db.CreateActivityLogRow{}, m.createErr
	}
	return db.CreateActivityLogRow{
		ID:                mustScanUUIDValue("abababab-abab-abab-abab-abababababab"),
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

func (m *mockCreateActivityLogQuerier) AddInternalAttendee(ctx context.Context, arg db.AddInternalAttendeeParams) error {
	m.internalAttendeeParams = append(m.internalAttendeeParams, arg)
	return nil
}

func (m *mockCreateActivityLogQuerier) AddExternalAttendee(ctx context.Context, arg db.AddExternalAttendeeParams) error {
	m.externalAttendeeParams = append(m.externalAttendeeParams, arg)
	return nil
}

func (m *mockCreateActivityLogQuerier) CreateInteractionJob(ctx context.Context, arg db.CreateInteractionJobParams) (db.InteractionJob, error) {
	m.interactionJobParams = append(m.interactionJobParams, arg)
	return db.InteractionJob{}, nil
}

func (m *mockCreateActivityLogQuerier) CompleteInteractionJob(ctx context.Context, arg db.CompleteInteractionJobParams) error {
	m.completedJobParams = append(m.completedJobParams, arg)
	return nil
}

func (m *mockCreateActivityLogQuerier) FailInteractionJob(ctx context.Context, arg db.FailInteractionJobParams) error {
	m.failedJobParams = append(m.failedJobParams, arg)
	return nil
}

func (m *mockCreateActivityLogQuerier) UpsertInteraction(ctx context.Context, arg db.UpsertInteractionParams) (db.Interaction, error) {
	m.upsertInteractionParams = append(m.upsertInteractionParams, arg)
	return db.Interaction{ID: mustScanUUIDValue("77777777-7777-7777-7777-777777777777")}, nil
}

func (m *mockCreateActivityLogQuerier) UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error) {
	m.upsertChunkParams = append(m.upsertChunkParams, arg)
	return db.UpsertInteractionChunkRow{ID: 101}, nil
}

func (m *mockCreateActivityLogQuerier) CreateChunkJob(ctx context.Context, arg db.CreateChunkJobParams) (db.InteractionChunkJob, error) {
	m.chunkJobParams = append(m.chunkJobParams, arg)
	return db.InteractionChunkJob{}, nil
}

func TestCreateActivityLog(t *testing.T) {
	now := time.Date(2026, time.March, 19, 17, 5, 0, 0, time.UTC)
	companyID := mustScanUUID(t, "55555555-5555-5555-5555-555555555555")
	activityTypeID := mustScanUUID(t, "66666666-6666-6666-6666-666666666666")
	createdByID := mustScanUUID(t, "12121212-1212-1212-1212-121212121212")

	tests := []struct {
		name                  string
		input                 *CreateActivityLogInput
		author                *ActivityLogAuthor
		now                   time.Time
		wantErr               string
		wantCreatedByUserID   string
		wantCreatedByEmail    string
		wantAttributionSource string
		assert                func(t *testing.T, mock *mockCreateActivityLogQuerier, output *CreateActivityLogOutput)
	}{
		{
			name: "successful create with attendees custom fields and attribution",
			input: &CreateActivityLogInput{
				CompanyID:         "55555555-5555-5555-5555-555555555555",
				ActivityTypeID:    "66666666-6666-6666-6666-666666666666",
				Subject:           "QBR follow-up",
				Content:           "Captured decisions and owners.",
				ActivityDate:      "2026-03-18T10:15:00Z",
				CustomFieldValues: map[string]any{"risk": "medium"},
				InternalAttendees: []string{"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"},
				ExternalAttendees: []string{"bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"},
			},
			author: &ActivityLogAuthor{
				UserID:            createdByID,
				Email:             "owner@example.com",
				Name:              "Owner User",
				AttributionSource: "bearer_token",
			},
			wantCreatedByUserID:   "12121212-1212-1212-1212-121212121212",
			wantCreatedByEmail:    "owner@example.com",
			wantAttributionSource: "bearer_token",
			assert: func(t *testing.T, mock *mockCreateActivityLogQuerier, output *CreateActivityLogOutput) {
				if mock.createParams.CompanyID != companyID {
					t.Fatalf("company id = %v, want %v", mock.createParams.CompanyID, companyID)
				}
				if mock.createParams.ActivityTypeID != activityTypeID {
					t.Fatalf("activity type id = %v, want %v", mock.createParams.ActivityTypeID, activityTypeID)
				}
				if string(mock.createParams.CustomFieldValues) != `{"risk":"medium"}` {
					t.Fatalf("customFieldValues = %s", string(mock.createParams.CustomFieldValues))
				}
				if len(mock.internalAttendeeParams) != 1 {
					t.Fatalf("internal attendees = %d, want 1", len(mock.internalAttendeeParams))
				}
				if len(mock.externalAttendeeParams) != 1 {
					t.Fatalf("external attendees = %d, want 1", len(mock.externalAttendeeParams))
				}
				if len(mock.interactionJobParams) != 1 {
					t.Fatalf("interaction jobs = %d, want 1", len(mock.interactionJobParams))
				}
				if len(mock.completedJobParams) != 1 {
					t.Fatalf("completed jobs = %d, want 1", len(mock.completedJobParams))
				}
				if len(mock.chunkJobParams) != 1 {
					t.Fatalf("chunk jobs = %d, want 1", len(mock.chunkJobParams))
				}
				if output.Subject != "QBR follow-up" {
					t.Fatalf("subject = %q", output.Subject)
				}
				if output.CustomFieldValues["risk"] != "medium" {
					t.Fatalf("output.customFieldValues[risk] = %v", output.CustomFieldValues["risk"])
				}
			},
		},
		{
			name: "defaults activity date when omitted and leaves attribution empty",
			input: &CreateActivityLogInput{
				CompanyID:      "55555555-5555-5555-5555-555555555555",
				ActivityTypeID: "66666666-6666-6666-6666-666666666666",
				Content:        "Short note",
			},
			now: now,
			assert: func(t *testing.T, mock *mockCreateActivityLogQuerier, output *CreateActivityLogOutput) {
				if !mock.createParams.ActivityDate.Valid || !mock.createParams.ActivityDate.Time.Equal(now) {
					t.Fatalf("activityDate = %v, want %v", mock.createParams.ActivityDate.Time, now)
				}
				if output.ActivityDate != now.Format(time.RFC3339) {
					t.Fatalf("output.activityDate = %q, want %q", output.ActivityDate, now.Format(time.RFC3339))
				}
				if output.CreatedByUserID != "" {
					t.Fatalf("createdByUserId = %q, want empty", output.CreatedByUserID)
				}
				if output.CreatedByEmail != "" {
					t.Fatalf("createdByEmail = %q, want empty", output.CreatedByEmail)
				}
			},
		},
		{
			name: "rejects invalid company uuid",
			input: &CreateActivityLogInput{
				CompanyID:      "not-a-uuid",
				ActivityTypeID: "66666666-6666-6666-6666-666666666666",
			},
			wantErr: "invalid company_id",
		},
		{
			name: "rejects invalid rfc3339 timestamp",
			input: &CreateActivityLogInput{
				CompanyID:      "55555555-5555-5555-5555-555555555555",
				ActivityTypeID: "66666666-6666-6666-6666-666666666666",
				ActivityDate:   "03/19/2026 12:00",
			},
			wantErr: "invalid activity_date",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockCreateActivityLogQuerier{}

			handler := NewCreateActivityLogHandler(mock, nil)
			handler.now = func() time.Time {
				if !tt.now.IsZero() {
					return tt.now
				}
				return now
			}
			handler.SetAuthor(tt.author)

			result, err := handler.Execute(context.Background(), tt.input)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}

			if tt.wantErr != "" {
				if result == nil || !result.IsError {
					t.Fatalf("Execute() = %+v, want tool error %q", result, tt.wantErr)
				}
				if result.Error != tt.wantErr {
					t.Fatalf("tool error = %q, want %q", result.Error, tt.wantErr)
				}
				return
			}

			if result == nil || result.IsError {
				t.Fatalf("Execute() = %+v, want success", result)
			}

			output, ok := result.Data.(*CreateActivityLogOutput)
			if !ok {
				t.Fatalf("result.Data type = %T, want *CreateActivityLogOutput", result.Data)
			}
			if output.ID != "abababab-abab-abab-abab-abababababab" {
				t.Fatalf("output.id = %q", output.ID)
			}
			if output.CreatedByUserID != tt.wantCreatedByUserID {
				t.Fatalf("createdByUserId = %q, want %q", output.CreatedByUserID, tt.wantCreatedByUserID)
			}
			if output.CreatedByEmail != tt.wantCreatedByEmail {
				t.Fatalf("createdByEmail = %q, want %q", output.CreatedByEmail, tt.wantCreatedByEmail)
			}
			if output.AttributionSource != tt.wantAttributionSource {
				t.Fatalf("attributionSource = %q, want %q", output.AttributionSource, tt.wantAttributionSource)
			}
			if tt.assert != nil {
				tt.assert(t, mock, output)
			}
		})
	}
}

func mustScanUUIDValue(value string) pgtype.UUID {
	var id pgtype.UUID
	_ = id.Scan(value)
	return id
}
