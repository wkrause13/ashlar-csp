package slack

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const (
	// SlackSignatureVersion is the version prefix for Slack signatures
	SlackSignatureVersion = "v0"
	// SignatureMaxAge is the maximum age of a valid signature (5 minutes)
	SignatureMaxAge = 5 * time.Minute
)

// VerifySignature verifies the Slack request signature
func VerifySignature(r *http.Request, signingSecret string) ([]byte, error) {
	timestamp := r.Header.Get("X-Slack-Request-Timestamp")
	signature := r.Header.Get("X-Slack-Signature")

	if timestamp == "" || signature == "" {
		return nil, fmt.Errorf("missing signature headers")
	}

	// Parse timestamp
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid timestamp: %w", err)
	}

	// Check timestamp is recent (prevent replay attacks)
	requestTime := time.Unix(ts, 0)
	if time.Since(requestTime) > SignatureMaxAge {
		return nil, fmt.Errorf("request too old")
	}

	// Read body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("reading body: %w", err)
	}
	// Restore body for later use
	r.Body = io.NopCloser(bytes.NewBuffer(body))

	// Compute expected signature
	baseString := fmt.Sprintf("%s:%s:%s", SlackSignatureVersion, timestamp, string(body))
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write([]byte(baseString))
	expectedSig := SlackSignatureVersion + "=" + hex.EncodeToString(mac.Sum(nil))

	// Compare signatures
	if !hmac.Equal([]byte(signature), []byte(expectedSig)) {
		return nil, fmt.Errorf("invalid signature")
	}

	return body, nil
}
