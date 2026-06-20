# Investigation Agent Design

## Overview

A new capability for the account-level AI agent that enables it to investigate customer-reported issues. Depending on the nature of the request, the agent either answers directly from documentation, reproduces the issue in an isolated kind cluster, produces a detailed reproduction plan for cases requiring live infrastructure, or identifies what additional information is needed.

## Architecture

### Components

**1. Investigation Router (Insights Agent)**
A decision layer in the agent's system prompt that classifies incoming requests into four modes:
- **Direct Answer** - informational, answered from docs/tickets/knowledge
- **Kind Reproduction** - verifiable using Kubernetes + Solo products in an isolated kind cluster
- **Implementation Plan** - requires live infrastructure (AWS, GCP services, etc.) that cannot be simulated in kind
- **Needs Clarification** - insufficient information to classify or investigate

**2. Reproduction MCP Server**
A Go MCP server running on a dedicated GCE VM with Docker access. Manages kind cluster lifecycle: create, deploy products, execute reproduction steps, collect results. Exposed to the insights agent via Agentgateway.

**3. Reproduction Playbooks**
A `playbooks/` directory in the repo containing per-product YAML templates for common scenarios. The agent uses these as a starting point and adapts dynamically for novel issues using documentation from solo-projects search.

**4. Agentgateway**
Sits in front of the reproduction MCP server on the VM, handling routing, authentication, and transport.

### System Diagram

```
Insights Agent (GKE)
    ├── Portfolio MCP Server (existing - account data tools)
    └── Agentgateway (VM)
            └── Reproduction MCP Server (VM with Docker socket)
                    └── kind clusters (ephemeral)
```

### Products in Scope

All Solo products that can run in kind clusters:
- Kgateway / Gloo Gateway
- Istio / Solo Enterprise for Istio / Gloo Mesh
- Agentgateway
- Kagent
- Gloo Edge

## Investigation Flow

### Step 1: Gather Context

The agent collects: the question/issue description, the account's products in production (from `companyContext`), product versions if mentioned, and any linked ticket/issue content. If triggered from a ticket "Investigate" button, context is pre-populated.

### Step 2: Research

The agent queries solo-projects search for relevant docs, known issues, and similar tickets. This builds understanding before classification.

### Step 3: Classify

The agent applies a structured decision framework embedded in its system prompt:

1. Is this a knowledge question with no reproduction needed? (e.g., "what config option controls X?") -> **Direct Answer**
2. Does the issue involve only components that run in Kubernetes? (Solo products, Envoy, Istio, Gateway API, Kubernetes primitives) -> **Kind Reproduction**
3. Does it require external dependencies? (AWS Lambda, cloud load balancers, external DNS, external IdPs, customer-specific infrastructure) -> **Implementation Plan**
4. Is there not enough information to determine? -> **Needs Clarification** - return specific questions for the CSM to ask the reporter

### Step 4: Confirm (for reproduction)

Before spinning up a kind cluster, the agent presents its plan: "I'd like to reproduce this by deploying Kgateway 2.1 in a kind cluster and testing HTTPRoute with TLS. Proceed?" The user confirms or redirects.

### Step 5: Execute & Report

Based on mode, the agent either answers directly, calls the reproduction MCP server, generates an implementation plan, or returns clarification questions.

## Reproduction MCP Server

### Tools

| Tool | Purpose |
|------|---------|
| `list_available_playbooks` | Discover playbooks and cached product versions |
| `reproduce_issue` | Start a reproduction job |
| `get_reproduction_results` | Poll job status, get results and bundle URL |
| `query_environment` | Run commands against a live cluster |
| `manage_environment` | Extend TTL or teardown |

### Tool: `reproduce_issue`

```
Parameters:
  - product: string (required) - Solo product name
  - version: string (required) - product version
  - playbook_id: string (optional) - specific playbook to use
  - description: string (required) - what to reproduce
  - custom_steps: string[] (optional) - additional steps beyond playbook
  - timeout_minutes: int (optional, default 10)

Returns:
  - job_id: string
  - status: "submitted"
  - estimated_steps: string[] - what the server plans to do
```

### Tool: `get_reproduction_results`

```
Parameters:
  - job_id: string (required)

Returns:
  - status: "pending" | "running" | "completed" | "failed"
  - current_step: string (if running)
  - logs: string[] (command outputs)
  - artifacts: object (kubectl outputs, curl responses, etc.)
  - duration_seconds: int
  - conclusion: string ("reproduced" | "not_reproduced" | "error")
  - bundle_url: string (download link)
  - environment_status: "active" | "expired"
  - environment_expires_at: timestamp
```

### Tool: `query_environment`

