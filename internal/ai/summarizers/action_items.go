package summarizers

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/solo-io/customer360/internal/ai"
)

// ActionItem represents a parsed action item from a call summary
type ActionItem struct {
	// Description is the action item text
	Description string `json:"description"`
	// Assignee is the name of the person assigned (may be empty)
	Assignee string `json:"assignee"`
	// Type is either "internal" or "external"
	Type string `json:"type"`
	// Priority is "low", "medium", or "high" (defaults to "medium")
	Priority string `json:"priority"`
	// DueDate is a relative duration string like "3 days", "1 week", "2 weeks"
	DueDate string `json:"due_date"`
}

// ExtractActionItemsFromSummary parses action items from a structured summary
// The summary is expected to have sections like:
// ### 4. Action Items
// #### Internal (Our Team)
// - [ ] Action item 1
// #### External (Customer)
// - [ ] Action item 2
func ExtractActionItemsFromSummary(summary string) []ActionItem {
	var items []ActionItem

	// Find the Action Items section
	actionItemsIdx := strings.Index(summary, "### 4. Action Items")
	if actionItemsIdx == -1 {
		// Try alternate heading format
		actionItemsIdx = strings.Index(summary, "## Action Items")
		if actionItemsIdx == -1 {
			actionItemsIdx = strings.Index(summary, "# Action Items")
		}
	}

	if actionItemsIdx == -1 {
		return items
	}

	// Find the next major section (### 5. or similar)
	sectionEnd := len(summary)
	searchOffset := actionItemsIdx + 20
	if searchOffset < len(summary) {
		nextSectionPattern := regexp.MustCompile(`\n###?\s*\d+\.`)
		matches := nextSectionPattern.FindStringIndex(summary[searchOffset:])
		if matches != nil {
			sectionEnd = searchOffset + matches[0]
		}
	}

	actionSection := summary[actionItemsIdx:sectionEnd]

	// Parse internal items
	internalItems := extractItemsFromSection(actionSection, "Internal", "internal")
	items = append(items, internalItems...)

	// Parse external items
	externalItems := extractItemsFromSection(actionSection, "External", "external")
	items = append(items, externalItems...)

	return items
}

// extractItemsFromSection extracts action items from a subsection
func extractItemsFromSection(section, sectionName, itemType string) []ActionItem {
	var items []ActionItem

	// Find the subsection (e.g., "#### Internal (Our Team)" or "**Internal:**")
	patterns := []string{
		"#### " + sectionName,
		"**" + sectionName,
		sectionName + " (Our Team)",
		sectionName + " (Customer)",
	}

	startIdx := -1
	for _, pattern := range patterns {
		idx := strings.Index(section, pattern)
		if idx != -1 {
			startIdx = idx
			break
		}
	}

	if startIdx == -1 {
		return items
	}

	// Find the end of this subsection (next #### or end of section)
	subsectionEnd := len(section)
	subsearchOffset := startIdx + 10
	if subsearchOffset < len(section) {
		nextSubsectionIdx := strings.Index(section[subsearchOffset:], "####")
		if nextSubsectionIdx != -1 {
			subsectionEnd = subsearchOffset + nextSubsectionIdx
		}
	}

	subsection := section[startIdx:subsectionEnd]

	// Extract checkbox items: - [ ] item or - [x] item
	checkboxPattern := regexp.MustCompile(`-\s*\[[ x]\]\s*(.+)`)
	matches := checkboxPattern.FindAllStringSubmatch(subsection, -1)

	for _, match := range matches {
		if len(match) >= 2 {
			text := strings.TrimSpace(match[1])
			if text != "" && !strings.Contains(strings.ToLower(text), "no action items") {
				item := ActionItem{
					Description: text,
					Type:        itemType,
					Priority:    "medium", // Default for regex fallback
					DueDate:     "",       // Empty for regex fallback
				}

				// Try to extract assignee from patterns like "John: do something" or "(John) do something"
				item.Assignee, item.Description = extractAssignee(text)

				items = append(items, item)
			}
		}
	}

	return items
}

