package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

// --- Mocks ---

type archiveMockQuerier struct {
	db.Querier
	GetEndUserByIDFn func(ctx context.Context, id pgtype.UUID) (db.EndUser, error)
	ArchiveEndUserFn func(ctx context.Context, id pgtype.UUID) error
}

func (m *archiveMockQuerier) GetEndUserByID(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
	return m.GetEndUserByIDFn(ctx, id)
}

func (m *archiveMockQuerier) ArchiveEndUser(ctx context.Context, id pgtype.UUID) error {
	return m.ArchiveEndUserFn(ctx, id)
}

func (m *archiveMockQuerier) CreateAuditLog(ctx context.Context, arg db.CreateAuditLogParams) (db.AuditLog, error) {
	return db.AuditLog{}, nil
}

type archiveFakeSFClient struct {
	salesforce.SalesforceClient
	UpdateRecordFn func(ctx context.Context, sobject, id string, fields map[string]interface{}) error
	calls          []map[string]interface{}
}

func (f *archiveFakeSFClient) UpdateRecord(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
	f.calls = append(f.calls, fields)
	return f.UpdateRecordFn(ctx, sobject, id, fields)
}

// --- Helpers ---

func archiveTestUUID() pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{0xab, 0xcd}, Valid: true}
}

func archiveTestContact(source string, leadStatus, disposition pgtype.Text) db.EndUser {
	return db.EndUser{
		ID:          archiveTestUUID(),
		Source:      source,
		SourceID:    "003XXXXXXXXXXXXXXX",
		LeadStatus:  leadStatus,
		Disposition: disposition,
	}
}

func archiveDoRequest(t *testing.T, server *Server, idStr string) *httptest.ResponseRecorder {
	t.Helper()
	user := &auth.User{Email: "u@example.com", Name: "U"}
	req := httptest.NewRequest("POST", "/api/contacts/"+idStr+"/archive", nil)
	req.SetPathValue("id", idStr)
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
	w := httptest.NewRecorder()
	server.handleArchiveContact(w, req)
	return w
}

// --- Tests ---

func TestHandleArchiveContact(t *testing.T) {
	idStr := "abcd0000-0000-0000-0000-000000000000"

	t.Run("happy path: writes to salesforce then updates local row", func(t *testing.T) {
		sf := &archiveFakeSFClient{
			UpdateRecordFn: func(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
				assert.Equal(t, "Contact", sobject)
				assert.Equal(t, "003XXXXXXXXXXXXXXX", id)
				assert.Equal(t, "Invalid", fields["Lead_Status__c"])
				assert.Equal(t, "No longer at company", fields["Nurture_Status__c"])
				return nil
			},
		}
		archiveCalled := false
		q := &archiveMockQuerier{
			GetEndUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
				return archiveTestContact("salesforce", pgtype.Text{}, pgtype.Text{}), nil
			},
			ArchiveEndUserFn: func(ctx context.Context, id pgtype.UUID) error {
				archiveCalled = true
				return nil
			},
		}
		server := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))

		w := archiveDoRequest(t, server, idStr)

		assert.Equal(t, http.StatusOK, w.Code)
		var body map[string]bool
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.True(t, body["archived"])
		assert.True(t, archiveCalled, "local ArchiveEndUser should be called on SF success")
		assert.Len(t, sf.calls, 1, "salesforce should be called exactly once")
	})

	t.Run("already archived: short-circuits with 200 and no SF call", func(t *testing.T) {
		sf := &archiveFakeSFClient{
			UpdateRecordFn: func(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
				t.Fatalf("salesforce must not be called when contact is already archived")
				return nil
			},
		}
		q := &archiveMockQuerier{
			GetEndUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
				return archiveTestContact("salesforce",
					pgtype.Text{String: "Invalid", Valid: true},
					pgtype.Text{String: "No longer at company", Valid: true},
				), nil
			},
			ArchiveEndUserFn: func(ctx context.Context, id pgtype.UUID) error {
				t.Fatalf("ArchiveEndUser must not be called when already archived")
				return nil
			},
		}
		server := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))

		w := archiveDoRequest(t, server, idStr)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("non-salesforce contact: 400 and no side effects", func(t *testing.T) {
		sf := &archiveFakeSFClient{
			UpdateRecordFn: func(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
				t.Fatalf("salesforce must not be called for a non-salesforce contact")
				return nil
			},
		}
		q := &archiveMockQuerier{
			GetEndUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
				return archiveTestContact("manual", pgtype.Text{}, pgtype.Text{}), nil
			},
			ArchiveEndUserFn: func(ctx context.Context, id pgtype.UUID) error {
				t.Fatalf("ArchiveEndUser must not be called")
				return nil
			},
		}
		server := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))

		w := archiveDoRequest(t, server, idStr)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("salesforce failure: 502 and local row unchanged", func(t *testing.T) {
		sf := &archiveFakeSFClient{
			UpdateRecordFn: func(ctx context.Context, sobject, id string, fields map[string]interface{}) error {
				return errors.New("sf boom")
			},
		}
		q := &archiveMockQuerier{
			GetEndUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.EndUser, error) {
				return archiveTestContact("salesforce", pgtype.Text{}, pgtype.Text{}), nil
			},
			ArchiveEndUserFn: func(ctx context.Context, id pgtype.UUID) error {
				t.Fatalf("ArchiveEndUser must not be called when SF write fails")
				return nil
			},
		}
		server := NewServer(nil, slog.Default(), WithQueries(q), WithSalesforceClient(sf))

		w := archiveDoRequest(t, server, idStr)
		assert.Equal(t, http.StatusBadGateway, w.Code)

		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		assert.Contains(t, body["error"], "salesforce")
	})

	t.Run("invalid UUID: 400", func(t *testing.T) {
		server := NewServer(nil, slog.Default(), WithQueries(&archiveMockQuerier{}), WithSalesforceClient(&archiveFakeSFClient{}))
		w := archiveDoRequest(t, server, "not-a-uuid")
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}
