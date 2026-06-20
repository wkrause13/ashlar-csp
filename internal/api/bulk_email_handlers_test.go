package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/auth"
	"github.com/solo-io/customer360/internal/db"
)

type mockBulkEmailAccessQuerier struct {
	db.Querier
	GetBulkEmailSettingsFn              func(ctx context.Context) (db.BulkEmailSetting, error)
	GetUserByEmailFn                    func(ctx context.Context, email string) (db.User, error)
	GetGoogleIntegrationByEmailFn       func(ctx context.Context, email string) (db.GoogleIntegration, error)
	ListBulkEmailCampaignsFn            func(ctx context.Context, arg db.ListBulkEmailCampaignsParams) ([]db.BulkEmailCampaign, error)
	GetBulkEmailCampaignFn              func(ctx context.Context, id pgtype.UUID) (db.BulkEmailCampaign, error)
	ListBulkEmailRecipientsByCampaignFn func(ctx context.Context, campaignID pgtype.UUID) ([]db.BulkEmailRecipient, error)
	ReserveBulkEmailQuotaFn             func(ctx context.Context, n int32) (int32, error)
	CreateBulkEmailCampaignFn           func(ctx context.Context, arg db.CreateBulkEmailCampaignParams) (db.BulkEmailCampaign, error)
	GetUserByIDFn                       func(ctx context.Context, id pgtype.UUID) (db.User, error)
	ListFailedBulkEmailRecipientsFn     func(ctx context.Context, campaignID pgtype.UUID) ([]db.BulkEmailRecipient, error)
	ResetFailedRecipientsToRetryFn      func(ctx context.Context, campaignID pgtype.UUID) error

	mu             sync.Mutex
	refunded       int32
	refundCalled   bool
	reservedAmount int32
}

func (m *mockBulkEmailAccessQuerier) GetBulkEmailSettings(ctx context.Context) (db.BulkEmailSetting, error) {
	return m.GetBulkEmailSettingsFn(ctx)
}

func (m *mockBulkEmailAccessQuerier) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	return m.GetUserByEmailFn(ctx, email)
}

func (m *mockBulkEmailAccessQuerier) GetGoogleIntegrationByEmail(ctx context.Context, email string) (db.GoogleIntegration, error) {
	return m.GetGoogleIntegrationByEmailFn(ctx, email)
}

func (m *mockBulkEmailAccessQuerier) ListBulkEmailCampaigns(ctx context.Context, arg db.ListBulkEmailCampaignsParams) ([]db.BulkEmailCampaign, error) {
	return m.ListBulkEmailCampaignsFn(ctx, arg)
}

func (m *mockBulkEmailAccessQuerier) GetBulkEmailCampaign(ctx context.Context, id pgtype.UUID) (db.BulkEmailCampaign, error) {
	return m.GetBulkEmailCampaignFn(ctx, id)
}

func (m *mockBulkEmailAccessQuerier) ListBulkEmailRecipientsByCampaign(ctx context.Context, campaignID pgtype.UUID) ([]db.BulkEmailRecipient, error) {
	return m.ListBulkEmailRecipientsByCampaignFn(ctx, campaignID)
}

func (m *mockBulkEmailAccessQuerier) ReserveBulkEmailQuota(ctx context.Context, n int32) (int32, error) {
	m.mu.Lock()
	m.reservedAmount = n
	m.mu.Unlock()
	if m.ReserveBulkEmailQuotaFn != nil {
		return m.ReserveBulkEmailQuotaFn(ctx, n)
	}
	return n, nil
}

func (m *mockBulkEmailAccessQuerier) RefundBulkEmailQuota(ctx context.Context, n int32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refunded += n
	m.refundCalled = true
	return nil
}

func (m *mockBulkEmailAccessQuerier) CreateBulkEmailCampaign(ctx context.Context, arg db.CreateBulkEmailCampaignParams) (db.BulkEmailCampaign, error) {
	return m.CreateBulkEmailCampaignFn(ctx, arg)
}

func (m *mockBulkEmailAccessQuerier) GetUserByID(ctx context.Context, id pgtype.UUID) (db.User, error) {
	return m.GetUserByIDFn(ctx, id)
}

