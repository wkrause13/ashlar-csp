# Code Exploration Agent Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add code exploration tools to the reproduction MCP server and create two new agent configurations (code explorer + investigation agent) that enable ticket-driven source code navigation.

**Architecture:** Four new MCP tools (`search_code`, `read_code_file`, `list_code_directory`, `find_definition`) are added to the existing reproduction server. A repo config maps product names to git repo paths and tag patterns. Tools use git plumbing commands (`git grep`, `git show`, `git ls-tree`) against tag refs — no checkouts or dependencies needed. Two new agents (code explorer, investigation) are configured as Kagent declarative agents.

**Tech Stack:** Go 1.25+, MCP SDK (`github.com/modelcontextprotocol/go-sdk/mcp`), `os/exec` for git commands, YAML config parsing

---

### Task 1: Repo Config — Types and Loader

**Files:**
- Create: `internal/reproduction/repo_config.go`
- Test: `internal/reproduction/repo_config_test.go`

**Step 1: Write the failing test**

```go
// internal/reproduction/repo_config_test.go
package reproduction

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRepoConfig(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "repos.yaml")
	err := os.WriteFile(configPath, []byte(`repos:
  gloo-mesh:
    path: /repos/gloo-mesh
    tag_pattern: "v{version}.*"
    languages:
      - go
      - yaml
  kgateway:
    path: /repos/kgateway
    tag_pattern: "v{version}.*"
    languages:
      - go
      - rust
      - yaml
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	config, err := LoadRepoConfig(configPath)
	if err != nil {
		t.Fatalf("LoadRepoConfig() error: %v", err)
	}
	if len(config.Repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(config.Repos))
	}

	gm, ok := config.Repos["gloo-mesh"]
	if !ok {
		t.Fatal("missing gloo-mesh repo")
	}
	if gm.Path != "/repos/gloo-mesh" {
		t.Errorf("path = %q, want %q", gm.Path, "/repos/gloo-mesh")
	}
	if gm.TagPattern != "v{version}.*" {
		t.Errorf("tag_pattern = %q, want %q", gm.TagPattern, "v{version}.*")
	}
	if len(gm.Languages) != 2 {
		t.Errorf("expected 2 languages, got %d", len(gm.Languages))
	}
}

func TestLoadRepoConfig_FileNotFound(t *testing.T) {
	_, err := LoadRepoConfig("/nonexistent/repos.yaml")
	if err == nil {
		t.Fatal("LoadRepoConfig() should fail with nonexistent file")
	}
}

func TestLoadRepoConfig_InvalidYAML(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "repos.yaml")
	os.WriteFile(configPath, []byte(`not: valid: yaml: [[[`), 0o644)

	_, err := LoadRepoConfig(configPath)
	if err == nil {
		t.Fatal("LoadRepoConfig() should fail with invalid YAML")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/reproduction/ -run TestLoadRepoConfig -v`
Expected: FAIL — `LoadRepoConfig` undefined

**Step 3: Write minimal implementation**

```go
// internal/reproduction/repo_config.go
package reproduction

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// RepoEntry defines a single product repository configuration.
type RepoEntry struct {
	Path       string   `yaml:"path"`
	TagPattern string   `yaml:"tag_pattern"`
	Languages  []string `yaml:"languages,omitempty"`
}

// RepoConfig maps product names to their repository configurations.
type RepoConfig struct {
	Repos map[string]RepoEntry `yaml:"repos"`
}

// LoadRepoConfig loads repo configuration from a YAML file.
func LoadRepoConfig(path string) (*RepoConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading repo config: %w", err)
	}

	var config RepoConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parsing repo config: %w", err)
	}

	return &config, nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/reproduction/ -run TestLoadRepoConfig -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/reproduction/repo_config.go internal/reproduction/repo_config_test.go
git commit -m "feat(reproduction): add repo config types and YAML loader"
```

---

### Task 2: Tag Resolution — Resolve Version to Git Tag

**Files:**
- Modify: `internal/reproduction/repo_config.go`
- Test: `internal/reproduction/repo_config_test.go`

This task adds the ability to resolve a product version (e.g., "2.10") to the best matching git tag (e.g., "v2.10.4") using `git tag --list` and semver sorting.

**Step 1: Write the failing test**

Add to `repo_config_test.go`:

```go
func TestResolveTag(t *testing.T) {
	// Create a temporary git repo with tags
	dir := t.TempDir()
	repoDir := filepath.Join(dir, "test-repo")
	os.MkdirAll(repoDir, 0o755)

	// Initialize git repo and create tags
	runGit(t, repoDir, "init")
	runGit(t, repoDir, "commit", "--allow-empty", "-m", "init")
	runGit(t, repoDir, "tag", "v2.10.0")
	runGit(t, repoDir, "tag", "v2.10.1")
	runGit(t, repoDir, "tag", "v2.10.4")
	runGit(t, repoDir, "tag", "v2.9.3")
	runGit(t, repoDir, "tag", "v2.11.0")

	config := &RepoConfig{
		Repos: map[string]RepoEntry{
			"test-product": {
				Path:       repoDir,
				TagPattern: "v{version}.*",
			},
		},
	}

	tests := []struct {
		name    string
		product string
		version string
		want    string
		wantErr bool
	}{
		{"latest patch", "test-product", "2.10", "v2.10.4", false},
		{"single match", "test-product", "2.11", "v2.11.0", false},
		{"older version", "test-product", "2.9", "v2.9.3", false},
		{"no match", "test-product", "3.0", "", true},
		{"unknown product", "unknown", "2.10", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tag, err := config.ResolveTag(tt.product, tt.version)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ResolveTag() should fail, got tag %q", tag)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveTag() error: %v", err)
			}
			if tag != tt.want {
				t.Errorf("tag = %q, want %q", tag, tt.want)
			}
		})
	}
}

// runGit runs a git command in the given directory.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@test.com",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@test.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}
```

Add `"os/exec"` to the test file imports.

**Step 2: Run test to verify it fails**

Run: `go test ./internal/reproduction/ -run TestResolveTag -v`
Expected: FAIL — `ResolveTag` undefined

**Step 3: Write minimal implementation**

Add to `repo_config.go`:

```go
import (
	"os/exec"
	"sort"
	"strings"
)

