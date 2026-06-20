package docs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractTOC(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected []TOCItem
	}{
		{
			name:    "Basic headings",
			content: "\n# Title (ignored)\n## Heading 2\nSome text.\n### Heading 3\nMore text.\n## Another H2\n",
			expected: []TOCItem{
				{Level: 2, Text: "Heading 2", Anchor: "heading-2"},
				{Level: 3, Text: "Heading 3", Anchor: "heading-3"},
				{Level: 2, Text: "Another H2", Anchor: "another-h2"},
			},
		},
		{
			name:    "Complex headings",
			content: "\n## Hello World!\n### This & That\n## It's a \"Test\"\n",
			expected: []TOCItem{
				{Level: 2, Text: "Hello World!", Anchor: "hello-world"},
				{Level: 3, Text: "This & That", Anchor: "this-that"},
				{Level: 2, Text: "It's a \"Test\"", Anchor: "its-a-test"},
			},
		},
		{
			name:    "Ignore code blocks",
			content: "\n## Valid Heading\n```\n## Fake Heading in Code\n```\n",
			expected: []TOCItem{
				{Level: 2, Text: "Valid Heading", Anchor: "valid-heading"},
			},
		},
		{
			name:    "Duplicate headings get disambiguated",
			content: "\n## Overview\nFirst overview.\n## Details\nSome details.\n## Overview\nSecond overview.\n### Overview\nNested overview.\n",
			expected: []TOCItem{
				{Level: 2, Text: "Overview", Anchor: "overview"},
				{Level: 2, Text: "Details", Anchor: "details"},
				{Level: 2, Text: "Overview", Anchor: "overview-1"},
				{Level: 3, Text: "Overview", Anchor: "overview-2"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			toc, err := ExtractTOC(tt.content)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, toc)
		})
	}
}

