package transcriptlogs

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ParseResponse parses the structured AI response.
func ParseResponse(raw string) (*Response, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("empty response")
	}

	jsonBlock, err := extractJSONObject(raw)
	if err != nil {
		return nil, err
	}

	var resp Response
	if err := json.Unmarshal([]byte(jsonBlock), &resp); err != nil {
		return nil, fmt.Errorf("unmarshaling response: %w", err)
	}

	return &resp, nil
}

func extractJSONObject(raw string) (string, error) {
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start == -1 || end == -1 || end <= start {
		return "", fmt.Errorf("response did not contain a JSON object")
	}
	return raw[start : end+1], nil
}
