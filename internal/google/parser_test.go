package google

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStripQuotedText(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		expected string
	}{
		{
			name:     "Simple reply",
			body:     "This is my reply.\n\nOn Mon, Dec 30, 2025 at 10:00 AM, John Doe <john@example.com> wrote:\n> This is the original message.",
			expected: "This is my reply.",
		},
		{
			name:     "Reply with quoted lines",
			body:     "I agree with you.\n\n> Should we do this?\n> Yes, let's do it.",
			expected: "I agree with you.",
		},
		{
			name:     "Multiple quotes",
			body:     "Third reply.\n\nOn Mon, Dec 30, 2025 John wrote:\n> Second reply.\n>\n> On Sun, Dec 29, 2025 Jane wrote:\n> > First message.",
			expected: "Third reply.",
		},
		{
			name:     "No quotes",
			body:     "Just a single message with no replies.",
			expected: "Just a single message with no replies.",
		},
		{
			name:     "Signature after reply (standard library should handle this)",
			body:     "Here is my response.\n\n--\nJohn Doe\nCEO, Example Corp",
			expected: "Here is my response.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := StripQuotedText(tt.body)
			assert.Equal(t, tt.expected, actual)
		})
	}
}
