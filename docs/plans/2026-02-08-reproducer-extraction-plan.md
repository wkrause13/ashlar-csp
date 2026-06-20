# Reproducer Extraction Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Extract the reproducer/playbook functionality from customer360 into a standalone repo at `github.com/solo-io/customer-success-reproducer-agent`, splitting the monolithic `internal/reproduction` package into 5 focused sub-packages.

**Architecture:** The current `internal/reproduction/` package is completely self-contained (zero imports from other customer360 packages). We copy it to the new repo, split into `playbook`, `job`, `tools`, `server`, and `explorer` packages following the dependency graph: `server → tools → {job → playbook, explorer}`. Then we clean up customer360 by removing the moved code.

**Tech Stack:** Go 1.25, MCP SDK (`github.com/modelcontextprotocol/go-sdk`), Cobra CLI, YAML playbooks, Docker, GitHub Actions

---

### Task 1: Initialize the new repo with go.mod, .gitignore, Makefile

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/go.mod`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/.gitignore`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/Makefile`

**Step 1: Create go.mod**

```
module github.com/solo-io/customer-success-reproducer-agent

go 1.25

require (
	github.com/google/uuid v1.6.0
	github.com/modelcontextprotocol/go-sdk v1.2.0
	github.com/spf13/cobra v1.8.1
	github.com/stretchr/testify v1.11.1
	gopkg.in/yaml.v3 v3.0.1
)
```

Note: After writing go.mod, run `go mod tidy` to resolve indirect dependencies.

**Step 2: Create .gitignore**

```
bin/
bundles/
*.exe
*.test
*.out
.env
```

**Step 3: Create Makefile**

```makefile
.PHONY: build build-test-playbook build-test-code-explorer test test-integration docker-build docker-push clean

REGISTRY ?= us-central1-docker.pkg.dev/customer-success-386314/apps/customer360
TAG ?= latest

build:
	@echo "Building server binary..."
	go build -o bin/server ./cmd/server
	@echo "Build complete: bin/server"

build-test-playbook:
	@echo "Building test-playbook binary..."
	go build -o bin/test-playbook ./cmd/test-playbook
	@echo "Build complete: bin/test-playbook"

build-test-code-explorer:
	@echo "Building test-code-explorer binary..."
	go build -o bin/test-code-explorer ./cmd/test-code-explorer
	@echo "Build complete: bin/test-code-explorer"

test:
	go test ./...

test-integration:
	go test -tags integration -timeout 15m ./...

docker-build:
	@echo "Building reproduction server image for linux/amd64..."
	docker build --platform linux/amd64 -t $(REGISTRY)/reproduction-server:$(TAG) .

docker-push:
	@echo "Pushing reproduction server image..."
	docker push $(REGISTRY)/reproduction-server:$(TAG)

clean:
	rm -rf bin/
```

**Step 4: Verify go.mod is valid**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go mod tidy`

This will fail until we add Go source files, but the module itself should parse.

**Step 5: Commit**

```bash
git add go.mod .gitignore Makefile
git commit -m "feat: initialize repo with go.mod, Makefile, .gitignore"
```

---

### Task 2: Create `internal/playbook` package

This package owns: `Playbook`, `VerifyStep`, `PlaybookStore`, `ResolvedPlaybook`, and all playbook loading/resolution logic.

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/playbook/playbook.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/playbook/playbook_test.go`

**Step 1: Create `internal/playbook/playbook.go`**

Copy the entire content of `/Users/williamkrause/development/customer360/internal/reproduction/playbook.go` and change:
- Package declaration: `package reproduction` → `package playbook`
- No import changes needed (only uses stdlib + yaml.v3)

**Step 2: Create `internal/playbook/playbook_test.go`**

Copy the entire content of `/Users/williamkrause/development/customer360/internal/reproduction/playbook_test.go` and change:
- Package declaration: `package reproduction` → `package playbook`
- No other changes needed — all types are in the same package

**Step 3: Run tests to verify**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go test ./internal/playbook/...`
Expected: All tests pass

**Step 4: Commit**

```bash
git add internal/playbook/
git commit -m "feat: add playbook package (types, loading, resolution)"
```

---

### Task 3: Create `internal/job` package

