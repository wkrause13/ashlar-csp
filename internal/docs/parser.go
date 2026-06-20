package docs

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"
)

// TOCItem represents a table of contents entry
type TOCItem struct {
	Level  int    `json:"level"`
	Text   string `json:"text"`
	Anchor string `json:"anchor"`
}

// Frontmatter represents YAML frontmatter parsed from markdown files
type Frontmatter struct {
	Title       string `yaml:"title"`
	Slug        string `yaml:"slug"`
	Category    string `yaml:"category"`
	Order       int    `yaml:"order"`
	NavOrder    int    `yaml:"nav_order"` // Alias for order
	Description string `yaml:"description"`
}

// Article represents a parsed documentation article
type Article struct {
	Slug        string
	Title       string
	Description string
	Content     string
	Chunks      []Chunk
	NavOrder    int // From frontmatter or 0
}

// Chunk represents a section of content for embedding
type Chunk struct {
	Index         int
	Heading       string
	HeadingAnchor string
	Content       string
}

// Parser handles markdown documentation parsing
type Parser struct {
	targetTokens int // Target tokens per chunk (~500)
}

// NewParser creates a new documentation parser
func NewParser() *Parser {
	return &Parser{
		targetTokens: 500, // Approximately 500 tokens per chunk
	}
}

// ParseFile parses a markdown documentation file and returns an Article
func (p *Parser) ParseFile(filePath, category string) (*Article, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("reading file: %w", err)
	}

	contentStr := string(content)

	// Try to parse frontmatter first
	frontmatter, markdownContent := ParseFrontmatter(contentStr)

	// Extract title from frontmatter or first H1 heading
	title := frontmatter.Title
	if title == "" {
		title = extractTitle(markdownContent)
	}
	if title == "" {
		// Fall back to filename
		title = titleFromFilename(filepath.Base(filePath))
	}

	// Extract description from frontmatter or first paragraph after title
	description := frontmatter.Description
	if description == "" {
		description = extractDescription(markdownContent)
	}

	// Get slug from frontmatter or filename
	slug := frontmatter.Slug
	if slug == "" {
		slug = slugFromFilename(filepath.Base(filePath))
	}

	// Get nav order from frontmatter (order or nav_order field)
	navOrder := frontmatter.Order
	if navOrder == 0 && frontmatter.NavOrder != 0 {
		navOrder = frontmatter.NavOrder
	}

	// Chunk the content (use markdown content without frontmatter for chunking)
	chunks := p.chunkContent(markdownContent)

	return &Article{
		Slug:        slug,
		Title:       title,
		Description: description,
		Content:     contentStr, // Keep full content for display
		Chunks:      chunks,
		NavOrder:    navOrder,
	}, nil
}

// ParseFrontmatter extracts YAML frontmatter from markdown content.
// Returns the frontmatter struct and the remaining markdown content.
// If no frontmatter is found, returns empty frontmatter and original content.
func ParseFrontmatter(content string) (Frontmatter, string) {
	var fm Frontmatter

	// Check for frontmatter delimiter
	if !strings.HasPrefix(content, "---") {
		return fm, content
	}

	// Find the ending delimiter
	endIndex := strings.Index(content[3:], "\n---")
	if endIndex == -1 {
		return fm, content
	}

	// Extract frontmatter YAML
	frontmatterYAML := content[3 : endIndex+3]

	// Parse YAML
	if err := yaml.Unmarshal([]byte(frontmatterYAML), &fm); err != nil {
		// Invalid YAML, return original content
		return Frontmatter{}, content
	}

	// Return parsed frontmatter and remaining content
	remainingContent := strings.TrimPrefix(content[endIndex+7:], "\n")
	return fm, remainingContent
}

// extractTitle extracts the title from the first H1 heading
func extractTitle(content string) string {
	lines := strings.Split(content, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") && !strings.HasPrefix(line, "## ") {
			return strings.TrimPrefix(line, "# ")
		}
	}
	return ""
}