```
Parameters:
  - job_id: string (required) - the reproduction job
  - action: string (required) - "exec", "logs", "get", "curl"
  - target: string (required) - pod name, resource, URL, or raw command
  - args: string (optional) - additional arguments

Returns:
  - output: string - command output
  - status: "success" | "error"
  - environment_expires_at: timestamp
```

### Tool: `manage_environment`

```
Parameters:
  - job_id: string (required)
  - action: string (required) - "extend" | "teardown"

Returns:
  - status: string
  - environment_expires_at: timestamp (if extended)
```

### Tool: `list_available_playbooks`

```
Parameters:
  - product: string (optional) - filter by product

Returns:
  - playbooks: array of { id, product, name, versions[], description }
  - cached_images: array of { product, version } - available for local loading
```

### Job Lifecycle

1. Create a kind cluster with a unique name (scoped to the job)
2. Load pre-cached Docker images via `kind load docker-image`
3. Install requested Solo product(s) at specified version via Helm
4. Apply scenario configuration (from playbook or agent-generated steps)
5. Execute test/verification commands
6. Collect logs, kubectl output, and test results
7. Cluster stays active for interactive follow-up (default 2 hours, max 8 hours)
8. Auto-teardown on expiry or explicit teardown

### Constraints

- One cluster per job
- Default timeout: 10 minutes, max: 30 minutes (for reproduction execution)
- Environment TTL: default 2 hours, max 8 hours (idle timer resets on interaction)
- Max concurrent jobs: configurable (start with 3)

### Image Cache Strategy

Pre-cached product images on the VM's Docker daemon for all currently supported versions. On job start, images are loaded into the kind cluster via `kind load docker-image` (seconds vs minutes for registry pulls).

A background cron job periodically pulls new product versions. The `list_available_playbooks` tool exposes which versions are cached so the agent knows what's available.

## Reproduction Playbooks

### Directory Structure

```
playbooks/
├── kgateway/
│   ├── httproute-basic.yaml
│   ├── tls-termination.yaml
│   ├── rate-limiting.yaml
│   └── jwt-auth.yaml
├── istio/
│   ├── ambient-mode.yaml
│   ├── mtls-strict.yaml
│   └── waypoint-proxy.yaml
├── gloo-mesh/
│   ├── multi-cluster-setup.yaml
│   └── workspace-isolation.yaml
├── agentgateway/
│   ├── basic-routing.yaml
│   └── ...
└── _shared/
    ├── kind-cluster.yaml
    └── sample-apps.yaml
```

### Playbook Schema

```yaml
name: httproute-basic
product: kgateway
versions: ["2.0", "2.1", "2.2"]
description: Basic HTTPRoute routing with path and header matching
dependencies:
  - cert-manager: "1.14"
install:
  - helm repo add kgateway https://...
  - helm install kgateway kgateway/kgateway --version {{ version }}
setup:
  - kubectl apply -f {{ scenario_config }}
verify:
  - command: curl -H "Host: example.com" http://localhost:8080/api
    expect: "200"
  - command: kubectl get httproute -o jsonpath='{.status...}'
    expect: "Accepted"
teardown: []  # kind delete handles this
```

The agent selects the closest matching playbook, adapts parameters to the customer's scenario, and can inject additional steps. When no playbook matches, the agent composes steps from scratch using product docs via solo-projects search.

## Investigation Persistence

### Reproduction Bundle

Each reproduction produces a downloadable bundle (tarball/zip) containing:
- `kind-config.yaml` - the kind cluster configuration
- `install.sh` - scripted product installation steps
- `scenario/` - all applied manifests (HTTPRoutes, Gateway configs, test apps)
- `verify.sh` - the verification commands that were run
- `README.md` - human-readable walkthrough of what was tested and found

The CSM can download and share this with the customer for local reproduction.

### Interactive Environments

After reproduction completes, the kind cluster stays active for follow-up investigation. The CSM can ask questions in the chat:
- "What do the gateway logs show?"
- "What happens if you curl with this header?"
- "Show me the envoy config dump"

The agent translates these into commands via the `query_environment` tool and returns results. The idle timer resets on each interaction.

### Database Schema