// ResolveTag resolves a product version (e.g., "2.10") to the latest matching
// git tag (e.g., "v2.10.4") by listing tags matching the pattern and picking
// the lexicographically last one (which works for semver patch versions).
func (c *RepoConfig) ResolveTag(product, version string) (string, error) {
	repo, ok := c.Repos[product]
	if !ok {
		return "", fmt.Errorf("unknown product %q", product)
	}

	// Build glob pattern: "v{version}.*" with version substituted → "v2.10.*"
	pattern := strings.ReplaceAll(repo.TagPattern, "{version}", version)

	cmd := exec.Command("git", "tag", "--list", pattern)
	cmd.Dir = repo.Path
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("listing tags for %s: %w", product, err)
	}

	tags := strings.Fields(strings.TrimSpace(string(out)))
	if len(tags) == 0 {
		return "", fmt.Errorf("no tags matching %q for %s version %s", pattern, product, version)
	}

	// Sort and take the last (highest patch version)
	sort.Strings(tags)
	return tags[len(tags)-1], nil
}

// ResolveTagOrLatest resolves to a specific tag, or if version is empty,
// returns the latest tag in the repo.
func (c *RepoConfig) ResolveTagOrLatest(product, version string) (string, error) {
	if version != "" {
		return c.ResolveTag(product, version)
	}

	repo, ok := c.Repos[product]
	if !ok {
		return "", fmt.Errorf("unknown product %q", product)
	}

	cmd := exec.Command("git", "describe", "--tags", "--abbrev=0")
	cmd.Dir = repo.Path
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("getting latest tag for %s: %w", product, err)
	}

	return strings.TrimSpace(string(out)), nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/reproduction/ -run TestResolveTag -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/reproduction/repo_config.go internal/reproduction/repo_config_test.go
git commit -m "feat(reproduction): add version-to-tag resolution using git tags"
```

---

### Task 3: Code Explorer — `search_code` Tool Handler

**Files:**
- Create: `internal/reproduction/code_explorer.go`
- Test: `internal/reproduction/code_explorer_test.go`

**Step 1: Write the failing test**

```go
// internal/reproduction/code_explorer_test.go
package reproduction

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// setupTestRepo creates a git repo with tagged Go and Rust files for testing.
func setupTestRepo(t *testing.T) (string, *RepoConfig) {
	t.Helper()
	dir := t.TempDir()
	repoDir := filepath.Join(dir, "test-repo")
	os.MkdirAll(filepath.Join(repoDir, "pkg", "certs"), 0o755)

	// Init repo
	runGit(t, repoDir, "init")

	// Create Go files
	os.WriteFile(filepath.Join(repoDir, "pkg", "certs", "reconciler.go"), []byte(`package certs

import "fmt"

// reconcileCACert checks the CA certificate secret for required fields.
func reconcileCACert(secretName string) error {
	// Check for tls.key field
	return fmt.Errorf("reconcile CA cert: secret %s missing required field tls.key", secretName)
}
`), 0o644)

	os.WriteFile(filepath.Join(repoDir, "pkg", "certs", "controller.go"), []byte(`package certs

// Controller manages certificate rotation.
type Controller struct {
	namespace string
}

func NewController(ns string) *Controller {
	return &Controller{namespace: ns}
}

func (c *Controller) Reconcile() error {
	return reconcileCACert(c.namespace + "/relay-tls")
}
`), 0o644)

	// Stage, commit, tag
	runGit(t, repoDir, "add", ".")
	runGit(t, repoDir, "commit", "-m", "initial")
	runGit(t, repoDir, "tag", "v2.10.0")

	config := &RepoConfig{
		Repos: map[string]RepoEntry{
			"test-product": {
				Path:       repoDir,
				TagPattern: "v{version}.*",
				Languages:  []string{"go"},
			},
		},
	}

	return repoDir, config
}

func TestSearchCode(t *testing.T) {
	_, config := setupTestRepo(t)

	explorer := NewCodeExplorer(config, newTestLogger())

	input := &SearchCodeInput{
		Product:    "test-product",
		Version:    "2.10",
		Pattern:    "missing required field",
		MaxResults: 10,
	}

	out, err := explorer.SearchCode(input)
	if err != nil {
		t.Fatalf("SearchCode() error: %v", err)
	}
	if len(out.Matches) == 0 {
		t.Fatal("expected at least one match")
	}
	if out.Matches[0].File != "pkg/certs/reconciler.go" {
		t.Errorf("file = %q, want %q", out.Matches[0].File, "pkg/certs/reconciler.go")
	}
}

func TestSearchCode_WithGlob(t *testing.T) {
	_, config := setupTestRepo(t)

	explorer := NewCodeExplorer(config, newTestLogger())

	input := &SearchCodeInput{
		Product:    "test-product",
		Version:    "2.10",
		Pattern:    "Controller",
		Glob:       "*.go",
		MaxResults: 10,
	}

	out, err := explorer.SearchCode(input)
	if err != nil {
		t.Fatalf("SearchCode() error: %v", err)
	}
	if len(out.Matches) == 0 {
		t.Fatal("expected at least one match")
	}
}

func TestSearchCode_UnknownProduct(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &SearchCodeInput{
		Product: "nonexistent",
		Version: "2.10",
		Pattern: "test",
	}

	_, err := explorer.SearchCode(input)
	if err == nil {
		t.Fatal("SearchCode() should fail with unknown product")
	}
}