// extractAssignee attempts to extract an assignee name from the action item text
// Patterns supported:
// - "John: Review the document" -> assignee: "John", description: "Review the document"
// - "(John) Review the document" -> assignee: "John", description: "Review the document"
// - "[John] Review the document" -> assignee: "John", description: "Review the document"
// - "Review the document (assigned to John)" -> assignee: "John", description: "Review the document"
// - "John Smith: Review the document" -> assignee: "John Smith", description: "Review the document"
// - "Dr. John Smith Jr.: Call the client" -> assignee: "Dr. John Smith Jr.", description: "Call the client"
// Handles various name formats including hyphenated names, apostrophes, and titles/suffixes with periods
func extractAssignee(text string) (assignee, description string) {
	description = text

	// Pattern 1: "Name: task" - matches names with letters, spaces, hyphens, apostrophes, periods
	// Use (?i) for case-insensitive matching
	// Updated to allow trailing periods (for Jr., Sr., Ph.D., etc.)
	colonPattern := regexp.MustCompile(`(?i)^([A-Za-z][A-Za-z\-''\.\s]{0,40}[A-Za-z\.])\s*:\s*(.+)$`)
	if matches := colonPattern.FindStringSubmatch(text); len(matches) == 3 {
		name := strings.TrimSpace(matches[1])
		// Validate it looks like a name (not too many spaces, not just "Team")
		if !strings.Contains(name, "  ") && len(strings.Fields(name)) <= 5 {
			return name, strings.TrimSpace(matches[2])
		}
	}

	// Pattern 2: "(Name) task" or "[Name] task"
	prefixPattern := regexp.MustCompile(`(?i)^[\(\[]([A-Za-z][A-Za-z\-''\.\s]{0,40}[A-Za-z\.])[\)\]]\s*(.+)$`)
	if matches := prefixPattern.FindStringSubmatch(text); len(matches) == 3 {
		name := strings.TrimSpace(matches[1])
		if !strings.Contains(name, "  ") && len(strings.Fields(name)) <= 5 {
			return name, strings.TrimSpace(matches[2])
		}
	}

	// Pattern 3: "task (assigned to Name)" - simpler, more targeted pattern
	assignedToPattern := regexp.MustCompile(`(?i)^(.+?)\s*\(assigned to\s+([A-Za-z][A-Za-z\-''\.\s]{1,40}[A-Za-z\.])\)\s*$`)
	if matches := assignedToPattern.FindStringSubmatch(text); len(matches) == 3 {
		name := strings.TrimSpace(matches[2])
		if !strings.Contains(name, "  ") && len(strings.Fields(name)) <= 5 {
			return name, strings.TrimSpace(matches[1])
		}
	}

	return "", description
}

// ActionItemsJSON represents the JSON structure for action items output
type ActionItemsJSON struct {
	Internal []ActionItemEntry `json:"internal"`
	External []ActionItemEntry `json:"external"`
}

// ActionItemEntry represents a single action item in JSON format
type ActionItemEntry struct {
	Task     string `json:"task"`
	Assignee string `json:"assignee,omitempty"`
	Priority string `json:"priority,omitempty"`
	DueDate  string `json:"due_date,omitempty"`
}

// ParseActionItemsJSON parses action items from JSON format
// Expected format:
// {"internal": [{"task": "...", "assignee": "..."}], "external": [{"task": "..."}]}
func ParseActionItemsJSON(jsonStr string) []ActionItem {
	var items []ActionItem

	// Try to find JSON block in the text
	jsonStart := strings.Index(jsonStr, "{")
	jsonEnd := strings.LastIndex(jsonStr, "}")

	if jsonStart == -1 || jsonEnd == -1 || jsonEnd <= jsonStart {
		return items
	}

	jsonBlock := jsonStr[jsonStart : jsonEnd+1]

	var parsed ActionItemsJSON
	if err := json.Unmarshal([]byte(jsonBlock), &parsed); err != nil {
		return items
	}

	for _, item := range parsed.Internal {
		if item.Task != "" {
			items = append(items, ActionItem{
				Description: item.Task,
				Assignee:    item.Assignee,
				Type:        "internal",
				Priority:    normalizePriority(item.Priority),
				DueDate:     item.DueDate,
			})
		}
	}

	for _, item := range parsed.External {
		if item.Task != "" {
			items = append(items, ActionItem{
				Description: item.Task,
				Assignee:    item.Assignee,
				Type:        "external",
				Priority:    normalizePriority(item.Priority),
				DueDate:     item.DueDate,
			})
		}
	}

	return items
}