```sql
CREATE TABLE investigations (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id             UUID NOT NULL REFERENCES companies(id),
    initiated_by           UUID REFERENCES users(id),
    source_type            TEXT,
    source_id              TEXT,
    product                TEXT NOT NULL,
    product_version        TEXT,
    description            TEXT NOT NULL,
    mode                   TEXT NOT NULL,
    status                 TEXT NOT NULL DEFAULT 'pending',
    playbook_id            TEXT,
    job_id                 TEXT,
    conclusion             TEXT,
    summary                TEXT,
    resolution             TEXT,
    bundle_url             TEXT,
    environment_expires_at TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE investigation_logs (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    investigation_id UUID NOT NULL REFERENCES investigations(id),
    step_number      INT NOT NULL,
    command          TEXT NOT NULL,
    output           TEXT,
    status           TEXT NOT NULL,
    executed_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

## Frontend Changes

### AIChat Widget Extensions

- **New suggested prompts** on the support/tickets tab: "Investigate this issue", "Can this be reproduced?"
- **Reproduction status display** - progress card in chat showing current step, elapsed time
- **Results rendering** - collapsible card with conclusion badge, steps taken, expandable log snippets, suggested resolution
- **Implementation plan rendering** - structured checklist with steps, required infrastructure, expected outcomes
- **Clarification rendering** - clear list of follow-up questions the CSM can copy/forward to the customer
- **Bundle download** - link to download the reproduction bundle

### "Investigate" Button on Tickets

On the support tab where Zendesk tickets and GitHub issues are listed, each ticket row gets an "Investigate" action button. Clicking it opens the AIChat widget pre-populated with the ticket subject, description, product, and version.

## Agent System Prompt Additions

The investigation decision framework is added to the existing instructions in `internal/agent/instructions.go`:

1. **Research first** - use solo-projects search to find relevant docs, known issues, and similar tickets before classifying
2. **Classify** using the structured decision framework (direct answer / kind reproduction / implementation plan / needs clarification)
3. **Confirm before reproduction** - present the plan and wait for user confirmation
4. **After reproduction** - synthesize results with a suggested resolution, cross-reference docs for known fixes or workarounds

When triggered from a ticket, the system prompt dynamically includes ticket metadata (title, description, product, version, reporter).

## Infrastructure (Terraform)

Terraform module in `customer-success-shared-infrastructure` repo provisions:

- **GCE Instance** (`e2-standard-8`, 8 vCPU, 32GB RAM) for running concurrent kind clusters
- **Boot disk** (200GB+ SSD) for cached Docker images
- **Service account** scoped to Artifact Registry read, GCS read/write, Cloud Logging
- **Firewall rule** allowing inbound on Agentgateway port from GKE pod CIDR only
- **Static internal IP** for stable connectivity from the insights agent
- **Startup script** installing Docker, kind, Helm, kubectl, Agentgateway, and the reproduction MCP server binary
- **Systemd units** for Agentgateway and reproduction MCP server

### Terraform Variables

```hcl
variable "project_id" {}
variable "region" { default = "us-central1" }
variable "zone" { default = "us-central1-a" }
variable "machine_type" { default = "e2-standard-8" }
variable "disk_size_gb" { default = 200 }
variable "max_concurrent_jobs" { default = 3 }
variable "gke_pod_cidr" {}
variable "products_to_cache" {
  type = list(object({
    name     = string
    versions = list(string)
    registry = string
  }))
}
```

## Insights Agent Configuration

The insights agent gains a second MCP server connection for reproduction tools:

```go
type AgentConfig struct {
    MCPServerCmd       string   // Portfolio MCP (existing)
    MCPServerArgs      []string
    MCPURL             string
    ReproductionMCPURL string   // Agentgateway URL for reproduction MCP server
    ModelName          string
    Logger             *slog.Logger
    MaxIterations      int
}
```

The agent's tool set becomes the union of both MCP servers: portfolio tools for account data, reproduction tools for investigation.

## End-to-End Flows

### Flow 1: Direct Answer

1. CSM asks "What config option controls retry policy in Kgateway?"
2. Agent queries solo-projects search for docs
3. Agent returns the answer with doc references
4. Investigation record saved with mode `direct_answer`

### Flow 2: Kind Reproduction

1. CSM clicks "Investigate" on a Zendesk ticket about HTTPRoute not matching headers in Kgateway 2.1
2. AIChat opens pre-populated with ticket context
3. Agent searches solo-projects for known issues, finds nothing definitive
4. Agent classifies: Kubernetes-native, playbook exists -> kind reproduction
5. Agent presents plan and asks for confirmation
6. CSM confirms
7. Agent calls `reproduce_issue` via Agentgateway
8. Chat shows live progress
9. Reproduction completes - issue confirmed
10. Agent synthesizes conclusion, logs, suggested resolution
11. Environment stays active for 2 hours for follow-up questions
12. CSM downloads reproduction bundle to share with customer
13. Investigation record saved

### Flow 3: Implementation Plan

1. CSM asks about a Gloo Gateway + AWS ALB header forwarding issue
2. Agent searches docs, classifies: requires AWS ALB -> cannot reproduce in kind
3. Agent returns structured implementation plan with prerequisites, setup steps, test commands
4. Investigation record saved with mode `implementation_plan`

### Flow 4: Needs Clarification

1. CSM asks "Customer says routing is broken"
2. Agent determines: not enough info
3. Agent returns specific questions: which product/version, expected vs observed behavior, request to share manifests
4. Investigation record saved with mode `clarification`, updated when CSM returns with answers
