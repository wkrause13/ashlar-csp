package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type mockGmailThreadQuerier struct {
	db.Querier
	listByThreadFn func(ctx context.Context, threadID string) ([]db.ListGmailEmailsByThreadIDRow, error)
}

func (m *mockGmailThreadQuerier) ListGmailEmailsByThreadID(ctx context.Context, threadID string) ([]db.ListGmailEmailsByThreadIDRow, error) {
	if m.listByThreadFn == nil {
		return nil, nil
	}
	return m.listByThreadFn(ctx, threadID)
}

func (m *mockGmailThreadQuerier) ListParticipantsByEmail(ctx context.Context, emailID pgtype.UUID) ([]db.ListParticipantsByEmailRow, error) {
	return nil, nil
}

func (m *mockGmailThreadQuerier) GetGmailAttachments(ctx context.Context, emailID pgtype.UUID) ([]db.GmailAttachment, error) {
	return nil, nil
}

func TestHandleGetGmailThread_DedupesNearIdenticalMessagesWithinWindow(t *testing.T) {
	threadID := "thread-123"
	base := time.Date(2026, 3, 4, 9, 15, 43, 0, time.UTC)

	mock := &mockGmailThreadQuerier{
		listByThreadFn: func(ctx context.Context, id string) ([]db.ListGmailEmailsByThreadIDRow, error) {
			if id != threadID {
				t.Fatalf("unexpected thread ID: %s", id)
			}
			return []db.ListGmailEmailsByThreadIDRow{
				newThreadRow("00000000-0000-0000-0000-000000000001", "m1", threadID, base),
				newThreadRow("00000000-0000-0000-0000-000000000002", "m2", threadID, base.Add(40*time.Minute+31*time.Second)),
				newThreadRow("00000000-0000-0000-0000-000000000003", "m3", threadID, base.Add(41*time.Minute+13*time.Second)),
			}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/integrations/google/threads/"+threadID, nil)
	req.SetPathValue("id", threadID)
	w := httptest.NewRecorder()

	server.handleGetGmailThread(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	var got []ActivityResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("expected 1 deduped message, got %d", len(got))
	}

	if got[0].ID != "00000000-0000-0000-0000-000000000003" {
		t.Fatalf("expected most recent message kept, got id %q", got[0].ID)
	}
}

func TestHandleGetGmailThread_DoesNotDedupeOutsideWindow(t *testing.T) {
	threadID := "thread-456"
	base := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)

	mock := &mockGmailThreadQuerier{
		listByThreadFn: func(ctx context.Context, id string) ([]db.ListGmailEmailsByThreadIDRow, error) {
			if id != threadID {
				t.Fatalf("unexpected thread ID: %s", id)
			}
			return []db.ListGmailEmailsByThreadIDRow{
				newThreadRow("00000000-0000-0000-0000-000000000011", "m11", threadID, base),
				newThreadRow("00000000-0000-0000-0000-000000000012", "m12", threadID, base.Add(3*time.Hour)),
			}, nil
		},
	}

	server := NewServer(nil, slog.Default(), WithQueries(mock))

	req := httptest.NewRequest(http.MethodGet, "/api/integrations/google/threads/"+threadID, nil)
	req.SetPathValue("id", threadID)
	w := httptest.NewRecorder()

	server.handleGetGmailThread(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	var got []ActivityResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("expected 2 messages outside dedupe window, got %d", len(got))
	}
}

func newThreadRow(id, messageID, threadID string, receivedAt time.Time) db.ListGmailEmailsByThreadIDRow {
	uuid, err := parseUUID(id)
	if err != nil {
		panic(err)
	}

	return db.ListGmailEmailsByThreadIDRow{
		ID:          uuid,
		MessageID:   messageID,
		ThreadID:    threadID,
		FromAddress: "Dmitrii Malyshev <dmalyshev@bol.com>",
		ToAddresses: []string{"scott.dainty@solo.io", "rkool@bol.com"},
		Subject:     pgtype.Text{String: "Status update: Solo x Bol", Valid: true},
		Snippet:     pgtype.Text{String: "Hi Scott, We'd like to see where we stand...", Valid: true},
		BodyText: pgtype.Text{
			String: "Hi Scott, We'd like to see where we stand as at the moment Bol can't make use of the purchased software.",
			Valid:  true,
		},
		BodyHtml:   pgtype.Text{String: "<p>Hi Scott, We'd like to see where we stand as at the moment Bol can't make use of the purchased software.</p>", Valid: true},
		BodyClean:  pgtype.Text{String: "Hi Scott, We'd like to see where we stand as at the moment Bol can't make use of the purchased software.", Valid: true},
		ReceivedAt: pgtype.Timestamptz{Time: receivedAt, Valid: true},
	}
}