func (m *mockBulkEmailAccessQuerier) ListFailedBulkEmailRecipients(ctx context.Context, campaignID pgtype.UUID) ([]db.BulkEmailRecipient, error) {
	return m.ListFailedBulkEmailRecipientsFn(ctx, campaignID)
}

func (m *mockBulkEmailAccessQuerier) ResetFailedRecipientsToRetry(ctx context.Context, campaignID pgtype.UUID) error {
	return m.ResetFailedRecipientsToRetryFn(ctx, campaignID)
}

func TestBulkEmailAdminAccess(t *testing.T) {
	server := NewServer(nil, slog.Default())

	endpoints := []struct {
		name     string
		method   string
		path     string
		body     string
		setPath  func(*http.Request)
		execFunc func(*Server, http.ResponseWriter, *http.Request)
	}{
		{
			name:   "retry campaign",
			method: http.MethodPost,
			path:   "/api/bulk-email/campaigns/01234567-89ab-cdef-fedc-ba9876543210/retry",
			setPath: func(req *http.Request) {
				req.SetPathValue("id", "01234567-89ab-cdef-fedc-ba9876543210")
			},
			execFunc: (*Server).handleRetryBulkEmailCampaign,
		},
		{
			name:     "list bounces",
			method:   http.MethodGet,
			path:     "/api/bulk-email/bounces",
			execFunc: (*Server).handleListBulkEmailBounces,
		},
		{
			name:   "dismiss bounce",
			method: http.MethodPost,
			path:   "/api/bulk-email/bounces/01234567-89ab-cdef-fedc-ba9876543210/dismiss",
			setPath: func(req *http.Request) {
				req.SetPathValue("id", "01234567-89ab-cdef-fedc-ba9876543210")
			},
			execFunc: (*Server).handleDismissBulkEmailBounce,
		},
		{
			name:     "get settings",
			method:   http.MethodGet,
			path:     "/api/bulk-email/settings",
			execFunc: (*Server).handleGetBulkEmailSettings,
		},
	}

	userCases := []struct {
		name     string
		user     *auth.User
		expected int
	}{
		{
			name:     "unauthenticated",
			user:     nil,
			expected: http.StatusUnauthorized,
		},
		{
			name:     "non-admin",
			user:     &auth.User{Email: "user@example.com", Role: "user"},
			expected: http.StatusForbidden,
		},
	}

	for _, endpoint := range endpoints {
		for _, userCase := range userCases {
			t.Run(endpoint.name+"/"+userCase.name, func(t *testing.T) {
				var body *bytes.Buffer
				if endpoint.body != "" {
					body = bytes.NewBufferString(endpoint.body)
				} else {
					body = bytes.NewBuffer(nil)
				}
				req := httptest.NewRequest(endpoint.method, endpoint.path, body)
				if endpoint.setPath != nil {
					endpoint.setPath(req)
				}
				if userCase.user != nil {
					req = req.WithContext(context.WithValue(req.Context(), userContextKey, userCase.user))
				}
				w := httptest.NewRecorder()

				endpoint.execFunc(server, w, req)

				if w.Code != userCase.expected {
					t.Fatalf("expected status %d, got %d", userCase.expected, w.Code)
				}
			})
		}
	}
}

