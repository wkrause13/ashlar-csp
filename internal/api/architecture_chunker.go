// internal/api/architecture_chunker.go
package api

import (
	"regexp"
	"strings"
)

// Regex patterns for stripping base64 content to prevent tsvector overflow
var (
	// Matches markdown images with data URIs: ![alt](data:...)
	base64MarkdownImagePattern = regexp.MustCompile(`!\[[^\]]*\]\(data:[^)]+\)`)
	// Matches HTML img tags with data URIs: <img src="data:...">
	base64HTMLImagePattern = regexp.MustCompile(`<img[^>]+src=["']data:[^"']+["'][^>]*>`)
	// Matches any data: URI in markdown links: [text](data:...)
	base64DataURIPattern = regexp.MustCompile(`\[[^\]]*\]\(data:[^)]+\)`)
	// Matches sequences of base64 characters - used with ReplaceAllStringFunc to filter by length
	base64CharPattern = regexp.MustCompile(`[A-Za-z0-9+/=]{100,}`)
)

// chunkArchitectureDoc splits markdown content into sections.
// Primary: splits on --- (horizontal rule) dividers
// Fallback: splits on ## headers if no --- found
// Final: returns whole content as single chunk
// Base64 images are stripped to prevent tsvector overflow.
func chunkArchitectureDoc(content string) []string {
	content = strings.TrimSpace(content)
	if content == "" {
		return []string{}
	}

	// Strip base64 images early to prevent tsvector overflow (max 1MB)
	content = stripBase64Images(content)

	// Try splitting on --- (horizontal rule)
	// Match --- on its own line (with optional whitespace)
	hrPattern := regexp.MustCompile(`\n---\s*\n|\n---\s*$|^---\s*\n`)
	hrParts := hrPattern.Split(content, -1)

	if len(hrParts) > 1 {
		return cleanChunks(hrParts)
	}

	// Fallback: split on ## headers
	h2Pattern := regexp.MustCompile(`(?m)^## `)
	if h2Pattern.MatchString(content) {
		// Split but keep the ## prefix with each section
		parts := h2Pattern.Split(content, -1)
		var result []string
		for i, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			// Add back ## prefix (except for content before first header)
			if i > 0 || strings.HasPrefix(content, "## ") {
				if i > 0 {
					part = "## " + part
				}
			}
			result = append(result, part)
		}
		if len(result) > 0 {
			return result
		}
	}

	// Final fallback: single chunk
	return []string{content}
}

// cleanChunks trims whitespace and removes empty chunks
func cleanChunks(chunks []string) []string {
	var result []string
	for _, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk != "" {
			result = append(result, chunk)
		}
	}
	return result
}

// stripBase64Images removes base64 encoded data from content to prevent
// tsvector overflow errors (max 1MB). Replaces with placeholder text.
func stripBase64Images(content string) string {
	// Replace markdown base64 images: ![alt](data:...)
	content = base64MarkdownImagePattern.ReplaceAllString(content, "[image]")
	// Replace HTML base64 images: <img src="data:...">
	content = base64HTMLImagePattern.ReplaceAllString(content, "[image]")
	// Replace markdown links with data URIs: [text](data:...)
	content = base64DataURIPattern.ReplaceAllString(content, "[data]")
	// Final catch-all: any long base64-like string (10KB+)
	content = base64CharPattern.ReplaceAllStringFunc(content, func(match string) string {
		if len(match) >= 10000 {
			return "[base64-data]"
		}
		return match
	})
	return content
}