// normalizePriority returns a valid priority or "medium" default
func normalizePriority(priority string) string {
	switch strings.ToLower(strings.TrimSpace(priority)) {
	case "low", "medium", "high":
		return strings.ToLower(strings.TrimSpace(priority))
	default:
		return "medium"
	}
}

// ActionItemExtractor provides schema-based action item extraction using Gemini
type ActionItemExtractor struct {
	client *ai.RetryableGeminiClient
}

// NewActionItemExtractor creates a new extractor using Gemini
func NewActionItemExtractor(client *ai.RetryableGeminiClient) *ActionItemExtractor {
	return &ActionItemExtractor{client: client}
}

// ExtractFromSummary extracts action items from a summary using schema-enforced JSON
func (e *ActionItemExtractor) ExtractFromSummary(ctx context.Context, summary string) ([]ActionItem, error) {
	if e.client == nil {
		// Fallback to regex-based extraction
		return ExtractActionItemsFromSummary(summary), nil
	}

	systemPrompt := `You are an expert at extracting action items from meeting summaries.
Extract ALL action items mentioned in the summary and categorize them as:
- internal: Tasks for our team (Sales, CSM, Support, Engineering)
- external: Tasks for the customer or external parties

For each action item:
- task: The specific action to be taken
- assignee: The person's name if mentioned, or empty string if not specified
- priority: Infer priority based on urgency ("low", "medium", "high"). Use "high" for urgent items, explicit commitments, blockers, or time-sensitive requests. Use "low" for nice-to-haves, long-term considerations, or minor tasks. Default to "medium" if unclear.
- due_date: Extract or infer a relative timeframe as a duration string (e.g., "3 days", "1 week", "2 weeks", "1 month"). If a specific deadline is mentioned, convert to relative duration. If no deadline is mentioned, infer based on task complexity and urgency - most tasks fall in the 1-2 week range. Leave empty only if the task has no reasonable timeframe.

Be thorough - don't miss any action items. Include follow-ups, todos, and commitments.`

	messages := []ai.ChatMessage{
		{Role: "user", Content: summary},
	}

	result, err := e.client.ChatWithSchema(ctx, systemPrompt, messages, ai.ActionItemsSchema())
	if err != nil {
		// Fallback to regex extraction on error
		return ExtractActionItemsFromSummary(summary), nil
	}

	if result == nil || result.Response == "" {
		return ExtractActionItemsFromSummary(summary), nil
	}

	// Parse the structured response
	var parsed ActionItemsJSON
	if err := json.Unmarshal([]byte(result.Response), &parsed); err != nil {
		// Fallback to regex extraction on parse error
		return ExtractActionItemsFromSummary(summary), nil
	}

	var items []ActionItem
	for _, item := range parsed.Internal {
		if item.Task != "" {
			items = append(items, ActionItem{
				Description: item.Task,
				Assignee:    item.Assignee,
				Type:        "internal",
				Priority:    normalizePriority(item.Priority),
				DueDate:     item.DueDate,
			})
		}
	}

	for _, item := range parsed.External {
		if item.Task != "" {
			items = append(items, ActionItem{
				Description: item.Task,
				Assignee:    item.Assignee,
				Type:        "external",
				Priority:    normalizePriority(item.Priority),
				DueDate:     item.DueDate,
			})
		}
	}

	return items, nil
}