func TestBulkEmailUserAccess(t *testing.T) {
	settingsReset := time.Now().Add(1 * time.Hour)
	mock := &mockBulkEmailAccessQuerier{
		GetBulkEmailSettingsFn: func(ctx context.Context) (db.BulkEmailSetting, error) {
			return db.BulkEmailSetting{
				ID:             pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
				DailySendLimit: 100,
				DailySendCount: 0,
				CountResetAt:   pgtype.Timestamptz{Time: settingsReset, Valid: true},
			}, nil
		},
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: pgtype.UUID{Bytes: [16]byte{2}, Valid: true}, Email: email}, nil
		},
		GetGoogleIntegrationByEmailFn: func(ctx context.Context, email string) (db.GoogleIntegration, error) {
			return db.GoogleIntegration{}, errors.New("not connected")
		},
		ListBulkEmailCampaignsFn: func(ctx context.Context, arg db.ListBulkEmailCampaignsParams) ([]db.BulkEmailCampaign, error) {
			return []db.BulkEmailCampaign{}, nil
		},
		GetBulkEmailCampaignFn: func(ctx context.Context, id pgtype.UUID) (db.BulkEmailCampaign, error) {
			return db.BulkEmailCampaign{}, errors.New("not found")
		},
		ListBulkEmailRecipientsByCampaignFn: func(ctx context.Context, campaignID pgtype.UUID) ([]db.BulkEmailRecipient, error) {
			return []db.BulkEmailRecipient{}, nil
		},
	}
	server := NewServer(nil, slog.Default(), WithQueries(mock))

	nonAdmin := &auth.User{Email: "user@example.com", Role: "user"}

	t.Run("create campaign allowed for non-admin", func(t *testing.T) {
		body := `{"subjectTemplate":"Hello","bodyTemplate":"<p>Hello</p>","recipients":[{"email":"user@example.com"}]}`
		req := httptest.NewRequest(http.MethodPost, "/api/bulk-email/campaigns", bytes.NewBufferString(body))
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, nonAdmin))
		w := httptest.NewRecorder()

		server.handleCreateBulkEmailCampaign(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("create campaign returns 429 when quota reservation fails", func(t *testing.T) {
		mock.ReserveBulkEmailQuotaFn = func(ctx context.Context, n int32) (int32, error) {
			return 0, pgx.ErrNoRows
		}
		// Quota is reserved after the sender resolves, so the integration must
		// resolve cleanly for the request to reach the reservation.
		mock.GetGoogleIntegrationByEmailFn = func(ctx context.Context, email string) (db.GoogleIntegration, error) {
			return db.GoogleIntegration{AccessToken: "token"}, nil
		}
		defer func() {
			mock.ReserveBulkEmailQuotaFn = nil
			mock.GetGoogleIntegrationByEmailFn = func(ctx context.Context, email string) (db.GoogleIntegration, error) {
				return db.GoogleIntegration{}, errors.New("not connected")
			}
		}()

		body := `{"subjectTemplate":"Hello","bodyTemplate":"<p>Hello</p>","recipients":[{"email":"user@example.com"}]}`
		req := httptest.NewRequest(http.MethodPost, "/api/bulk-email/campaigns", bytes.NewBufferString(body))
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, nonAdmin))
		w := httptest.NewRecorder()

		server.handleCreateBulkEmailCampaign(w, req)

		if w.Code != http.StatusTooManyRequests {
			t.Fatalf("expected status %d, got %d", http.StatusTooManyRequests, w.Code)
		}
	})

	t.Run("list campaigns allowed for non-admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/bulk-email/campaigns", nil)
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, nonAdmin))
		w := httptest.NewRecorder()

		server.handleListBulkEmailCampaigns(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status %d, got %d", http.StatusOK, w.Code)
		}
	})

	t.Run("get campaign allowed for non-admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/bulk-email/campaigns/01234567-89ab-cdef-fedc-ba9876543210", nil)
		req.SetPathValue("id", "01234567-89ab-cdef-fedc-ba9876543210")
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, nonAdmin))
		w := httptest.NewRecorder()

		server.handleGetBulkEmailCampaign(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("get quota allowed for non-admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/bulk-email/quota", nil)
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, nonAdmin))
		w := httptest.NewRecorder()

		server.handleGetBulkEmailQuota(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status %d, got %d", http.StatusOK, w.Code)
		}
	})
}