func TestExtractTitle(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "standard H1",
			content:  "# My Title\n\nSome content",
			expected: "My Title",
		},
		{
			name:     "H1 after whitespace",
			content:  "\n\n# Title After Whitespace\n\nContent",
			expected: "Title After Whitespace",
		},
		{
			name:     "no H1",
			content:  "## Only H2\n\nSome content",
			expected: "",
		},
		{
			name:     "H2 before H1",
			content:  "## H2 First\n\n# H1 Second\n\nContent",
			expected: "H1 Second",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractTitle(tt.content)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSlugFromFilename(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		expected string
	}{
		{
			name:     "simple filename",
			filename: "getting-started.md",
			expected: "getting-started",
		},
		{
			name:     "underscores to hyphens",
			filename: "user_guide_intro.md",
			expected: "user-guide-intro",
		},
		{
			name:     "spaces to hyphens",
			filename: "my document.md",
			expected: "my-document",
		},
		{
			name:     "special characters removed",
			filename: "what's-new!.md",
			expected: "whats-new",
		},
		{
			name:     "consecutive hyphens collapsed",
			filename: "test--document---file.md",
			expected: "test-document-file",
		},
		{
			name:     "uppercase to lowercase",
			filename: "MyDocument.md",
			expected: "mydocument",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := slugFromFilename(tt.filename)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestGenerateAnchor(t *testing.T) {
	tests := []struct {
		name     string
		heading  string
		expected string
	}{
		{
			name:     "simple heading",
			heading:  "Getting Started",
			expected: "getting-started",
		},
		{
			name:     "heading with special chars",
			heading:  "What's New?",
			expected: "whats-new",
		},
		{
			name:     "heading with numbers",
			heading:  "Version 2.0 Release",
			expected: "version-20-release",
		},
		{
			name:     "heading with quotes",
			heading:  `It's a "Test"`,
			expected: "its-a-test",
		},
		{
			name:     "heading with ampersand",
			heading:  "This & That",
			expected: "this-that",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := generateAnchor(tt.heading)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestContentHash(t *testing.T) {
	content1 := "Hello, World!"
	content2 := "Hello, World!"
	content3 := "Different content"

	hash1 := ContentHash(content1)
	hash2 := ContentHash(content2)
	hash3 := ContentHash(content3)

	// Same content should produce same hash
	assert.Equal(t, hash1, hash2, "same content should produce same hash")

	// Different content should produce different hash
	assert.NotEqual(t, hash1, hash3, "different content should produce different hash")

	// Hash should be 32 bytes (SHA-256)
	assert.Len(t, hash1, 32, "hash should be 32 bytes")
}

func TestBuildChunkText(t *testing.T) {
	tests := []struct {
		name     string
		title    string
		heading  string
		content  string
		expected string
	}{
		{
			name:     "with heading",
			title:    "My Article",
			heading:  "Introduction",
			content:  "This is the content.",
			expected: "Article: My Article\nSection: Introduction\n\nThis is the content.",
		},
		{
			name:     "without heading",
			title:    "My Article",
			heading:  "",
			content:  "This is the content.",
			expected: "Article: My Article\n\nThis is the content.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := BuildChunkText(tt.title, tt.heading, tt.content)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParserChunkContent(t *testing.T) {
	parser := NewParser()

	content := `# Document Title

Introduction paragraph.

## First Section

Content of first section.

### Subsection

More detailed content here.

## Second Section

Content of second section.
`

	chunks := parser.chunkContent(content)

	require.GreaterOrEqual(t, len(chunks), 2, "should have at least 2 chunks")

	// Check that chunks have proper heading anchors
	var foundFirstSection bool
	for _, chunk := range chunks {
		if chunk.Heading == "First Section" {
			foundFirstSection = true
			assert.Equal(t, "first-section", chunk.HeadingAnchor, "anchor should match heading")
		}
	}

	assert.True(t, foundFirstSection, "should find chunk with heading 'First Section'")
}

func TestParserParseFile(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test-document.md")

	content := `# Test Document

This is the description paragraph.

## Features

- Feature 1
- Feature 2

### Sub-feature

Details here.

## Getting Started

Installation instructions.
`

	err := os.WriteFile(testFile, []byte(content), 0644)
	require.NoError(t, err, "should create test file")

	parser := NewParser()
	article, err := parser.ParseFile(testFile, "features")
	require.NoError(t, err, "should parse file without error")

	assert.Equal(t, "test-document", article.Slug)
	assert.Equal(t, "Test Document", article.Title)
	assert.Equal(t, "This is the description paragraph.", article.Description)
	assert.NotEmpty(t, article.Chunks, "should generate chunks")
}

func TestExtractDescription(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "simple description",
			content:  "# Title\n\nThis is the description.\n\n## Section",
			expected: "This is the description.",
		},
		{
			name:     "multi-line description",
			content:  "# Title\n\nFirst line.\nSecond line.\n\n## Section",
			expected: "First line. Second line.",
		},
		{
			name:     "no description",
			content:  "# Title\n\n## Section",
			expected: "",
		},
		{
			name:     "description stops at heading",
			content:  "# Title\n\nDescription text\n## Section\nNot description",
			expected: "Description text",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractDescription(tt.content)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseFile_MissingFile(t *testing.T) {
	parser := NewParser()
	_, err := parser.ParseFile("/nonexistent/path/file.md", "category")
	assert.Error(t, err, "should return error for missing file")
}

func TestChunkContent_CodeBlocks(t *testing.T) {
	parser := NewParser()

	// Content with code block containing headings - should NOT split on heading in code
	content := "# Title\n\nIntro.\n\n```go\n## This is in code\nfunc main() {}\n```\n\n## Real Heading\n\nContent."

	chunks := parser.chunkContent(content)

	// Verify code block heading was not treated as real heading
	for _, chunk := range chunks {
		if chunk.Heading == "This is in code" {
			t.Error("Code block heading should not be extracted as a real heading")
		}
	}
}

func TestTitleFromFilename(t *testing.T) {
	tests := []struct {
		filename string
		expected string
	}{
		{"getting-started.md", "Getting Started"},
		{"user_guide.md", "User Guide"},
		{"simple.md", "Simple"},
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			result := titleFromFilename(tt.filename)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseFrontmatter(t *testing.T) {
	tests := []struct {
		name            string
		content         string
		expectedFM      Frontmatter
		expectedContent string
	}{
		{
			name: "valid frontmatter with all fields",
			content: `---
title: Getting Started
slug: getting-started
category: onboarding
order: 1
description: A guide to getting started
---
# Content Title

This is the content.`,
			expectedFM: Frontmatter{
				Title:       "Getting Started",
				Slug:        "getting-started",
				Category:    "onboarding",
				Order:       1,
				Description: "A guide to getting started",
			},
			expectedContent: `# Content Title

This is the content.`,
		},
		{
			name: "nav_order alias",
			content: `---
title: Test Article
nav_order: 5
---
# Content`,
			expectedFM: Frontmatter{
				Title:    "Test Article",
				NavOrder: 5,
			},
			expectedContent: `# Content`,
		},
		{
			name: "no frontmatter",
			content: `# Regular Markdown

This is just regular markdown without frontmatter.`,
			expectedFM: Frontmatter{},
			expectedContent: `# Regular Markdown

This is just regular markdown without frontmatter.`,
		},
		{
			name:            "empty content",
			content:         "",
			expectedFM:      Frontmatter{},
			expectedContent: "",
		},
		{
			name: "incomplete frontmatter (no closing delimiter)",
			content: `---
title: Incomplete
# Content without closing delimiter`,
			expectedFM: Frontmatter{},
			expectedContent: `---
title: Incomplete
# Content without closing delimiter`,
		},
		{
			name: "frontmatter with only title",
			content: `---
title: Simple Title
---
Content here.`,
			expectedFM: Frontmatter{
				Title: "Simple Title",
			},
			expectedContent: `Content here.`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm, content := ParseFrontmatter(tt.content)
			assert.Equal(t, tt.expectedFM, fm, "frontmatter should match")
			assert.Equal(t, tt.expectedContent, content, "remaining content should match")
		})
	}
}

func TestParseFile_WithFrontmatter(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test-article.md")

	content := `---
title: Custom Title
slug: custom-slug
order: 3
description: Custom description from frontmatter
---
# Markdown Title

This is paragraph content.

## Section One

Section content.
`

	err := os.WriteFile(testFile, []byte(content), 0644)
	require.NoError(t, err)

	parser := NewParser()
	article, err := parser.ParseFile(testFile, "features")
	require.NoError(t, err)

	// Frontmatter values should take precedence
	assert.Equal(t, "Custom Title", article.Title, "title should come from frontmatter")
	assert.Equal(t, "custom-slug", article.Slug, "slug should come from frontmatter")
	assert.Equal(t, "Custom description from frontmatter", article.Description, "description should come from frontmatter")
	assert.Equal(t, 3, article.NavOrder, "nav_order should come from frontmatter")
}

func TestParseFile_NavOrderFallback(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test-article.md")

	content := `---
title: Test Article
nav_order: 7
---
# Content
`

	err := os.WriteFile(testFile, []byte(content), 0644)
	require.NoError(t, err)

	parser := NewParser()
	article, err := parser.ParseFile(testFile, "features")
	require.NoError(t, err)

	assert.Equal(t, 7, article.NavOrder, "nav_order alias should work")
}