// titleFromFilename converts a filename to a title
func titleFromFilename(filename string) string {
	// Remove .md extension
	name := strings.TrimSuffix(filename, ".md")
	// Replace hyphens and underscores with spaces
	name = strings.ReplaceAll(name, "-", " ")
	name = strings.ReplaceAll(name, "_", " ")
	// Title case using proper Unicode-aware casing
	caser := cases.Title(language.English)
	return caser.String(name)
}

// extractDescription extracts the first paragraph after the title
func extractDescription(content string) string {
	lines := strings.Split(content, "\n")
	foundTitle := false
	var descLines []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip until we find and pass the title
		if strings.HasPrefix(trimmed, "# ") && !strings.HasPrefix(trimmed, "## ") {
			foundTitle = true
			continue
		}

		if !foundTitle {
			continue
		}

		// Skip empty lines at the start
		if len(descLines) == 0 && trimmed == "" {
			continue
		}

		// Stop at next heading or empty line after content
		if strings.HasPrefix(trimmed, "#") || (len(descLines) > 0 && trimmed == "") {
			break
		}

		descLines = append(descLines, trimmed)
	}

	description := strings.Join(descLines, " ")
	// Truncate if too long
	if len(description) > 300 {
		description = description[:297] + "..."
	}
	return description
}

// slugFromFilename generates a URL-safe slug from a filename
func slugFromFilename(filename string) string {
	// Remove .md extension
	slug := strings.TrimSuffix(filename, ".md")
	// Convert to lowercase
	slug = strings.ToLower(slug)
	// Replace spaces and underscores with hyphens
	slug = strings.ReplaceAll(slug, " ", "-")
	slug = strings.ReplaceAll(slug, "_", "-")
	// Remove special characters except hyphens
	reg := regexp.MustCompile(`[^a-z0-9-]`)
	slug = reg.ReplaceAllString(slug, "")
	// Remove consecutive hyphens
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	// Trim leading/trailing hyphens
	slug = strings.Trim(slug, "-")
	return slug
}

// chunkContent splits markdown content into chunks of approximately targetTokens size
// Chunks are split at H2/H3 heading boundaries
func (p *Parser) chunkContent(content string) []Chunk {
	lines := strings.Split(content, "\n")
	var chunks []Chunk
	var currentChunk strings.Builder
	var currentHeading string
	var currentAnchor string
	chunkIndex := 0

	// Approximate characters per token (rough estimate)
	charsPerToken := 4
	targetChars := p.targetTokens * charsPerToken

	flushChunk := func() {
		chunkContent := strings.TrimSpace(currentChunk.String())
		if chunkContent != "" {
			chunks = append(chunks, Chunk{
				Index:         chunkIndex,
				Heading:       currentHeading,
				HeadingAnchor: currentAnchor,
				Content:       chunkContent,
			})
			chunkIndex++
		}
		currentChunk.Reset()
	}

	inCodeBlock := false
	for _, line := range lines {
		// Track code blocks to avoid splitting within them
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCodeBlock = !inCodeBlock
			currentChunk.WriteString(line)
			currentChunk.WriteString("\n")
			continue
		}

		// If we're in a code block, don't split
		if inCodeBlock {
			currentChunk.WriteString(line)
			currentChunk.WriteString("\n")
			continue
		}

		// Check for H2 or H3 heading
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") || strings.HasPrefix(trimmed, "### ") {
			// Flush current chunk before starting new section
			flushChunk()

			// Extract heading text and anchor
			headingText := trimmed
			if strings.HasPrefix(headingText, "### ") {
				headingText = strings.TrimPrefix(headingText, "### ")
			} else {
				headingText = strings.TrimPrefix(headingText, "## ")
			}
			currentHeading = headingText
			currentAnchor = generateAnchor(headingText)
		}

		currentChunk.WriteString(line)
		currentChunk.WriteString("\n")

		// Check if we should split based on size (but not in code blocks)
		if currentChunk.Len() > targetChars {
			// Try to find a paragraph break to split at
			content := currentChunk.String()
			splitPoint := findParagraphBreak(content, targetChars)
			if splitPoint > 0 {
				// Create chunk from content up to split point
				chunkContent := strings.TrimSpace(content[:splitPoint])
				if chunkContent != "" {
					chunks = append(chunks, Chunk{
						Index:         chunkIndex,
						Heading:       currentHeading,
						HeadingAnchor: currentAnchor,
						Content:       chunkContent,
					})
					chunkIndex++
				}
				// Keep remainder in buffer
				currentChunk.Reset()
				currentChunk.WriteString(content[splitPoint:])
			}
		}
	}

	// Flush any remaining content
	flushChunk()

	return chunks
}