This package owns: `Job`, `JobManager`, `JobStatus`, `JobConclusion`, `JobLog`, `ReproduceRequest`, `ExecFunc`, and all job execution logic.

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/job/job.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/job/job_test.go`

**Step 1: Create `internal/job/job.go`**

Copy the entire content of `/Users/williamkrause/development/customer360/internal/reproduction/job.go` and change:
- Package declaration: `package reproduction` → `package job`
- Add import: `"github.com/solo-io/customer-success-reproducer-agent/internal/playbook"`
- Change `*PlaybookStore` → `*playbook.PlaybookStore` in the `JobManager` struct field and `NewJobManager` parameter
- Change `playbookStore.Resolve(...)` → `m.playbookStore.Resolve(...)` (already correct, just the type changes)
- Change `resolved.SkipAutoCluster` etc. — these all work since `ResolvedPlaybook` and `VerifyStep` are now `playbook.ResolvedPlaybook` and `playbook.VerifyStep`

Specifically, the following references to types from `playbook` package must be qualified:
- `*PlaybookStore` → `*playbook.PlaybookStore`
- `ResolvedPlaybook` (only used via `m.playbookStore.Resolve()` return, which returns `*playbook.ResolvedPlaybook`)
- `VerifyStep` is accessed via `resolved.Verify` which is `[]playbook.VerifyStep` — accessed as `.Command` (no explicit type reference needed)

**Step 2: Create `internal/job/job_test.go`**

Copy the entire content of `/Users/williamkrause/development/customer360/internal/reproduction/job_test.go` and change:
- Package declaration: `package reproduction` → `package job`
- Add import: `"github.com/solo-io/customer-success-reproducer-agent/internal/playbook"`
- Change `NewPlaybookStore()` → `playbook.NewPlaybookStore()`
- Change `store.playbooks[...]` → This won't work since `playbooks` is unexported. We need to either:
  - Use `store.LoadFromDirectory()` with temp YAML files for tests that need pre-populated stores, OR
  - Add a `PlaybookStore.Add(pb *Playbook)` method to the playbook package

**Important:** The existing tests directly set `store.playbooks[...]` which is an unexported map. Since `job_test.go` is now in a different package, we need to add a helper to `internal/playbook/playbook.go`:

```go
// Add adds a playbook to the store. Intended for testing.
func (s *PlaybookStore) Add(pb *Playbook) {
	s.playbooks[pb.ID()] = pb
}
```

Then in job tests, replace `store.playbooks["id"] = &Playbook{...}` with:
```go
store.Add(&playbook.Playbook{...})
```

Also change all literal type references:
- `&Playbook{...}` → `&playbook.Playbook{...}`
- `[]VerifyStep{...}` → `[]playbook.VerifyStep{...}`
- `&ReproduceRequest{...}` stays as `&ReproduceRequest{...}` (it's in the job package)
- `JobStatusPending` stays (same package)
- References to unexported functions like `needsShell`, `injectClusterContext`, `extractKindClusterName`, `resolveImageTemplates`, `injectImageLoading` stay as-is (they're in the job package)

**Step 3: Run tests to verify**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go test ./internal/job/...`
Expected: All tests pass

Note: Tests that use `store.LoadFromDirectory("../../playbooks")` need the playbooks directory to exist. These tests should be updated to use `"../../playbooks"` relative path, which will work once we copy the playbooks in Task 6.

For now, skip tests that reference `../../playbooks` by checking if the path exists, or temporarily mark them to run after playbooks are copied. Alternative: copy playbooks first (reorder Task 6 before this).

**Recommended approach:** Copy playbooks directory early (as part of Task 2 or as a standalone mini-task) so relative paths work for all tests.

**Step 4: Commit**

```bash
git add internal/job/
git commit -m "feat: add job package (manager, execution, lifecycle)"
```

---

