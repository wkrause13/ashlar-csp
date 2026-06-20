package slack

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestVerifySignature(t *testing.T) {
	signingSecret := "test-secret"
	body := []byte(`{"type":"event_callback"}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)

	// Compute valid signature
	baseString := fmt.Sprintf("v0:%s:%s", timestamp, string(body))
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write([]byte(baseString))
	signature := "v0=" + hex.EncodeToString(mac.Sum(nil))

	t.Run("valid signature", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/slack/events", bytes.NewReader(body))
		req.Header.Set("X-Slack-Request-Timestamp", timestamp)
		req.Header.Set("X-Slack-Signature", signature)

		resultBody, err := VerifySignature(req, signingSecret)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !bytes.Equal(resultBody, body) {
			t.Error("body mismatch")
		}
	})

	t.Run("invalid signature", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/slack/events", bytes.NewReader(body))
		req.Header.Set("X-Slack-Request-Timestamp", timestamp)
		req.Header.Set("X-Slack-Signature", "v0=invalid")

		_, err := VerifySignature(req, signingSecret)
		if err == nil {
			t.Error("expected error for invalid signature")
		}
	})

	t.Run("missing headers", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/api/slack/events", bytes.NewReader(body))

		_, err := VerifySignature(req, signingSecret)
		if err == nil {
			t.Error("expected error for missing headers")
		}
	})

	t.Run("old timestamp", func(t *testing.T) {
		oldTimestamp := strconv.FormatInt(time.Now().Add(-10*time.Minute).Unix(), 10)
		oldBaseString := fmt.Sprintf("v0:%s:%s", oldTimestamp, string(body))
		oldMac := hmac.New(sha256.New, []byte(signingSecret))
		oldMac.Write([]byte(oldBaseString))
		oldSig := "v0=" + hex.EncodeToString(oldMac.Sum(nil))

		req := httptest.NewRequest("POST", "/api/slack/events", bytes.NewReader(body))
		req.Header.Set("X-Slack-Request-Timestamp", oldTimestamp)
		req.Header.Set("X-Slack-Signature", oldSig)

		_, err := VerifySignature(req, signingSecret)
		if err == nil {
			t.Error("expected error for old timestamp")
		}
	})
}