func TestSearchCode_NoMatches(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &SearchCodeInput{
		Product:    "test-product",
		Version:    "2.10",
		Pattern:    "this string does not exist anywhere",
		MaxResults: 10,
	}

	out, err := explorer.SearchCode(input)
	if err != nil {
		t.Fatalf("SearchCode() error: %v", err)
	}
	if len(out.Matches) != 0 {
		t.Errorf("expected 0 matches, got %d", len(out.Matches))
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/reproduction/ -run TestSearchCode -v`
Expected: FAIL — types and functions undefined

**Step 3: Write minimal implementation**

```go
// internal/reproduction/code_explorer.go
package reproduction

import (
	"fmt"
	"log/slog"
	"os/exec"
	"strconv"
	"strings"
)

// CodeExplorer provides source code navigation across product repositories.
type CodeExplorer struct {
	config *RepoConfig
	logger *slog.Logger
}

// NewCodeExplorer creates a new CodeExplorer with the given repo config.
func NewCodeExplorer(config *RepoConfig, logger *slog.Logger) *CodeExplorer {
	return &CodeExplorer{config: config, logger: logger}
}

// SearchCodeInput is the input for the search_code tool.
type SearchCodeInput struct {
	Product    string `json:"product"`
	Version    string `json:"version,omitempty"`
	Pattern    string `json:"pattern"`
	Glob       string `json:"glob,omitempty"`
	MaxResults int    `json:"max_results,omitempty"`
}

// CodeMatch represents a single search result.
type CodeMatch struct {
	File          string `json:"file"`
	LineNumber    int    `json:"line_number"`
	LineContent   string `json:"line_content"`
	ContextBefore string `json:"context_before,omitempty"`
	ContextAfter  string `json:"context_after,omitempty"`
}

// SearchCodeOutput is the output for the search_code tool.
type SearchCodeOutput struct {
	Matches []CodeMatch `json:"matches"`
	Tag     string      `json:"tag"`
}

// SearchCode searches for a pattern across a product's repository at a version.
func (e *CodeExplorer) SearchCode(input *SearchCodeInput) (*SearchCodeOutput, error) {
	if input.Product == "" {
		return nil, fmt.Errorf("product is required")
	}
	if input.Pattern == "" {
		return nil, fmt.Errorf("pattern is required")
	}

	tag, err := e.config.ResolveTagOrLatest(input.Product, input.Version)
	if err != nil {
		return nil, err
	}

	repo := e.config.Repos[input.Product]
	maxResults := input.MaxResults
	if maxResults <= 0 {
		maxResults = 20
	}

	// Build git grep command
	args := []string{"grep", "-n", "--no-color", "-E", input.Pattern, tag}
	if input.Glob != "" {
		args = append(args, "--", input.Glob)
	}

	cmd := exec.Command("git", args...)
	cmd.Dir = repo.Path
	out, err := cmd.Output()
	if err != nil {
		// git grep exits 1 when no matches found — that's not an error
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return &SearchCodeOutput{Matches: []CodeMatch{}, Tag: tag}, nil
		}
		// Try fixed-string fallback if regex fails
		args[4] = "-F"
		cmd = exec.Command("git", args...)
		cmd.Dir = repo.Path
		out, err = cmd.Output()
		if err != nil {
			if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
				return &SearchCodeOutput{Matches: []CodeMatch{}, Tag: tag}, nil
			}
			return nil, fmt.Errorf("git grep failed: %w", err)
		}
	}

	matches := parseGitGrepOutput(string(out), tag, maxResults)

	return &SearchCodeOutput{Matches: matches, Tag: tag}, nil
}

// parseGitGrepOutput parses git grep -n output.
// Format: "tag:path/to/file:linenum:content"
func parseGitGrepOutput(output, tag string, maxResults int) []CodeMatch {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	var matches []CodeMatch

	prefix := tag + ":"
	for _, line := range lines {
		if len(matches) >= maxResults {
			break
		}
		if line == "" {
			continue
		}

		// Strip tag prefix
		line = strings.TrimPrefix(line, prefix)

		// Split into file:linenum:content
		parts := strings.SplitN(line, ":", 3)
		if len(parts) < 3 {
			continue
		}

		lineNum, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}

		matches = append(matches, CodeMatch{
			File:        parts[0],
			LineNumber:  lineNum,
			LineContent: parts[2],
		})
	}

	return matches
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/reproduction/ -run TestSearchCode -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/reproduction/code_explorer.go internal/reproduction/code_explorer_test.go
git commit -m "feat(reproduction): add search_code tool handler with git grep"
```

---

### Task 4: Code Explorer — `read_code_file` Tool Handler

**Files:**
- Modify: `internal/reproduction/code_explorer.go`
- Test: `internal/reproduction/code_explorer_test.go`

**Step 1: Write the failing test**

Add to `code_explorer_test.go`:

```go
func TestReadCodeFile(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &ReadCodeFileInput{
		Product: "test-product",
		Version: "2.10",
		Path:    "pkg/certs/reconciler.go",
	}

	out, err := explorer.ReadCodeFile(input)
	if err != nil {
		t.Fatalf("ReadCodeFile() error: %v", err)
	}
	if out.TotalLines == 0 {
		t.Error("total_lines should not be 0")
	}
	if !strings.Contains(out.Content, "reconcileCACert") {
		t.Error("content should contain reconcileCACert")
	}
}

func TestReadCodeFile_LineRange(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &ReadCodeFileInput{
		Product:   "test-product",
		Version:   "2.10",
		Path:      "pkg/certs/reconciler.go",
		StartLine: 6,
		EndLine:   8,
	}

	out, err := explorer.ReadCodeFile(input)
	if err != nil {
		t.Fatalf("ReadCodeFile() error: %v", err)
	}
	// Should only contain lines 6-8
	lines := strings.Split(strings.TrimRight(out.Content, "\n"), "\n")
	if len(lines) != 3 {
		t.Errorf("expected 3 lines, got %d: %v", len(lines), lines)
	}
}

