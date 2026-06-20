// internal/api/architecture_chunker_test.go
package api

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestChunkArchitectureDoc(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []string
	}{
		{
			name:     "empty content",
			content:  "",
			expected: []string{},
		},
		{
			name:     "single section no dividers",
			content:  "Just some content",
			expected: []string{"Just some content"},
		},
		{
			name:     "multiple sections with hr dividers",
			content:  "Section 1\n---\nSection 2\n---\nSection 3",
			expected: []string{"Section 1", "Section 2", "Section 3"},
		},
		{
			name:     "fallback to h2 headers",
			content:  "## Header 1\nContent 1\n## Header 2\nContent 2",
			expected: []string{"## Header 1\nContent 1", "## Header 2\nContent 2"},
		},
		{
			name:     "trims whitespace",
			content:  "  \nSection 1\n  \n---\n  \nSection 2\n  ",
			expected: []string{"Section 1", "Section 2"},
		},
		{
			name:     "strips markdown base64 images",
			content:  "Text before ![screenshot](data:image/png;base64,iVBORw0KGgo=) text after",
			expected: []string{"Text before [image] text after"},
		},
		{
			name:     "strips html base64 images",
			content:  `Text before <img src="data:image/png;base64,iVBORw0KGgo=" alt="test"> text after`,
			expected: []string{`Text before [image] text after`},
		},
		{
			name:     "strips multiple base64 images",
			content:  "![a](data:image/png;base64,abc=) middle ![b](data:image/jpeg;base64,xyz=)",
			expected: []string{"[image] middle [image]"},
		},
		{
			name:     "strips long base64-like strings",
			content:  "Before " + strings.Repeat("ABCDabcd1234+/=", 1000) + " after",
			expected: []string{"Before [base64-data] after"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := chunkArchitectureDoc(tt.content)
			assert.Equal(t, tt.expected, result)
		})
	}
}
