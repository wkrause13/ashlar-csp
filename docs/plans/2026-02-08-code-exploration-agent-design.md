# Code Exploration Agent Design

## Overview

Extends the investigation system (see `2026-02-05-investigation-agent-design.md`) with the ability to explore product source codebases during ticket investigation. An agent analyzing a customer ticket can search product source code to understand where errors originate, how features are implemented, and what logic surrounds the reported behavior — then use that understanding to pick the right playbook and customize reproduction steps.

## Goals

1. Agent can search and read source code of Solo.io product repos (gloo-mesh, kgateway, gloo-edge, solo-istio, etc.) at the customer's specific version
2. Code exploration results inform playbook selection and custom reproduction steps
3. Context window stays clean — raw code stays in the explorer agent, investigation agent receives concise summaries

## Architecture: Two-Agent Model

The investigation capability is split into two agents instead of one monolithic agent:

```
Insights Agent (existing, GKE)
    ├── Portfolio MCP Server (existing - account data)
    └── Investigation Agent (new, VM via A2A)
            ├── Reproduction MCP Server (existing - playbooks, jobs)
            │       └── Code exploration tools (new)
            └── Code Explorer Agent (new, VM via A2A)
                    └── Reproduction MCP Server (same - code tools only)
```

### Code Explorer Agent

A focused agent whose only job is answering questions about product source code.

**Inputs (via A2A message):**
- `product` — which codebase to explore
- `version` — which version tag
- `question` — natural language, e.g., "Where is this error emitted: 'CA secret missing required key tls.key'?"

**Outputs (via A2A response):**
- A concise summary: file locations, relevant function signatures, call chain, and explanation of the logic
- Typically 200-500 tokens regardless of how many files were read internally

**System prompt characteristics:**
- You are a source code navigation agent. You have access to search, read, list, and find-definition tools across multiple product repositories.
- Languages: Go (primary), Rust, TypeScript, YAML
- Always cite file paths and line numbers in responses
- Summarize findings concisely — the caller does not need raw file contents

**Why a separate agent:**
- Code exploration generates a lot of tokens (reading 5-10 files with context). Isolating it prevents the investigation agent's context from filling up with raw source code.
- The code explorer returns a concise summary (a few hundred tokens) instead of raw file contents (potentially thousands).
- Reusable — CSMs asking "how does feature X work?" or "what changed between versions?" could use the same agent outside of investigation context.

### Investigation Agent

Orchestrates the full investigation workflow. Connects to:
- **Portfolio MCP** — customer environment, architecture docs, ticket details
- **Reproduction MCP** — playbooks, job execution, environment management
- **Code Explorer Agent** — via A2A, for codebase questions

**Workflow:**

1. **Ticket Analysis** — Extract product, version, error strings from ticket + customer context (architecture doc, products in production)
2. **Code Exploration** — Ask the code explorer 1-3 targeted questions to understand where the reported error/behavior originates
3. **Playbook Selection** — With code-level understanding, pick the best base playbook and craft informed custom steps
4. **Reproduction** — Execute via reproduction MCP, report results

## New MCP Tools

Four tools added to the reproduction server, all operating on mounted git repos. These are stateless and read-only — they don't interact with the job manager, clusters, or any mutable state.

### `search_code`

The workhorse tool. Searches across a repo at a specific version tag.

```
Input:
  product: string        # required — maps to repo via config
  version: string        # optional — resolved to latest matching tag; defaults to latest
  pattern: string        # required — regex pattern (ripgrep syntax)
  glob: string           # optional — file filter (e.g., "*.go", "**/*_test.go")
  max_results: int       # optional — default 20

Output:
  matches: [{file, line_number, line_content, context_before, context_after}]
```

Implementation: `git grep -n -E <pattern> <resolved_tag> -- <glob>`. Falls back to `git grep -F` for literal strings if regex compilation fails.

### `read_code_file`