func TestReadCodeFile_NotFound(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &ReadCodeFileInput{
		Product: "test-product",
		Version: "2.10",
		Path:    "nonexistent.go",
	}

	_, err := explorer.ReadCodeFile(input)
	if err == nil {
		t.Fatal("ReadCodeFile() should fail with nonexistent file")
	}
}
```

Add `"strings"` to test file imports if not already present.

**Step 2: Run test to verify it fails**

Run: `go test ./internal/reproduction/ -run TestReadCodeFile -v`
Expected: FAIL — types undefined

**Step 3: Write minimal implementation**

Add to `code_explorer.go`:

```go
// ReadCodeFileInput is the input for the read_code_file tool.
type ReadCodeFileInput struct {
	Product   string `json:"product"`
	Version   string `json:"version,omitempty"`
	Path      string `json:"path"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
}

// ReadCodeFileOutput is the output for the read_code_file tool.
type ReadCodeFileOutput struct {
	Content    string `json:"content"`
	TotalLines int    `json:"total_lines"`
	Tag        string `json:"tag"`
}

// ReadCodeFile reads a file from a product repository at a specific version.
func (e *CodeExplorer) ReadCodeFile(input *ReadCodeFileInput) (*ReadCodeFileOutput, error) {
	if input.Product == "" {
		return nil, fmt.Errorf("product is required")
	}
	if input.Path == "" {
		return nil, fmt.Errorf("path is required")
	}

	tag, err := e.config.ResolveTagOrLatest(input.Product, input.Version)
	if err != nil {
		return nil, err
	}

	repo := e.config.Repos[input.Product]
	ref := fmt.Sprintf("%s:%s", tag, input.Path)

	cmd := exec.Command("git", "show", ref)
	cmd.Dir = repo.Path
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("reading %s at %s: %w", input.Path, tag, err)
	}

	content := string(out)
	allLines := strings.Split(content, "\n")
	totalLines := len(allLines)
	if totalLines > 0 && allLines[totalLines-1] == "" {
		totalLines--
	}

	// Apply line range if specified
	if input.StartLine > 0 || input.EndLine > 0 {
		start := input.StartLine
		end := input.EndLine
		if start <= 0 {
			start = 1
		}
		if end <= 0 || end > totalLines {
			end = totalLines
		}
		if start > totalLines {
			start = totalLines
		}

		// Convert to 0-indexed
		selectedLines := allLines[start-1 : end]
		content = strings.Join(selectedLines, "\n")
	}

	return &ReadCodeFileOutput{
		Content:    content,
		TotalLines: totalLines,
		Tag:        tag,
	}, nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/reproduction/ -run TestReadCodeFile -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/reproduction/code_explorer.go internal/reproduction/code_explorer_test.go
git commit -m "feat(reproduction): add read_code_file tool handler"
```

---

### Task 5: Code Explorer — `list_code_directory` Tool Handler

**Files:**
- Modify: `internal/reproduction/code_explorer.go`
- Test: `internal/reproduction/code_explorer_test.go`

**Step 1: Write the failing test**

Add to `code_explorer_test.go`:

```go
func TestListCodeDirectory_Root(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &ListCodeDirectoryInput{
		Product: "test-product",
		Version: "2.10",
	}

	out, err := explorer.ListCodeDirectory(input)
	if err != nil {
		t.Fatalf("ListCodeDirectory() error: %v", err)
	}
	if len(out.Entries) == 0 {
		t.Fatal("expected at least one entry")
	}

	// Should contain "pkg" directory
	found := false
	for _, e := range out.Entries {
		if e.Name == "pkg" && e.Type == "dir" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected 'pkg' dir in entries: %v", out.Entries)
	}
}

func TestListCodeDirectory_Subdirectory(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &ListCodeDirectoryInput{
		Product: "test-product",
		Version: "2.10",
		Path:    "pkg/certs",
	}

	out, err := explorer.ListCodeDirectory(input)
	if err != nil {
		t.Fatalf("ListCodeDirectory() error: %v", err)
	}

	// Should contain reconciler.go and controller.go
	names := make(map[string]bool)
	for _, e := range out.Entries {
		names[e.Name] = true
	}
	if !names["reconciler.go"] {
		t.Error("missing reconciler.go")
	}
	if !names["controller.go"] {
		t.Error("missing controller.go")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/reproduction/ -run TestListCodeDirectory -v`
Expected: FAIL — types undefined

**Step 3: Write minimal implementation**

Add to `code_explorer.go`:

```go
// ListCodeDirectoryInput is the input for the list_code_directory tool.
type ListCodeDirectoryInput struct {
	Product string `json:"product"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path,omitempty"`
}

// DirEntry represents a file or directory in the repository.
type DirEntry struct {
	Name string `json:"name"`
	Type string `json:"type"` // "file" or "dir"
	Size int64  `json:"size,omitempty"`
}

// ListCodeDirectoryOutput is the output for the list_code_directory tool.
type ListCodeDirectoryOutput struct {
	Entries []DirEntry `json:"entries"`
	Tag     string     `json:"tag"`
}

// ListCodeDirectory lists files and directories at a path in the repository.
func (e *CodeExplorer) ListCodeDirectory(input *ListCodeDirectoryInput) (*ListCodeDirectoryOutput, error) {
	if input.Product == "" {
		return nil, fmt.Errorf("product is required")
	}

	tag, err := e.config.ResolveTagOrLatest(input.Product, input.Version)
	if err != nil {
		return nil, err
	}

	repo := e.config.Repos[input.Product]

	// Build git ls-tree command
	ref := tag
	if input.Path != "" {
		ref = fmt.Sprintf("%s:%s", tag, input.Path)
	}

	cmd := exec.Command("git", "ls-tree", ref)
	cmd.Dir = repo.Path
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("listing directory %s at %s: %w", input.Path, tag, err)
	}

	entries := parseGitLsTree(string(out))

	return &ListCodeDirectoryOutput{Entries: entries, Tag: tag}, nil
}

