package zendesk

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"
)

// webhookTimestampSkew is the maximum allowed difference between a webhook
// timestamp and the verifying clock. Anything outside ±skew is rejected as a
// replay candidate.
const webhookTimestampSkew = 5 * time.Minute

// VerifyWebhookSignature checks the HMAC-SHA256 signature Zendesk attaches to
// every webhook delivery. The MAC is computed over the concatenation
// `timestamp + body` using the shared secret. Returns nil iff the signature
// matches AND the timestamp is within ±5 minutes of `now` (replay window).
//
// `now` is injectable so tests can pin clock behavior; pass time.Now() in
// production.
func VerifyWebhookSignature(secret, body []byte, signature, timestamp string, now time.Time) error {
	if signature == "" {
		return fmt.Errorf("missing signature header")
	}
	if timestamp == "" {
		return fmt.Errorf("missing timestamp header")
	}
	ts, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		return fmt.Errorf("parsing timestamp: %w", err)
	}
	delta := now.Sub(ts)
	if delta > webhookTimestampSkew || delta < -webhookTimestampSkew {
		return fmt.Errorf("timestamp skew %s exceeds %s", delta, webhookTimestampSkew)
	}
	expected, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return fmt.Errorf("decoding signature: %w", err)
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(timestamp))
	mac.Write(body)
	if !hmac.Equal(expected, mac.Sum(nil)) {
		return fmt.Errorf("signature mismatch")
	}
	return nil
}