Read a file at a specific version.

```
Input:
  product: string
  version: string
  path: string           # file path relative to repo root
  start_line: int        # optional
  end_line: int          # optional

Output:
  content: string        # file content with line numbers
  total_lines: int
```

Implementation: `git show <tag>:<path>`, then slice by line range.

### `list_code_directory`

Browse repository structure at a version.

```
Input:
  product: string
  version: string
  path: string           # directory path, defaults to root

Output:
  entries: [{name, type (file|dir), size}]
```

Implementation: `git ls-tree <tag> <path>/`.

### `find_definition`

Lightweight symbol lookup. No LSP or module downloads required — uses regex patterns tuned to common declaration forms.

```
Input:
  product: string
  version: string
  symbol: string         # function, type, method, struct, trait name
  language: string       # optional — inferred from file extension if glob provided
  glob: string           # optional — narrow search scope

Output:
  definitions: [{file, line_number, kind (func|type|method|interface|struct|trait|class), signature}]
```

**Language-specific patterns:**

| Language   | Declaration patterns matched |
|------------|------------------------------|
| Go         | `^func `, `^type `, method receivers `^func (r *Receiver)` |
| Rust       | `^fn `, `^struct `, `^enum `, `^trait `, `^impl ` |
| TypeScript | `^export function `, `^export class `, `^export interface `, `^export type ` |
| YAML       | Not applicable — use `search_code` for CRD schemas and Helm templates |

Implementation: `git grep -n -E <declaration_pattern> <tag> -- <glob>`, filtered by symbol name.

## Repo Management

### Host Layout

Product repos are cloned on the host VM and bind-mounted into the reproduction server container.

```
Host:      /opt/solo-repos/<repo>/
Container: /repos/<repo>/ (read-only bind mount)
```

```
/opt/solo-repos/
├── gloo-mesh/
│   └── .git/
├── kgateway/
│   └── .git/
├── gloo-edge/
│   └── .git/
├── solo-istio/
│   └── .git/
├── gloo-mesh-enterprise/
│   └── .git/
└── ...
```

### Docker Bind Mount

```yaml
# docker-compose.yml
services:
  reproduction-server:
    volumes:
      - /opt/solo-repos:/repos:ro
      - ./repo-config.yaml:/etc/reproduction/repos.yaml:ro
```

### Version-Aware Access (Git-Native)

All code tools use git plumbing commands (`git show`, `git grep`, `git ls-tree`) against tag refs. No checkout switching, no worktrees, no dependency installation.

When the agent requests "gloo-mesh version 2.10", the tool resolves it to the latest matching tag (e.g., `v2.10.4`) by listing tags matching the pattern and sorting by semver.

### Repo Config

A YAML config file maps product names (as customers know them) to repo paths and tag conventions.

