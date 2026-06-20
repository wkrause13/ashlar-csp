// internal/seed/anonymizer.go
package seed

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
)

var firstNames = []string{
	"Alex", "Jordan", "Taylor", "Morgan", "Casey",
	"Riley", "Quinn", "Avery", "Cameron", "Drew",
	"Harper", "Sage", "Reese", "Parker", "Hayden",
	"Blake", "Emery", "Dakota", "Skyler", "Finley",
}

var lastNames = []string{
	"Smith", "Johnson", "Williams", "Brown", "Jones",
	"Garcia", "Miller", "Davis", "Rodriguez", "Martinez",
	"Hernandez", "Lopez", "Gonzalez", "Wilson", "Anderson",
	"Thomas", "Taylor", "Moore", "Jackson", "Martin",
}

var loremWords = []string{
	"lorem", "ipsum", "dolor", "sit", "amet", "consectetur",
	"adipiscing", "elit", "sed", "do", "eiusmod", "tempor",
	"incididunt", "ut", "labore", "et", "dolore", "magna",
	"aliqua", "enim", "ad", "minim", "veniam", "quis",
	"nostrud", "exercitation", "ullamco", "laboris", "nisi",
	"aliquip", "ex", "ea", "commodo", "consequat",
}

// Anonymizer provides deterministic anonymization using SHA256 hashing.
// Same input always produces the same fake output, preserving referential consistency.
type Anonymizer struct{}

func NewAnonymizer() *Anonymizer {
	return &Anonymizer{}
}

func (a *Anonymizer) hash(input string) uint64 {
	h := sha256.Sum256([]byte(input))
	return binary.BigEndian.Uint64(h[:8])
}

func (a *Anonymizer) Name(input string) string {
	if input == "" {
		return ""
	}
	h := a.hash(input)
	first := firstNames[h%uint64(len(firstNames))]
	last := lastNames[(h/uint64(len(firstNames)))%uint64(len(lastNames))]
	return first + " " + last
}

func (a *Anonymizer) Email(input string) string {
	if input == "" {
		return ""
	}
	h := a.hash(input)
	first := strings.ToLower(firstNames[h%uint64(len(firstNames))])
	last := strings.ToLower(lastNames[(h/uint64(len(firstNames)))%uint64(len(lastNames))])
	return fmt.Sprintf("%s.%s@example.com", first, last)
}

func (a *Anonymizer) Text(input string) string {
	if input == "" {
		return ""
	}
	wordCount := len(strings.Fields(input))
	if wordCount == 0 {
		wordCount = 5
	}
	words := make([]string, wordCount)
	h := a.hash(input)
	for i := range words {
		words[i] = loremWords[(h+uint64(i))%uint64(len(loremWords))]
	}
	if len(words) > 0 && len(words[0]) > 0 {
		words[0] = strings.ToUpper(words[0][:1]) + words[0][1:]
	}
	return strings.Join(words, " ")
}
