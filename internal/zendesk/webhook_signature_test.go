package zendesk

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

// signZendesk computes the base64-encoded HMAC-SHA256 signature Zendesk would
// attach to a webhook delivery for the given timestamp + body using secret.
func signZendesk(t *testing.T, secret []byte, timestamp string, body []byte) string {
	t.Helper()
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(timestamp))
	mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestVerifyWebhookSignature_ValidSignaturePasses(t *testing.T) {
	secret := []byte("shared-secret")
	timestamp := "2026-05-14T14:30:00Z"
	body := []byte(`{"hello":"world"}`)
	now := time.Date(2026, 5, 14, 14, 30, 0, 0, time.UTC)

	sig := signZendesk(t, secret, timestamp, body)

	if err := VerifyWebhookSignature(secret, body, sig, timestamp, now); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestVerifyWebhookSignature_TamperedBodyFails(t *testing.T) {
	secret := []byte("shared-secret")
	timestamp := "2026-05-14T14:30:00Z"
	bodyA := []byte(`{"hello":"world"}`)
	bodyB := []byte(`{"hello":"WORLD"}`)
	now := time.Date(2026, 5, 14, 14, 30, 0, 0, time.UTC)

	sig := signZendesk(t, secret, timestamp, bodyA)

	err := VerifyWebhookSignature(secret, bodyB, sig, timestamp, now)
	if err == nil {
		t.Fatalf("expected error for tampered body, got nil")
	}
	if !strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("expected signature mismatch error, got %v", err)
	}
}

func TestVerifyWebhookSignature_TamperedTimestampFails(t *testing.T) {
	secret := []byte("shared-secret")
	timestamp1 := "2026-05-14T14:30:00Z"
	timestamp2 := "2026-05-14T14:31:00Z"
	body := []byte(`{"hello":"world"}`)
	// now is within skew of both timestamps to isolate the MAC check
	now := time.Date(2026, 5, 14, 14, 30, 30, 0, time.UTC)

	sig := signZendesk(t, secret, timestamp1, body)

	err := VerifyWebhookSignature(secret, body, sig, timestamp2, now)
	if err == nil {
		t.Fatalf("expected error for tampered timestamp, got nil")
	}
	if !strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("expected signature mismatch error, got %v", err)
	}
}

func TestVerifyWebhookSignature_WrongSecretFails(t *testing.T) {
	secretA := []byte("secret-a")
	secretB := []byte("secret-b")
	timestamp := "2026-05-14T14:30:00Z"
	body := []byte(`{"hello":"world"}`)
	now := time.Date(2026, 5, 14, 14, 30, 0, 0, time.UTC)

	sig := signZendesk(t, secretA, timestamp, body)

	err := VerifyWebhookSignature(secretB, body, sig, timestamp, now)
	if err == nil {
		t.Fatalf("expected error for wrong secret, got nil")
	}
	if !strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("expected signature mismatch error, got %v", err)
	}
}

func TestVerifyWebhookSignature_MissingSignatureFails(t *testing.T) {
	secret := []byte("shared-secret")
	timestamp := "2026-05-14T14:30:00Z"
	body := []byte(`{"hello":"world"}`)
	now := time.Date(2026, 5, 14, 14, 30, 0, 0, time.UTC)

	err := VerifyWebhookSignature(secret, body, "", timestamp, now)
	if err == nil {
		t.Fatalf("expected error for missing signature, got nil")
	}
	if !strings.Contains(err.Error(), "missing signature") {
		t.Fatalf("expected missing signature error, got %v", err)
	}
}

func TestVerifyWebhookSignature_MissingTimestampFails(t *testing.T) {
	secret := []byte("shared-secret")
	body := []byte(`{"hello":"world"}`)
	now := time.Date(2026, 5, 14, 14, 30, 0, 0, time.UTC)

	// Any non-empty signature; we should fail before checking it.
	err := VerifyWebhookSignature(secret, body, "AAAA", "", now)
	if err == nil {
		t.Fatalf("expected error for missing timestamp, got nil")
	}
	if !strings.Contains(err.Error(), "missing timestamp") {
		t.Fatalf("expected missing timestamp error, got %v", err)
	}
}

func TestVerifyWebhookSignature_UnparseableTimestampFails(t *testing.T) {
	secret := []byte("shared-secret")
	body := []byte(`{"hello":"world"}`)
	now := time.Date(2026, 5, 14, 14, 30, 0, 0, time.UTC)

	err := VerifyWebhookSignature(secret, body, "AAAA", "not-a-timestamp", now)
	if err == nil {
		t.Fatalf("expected error for unparseable timestamp, got nil")
	}
	if !strings.Contains(err.Error(), "parsing timestamp") {
		t.Fatalf("expected parsing timestamp error, got %v", err)
	}
}

func TestVerifyWebhookSignature_TooOldTimestampFails(t *testing.T) {
	secret := []byte("shared-secret")
	timestamp := "2026-05-14T14:30:00Z"
	body := []byte(`{"hello":"world"}`)
	// now is 10 minutes after the timestamp
	now := time.Date(2026, 5, 14, 14, 40, 0, 0, time.UTC)

	sig := signZendesk(t, secret, timestamp, body)

	err := VerifyWebhookSignature(secret, body, sig, timestamp, now)
	if err == nil {
		t.Fatalf("expected error for too-old timestamp, got nil")
	}
	if !strings.Contains(err.Error(), "skew") {
		t.Fatalf("expected skew error, got %v", err)
	}
}

func TestVerifyWebhookSignature_FutureTimestampFails(t *testing.T) {
	secret := []byte("shared-secret")
	timestamp := "2026-05-14T14:30:00Z"
	body := []byte(`{"hello":"world"}`)
	// now is 10 minutes before the timestamp
	now := time.Date(2026, 5, 14, 14, 20, 0, 0, time.UTC)

	sig := signZendesk(t, secret, timestamp, body)

	err := VerifyWebhookSignature(secret, body, sig, timestamp, now)
	if err == nil {
		t.Fatalf("expected error for future timestamp, got nil")
	}
	if !strings.Contains(err.Error(), "skew") {
		t.Fatalf("expected skew error, got %v", err)
	}
}

func TestVerifyWebhookSignature_AtSkewBoundaryAccepted(t *testing.T) {
	secret := []byte("shared-secret")
	timestamp := "2026-05-14T14:30:00Z"
	body := []byte(`{"hello":"world"}`)
	// now is exactly 5 minutes after the timestamp
	now := time.Date(2026, 5, 14, 14, 35, 0, 0, time.UTC)

	sig := signZendesk(t, secret, timestamp, body)

	if err := VerifyWebhookSignature(secret, body, sig, timestamp, now); err != nil {
		t.Fatalf("expected nil error at skew boundary, got %v", err)
	}
}

func TestVerifyWebhookSignature_InvalidBase64Fails(t *testing.T) {
	secret := []byte("shared-secret")
	timestamp := "2026-05-14T14:30:00Z"
	body := []byte(`{"hello":"world"}`)
	now := time.Date(2026, 5, 14, 14, 30, 0, 0, time.UTC)

	err := VerifyWebhookSignature(secret, body, "not!!base64!!", timestamp, now)
	if err == nil {
		t.Fatalf("expected error for invalid base64, got nil")
	}
	if !strings.Contains(err.Error(), "decoding signature") {
		t.Fatalf("expected decoding signature error, got %v", err)
	}
}