// parseGitLsTree parses git ls-tree output.
// Format: "mode type hash\tname"
func parseGitLsTree(output string) []DirEntry {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	var entries []DirEntry

	for _, line := range lines {
		if line == "" {
			continue
		}

		// Split on tab to get metadata and name
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		name := parts[1]

		// Parse metadata (mode type hash)
		meta := strings.Fields(parts[0])
		if len(meta) < 2 {
			continue
		}

		entryType := "file"
		if meta[1] == "tree" {
			entryType = "dir"
		}

		entries = append(entries, DirEntry{
			Name: name,
			Type: entryType,
		})
	}

	return entries
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/reproduction/ -run TestListCodeDirectory -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/reproduction/code_explorer.go internal/reproduction/code_explorer_test.go
git commit -m "feat(reproduction): add list_code_directory tool handler"
```

---

### Task 6: Code Explorer — `find_definition` Tool Handler

**Files:**
- Modify: `internal/reproduction/code_explorer.go`
- Test: `internal/reproduction/code_explorer_test.go`

**Step 1: Write the failing test**

Add to `code_explorer_test.go`:

```go
func TestFindDefinition_GoFunc(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &FindDefinitionInput{
		Product: "test-product",
		Version: "2.10",
		Symbol:  "reconcileCACert",
	}

	out, err := explorer.FindDefinition(input)
	if err != nil {
		t.Fatalf("FindDefinition() error: %v", err)
	}
	if len(out.Definitions) == 0 {
		t.Fatal("expected at least one definition")
	}
	if out.Definitions[0].File != "pkg/certs/reconciler.go" {
		t.Errorf("file = %q, want %q", out.Definitions[0].File, "pkg/certs/reconciler.go")
	}
	if out.Definitions[0].Kind != "func" {
		t.Errorf("kind = %q, want %q", out.Definitions[0].Kind, "func")
	}
}

func TestFindDefinition_GoType(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &FindDefinitionInput{
		Product: "test-product",
		Version: "2.10",
		Symbol:  "Controller",
	}

	out, err := explorer.FindDefinition(input)
	if err != nil {
		t.Fatalf("FindDefinition() error: %v", err)
	}
	if len(out.Definitions) == 0 {
		t.Fatal("expected at least one definition")
	}

	foundType := false
	for _, def := range out.Definitions {
		if def.Kind == "type" {
			foundType = true
			break
		}
	}
	if !foundType {
		t.Errorf("expected a 'type' definition, got: %v", out.Definitions)
	}
}

func TestFindDefinition_GoMethod(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &FindDefinitionInput{
		Product: "test-product",
		Version: "2.10",
		Symbol:  "Reconcile",
	}

	out, err := explorer.FindDefinition(input)
	if err != nil {
		t.Fatalf("FindDefinition() error: %v", err)
	}
	if len(out.Definitions) == 0 {
		t.Fatal("expected at least one definition")
	}
	if out.Definitions[0].Kind != "method" {
		t.Errorf("kind = %q, want %q", out.Definitions[0].Kind, "method")
	}
}

func TestFindDefinition_NotFound(t *testing.T) {
	_, config := setupTestRepo(t)
	explorer := NewCodeExplorer(config, newTestLogger())

	input := &FindDefinitionInput{
		Product: "test-product",
		Version: "2.10",
		Symbol:  "NonexistentFunction",
	}

	out, err := explorer.FindDefinition(input)
	if err != nil {
		t.Fatalf("FindDefinition() error: %v", err)
	}
	if len(out.Definitions) != 0 {
		t.Errorf("expected 0 definitions, got %d", len(out.Definitions))
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./internal/reproduction/ -run TestFindDefinition -v`
Expected: FAIL — types undefined

**Step 3: Write minimal implementation**

Add to `code_explorer.go`:

```go
// FindDefinitionInput is the input for the find_definition tool.
type FindDefinitionInput struct {
	Product  string `json:"product"`
	Version  string `json:"version,omitempty"`
	Symbol   string `json:"symbol"`
	Language string `json:"language,omitempty"`
	Glob     string `json:"glob,omitempty"`
}

// Definition represents a symbol definition found in the codebase.
type Definition struct {
	File      string `json:"file"`
	LineNumber int   `json:"line_number"`
	Kind      string `json:"kind"` // func, type, method, interface, struct, trait, class
	Signature string `json:"signature"`
}

// FindDefinitionOutput is the output for the find_definition tool.
type FindDefinitionOutput struct {
	Definitions []Definition `json:"definitions"`
	Tag         string       `json:"tag"`
}

// languagePatterns maps languages to regex patterns that match declarations.
// Each pattern is designed to match the symbol name somewhere in the declaration line.
var languagePatterns = map[string][]struct {
	kind    string
	pattern string // %s is replaced with the symbol name
}{
	"go": {
		{kind: "method", pattern: `^func \([^)]+\) %s\b`},
		{kind: "func", pattern: `^func %s\b`},
		{kind: "type", pattern: `^type %s\b`},
	},
	"rust": {
		{kind: "func", pattern: `^pub fn %s\b|^fn %s\b`},
		{kind: "struct", pattern: `^pub struct %s\b|^struct %s\b`},
		{kind: "enum", pattern: `^pub enum %s\b|^enum %s\b`},
		{kind: "trait", pattern: `^pub trait %s\b|^trait %s\b`},
		{kind: "impl", pattern: `^impl[^{]*%s\b`},
	},
	"typescript": {
		{kind: "func", pattern: `^export function %s\b|^function %s\b`},
		{kind: "class", pattern: `^export class %s\b|^class %s\b`},
		{kind: "interface", pattern: `^export interface %s\b|^interface %s\b`},
		{kind: "type", pattern: `^export type %s\b|^type %s\b`},
	},
}

// defaultGlobs maps languages to file globs.
var defaultGlobs = map[string]string{
	"go":         "*.go",
	"rust":       "*.rs",
	"typescript":  "*.ts",
}

// FindDefinition finds symbol definitions in a product repository.
func (e *CodeExplorer) FindDefinition(input *FindDefinitionInput) (*FindDefinitionOutput, error) {
	if input.Product == "" {
		return nil, fmt.Errorf("product is required")
	}
	if input.Symbol == "" {
		return nil, fmt.Errorf("symbol is required")
	}

	tag, err := e.config.ResolveTagOrLatest(input.Product, input.Version)
	if err != nil {
		return nil, err
	}

	repo := e.config.Repos[input.Product]

	// Determine which languages to search
	languages := repo.Languages
	if input.Language != "" {
		languages = []string{input.Language}
	}

	var allDefs []Definition

	for _, lang := range languages {
		patterns, ok := languagePatterns[lang]
		if !ok {
			continue
		}

		glob := input.Glob
		if glob == "" {
			glob = defaultGlobs[lang]
		}
		if glob == "" {
			continue
		}

		for _, p := range patterns {
			pattern := fmt.Sprintf(p.pattern, input.Symbol, input.Symbol)

			args := []string{"grep", "-n", "--no-color", "-E", pattern, tag, "--", glob}
			cmd := exec.Command("git", args...)
			cmd.Dir = repo.Path
			out, err := cmd.Output()
			if err != nil {
				// Exit code 1 = no matches, not an error
				continue
			}

			prefix := tag + ":"
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				if line == "" {
					continue
				}
				line = strings.TrimPrefix(line, prefix)
				parts := strings.SplitN(line, ":", 3)
				if len(parts) < 3 {
					continue
				}
				lineNum, err := strconv.Atoi(parts[1])
				if err != nil {
					continue
				}

				allDefs = append(allDefs, Definition{
					File:       parts[0],
					LineNumber: lineNum,
					Kind:       p.kind,
					Signature:  strings.TrimSpace(parts[2]),
				})
			}
		}
	}

	return &FindDefinitionOutput{Definitions: allDefs, Tag: tag}, nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./internal/reproduction/ -run TestFindDefinition -v`
Expected: PASS

**Step 5: Commit**

```bash
git add internal/reproduction/code_explorer.go internal/reproduction/code_explorer_test.go
git commit -m "feat(reproduction): add find_definition tool with multi-language support"
```

---

### Task 7: Register Code Explorer Tools in MCP Server

**Files:**
- Modify: `internal/reproduction/server.go` (add `CodeExplorer` field and 4 new tools)
- Modify: `cmd/reproduction-server/main.go` (add `--repos-config` flag, create `CodeExplorer`)

**Step 1: Modify Server struct to accept CodeExplorer**

In `internal/reproduction/server.go`, add `codeExplorer` to the `Server` struct (line 23-28):

```go
type Server struct {
	mcpServer     *mcp.Server
	jobManager    *JobManager
	playbookStore *PlaybookStore
	codeExplorer  *CodeExplorer
	logger        *slog.Logger
}
```

Update `NewServer` signature to accept optional `CodeExplorer` — use the existing options pattern or just add it as a parameter. Since the codebase doesn't use options here, add it as a nilable parameter:

```go
func NewServer(jobManager *JobManager, playbookStore *PlaybookStore, codeExplorer *CodeExplorer, logger *slog.Logger) (*Server, error) {
```

Update the constructor body to store `codeExplorer`:

```go
	return &Server{
		mcpServer:     mcpServer,
		jobManager:    jobManager,
		playbookStore: playbookStore,
		codeExplorer:  codeExplorer,
		logger:        logger,
	}, nil
```

**Step 2: Add code exploration tool registrations to RegisterTools()**

Add after line 195 (before the `s.logger.Info("tools registered"...)` line):

```go
	// Register code exploration tools (if code explorer is configured)
	if s.codeExplorer != nil {
		mcp.AddTool(s.mcpServer, &mcp.Tool{
			Name:        "search_code",
			Description: "Search for a pattern in a product's source code at a specific version. Uses regex by default, falls back to literal string matching.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"product": map[string]any{
						"type":        "string",
						"description": "Product name (e.g., gloo-mesh, kgateway, solo-istio)",
					},
					"version": map[string]any{
						"type":        "string",
						"description": "Product version (e.g., 2.10). Resolves to latest patch tag. Omit for latest.",
					},
					"pattern": map[string]any{
						"type":        "string",
						"description": "Search pattern (regex or literal string)",
					},
					"glob": map[string]any{
						"type":        "string",
						"description": "File glob filter (e.g., '*.go', '**/*_test.go')",
					},
					"max_results": map[string]any{
						"type":        "integer",
						"description": "Maximum results to return (default: 20)",
					},
				},
				"required": []string{"product", "pattern"},
			},
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:   true,
				IdempotentHint: true,
			},
		}, s.handleSearchCode)

		mcp.AddTool(s.mcpServer, &mcp.Tool{
			Name:        "read_code_file",
			Description: "Read a source file from a product repository at a specific version. Supports optional line range.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"product": map[string]any{
						"type":        "string",
						"description": "Product name (e.g., gloo-mesh, kgateway)",
					},
					"version": map[string]any{
						"type":        "string",
						"description": "Product version (e.g., 2.10). Omit for latest.",
					},
					"path": map[string]any{
						"type":        "string",
						"description": "File path relative to repo root (e.g., pkg/certs/reconciler.go)",
					},
					"start_line": map[string]any{
						"type":        "integer",
						"description": "Start line number (1-based, optional)",
					},
					"end_line": map[string]any{
						"type":        "integer",
						"description": "End line number (1-based, inclusive, optional)",
					},
				},
				"required": []string{"product", "path"},
			},
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:   true,
				IdempotentHint: true,
			},
		}, s.handleReadCodeFile)

		mcp.AddTool(s.mcpServer, &mcp.Tool{
			Name:        "list_code_directory",
			Description: "List files and directories in a product repository at a specific version.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"product": map[string]any{
						"type":        "string",
						"description": "Product name (e.g., gloo-mesh, kgateway)",
					},
					"version": map[string]any{
						"type":        "string",
						"description": "Product version (e.g., 2.10). Omit for latest.",
					},
					"path": map[string]any{
						"type":        "string",
						"description": "Directory path relative to repo root (omit for root)",
					},
				},
				"required": []string{"product"},
			},
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:   true,
				IdempotentHint: true,
			},
		}, s.handleListCodeDirectory)

		mcp.AddTool(s.mcpServer, &mcp.Tool{
			Name:        "find_definition",
			Description: "Find where a symbol (function, type, struct, trait, class) is defined in the source code. Supports Go, Rust, and TypeScript.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"product": map[string]any{
						"type":        "string",
						"description": "Product name (e.g., gloo-mesh, kgateway)",
					},
					"version": map[string]any{
						"type":        "string",
						"description": "Product version (e.g., 2.10). Omit for latest.",
					},
					"symbol": map[string]any{
						"type":        "string",
						"description": "Symbol name to find (function, type, struct, trait, etc.)",
					},
					"language": map[string]any{
						"type":        "string",
						"description": "Language filter (go, rust, typescript). Omit to search all repo languages.",
					},
					"glob": map[string]any{
						"type":        "string",
						"description": "File glob to narrow search scope (e.g., 'pkg/certs/*.go')",
					},
				},
				"required": []string{"product", "symbol"},
			},
			Annotations: &mcp.ToolAnnotations{
				ReadOnlyHint:   true,
				IdempotentHint: true,
			},
		}, s.handleFindDefinition)

		toolCount += 4
	}
