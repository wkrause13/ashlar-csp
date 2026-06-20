package transcriptlogs

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	timestampedSpeakerLine = regexp.MustCompile(`^\s*\[?(?P<start>\d{1,2}:\d{2}(?::\d{2}(?:\.\d+)?)?)(?:\s*[-–—]\s*(?P<end>\d{1,2}:\d{2}(?::\d{2}(?:\.\d+)?)?))?\]?\s*(?P<speaker>[^:]+?):\s*(?P<text>.+?)\s*$`)
	speakerLine            = regexp.MustCompile(`^\s*(?P<speaker>[^:\[\]]{1,120}):\s*(?P<text>.+?)\s*$`)
)

// ParseTranscript normalizes a raw plain-text transcript into Gong-compatible
// segments.
func ParseTranscript(raw string) []TranscriptSegment {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")

	var segments []TranscriptSegment
	var paragraph []string

	flushParagraph := func() {
		text := strings.TrimSpace(strings.Join(paragraph, "\n"))
		paragraph = paragraph[:0]
		if text == "" {
			return
		}
		segments = append(segments, TranscriptSegment{
			SpeakerID: fallbackSpeakerLabel(len(segments) + 1),
			Sentences: []TranscriptSentence{{Text: text}},
		})
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flushParagraph()
			continue
		}

		if start, end, speaker, text, ok := parseSpeakerTurn(trimmed); ok {
			flushParagraph()
			segments = append(segments, TranscriptSegment{
				SpeakerID: speaker,
				Sentences: []TranscriptSentence{{
					Start: start,
					End:   end,
					Text:  text,
				}},
			})
			continue
		}

		paragraph = append(paragraph, trimmed)
	}

	flushParagraph()

	return segments
}

func parseSpeakerTurn(line string) (start, end *float64, speaker, text string, ok bool) {
	if matches := timestampedSpeakerLine.FindStringSubmatch(line); len(matches) == 5 {
		startValue, err := parseTimestamp(matches[1])
		if err != nil {
			goto speakerOnly
		}
		start = &startValue
		if matches[2] != "" {
			endValue, err := parseTimestamp(matches[2])
			if err == nil {
				end = &endValue
			}
		}
		speaker = strings.TrimSpace(matches[3])
		text = strings.TrimSpace(matches[4])
		if speaker != "" && text != "" {
			return start, end, speaker, text, true
		}
	}

speakerOnly:
	if matches := speakerLine.FindStringSubmatch(line); len(matches) == 3 {
		speaker = strings.TrimSpace(matches[1])
		text = strings.TrimSpace(matches[2])
		if speaker != "" && text != "" {
			return nil, nil, speaker, text, true
		}
	}

	return nil, nil, "", "", false
}

func parseTimestamp(raw string) (float64, error) {
	parts := strings.Split(raw, ":")
	switch len(parts) {
	case 2:
		minutes, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, err
		}
		seconds, err := strconv.ParseFloat(parts[1], 64)
		if err != nil {
			return 0, err
		}
		return float64(minutes)*60 + seconds, nil
	case 3:
		hours, err := strconv.Atoi(parts[0])
		if err != nil {
			return 0, err
		}
		minutes, err := strconv.Atoi(parts[1])
		if err != nil {
			return 0, err
		}
		seconds, err := strconv.ParseFloat(parts[2], 64)
		if err != nil {
			return 0, err
		}
		return float64(hours)*3600 + float64(minutes)*60 + seconds, nil
	default:
		return 0, strconv.ErrSyntax
	}
}

func fallbackSpeakerLabel(index int) string {
	return "Unknown " + strconv.Itoa(index)
}
