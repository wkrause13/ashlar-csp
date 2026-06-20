package interactions

import (
	"encoding/json"
	"fmt"
	"strings"
)

type activityLogTranscriptActionItem struct {
	Description string `json:"description"`
	Assignee    string `json:"assignee"`
	Priority    string `json:"priority"`
	DueDate     string `json:"dueDate"`
}

type activityLogTranscriptOutlineItem struct {
	Section   string   `json:"section"`
	StartTime *float64 `json:"startTime"`
	Duration  *float64 `json:"duration"`
}

// BuildActivityLogTranscriptInteractionData converts transcript artifacts into
// Gong-style summary/transcript chunks and a transcript-aware preview.
func BuildActivityLogTranscriptInteractionData(
	parsedTranscriptJSON []byte,
	shortSummary string,
	detailedSummary string,
	highlightsJSON []byte,
	actionItemsJSON []byte,
	callOutlineJSON []byte,
) ([]ChunkData, string, error) {
	var transcript []TranscriptSegment
	if len(parsedTranscriptJSON) > 0 {
		if err := json.Unmarshal(parsedTranscriptJSON, &transcript); err != nil {
			return nil, "", fmt.Errorf("parsing transcript artifacts: %w", err)
		}
	}

	summaryContent := buildActivityLogTranscriptSummary(
		shortSummary,
		detailedSummary,
		highlightsJSON,
		actionItemsJSON,
		callOutlineJSON,
	)

	chunks := BuildTranscriptChunks(summaryContent, transcript, nil, func(seg TranscriptSegment) TranscriptSegment {
		return seg
	})

	preview := ExtractPreview(shortSummary)
	if preview == "" {
		preview = ExtractPreview(summaryContent)
	}
	if preview == "" && len(chunks) > 0 {
		preview = ExtractPreview(chunks[0].Content)
	}

	return chunks, preview, nil
}

func buildActivityLogTranscriptSummary(
	shortSummary string,
	detailedSummary string,
	highlightsJSON []byte,
	actionItemsJSON []byte,
	callOutlineJSON []byte,
) string {
	var parts []string

	shortSummary = strings.TrimSpace(shortSummary)
	if shortSummary != "" {
		parts = append(parts, shortSummary)
	}

	if highlights := formatTranscriptHighlights(highlightsJSON); highlights != "" {
		parts = append(parts, highlights)
	}

	if actionItems := formatTranscriptActionItems(actionItemsJSON); actionItems != "" {
		parts = append(parts, actionItems)
	}

	if outline := formatTranscriptCallOutline(callOutlineJSON); outline != "" {
		parts = append(parts, outline)
	}

	detailedSummary = strings.TrimSpace(detailedSummary)
	if detailedSummary != "" {
		parts = append(parts, "Detailed Summary:\n"+detailedSummary)
	}

	return strings.Join(parts, "\n\n")
}

func formatTranscriptHighlights(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}

	var highlights []string
	if err := json.Unmarshal(raw, &highlights); err != nil || len(highlights) == 0 {
		return ""
	}

	var lines []string
	for _, highlight := range highlights {
		highlight = strings.TrimSpace(highlight)
		if highlight == "" {
			continue
		}
		lines = append(lines, "- "+highlight)
	}
	if len(lines) == 0 {
		return ""
	}

	return "Highlights:\n" + strings.Join(lines, "\n")
}

func formatTranscriptActionItems(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}

	var items []activityLogTranscriptActionItem
	if err := json.Unmarshal(raw, &items); err != nil || len(items) == 0 {
		return ""
	}

	var lines []string
	for _, item := range items {
		description := strings.TrimSpace(item.Description)
		if description == "" {
			continue
		}

		var extras []string
		if assignee := strings.TrimSpace(item.Assignee); assignee != "" {
			extras = append(extras, "assignee: "+assignee)
		}
		if priority := strings.TrimSpace(item.Priority); priority != "" {
			extras = append(extras, "priority: "+priority)
		}
		if dueDate := strings.TrimSpace(item.DueDate); dueDate != "" {
			extras = append(extras, "due: "+dueDate)
		}

		line := "- " + description
		if len(extras) > 0 {
			line += " (" + strings.Join(extras, ", ") + ")"
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}

	return "Action Items:\n" + strings.Join(lines, "\n")
}

func formatTranscriptCallOutline(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}

	var outline []activityLogTranscriptOutlineItem
	if err := json.Unmarshal(raw, &outline); err != nil || len(outline) == 0 {
		return ""
	}

	var lines []string
	for _, item := range outline {
		section := strings.TrimSpace(item.Section)
		if section == "" {
			continue
		}

		line := "- " + section
		var extras []string
		if item.StartTime != nil {
			extras = append(extras, "start: "+formatOutlineSeconds(*item.StartTime))
		}
		if item.Duration != nil {
			extras = append(extras, "duration: "+formatOutlineSeconds(*item.Duration))
		}
		if len(extras) > 0 {
			line += " (" + strings.Join(extras, ", ") + ")"
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}

	return "Call Outline:\n" + strings.Join(lines, "\n")
}

func formatOutlineSeconds(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	total := int(seconds)
	minutes := total / 60
	remaining := total % 60
	return fmt.Sprintf("%02d:%02d", minutes, remaining)
}