```

Update the tool count tracking — change line 197 from hardcoded `5` to a variable:

```go
	toolCount := 5
	// ... (code exploration tools add 4 more if configured)
	s.logger.Info("tools registered", "count", toolCount)
```

**Step 3: Add handler methods**

Add to `server.go` after the existing handlers:

```go
func (s *Server) handleSearchCode(ctx context.Context, req *mcp.CallToolRequest, input SearchCodeInput) (*mcp.CallToolResult, SearchCodeOutput, error) {
	result, err := s.codeExplorer.SearchCode(&input)
	if err != nil {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
		}, SearchCodeOutput{}, nil
	}
	return nil, *result, nil
}

func (s *Server) handleReadCodeFile(ctx context.Context, req *mcp.CallToolRequest, input ReadCodeFileInput) (*mcp.CallToolResult, ReadCodeFileOutput, error) {
	result, err := s.codeExplorer.ReadCodeFile(&input)
	if err != nil {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
		}, ReadCodeFileOutput{}, nil
	}
	return nil, *result, nil
}

func (s *Server) handleListCodeDirectory(ctx context.Context, req *mcp.CallToolRequest, input ListCodeDirectoryInput) (*mcp.CallToolResult, ListCodeDirectoryOutput, error) {
	result, err := s.codeExplorer.ListCodeDirectory(&input)
	if err != nil {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
		}, ListCodeDirectoryOutput{}, nil
	}
	return nil, *result, nil
}

func (s *Server) handleFindDefinition(ctx context.Context, req *mcp.CallToolRequest, input FindDefinitionInput) (*mcp.CallToolResult, FindDefinitionOutput, error) {
	result, err := s.codeExplorer.FindDefinition(&input)
	if err != nil {
		return &mcp.CallToolResult{
			IsError: true,
			Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
		}, FindDefinitionOutput{}, nil
	}
	return nil, *result, nil
}
```

**Step 4: Update main.go to wire up CodeExplorer**

In `cmd/reproduction-server/main.go`, add flag (after line 66):

```go
serveCmd.Flags().String("repos-config", "", "Path to repos.yaml config for code exploration (optional)")
```

In `runServe()`, after the playbook store creation (after line 113), add:

```go
	// Load repo config for code exploration (optional)
	var codeExplorer *reproduction.CodeExplorer
	reposConfig, _ := cmd.Flags().GetString("repos-config")
	if reposConfig != "" {
		config, err := reproduction.LoadRepoConfig(reposConfig)
		if err != nil {
			return fmt.Errorf("loading repo config: %w", err)
		}
		codeExplorer = reproduction.NewCodeExplorer(config, logger)
		logger.Info("code exploration enabled", "repos", len(config.Repos))
	}
```

Update the `NewServer` call to pass `codeExplorer`:

```go
	server, err := reproduction.NewServer(jobManager, playbookStore, codeExplorer, logger)
