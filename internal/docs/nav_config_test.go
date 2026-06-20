package docs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadNavConfig_ValidFile(t *testing.T) {
	// Create temp directory and nav.yaml
	tmpDir := t.TempDir()
	navPath := filepath.Join(tmpDir, "nav.yaml")

	navContent := `onboarding:
  - getting-started
  - dashboard-overview

features:
  - activity-timeline
  - sentiment-analysis
  - risk-scoring

admin:
  - field-mappings
  - user-management
`
	err := os.WriteFile(navPath, []byte(navContent), 0644)
	if err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	config, err := LoadNavConfig(navPath)
	if err != nil {
		t.Fatalf("LoadNavConfig failed: %v", err)
	}

	if config == nil {
		t.Fatal("expected non-nil config")
		return
	}

	// Verify onboarding
	if len(config.Onboarding) != 2 {
		t.Errorf("expected 2 onboarding items, got %d", len(config.Onboarding))
	}
	if config.Onboarding[0] != "getting-started" {
		t.Errorf("expected first onboarding item to be 'getting-started', got %s", config.Onboarding[0])
	}

	// Verify features
	if len(config.Features) != 3 {
		t.Errorf("expected 3 features items, got %d", len(config.Features))
	}

	// Verify admin
	if len(config.Admin) != 2 {
		t.Errorf("expected 2 admin items, got %d", len(config.Admin))
	}
}

func TestLoadNavConfig_MissingFile(t *testing.T) {
	config, err := LoadNavConfig("/nonexistent/path/nav.yaml")

	// Should return nil config and nil error for missing file (graceful fallback)
	if err != nil {
		t.Errorf("expected nil error for missing file, got: %v", err)
	}
	if config != nil {
		t.Error("expected nil config for missing file")
	}
}

func TestLoadNavConfig_EmptyFile(t *testing.T) {
	tmpDir := t.TempDir()
	navPath := filepath.Join(tmpDir, "nav.yaml")

	err := os.WriteFile(navPath, []byte(""), 0644)
	if err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	config, err := LoadNavConfig(navPath)
	if err != nil {
		t.Fatalf("LoadNavConfig failed: %v", err)
	}

	// Empty file should return empty config (not nil)
	if config == nil {
		t.Fatal("expected non-nil config for empty file")
		return
	}
	if len(config.Onboarding) != 0 || len(config.Features) != 0 || len(config.Admin) != 0 {
		t.Error("expected all categories to be empty")
	}
}

func TestLoadNavConfig_InvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	navPath := filepath.Join(tmpDir, "nav.yaml")

	// Invalid YAML syntax
	err := os.WriteFile(navPath, []byte("not: valid: yaml: ["), 0644)
	if err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	_, err = LoadNavConfig(navPath)
	if err == nil {
		t.Error("expected error for invalid YAML")
	}
}

func TestLoadNavConfig_PartialCategories(t *testing.T) {
	tmpDir := t.TempDir()
	navPath := filepath.Join(tmpDir, "nav.yaml")

	// Only onboarding category
	navContent := `onboarding:
  - getting-started
`
	err := os.WriteFile(navPath, []byte(navContent), 0644)
	if err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	config, err := LoadNavConfig(navPath)
	if err != nil {
		t.Fatalf("LoadNavConfig failed: %v", err)
	}

	if len(config.Onboarding) != 1 {
		t.Errorf("expected 1 onboarding item, got %d", len(config.Onboarding))
	}
	if len(config.Features) != 0 {
		t.Errorf("expected 0 features items, got %d", len(config.Features))
	}
	if len(config.Admin) != 0 {
		t.Errorf("expected 0 admin items, got %d", len(config.Admin))
	}
}