```yaml
# /etc/reproduction/repos.yaml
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

### Repo Sync Process

A lightweight cron job on the host VM keeps repos up to date.

```bash
#!/bin/bash
# /opt/solo-repos/sync.sh — runs every 30 minutes via cron
for repo in /opt/solo-repos/*/; do
  [ -d "$repo/.git" ] || continue
  cd "$repo"
  git fetch --all --tags --prune 2>&1 | logger -t repo-sync
done
```

Since the code tools use `git show <tag>:<path>` and `git grep <pattern> <tag>`, a `fetch` is all that's needed. No checkout, no branch switching. New tags become available immediately.

**Initial setup (one-time, per repo):**
```bash
cd /opt/solo-repos
git clone https://github.com/solo-io/gloo-mesh.git
git clone https://github.com/solo-io/kgateway.git
# ... etc
```

## Implementation Plan

### New Files

```
internal/reproduction/
├── code_explorer.go       # Tool handlers: search_code, read_code_file,
│                          #   list_code_directory, find_definition
├── repo_config.go         # Loads repos.yaml, resolves version tags to git tags
└── code_explorer_test.go  # Unit tests for tag resolution, pattern matching

deploy/agents/
├── code-explorer.yaml     # Code explorer agent system prompt + MCP config
└── investigation.yaml     # Investigation agent system prompt + MCP config

deploy/docker/
└── repo-sync.sh           # Cron script for host VM
```

### Modified Files

```
internal/reproduction/server.go   # Register 4 new MCP tools
deploy/docker/docker-compose.yml  # Add /repos bind mount, agent containers
deploy/docker/Dockerfile.reproduction-server  # Add ripgrep to image
```

### Implementation Order

1. **Repo config + tag resolution** (`repo_config.go`) — Load config, resolve "2.10" to "v2.10.4"
2. **Code tools** (`code_explorer.go`) — Implement the four tool handlers using git plumbing
3. **MCP registration** (`server.go`) — Wire tools into the existing MCP server
4. **Code explorer agent** (`code-explorer.yaml`) — System prompt, connects to reproduction MCP
5. **Investigation agent** (`investigation.yaml`) — System prompt, connects to reproduction MCP + code explorer via A2A
6. **Docker/deployment** — Bind mount, docker-compose, repo-sync cron
7. **Testing** — Unit tests for tag resolution and pattern matching, integration test with a sample repo

## Example Investigation Flow

**Ticket:** "After upgrading to Gloo Mesh 2.10, certificate rotation fails with error: 'reconcile CA cert: secret gloo-mesh/relay-tls missing required field tls.key'"

**Phase 1 — Ticket Analysis (Investigation Agent):**
- Product: gloo-mesh, Version: 2.10
- Error string: "reconcile CA cert: secret gloo-mesh/relay-tls missing required field tls.key"
- Customer architecture doc shows: multicluster setup, 3 clusters, cert-manager managed

**Phase 2 — Code Exploration (via Code Explorer Agent):**

Investigation agent asks: "Where is the error 'missing required field tls.key' emitted in gloo-mesh v2.10?"

Code explorer:
1. `search_code(product="gloo-mesh", version="2.10", pattern="missing required field")` — finds match in `pkg/certs/reconciler.go:142`
2. `read_code_file(product="gloo-mesh", version="2.10", path="pkg/certs/reconciler.go", start_line=120, end_line=170)` — reads surrounding context
3. `find_definition(product="gloo-mesh", version="2.10", symbol="reconcileCACert")` — finds it's called from `pkg/certs/controller.go:89`

Returns to investigation agent: "This error is emitted in `pkg/certs/reconciler.go:142` inside `reconcileCACert()`. The function expects the relay-tls secret to contain both `tls.crt` and `tls.key` fields. It's called by the main reconcile loop in `pkg/certs/controller.go:89` on every cert rotation interval. The secret is typically created by cert-manager's Certificate CR."

**Phase 3 — Playbook Selection (Investigation Agent):**
- Picks `gloo-mesh/certificate-rotation` playbook (bases on `gloo-mesh/multicluster`)
- Adds custom step: create relay-tls secret missing the `tls.key` field to trigger the exact error path
- Runs reproduction, confirms the error is reproducible
- Suggests resolution: check cert-manager Certificate CR output format, ensure `privateKey` section is present

## Future Enhancements

- **gopls integration** — If repos have dependencies pre-downloaded, enable LSP for precise go-to-definition and find-references. Requires Go module cache management.
- **RAG layer** — Index repo code into pgvector for semantic search when the agent doesn't have an exact string to grep for (e.g., "how does certificate rotation work?"). Adds chunking pipeline and embedding freshness concerns.
- **Version diffing** — `diff_versions` tool that shows what changed between two version tags for a file or package. Useful for "it worked on 2.9, broke on 2.10" investigations.
- **Cross-repo search** — Search across multiple repos simultaneously when the issue spans products (e.g., gloo-mesh + solo-istio interaction).