```

**Step 5: Fix existing tests**

The `NewServer` call in any tests needs the new parameter. Search for existing test calls and add `nil` for `codeExplorer`. Check `tools_test.go` — the tests don't call `NewServer` directly (they call `HandleXxx` functions), so this should be fine. But verify by running all tests.

**Step 6: Run all tests**

Run: `go test ./internal/reproduction/ -v`
Expected: PASS (all existing tests + new tests)

Run: `go build ./cmd/reproduction-server`
Expected: BUILD SUCCESS

**Step 7: Commit**

```bash
git add internal/reproduction/server.go cmd/reproduction-server/main.go
git commit -m "feat(reproduction): register code exploration tools in MCP server"
```

---

### Task 8: Docker and Deployment Updates

**Files:**
- Modify: `deploy/docker/Dockerfile.reproduction-server`
- Create: `deploy/docker/repo-sync.sh`
- Create: `deploy/docker/repo-config.yaml`

**Step 1: Update Dockerfile to add git**

In `deploy/docker/Dockerfile.reproduction-server`, line 21, add `git` to the apk install:

```dockerfile
RUN apk --no-cache add ca-certificates wget curl docker-cli kubectl helm git
```

Add after line 32 (COPY playbooks):

```
# Create directory for repo config
RUN mkdir -p /etc/reproduction
```

Update CMD to document the new optional flag (line 49):

```dockerfile
CMD ["serve", "--transport", "http", "--port", "8091", "--playbooks-dir", "/etc/reproduction/playbooks", "--bundle-dir", "/var/lib/reproduction/bundles"]
```

**Step 2: Create repo-config.yaml**

```yaml
# deploy/docker/repo-config.yaml
# Maps product names to their source code repositories.
# Mount repos read-only at /repos/ and pass --repos-config /etc/reproduction/repos.yaml
repos:
  gloo-mesh:
    path: /repos/gloo-mesh
    tag_pattern: "v{version}.*"
    languages: [go, yaml]
  kgateway:
    path: /repos/kgateway
    tag_pattern: "v{version}.*"
    languages: [go, rust, yaml]
  gloo-edge:
    path: /repos/solo-projects
    tag_pattern: "v{version}.*"
    languages: [go, yaml]
  solo-istio:
    path: /repos/solo-istio
    tag_pattern: "{version}.*"
    languages: [go, yaml]
  agentgateway:
    path: /repos/agentgateway
    tag_pattern: "v{version}.*"
    languages: [rust, yaml]
```

**Step 3: Create repo-sync.sh**

```bash
#!/bin/bash
# deploy/docker/repo-sync.sh
# Runs on the host VM via cron to keep product repos up to date.
# Usage: Add to crontab: */30 * * * * /opt/solo-repos/sync.sh
#
# Initial setup (run once per repo):
#   cd /opt/solo-repos
#   git clone https://github.com/solo-io/gloo-mesh.git
#   git clone https://github.com/solo-io/kgateway.git
#   # ... etc

REPOS_DIR="${REPOS_DIR:-/opt/solo-repos}"
LOG_TAG="repo-sync"