// findParagraphBreak finds a good split point near the target length
func findParagraphBreak(content string, targetLen int) int {
	// Look for double newline (paragraph break) near target
	searchStart := targetLen - 200
	if searchStart < 0 {
		searchStart = 0
	}
	searchEnd := targetLen + 200
	if searchEnd > len(content) {
		searchEnd = len(content)
	}

	searchArea := content[searchStart:searchEnd]
	idx := strings.Index(searchArea, "\n\n")
	if idx != -1 {
		return searchStart + idx + 2 // Include the double newline
	}

	// Fall back to single newline
	idx = strings.LastIndex(searchArea, "\n")
	if idx != -1 {
		return searchStart + idx + 1
	}

	return 0 // No good break point found
}

// generateAnchor creates a URL-safe anchor from heading text
func generateAnchor(heading string) string {
	// Convert to lowercase
	anchor := strings.ToLower(heading)

	// Replace spaces with hyphens
	anchor = strings.ReplaceAll(anchor, " ", "-")

	// Remove or replace special characters
	var result strings.Builder
	for _, r := range anchor {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			result.WriteRune(r)
		}
	}
	anchor = result.String()

	// Remove consecutive hyphens
	for strings.Contains(anchor, "--") {
		anchor = strings.ReplaceAll(anchor, "--", "-")
	}

	// Trim hyphens
	anchor = strings.Trim(anchor, "-")

	return anchor
}

// ContentHash generates a SHA-256 hash of the content
func ContentHash(content string) []byte {
	hash := sha256.Sum256([]byte(content))
	return hash[:]
}

// BuildChunkText builds the full text for embedding, including context
func BuildChunkText(articleTitle, heading, content string) string {
	var sb strings.Builder
	sb.WriteString("Article: ")
	sb.WriteString(articleTitle)
	sb.WriteString("\n")
	if heading != "" {
		sb.WriteString("Section: ")
		sb.WriteString(heading)
		sb.WriteString("\n")
	}
	sb.WriteString("\n")
	sb.WriteString(content)
	return sb.String()
}

// ExtractTOC parses markdown content and extracts H2 and H3 headings.
// Duplicate anchors are disambiguated by appending -1, -2, etc. (matching github-slugger behavior).
func ExtractTOC(content string) ([]TOCItem, error) {
	var items []TOCItem
	lines := strings.Split(content, "\n")
	inCodeBlock := false
	// Track anchor counts to disambiguate duplicates (matching github-slugger behavior)
	anchorCounts := make(map[string]int)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Track code blocks
		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
			continue
		}

		if inCodeBlock {
			continue
		}

		// Check for H2 or H3
		var text string
		var level int
		if strings.HasPrefix(trimmed, "## ") && !strings.HasPrefix(trimmed, "### ") {
			text = strings.TrimPrefix(trimmed, "## ")
			level = 2
		} else if strings.HasPrefix(trimmed, "### ") {
			text = strings.TrimPrefix(trimmed, "### ")
			level = 3
		} else {
			continue
		}

		baseAnchor := generateAnchor(text)
		anchor := baseAnchor

		// If we've seen this anchor before, append a suffix
		if count, seen := anchorCounts[baseAnchor]; seen {
			anchor = fmt.Sprintf("%s-%d", baseAnchor, count)
		}
		anchorCounts[baseAnchor]++

		items = append(items, TOCItem{
			Level:  level,
			Text:   text,
			Anchor: anchor,
		})
	}

	return items, nil
}
