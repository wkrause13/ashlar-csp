package google

import (
	"strings"

	"github.com/recapco/emailreplyparser"
)

// StripQuotedText removes quoted reply text from an email body.
func StripQuotedText(body string) string {
	if body == "" {
		return ""
	}

	reply, err := emailreplyparser.ParseReply(body)
	if err != nil {
		// Fallback to original body if parsing fails
		return strings.TrimSpace(body)
	}

	return strings.TrimSpace(reply)
}
