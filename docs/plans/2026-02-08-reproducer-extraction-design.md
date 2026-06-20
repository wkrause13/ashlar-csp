# Reproducer Extraction Design

## Goal

Extract the reproducer/playbook functionality from `customer360` into a standalone repo at `github.com/solo-io/customer-success-reproducer-agent`.

## Decisions

- **Module path**: `github.com/solo-io/customer-success-reproducer-agent`
- **Package structure**: Split `internal/reproduction/` into 5 sub-packages
- **Customer360 cleanup**: Remove all reproducer code, keep MCP client
- **Docker image path**: Keep `us-central1-docker.pkg.dev/customer-success-386314/apps/customer360/reproduction-server` (no deployment changes)
- **CI trigger**: Same `v*` tag pattern
- **Playbooks**: Embedded in new repo

## New Repo Structure

```
customer-success-reproducer-agent/
├── cmd/
│   ├── server/              # Main MCP server binary
│   ├── test-playbook/       # Playbook testing CLI
│   └── test-code-explorer/  # Code explorer test harness
├── internal/
│   ├── playbook/            # Types, YAML loading, base composition
│   ├── job/                 # JobManager, execution, lifecycle
│   ├── tools/               # MCP tool handlers
│   ├── server/              # MCP server setup, transport
│   └── explorer/            # Code exploration tools
├── playbooks/               # All YAML playbook files
├── Dockerfile
├── Makefile
├── go.mod
└── .github/workflows/docker-build.yml
```

## Package Dependency Graph

```
server
  └── tools
        ├── job
        │     └── playbook
        └── explorer
```

## File Mapping

| Current (customer360) | New package |
|---|---|
| `internal/reproduction/playbook.go` | `internal/playbook/` |
| `internal/reproduction/job.go` | `internal/job/` |
| `internal/reproduction/tools.go` | `internal/tools/` |
| `internal/reproduction/server.go` | `internal/server/` |
| `internal/reproduction/code_explorer.go` | `internal/explorer/` |
| `internal/reproduction/repo_config.go` | `internal/explorer/` |
| `internal/reproduction/integration_test.go` | `internal/server/` |

## Customer360 Cleanup

**Remove:**
- `internal/reproduction/` (all files)
- `cmd/reproduction-server/`, `cmd/test-playbook/`, `cmd/test-code-explorer/`
- `playbooks/` (entire directory)
- `deploy/docker/Dockerfile.reproduction-server`

**Update:**
- `Makefile` — remove reproduction targets
- `.github/workflows/docker-build.yml` — remove reproduction job

**Keep unchanged:**
- `internal/api/reproduction_mcp.go` (MCP client, no code dependency)
- `deploy/k8s/kagent/code-explorer-agent.yaml` (points at running server)

## Implementation Steps

1. Initialize new repo — `go.mod`, Makefile, `.gitignore`
2. Copy and split `internal/reproduction/` into 5 sub-packages
3. Copy `cmd/` binaries, update imports
4. Copy `playbooks/` verbatim
5. Copy Dockerfile, adjust build context
6. Copy CI workflow, simplify to single job
7. Verify — `go build ./...` and `go test ./...` pass
8. Clean up customer360 — remove moved files, update Makefile/CI
9. Verify customer360 — builds and tests still pass