### Task 2.5: Copy playbooks directory (do this before Task 3)

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/playbooks/` (entire directory tree)

**Step 1: Copy playbooks from customer360**

```bash
cp -r /Users/williamkrause/development/customer360/playbooks /Users/williamkrause/development/customer-success-reproducer-agent/playbooks
```

**Step 2: Verify the playbooks directory structure**

```bash
ls /Users/williamkrause/development/customer-success-reproducer-agent/playbooks/
```
Expected: `_shared/  enterprise-agentgateway/  enterprise-kagent/  enterprise-kgateway/  gloo-edge/  gloo-mesh/  gloo-portal/  istio/  kgateway/  ROADMAP.md  SUMMARY.md`

**Step 3: Commit**

```bash
git add playbooks/
git commit -m "feat: add playbook YAML definitions"
```

---

### Task 4: Create `internal/explorer` package

This package owns: `CodeExplorer`, `RepoConfig`, `RepoEntry`, and all code exploration tools (search, read, list, find-definition).

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/explorer/code_explorer.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/explorer/repo_config.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/explorer/code_explorer_test.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/explorer/repo_config_test.go`

**Step 1: Create `internal/explorer/code_explorer.go`**

Copy `/Users/williamkrause/development/customer360/internal/reproduction/code_explorer.go` and change:
- Package declaration: `package reproduction` → `package explorer`
- No other changes needed — this file has no imports from `reproduction`

**Step 2: Create `internal/explorer/repo_config.go`**

Copy `/Users/williamkrause/development/customer360/internal/reproduction/repo_config.go` and change:
- Package declaration: `package reproduction` → `package explorer`

**Step 3: Create `internal/explorer/repo_config_test.go`**

Copy `/Users/williamkrause/development/customer360/internal/reproduction/repo_config_test.go` and change:
- Package declaration: `package reproduction` → `package explorer`

Note: This test file contains the `runGit` and `initTaggedRepo` helpers that `code_explorer_test.go` also uses.

**Step 4: Create `internal/explorer/code_explorer_test.go`**