func TestBuildNavigation_WithNavConfig(t *testing.T) {
	config := &NavConfig{
		Onboarding: []string{"getting-started", "dashboard-overview"},
		Features:   []string{"activity-timeline", "sentiment-analysis"},
		Admin:      []string{"field-mappings"},
	}

	articles := []NavArticle{
		{Slug: "dashboard-overview", Title: "Dashboard Overview", Category: "onboarding", Order: 10, Description: "Dashboard desc"},
		{Slug: "getting-started", Title: "Getting Started", Category: "onboarding", Order: 1, Description: "Getting started desc"},
		{Slug: "field-mappings", Title: "Field Mappings", Category: "admin", Order: 1, Description: "Field mappings desc"},
		{Slug: "sentiment-analysis", Title: "Sentiment Analysis", Category: "features", Order: 2, Description: "Sentiment desc"},
		{Slug: "activity-timeline", Title: "Activity Timeline", Category: "features", Order: 1, Description: "Activity desc"},
		{Slug: "unknown-article", Title: "Unknown", Category: "features", Order: 99, Description: "Not in nav.yaml"},
	}

	result := BuildNavigation(config, articles)

	// Should have 3 categories
	if len(result.Onboarding) != 2 {
		t.Errorf("expected 2 onboarding items, got %d", len(result.Onboarding))
	}
	if len(result.Features) != 3 { // 2 from nav.yaml + 1 unknown (added at end)
		t.Errorf("expected 3 features items, got %d", len(result.Features))
	}
	if len(result.Admin) != 1 {
		t.Errorf("expected 1 admin item, got %d", len(result.Admin))
	}

	// Verify order from nav.yaml is respected
	if result.Onboarding[0].Slug != "getting-started" {
		t.Errorf("expected first onboarding to be 'getting-started', got %s", result.Onboarding[0].Slug)
	}
	if result.Onboarding[1].Slug != "dashboard-overview" {
		t.Errorf("expected second onboarding to be 'dashboard-overview', got %s", result.Onboarding[1].Slug)
	}

	// Unknown article should be added at the end of its category
	if result.Features[2].Slug != "unknown-article" {
		t.Errorf("expected unknown article at end of features, got %s", result.Features[2].Slug)
	}
}

func TestBuildNavigation_WithoutNavConfig(t *testing.T) {
	// nil config means fallback to nav_order
	articles := []NavArticle{
		{Slug: "dashboard-overview", Title: "Dashboard Overview", Category: "onboarding", Order: 10, Description: "Dashboard desc"},
		{Slug: "getting-started", Title: "Getting Started", Category: "onboarding", Order: 1, Description: "Getting started desc"},
		{Slug: "activity-timeline", Title: "Activity Timeline", Category: "features", Order: 1, Description: "Activity desc"},
	}

	result := BuildNavigation(nil, articles)

	// Should sort by nav_order within each category
	if len(result.Onboarding) != 2 {
		t.Errorf("expected 2 onboarding items, got %d", len(result.Onboarding))
	}

	// getting-started (order 1) should come before dashboard-overview (order 10)
	if result.Onboarding[0].Slug != "getting-started" {
		t.Errorf("expected first onboarding to be 'getting-started', got %s", result.Onboarding[0].Slug)
	}
	if result.Onboarding[1].Slug != "dashboard-overview" {
		t.Errorf("expected second onboarding to be 'dashboard-overview', got %s", result.Onboarding[1].Slug)
	}
}

func TestBuildNavigation_EmptyArticles(t *testing.T) {
	config := &NavConfig{
		Onboarding: []string{"getting-started"},
	}

	result := BuildNavigation(config, []NavArticle{})

	// All categories should be empty
	if len(result.Onboarding) != 0 {
		t.Errorf("expected 0 onboarding items, got %d", len(result.Onboarding))
	}
	if len(result.Features) != 0 {
		t.Errorf("expected 0 features items, got %d", len(result.Features))
	}
	if len(result.Admin) != 0 {
		t.Errorf("expected 0 admin items, got %d", len(result.Admin))
	}
}
