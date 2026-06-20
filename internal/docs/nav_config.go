package docs

import (
	"fmt"
	"os"
	"sort"

	"gopkg.in/yaml.v3"
)

// NavConfig represents the navigation configuration from nav.yaml
type NavConfig struct {
	Onboarding []string `yaml:"onboarding"`
	Features   []string `yaml:"features"`
	Admin      []string `yaml:"admin"`
}

// NavArticle represents an article in the navigation
type NavArticle struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	Order       int    `json:"order"`
	Description string `json:"description"`
}

// NavResponse represents the navigation API response grouped by category
type NavResponse struct {
	Onboarding []NavArticle `json:"onboarding"`
	Features   []NavArticle `json:"features"`
	Admin      []NavArticle `json:"admin"`
}

// LoadNavConfig reads and parses nav.yaml from the given path.
// Returns nil, nil if the file doesn't exist (graceful fallback).
// Returns error only for parse failures.
func LoadNavConfig(path string) (*NavConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// File doesn't exist - return nil config for fallback
			return nil, nil
		}
		return nil, fmt.Errorf("reading nav config: %w", err)
	}

	// Empty file returns empty config
	if len(data) == 0 {
		return &NavConfig{}, nil
	}

	var config NavConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parsing nav config: %w", err)
	}

	return &config, nil
}

// BuildNavigation orders articles according to nav.yaml or falls back to nav_order.
// If config is nil, articles are sorted by their Order field (nav_order from frontmatter).
// If config is provided, articles are ordered according to nav.yaml, with any
// unlisted articles appended at the end sorted by nav_order.
func BuildNavigation(config *NavConfig, articles []NavArticle) NavResponse {
	response := NavResponse{
		Onboarding: []NavArticle{},
		Features:   []NavArticle{},
		Admin:      []NavArticle{},
	}

	if len(articles) == 0 {
		return response
	}

	// Group articles by category
	byCategory := make(map[string][]NavArticle)
	for _, article := range articles {
		byCategory[article.Category] = append(byCategory[article.Category], article)
	}

	if config == nil {
		// No nav.yaml - sort by nav_order
		response.Onboarding = sortByOrder(byCategory["onboarding"])
		response.Features = sortByOrder(byCategory["features"])
		response.Admin = sortByOrder(byCategory["admin"])
		return response
	}

	// Use nav.yaml ordering
	response.Onboarding = orderByConfig(config.Onboarding, byCategory["onboarding"])
	response.Features = orderByConfig(config.Features, byCategory["features"])
	response.Admin = orderByConfig(config.Admin, byCategory["admin"])

	return response
}

// sortByOrder sorts articles by their Order field (nav_order)
func sortByOrder(articles []NavArticle) []NavArticle {
	if articles == nil {
		return []NavArticle{}
	}

	result := make([]NavArticle, len(articles))
	copy(result, articles)

	sort.Slice(result, func(i, j int) bool {
		return result[i].Order < result[j].Order
	})

	return result
}

// orderByConfig orders articles according to the slugs in configOrder.
// Articles not in configOrder are appended at the end, sorted by nav_order.
func orderByConfig(configOrder []string, articles []NavArticle) []NavArticle {
	if articles == nil {
		return []NavArticle{}
	}

	// Create a map for quick lookup
	articleMap := make(map[string]NavArticle)
	for _, a := range articles {
		articleMap[a.Slug] = a
	}

	// Track which articles are in configOrder
	inConfig := make(map[string]bool)
	for _, slug := range configOrder {
		inConfig[slug] = true
	}

	// Build result: first add articles in config order
	result := make([]NavArticle, 0, len(articles))
	for _, slug := range configOrder {
		if article, ok := articleMap[slug]; ok {
			result = append(result, article)
		}
	}

	// Collect articles not in config
	var remaining []NavArticle
	for _, article := range articles {
		if !inConfig[article.Slug] {
			remaining = append(remaining, article)
		}
	}

	// Sort remaining by nav_order and append
	sort.Slice(remaining, func(i, j int) bool {
		return remaining[i].Order < remaining[j].Order
	})
	result = append(result, remaining...)

	return result
}