Copy `/Users/williamkrause/development/customer360/internal/reproduction/code_explorer_test.go` and change:
- Package declaration: `package reproduction` → `package explorer`
- Remove the `newTestLogger()` helper (it's defined in tools_test.go in the original). Add it here:
```go
func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
```

**Step 5: Run tests to verify**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go test ./internal/explorer/...`
Expected: All tests pass

**Step 6: Commit**

```bash
git add internal/explorer/
git commit -m "feat: add explorer package (code search, read, list, find-definition)"
```

---

### Task 5: Create `internal/tools` package

This package owns: all MCP tool input/output types and handler functions (HandleListPlaybooks, HandleReproduce, HandleGetResults, HandleQueryEnvironment, HandleManageEnvironment).

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/tools/tools.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/tools/tools_test.go`

**Step 1: Create `internal/tools/tools.go`**

Copy `/Users/williamkrause/development/customer360/internal/reproduction/tools.go` and change:
- Package declaration: `package reproduction` → `package tools`
- Add imports:
  ```go
  "github.com/solo-io/customer-success-reproducer-agent/internal/playbook"
  "github.com/solo-io/customer-success-reproducer-agent/internal/job"
  ```
- Change type references:
  - `*PlaybookStore` → `*playbook.PlaybookStore`
  - `*JobManager` → `*job.JobManager`
  - `JobLog` → `job.JobLog`
  - `*ReproduceRequest` → not needed (ReproduceInput maps to job.ReproduceRequest internally)
  - `PlaybookSummary` stays (defined in this file)
  - `VerifyStep` accessed via resolved playbook fields (no explicit reference needed)
- In `HandleReproduce`: change `mgr.Submit(&ReproduceRequest{...})` → `mgr.Submit(&job.ReproduceRequest{...})`
- In `estimateSteps`: change `store *PlaybookStore` → `store *playbook.PlaybookStore`
- In `HandleGetResults`: change `job.Logs` type reference — `JobLog` is `job.JobLog` but the field type comes from `job.Get()` return, so the `GetResultsOutput.Logs` field should be `[]job.JobLog`

**Step 2: Create `internal/tools/tools_test.go`**

Copy `/Users/williamkrause/development/customer360/internal/reproduction/tools_test.go` and change:
- Package declaration: `package reproduction` → `package tools`
- Add imports:
  ```go
  "github.com/solo-io/customer-success-reproducer-agent/internal/playbook"
  "github.com/solo-io/customer-success-reproducer-agent/internal/job"
  ```
- Change helper functions:
  - `newTestPlaybookStore()`: use `playbook.NewPlaybookStore()`, `store.Add(&playbook.Playbook{...})`, `[]playbook.VerifyStep{...}`
  - `newTestJobManager()`: use `job.NewJobManager(...)`, and set `mgr.execFunc` — but `execFunc` is unexported!

**Important:** `execFunc` is an unexported field on `JobManager`. The test overrides it to mock command execution. We need to add a setter:

Add to `internal/job/job.go`:
```go
// SetExecFunc overrides the command execution function. Intended for testing.
func (m *JobManager) SetExecFunc(fn ExecFunc) {
	m.execFunc = fn
}
```

Then in tools_test.go:
```go
func newTestJobManager(store *playbook.PlaybookStore) *job.JobManager {
	mgr := job.NewJobManager(3, store, "/tmp/bundles", newTestLogger())
	mgr.SetExecFunc(func(_ context.Context, _ string, command string) (string, error) {
		return fmt.Sprintf("executed: %s", command), nil
	})
	return mgr
}
```

- Change all type literals: `&Playbook{...}` → `&playbook.Playbook{...}`, etc.
- Change `mgr.Submit(...)` → stays the same (Submit is exported)
- Change `mgr.RunJob(...)` → stays the same
- `HandleListPlaybooks`, `HandleReproduce`, etc. → stay (same package)

**Step 3: Run tests to verify**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go test ./internal/tools/...`
Expected: All tests pass

**Step 4: Commit**

```bash
git add internal/tools/ internal/job/job.go
git commit -m "feat: add tools package (MCP tool handlers)"
```

---

### Task 6: Create `internal/server` package

This package owns: `Server` struct, tool registration, HTTP/SSE and stdio transports.

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/server/server.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/internal/server/integration_test.go`

**Step 1: Create `internal/server/server.go`**

Copy `/Users/williamkrause/development/customer360/internal/reproduction/server.go` and change:
- Package declaration: `package reproduction` → `package server`
- Add imports:
  ```go
  "github.com/solo-io/customer-success-reproducer-agent/internal/playbook"
  "github.com/solo-io/customer-success-reproducer-agent/internal/job"
  "github.com/solo-io/customer-success-reproducer-agent/internal/tools"
  "github.com/solo-io/customer-success-reproducer-agent/internal/explorer"
  ```
- Change struct field types:
  - `*JobManager` → `*job.JobManager`
  - `*PlaybookStore` → `*playbook.PlaybookStore`
  - `*CodeExplorer` → `*explorer.CodeExplorer`
- Change `NewServer` parameter types accordingly
- Change handler method implementations to delegate to `tools.HandleXxx()` and `explorer` methods:
  - `handleListPlaybooks`: calls `tools.HandleListPlaybooks(s.playbookStore, &input)`
  - `handleReproduceIssue`: calls `tools.HandleReproduce(s.jobManager, &input)`
  - `handleGetResults`: calls `tools.HandleGetResults(s.jobManager, &input)`
  - `handleQueryEnvironment`: calls `tools.HandleQueryEnvironment(s.jobManager, &input)`
  - `handleManageEnvironment`: calls `tools.HandleManageEnvironment(s.jobManager, &input)`
  - Code explorer handlers call `s.codeExplorer.SearchCode(...)` etc. directly

- Change MCP handler input/output types:
  - `ListPlaybooksInput` → `tools.ListPlaybooksInput`
  - `ListPlaybooksOutput` → `tools.ListPlaybooksOutput`
  - `ReproduceInput` → `tools.ReproduceInput`
  - `ReproduceOutput` → `tools.ReproduceOutput`
  - `GetResultsInput` → `tools.GetResultsInput`
  - `GetResultsOutput` → `tools.GetResultsOutput`
  - `QueryEnvironmentInput` → `tools.QueryEnvironmentInput`
  - `QueryEnvironmentOutput` → `tools.QueryEnvironmentOutput`
  - `ManageEnvironmentInput` → `tools.ManageEnvironmentInput`
  - `ManageEnvironmentOutput` → `tools.ManageEnvironmentOutput`
  - `SearchCodeInput` → `explorer.SearchCodeInput`
  - `SearchCodeOutput` → `explorer.SearchCodeOutput`
  - `ReadCodeFileInput` → `explorer.ReadCodeFileInput`
  - `ReadCodeFileOutput` → `explorer.ReadCodeFileOutput`
  - `ListCodeDirectoryInput` → `explorer.ListCodeDirectoryInput`
  - `ListCodeDirectoryOutput` → `explorer.ListCodeDirectoryOutput`
  - `FindDefinitionInput` → `explorer.FindDefinitionInput`
  - `FindDefinitionOutput` → `explorer.FindDefinitionOutput`

**Step 2: Create `internal/server/integration_test.go`**

Copy `/Users/williamkrause/development/customer360/internal/reproduction/integration_test.go` and change:
- Package declaration: `package reproduction` → `package server`
- Add imports for `playbook`, `job`, `tools` packages
- Change all type references:
  - `NewPlaybookStore()` → `playbook.NewPlaybookStore()`
  - `NewJobManager(...)` → `job.NewJobManager(...)`
  - `&ReproduceRequest{...}` → `&job.ReproduceRequest{...}`
  - `HandleGetResults(...)` → `tools.HandleGetResults(...)`
  - `HandleQueryEnvironment(...)` → `tools.HandleQueryEnvironment(...)`
  - `HandleManageEnvironment(...)` → `tools.HandleManageEnvironment(...)`
  - `&GetResultsInput{...}` → `&tools.GetResultsInput{...}`
  - `&QueryEnvironmentInput{...}` → `&tools.QueryEnvironmentInput{...}`
  - `&ManageEnvironmentInput{...}` → `&tools.ManageEnvironmentInput{...}`
  - `JobStatusPending` → `job.JobStatusPending`
  - `JobStatusCompleted` → `job.JobStatusCompleted`
  - `JobStatusFailed` → `job.JobStatusFailed`
  - `JobConclusionReproduced` → `job.JobConclusionReproduced`
- The `newTestLogger()` helper needs to be defined here (or imported — define locally)

**Step 3: Run unit tests to verify (skip integration)**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go test ./internal/server/...`
Expected: Tests pass (integration tests skipped without build tag)

**Step 4: Run all tests across all packages**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go test ./...`
Expected: All tests pass

**Step 5: Commit**

```bash
git add internal/server/
git commit -m "feat: add server package (MCP server, transports, tool registration)"
```

---

### Task 7: Create cmd binaries

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/cmd/server/main.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/cmd/test-playbook/main.go`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/cmd/test-code-explorer/main.go`

**Step 1: Create `cmd/server/main.go`**

Copy `/Users/williamkrause/development/customer360/cmd/reproduction-server/main.go` and change:
- Import path: `"github.com/solo-io/customer360/internal/reproduction"` → split into:
  ```go
  "github.com/solo-io/customer-success-reproducer-agent/internal/explorer"
  "github.com/solo-io/customer-success-reproducer-agent/internal/job"
  "github.com/solo-io/customer-success-reproducer-agent/internal/playbook"
  "github.com/solo-io/customer-success-reproducer-agent/internal/server"
  ```
- Change type references in `runServe`:
  - `reproduction.NewPlaybookStore()` → `playbook.NewPlaybookStore()`
  - `reproduction.LoadRepoConfig(...)` → `explorer.LoadRepoConfig(...)`
  - `reproduction.NewCodeExplorer(...)` → `explorer.NewCodeExplorer(...)`
  - `reproduction.NewJobManager(...)` → `job.NewJobManager(...)`
  - `reproduction.NewServer(...)` → `server.NewServer(...)`
  - `var codeExplorer *reproduction.CodeExplorer` → `var codeExplorer *explorer.CodeExplorer`

**Step 2: Create `cmd/test-playbook/main.go`**

Copy `/Users/williamkrause/development/customer360/cmd/test-playbook/main.go` and change:
- Import path: `"github.com/solo-io/customer360/internal/reproduction"` → `"github.com/solo-io/customer-success-reproducer-agent/internal/playbook"`
- Change type references:
  - `reproduction.NewPlaybookStore()` → `playbook.NewPlaybookStore()`
  - `store.Resolve(...)` stays the same (method on PlaybookStore)

**Step 3: Create `cmd/test-code-explorer/main.go`**

Copy `/Users/williamkrause/development/customer360/cmd/test-code-explorer/main.go` and change:
- Import path: `"github.com/solo-io/customer360/internal/reproduction"` → `"github.com/solo-io/customer-success-reproducer-agent/internal/explorer"`
- Change type references:
  - `reproduction.RepoConfig` → `explorer.RepoConfig`
  - `reproduction.RepoEntry` → `explorer.RepoEntry`
  - `reproduction.NewCodeExplorer(...)` → `explorer.NewCodeExplorer(...)`
  - `reproduction.SearchCodeInput` → `explorer.SearchCodeInput`
  - `reproduction.ReadCodeFileInput` → `explorer.ReadCodeFileInput`
  - `reproduction.ListCodeDirectoryInput` → `explorer.ListCodeDirectoryInput`
  - `reproduction.FindDefinitionInput` → `explorer.FindDefinitionInput`

**Step 4: Build all binaries**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go build ./cmd/server && go build ./cmd/test-playbook && go build ./cmd/test-code-explorer`
Expected: All three build successfully

**Step 5: Run go mod tidy**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go mod tidy`

**Step 6: Commit**

```bash
git add cmd/ go.mod go.sum
git commit -m "feat: add server, test-playbook, and test-code-explorer binaries"
```

---

### Task 8: Add Dockerfile and CI workflow

**Files:**
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/Dockerfile`
- Create: `/Users/williamkrause/development/customer-success-reproducer-agent/.github/workflows/docker-build.yml`

**Step 1: Create Dockerfile**

Based on `/Users/williamkrause/development/customer360/deploy/docker/Dockerfile.reproduction-server` with adjusted paths:

```dockerfile
# Build stage
FROM golang:1.25-alpine AS builder

WORKDIR /build

# Copy dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build server binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o server ./cmd/server

# Runtime stage
FROM alpine:latest

# Install ca-certificates for HTTPS, wget for health checks,
# and tools needed for environment reproduction
RUN apk --no-cache add ca-certificates wget curl docker-cli kubectl helm git

# Install kind for creating local Kubernetes clusters
RUN curl -Lo /usr/local/bin/kind https://kind.sigs.k8s.io/dl/v0.25.0/kind-linux-amd64 && \
    chmod +x /usr/local/bin/kind

WORKDIR /app

COPY --from=builder /build/server /usr/local/bin/reproduction-server

# Copy playbooks for reproduction scenarios
COPY playbooks/ /etc/reproduction/playbooks/

# Create directory for support bundles and fix permissions for non-root user
RUN mkdir -p /var/lib/reproduction/bundles && \
    chown -R 1000:1000 /var/lib/reproduction /etc/reproduction /app

# Reproduction server runs on port 8091 for HTTP transport
EXPOSE 8091

# Run as non-root user
USER 1000:1000

# Health check for Kubernetes probes
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8091/health || exit 1

ENTRYPOINT ["reproduction-server"]
CMD ["serve", "--transport", "http", "--port", "8091", "--playbooks-dir", "/etc/reproduction/playbooks", "--bundle-dir", "/var/lib/reproduction/bundles"]
```

**Step 2: Create `.github/workflows/docker-build.yml`**

```yaml
name: Build and Push Docker Image

on:
  push:
    tags:
      - 'v*'

env:
  REGISTRY: us-central1-docker.pkg.dev/customer-success-386314/apps/customer360

jobs:
  build-reproduction-server:
    name: Build reproduction-server
    runs-on: ubuntu-latest

    permissions:
      contents: read
      id-token: write

    steps:
      - name: Checkout
        uses: actions/checkout@v4

      - name: Google Auth
        id: auth
        uses: google-github-actions/auth@v2
        with:
          workload_identity_provider: ${{ secrets.WIF_PROVIDER }}
          service_account: ${{ secrets.WIF_SERVICE_ACCOUNT }}

      - name: Set up Docker Buildx
        uses: docker/setup-buildx-action@v3

      - name: Authenticate Docker
        run: gcloud auth configure-docker us-central1-docker.pkg.dev --quiet

      - name: Extract tag
        id: tag
        run: echo "tag=${GITHUB_REF#refs/tags/}" >> $GITHUB_OUTPUT

      - name: Build and push
        uses: docker/build-push-action@v5
        with:
          context: .
          platforms: linux/amd64
          push: true
          tags: ${{ env.REGISTRY }}/reproduction-server:${{ steps.tag.outputs.tag }}
          cache-from: type=gha,scope=reproduction-server
          cache-to: type=gha,mode=max,scope=reproduction-server
```

**Step 3: Commit**

```bash
git add Dockerfile .github/
git commit -m "feat: add Dockerfile and CI workflow"
```

---

### Task 9: Full build and test verification

**Step 1: Run all tests**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go test ./...`
Expected: All tests pass

**Step 2: Build all binaries**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && make build && make build-test-playbook && make build-test-code-explorer`
Expected: All binaries build to `bin/`

**Step 3: Verify Docker build**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && docker build -t reproducer-test .`
Expected: Image builds successfully

**Step 4: Run go vet**

Run: `cd /Users/williamkrause/development/customer-success-reproducer-agent && go vet ./...`
Expected: No issues

**Step 5: Commit any go.sum changes**

```bash
git add go.sum
git commit -m "chore: update go.sum"
```

---

### Task 10: Clean up customer360

**Files to delete:**
- `/Users/williamkrause/development/customer360/internal/reproduction/` (entire directory)
- `/Users/williamkrause/development/customer360/cmd/reproduction-server/` (entire directory)
- `/Users/williamkrause/development/customer360/cmd/test-playbook/` (entire directory)
- `/Users/williamkrause/development/customer360/cmd/test-code-explorer/` (entire directory)
- `/Users/williamkrause/development/customer360/playbooks/` (entire directory)
- `/Users/williamkrause/development/customer360/deploy/docker/Dockerfile.reproduction-server`

**Files to modify:**
- `/Users/williamkrause/development/customer360/Makefile` — remove these targets:
  - `build-reproduction-server` (and from `.PHONY` line)
  - `docker-build-reproduction-server` (and from `.PHONY` line)
  - `docker-push-reproduction-server` (and from `.PHONY` line)
- `/Users/williamkrause/development/customer360/.github/workflows/docker-build.yml` — remove:
  - The `build-reproduction-server` job (lines 123-174 approximately)
  - The `build-reproduction-server` from the `needs:` of `update-gitops` job

**Step 1: Delete the moved directories and files**

```bash
rm -rf /Users/williamkrause/development/customer360/internal/reproduction
rm -rf /Users/williamkrause/development/customer360/cmd/reproduction-server
rm -rf /Users/williamkrause/development/customer360/cmd/test-playbook
rm -rf /Users/williamkrause/development/customer360/cmd/test-code-explorer
rm -rf /Users/williamkrause/development/customer360/playbooks
rm /Users/williamkrause/development/customer360/deploy/docker/Dockerfile.reproduction-server
```

**Step 2: Update Makefile**

Remove the `build-reproduction-server`, `docker-build-reproduction-server`, and `docker-push-reproduction-server` targets and their references from `.PHONY` and help text.

**Step 3: Update CI workflow**

Remove the `build-reproduction-server` job and its reference in the `needs:` array.

**Step 4: Run go mod tidy in customer360**

Run: `cd /Users/williamkrause/development/customer360 && go mod tidy`

**Step 5: Verify customer360 still builds**

Run: `cd /Users/williamkrause/development/customer360 && go build ./...`
Expected: Builds successfully (reproduction_mcp.go doesn't import internal/reproduction)

**Step 6: Verify customer360 tests still pass**

Run: `cd /Users/williamkrause/development/customer360 && go test ./...`
Expected: All tests pass

**Step 7: Commit**

```bash
cd /Users/williamkrause/development/customer360
git add -A
git commit -m "refactor: remove reproducer code (moved to customer-success-reproducer-agent)"
```

---

## Execution Notes

- **Task ordering matters:** Task 2.5 (copy playbooks) must happen before Task 3 (job tests reference `../../playbooks`)
- **The `Add()` and `SetExecFunc()` helpers** are the only new code — everything else is copy + package rename + import path updates
- **Test paths:** Some job tests reference `../../playbooks` — after the split this becomes `../../playbooks` from `internal/job/` which is the repo root's `playbooks/` directory. Verify the relative path is correct.
- **Integration tests** require Docker and kind — they'll be skipped in environments without them