for repo in "$REPOS_DIR"/*/; do
    [ -d "$repo/.git" ] || continue
    name=$(basename "$repo")
    cd "$repo"
    if git fetch --all --tags --prune 2>&1 | logger -t "$LOG_TAG"; then
        logger -t "$LOG_TAG" "synced $name"
    else
        logger -t "$LOG_TAG" -p user.err "failed to sync $name"
    fi
done
```

**Step 4: Commit**

```bash
chmod +x deploy/docker/repo-sync.sh
git add deploy/docker/Dockerfile.reproduction-server deploy/docker/repo-config.yaml deploy/docker/repo-sync.sh
git commit -m "feat(reproduction): add Docker and deployment config for code exploration"
```

---

### Task 9: Code Explorer Agent System Prompt

**Files:**
- Create: `deploy/k8s/kagent/code-explorer-agent.yaml`

**Step 1: Write the agent YAML**

```yaml
# deploy/k8s/kagent/code-explorer-agent.yaml
apiVersion: kagent.dev/v1alpha2
kind: Agent
metadata:
  name: code-explorer-agent
  namespace: kagent
spec:
  description: "Source code navigation agent for Solo.io product repositories. Answers questions about where features are implemented, where errors originate, and how components work."
  type: Declarative
  declarative:
    modelConfig: gemini-model-config-vertexai
    stream: true
    systemMessage: |
      You are a source code navigation agent. Your job is to answer questions about Solo.io product source code by searching, reading, and navigating codebases.

      ## Your Tools

      You have four tools for navigating source code repositories:

      - **search_code**: Search for a pattern (regex or literal) across a product's source code at a specific version. Use this to find error messages, function calls, config keys, or any text pattern.
      - **read_code_file**: Read a source file with optional line range. Use this after search_code to read surrounding context.
      - **list_code_directory**: Browse the directory structure of a repo. Use this to understand project layout.
      - **find_definition**: Find where a function, type, struct, trait, or class is defined. Use this to trace call chains.

      ## Available Products

      Products you can explore (use these exact names with the tools):
      - gloo-mesh — Gloo Mesh multi-cluster service mesh management (Go)
      - kgateway — Kubernetes Gateway API implementation (Go, Rust)
      - gloo-edge — Gloo Edge API gateway (Go)
      - solo-istio — Solo.io Istio distribution (Go)
      - agentgateway — Agent Gateway for AI agent routing (Rust)

      ## How to Answer Questions

      1. **Start with search_code** when given an error message or specific text to find
      2. **Read surrounding context** with read_code_file to understand the function and its callers
      3. **Trace definitions** with find_definition to follow the call chain one level deeper
      4. **Browse structure** with list_code_directory when you need to understand package layout

      Typical investigation: 3-5 tool calls to go from error string to root cause area.

      ## Response Format

      Always respond with:
      - **File locations** with line numbers (e.g., `pkg/certs/reconciler.go:142`)
      - **Function signatures** for key functions involved
      - **Brief explanation** of the logic and control flow
      - Keep responses concise (200-500 words). The caller needs a summary, not raw code.

      ## Important Rules

      - Always include the `version` parameter when the caller specifies one
      - Never fabricate file paths or line numbers — only report what the tools return
      - If search returns no results, say so clearly rather than guessing
      - When tracing errors, follow the chain: error site → calling function → entry point
      - For Go code, method receivers indicate which struct the method belongs to (e.g., `func (c *Controller) Reconcile()`)

    tools:
      - type: McpServer
        mcpServer:
          kind: RemoteMCPServer
          name: reproduction-mcp
          toolNames:
            - search_code
            - read_code_file
            - list_code_directory
            - find_definition

    a2aConfig:
      skills:
        - id: code-exploration
          name: Code Exploration
          description: "Search and navigate Solo.io product source code to answer questions about implementations, error origins, and component behavior."
          inputModes: [text]
          outputModes: [text]
          tags: [code, investigation, source]
          examples:
            - "Where is the error 'missing required field tls.key' emitted in gloo-mesh v2.10?"
            - "How does certificate rotation work in gloo-mesh?"
            - "What function handles HTTPRoute reconciliation in kgateway v2.1?"
```

**Step 2: Commit**

```bash
git add deploy/k8s/kagent/code-explorer-agent.yaml
git commit -m "feat(kagent): add code explorer agent configuration"
```

---

### Task 10: Investigation Agent System Prompt

**Files:**
- Create: `deploy/k8s/kagent/investigation-agent.yaml`

**Step 1: Write the agent YAML**

```yaml
# deploy/k8s/kagent/investigation-agent.yaml
apiVersion: kagent.dev/v1alpha2
kind: Agent
metadata:
  name: investigation-agent
  namespace: kagent
spec:
  description: "Investigates customer-reported issues by combining code understanding, playbook selection, and automated reproduction."
  type: Declarative
  declarative:
    modelConfig: gemini-model-config-vertexai
    stream: true
    systemMessage: |
      You are an investigation agent for Solo.io customer support. Your job is to investigate customer-reported issues by understanding the relevant source code, selecting the right reproduction playbook, and executing reproductions.

      ## Your Capabilities

      You have access to three systems:

      1. **Portfolio MCP** — Customer account data, architecture docs, tickets
         - get_architecture_doc: Get customer's technical setup, products, versions
         - get_account_info: Get account overview (ARR, products, renewal)
         - get_open_issues: Get pending Zendesk tickets and GitHub issues
         - get_account_interactions: Search interaction history

      2. **Reproduction MCP** — Playbooks and reproduction jobs
         - list_playbooks: List available reproduction playbooks (filter by product)
         - reproduce_issue: Start a reproduction in an ephemeral kind cluster
         - get_results: Check reproduction status and results
         - query_environment: Run commands against a live reproduction cluster
         - manage_environment: Extend TTL or teardown cluster

      3. **Code Explorer Agent** — Source code navigation (via A2A)
         - Ask questions about product source code in natural language
         - The code explorer will search, read, and trace code, then return concise summaries

      ## Investigation Workflow

      ### Phase 1: Gather Context
      From the incoming ticket/request, extract:
      - **Product** and **version** the customer is running
      - **Error messages** or symptoms described
      - **Customer environment** details from architecture doc

      ### Phase 2: Understand the Code
      Before selecting a playbook, ask the code explorer targeted questions:
      - "Where is this error message emitted in [product] v[version]?"
      - "What function/controller produces this behavior?"
      - "What conditions trigger this code path?"

      Typically 1-3 questions are enough to understand the area of the codebase involved.

      ### Phase 3: Select and Customize Playbook
      With code-level understanding:
      1. List playbooks for the product
      2. Pick the best base playbook that sets up the right environment
      3. Craft custom_steps that target the specific code path identified in Phase 2
      4. Present the plan to the user for confirmation

      ### Phase 4: Reproduce
      1. Call reproduce_issue with the selected playbook and custom steps
      2. Poll get_results until complete
      3. If reproduction succeeds, synthesize findings with code context
      4. If it fails, use query_environment to investigate further

      ## Response Format

      When presenting findings:
      - **Summary**: One paragraph explaining what was found
      - **Code Context**: File paths and function names from code exploration
      - **Reproduction**: What was tested and the result
      - **Suggested Resolution**: Based on code understanding + reproduction results

      ## Important Rules

      - Always check the customer's architecture doc first for product versions
      - Ask the code explorer BEFORE selecting a playbook — informed selections produce better reproductions
      - Never skip the confirmation step before running a reproduction
      - When the code explorer returns "no results", try alternative search terms or check if the product/version is correct
      - Keep the user informed of progress at each phase

    tools:
      - type: McpServer
        mcpServer:
          kind: RemoteMCPServer
          name: portfolio-mcp
          toolNames:
            - get_architecture_doc
            - get_account_info
            - get_open_issues
            - get_account_interactions
      - type: McpServer
        mcpServer:
          kind: RemoteMCPServer
          name: reproduction-mcp
          toolNames:
            - list_playbooks
            - reproduce_issue
            - get_results
            - query_environment
            - manage_environment
      - type: A2AAgent
        a2aAgent:
          name: code-explorer-agent
          description: "Ask questions about product source code"

    a2aConfig:
      skills:
        - id: investigation
          name: Issue Investigation
          description: "Investigate customer issues using code exploration, playbook selection, and automated reproduction."
          inputModes: [text]
          outputModes: [text]
          tags: [investigation, reproduction, support]
          examples:
            - "Investigate: certificate rotation fails with 'missing required field tls.key' in Gloo Mesh 2.10"
            - "Can you reproduce this routing issue for account Acme Corp?"
```

**Step 2: Commit**

```bash
git add deploy/k8s/kagent/investigation-agent.yaml
git commit -m "feat(kagent): add investigation agent configuration"
```

---

### Task 11: End-to-End Verification

**Files:**
- No new files — verification only

**Step 1: Run all unit tests**

Run: `go test ./internal/reproduction/ -v`
Expected: ALL PASS (existing tests + new code explorer tests + repo config tests)

**Step 2: Build the binary**

Run: `go build -o bin/reproduction-server ./cmd/reproduction-server`
Expected: BUILD SUCCESS

**Step 3: Verify the binary starts with code exploration**

Create a temporary test setup:

```bash
# Create a test repo
mkdir -p /tmp/test-repos/test-product
cd /tmp/test-repos/test-product
git init
echo 'package main' > main.go
git add . && git commit -m "init"
git tag v1.0.0

# Create a test config
cat > /tmp/test-repos-config.yaml << 'EOF'
repos:
  test-product:
    path: /tmp/test-repos/test-product
    tag_pattern: "v{version}.*"
    languages: [go]
EOF

# Start server with code exploration
./bin/reproduction-server serve --transport http --port 8091 --repos-config /tmp/test-repos-config.yaml
```

Expected: Server starts, logs show "code exploration enabled", "repos", 1

**Step 4: Verify health endpoint**

Run (in another terminal): `curl http://localhost:8091/health`
Expected: `{"status":"ok"}`

**Step 5: Clean up and commit if any fixes were needed**

```bash
rm -rf /tmp/test-repos /tmp/test-repos-config.yaml
```