// A request whose recipients are all blank/duplicate must be rejected with 400
// rather than reserving quota and creating a zero-recipient campaign.
func TestCreateBulkEmailCampaign_RejectsEmptyAfterDedupe(t *testing.T) {
	server := NewServer(nil, slog.Default(), WithQueries(&mockBulkEmailAccessQuerier{}))

	body := `{"subjectTemplate":"Hello","bodyTemplate":"<p>Hi</p>","recipients":[{"email":"  "},{"email":""}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/bulk-email/campaigns", bytes.NewBufferString(body))
	w := httptest.NewRecorder()

	server.handleCreateBulkEmailCampaign(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d (body: %s)", http.StatusBadRequest, w.Code, w.Body.String())
	}
}

// happyBulkEmailMock returns a mock wired so the create handler reaches campaign
// creation: settings/user/integration resolve cleanly and quota reserves succeed.
func happyBulkEmailMock() *mockBulkEmailAccessQuerier {
	return &mockBulkEmailAccessQuerier{
		GetBulkEmailSettingsFn: func(ctx context.Context) (db.BulkEmailSetting, error) {
			return db.BulkEmailSetting{
				ID:             pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
				DailySendLimit: 100,
				CountResetAt:   pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
			}, nil
		},
		GetUserByEmailFn: func(ctx context.Context, email string) (db.User, error) {
			return db.User{ID: pgtype.UUID{Bytes: [16]byte{2}, Valid: true}, Email: email}, nil
		},
		GetUserByIDFn: func(ctx context.Context, id pgtype.UUID) (db.User, error) {
			return db.User{ID: id, Email: "owner@example.com"}, nil
		},
		GetGoogleIntegrationByEmailFn: func(ctx context.Context, email string) (db.GoogleIntegration, error) {
			return db.GoogleIntegration{AccessToken: "token"}, nil // no expiry → no refresh
		},
	}
}

// If campaign creation fails after quota was reserved, the reservation must be
// refunded — otherwise the failed request permanently consumes daily quota.
func TestCreateBulkEmailCampaign_RefundsQuotaWhenCreateFails(t *testing.T) {
	mock := happyBulkEmailMock()
	mock.CreateBulkEmailCampaignFn = func(ctx context.Context, arg db.CreateBulkEmailCampaignParams) (db.BulkEmailCampaign, error) {
		return db.BulkEmailCampaign{}, errors.New("simulated insert failure")
	}
	server := NewServer(nil, slog.Default(), WithQueries(mock))

	body := `{"subjectTemplate":"Hello","bodyTemplate":"<p>Hi</p>","recipients":[{"email":"a@x.com"},{"email":"b@x.com"}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/bulk-email/campaigns", bytes.NewBufferString(body))
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{Email: "user@example.com", Role: "user"}))
	w := httptest.NewRecorder()

	server.handleCreateBulkEmailCampaign(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d (body: %s)", http.StatusInternalServerError, w.Code, w.Body.String())
	}
	if !mock.refundCalled || mock.refunded != mock.reservedAmount || mock.reservedAmount != 2 {
		t.Fatalf("refund called=%v refunded=%d reserved=%d, want full refund of 2", mock.refundCalled, mock.refunded, mock.reservedAmount)
	}
}

// If resetting failed recipients fails after the retry handler reserved quota,
// the reservation must be refunded.
func TestRetryBulkEmailCampaign_RefundsQuotaWhenResetFails(t *testing.T) {
	mock := happyBulkEmailMock()
	mock.GetBulkEmailCampaignFn = func(ctx context.Context, id pgtype.UUID) (db.BulkEmailCampaign, error) {
		return db.BulkEmailCampaign{ID: id, UserID: pgtype.UUID{Bytes: [16]byte{2}, Valid: true}, Status: "partial"}, nil
	}
	mock.ListFailedBulkEmailRecipientsFn = func(ctx context.Context, campaignID pgtype.UUID) ([]db.BulkEmailRecipient, error) {
		return []db.BulkEmailRecipient{{}, {}}, nil // 2 failed recipients
	}
	mock.ResetFailedRecipientsToRetryFn = func(ctx context.Context, campaignID pgtype.UUID) error {
		return errors.New("simulated reset failure")
	}
	server := NewServer(nil, slog.Default(), WithQueries(mock))

	req := httptest.NewRequest(http.MethodPost, "/api/bulk-email/campaigns/01234567-89ab-cdef-fedc-ba9876543210/retry", nil)
	req.SetPathValue("id", "01234567-89ab-cdef-fedc-ba9876543210")
	req = req.WithContext(context.WithValue(req.Context(), userContextKey, &auth.User{Email: "admin@example.com", Role: "admin"}))
	w := httptest.NewRecorder()

	server.handleRetryBulkEmailCampaign(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d (body: %s)", http.StatusInternalServerError, w.Code, w.Body.String())
	}
	if !mock.refundCalled || mock.refunded != 2 {
		t.Fatalf("refund called=%v refunded=%d, want refund of 2", mock.refundCalled, mock.refunded)
	}
}
