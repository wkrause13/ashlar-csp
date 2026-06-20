# Account Environments & Suggestion System Design

## Overview

Track what environments each customer has, what products and versions are running, platform dependencies (Kubernetes, OpenShift), and operational metrics. An AI-powered sweep worker periodically analyzes interaction data to propose updates via a suggestion system — evidence-based recommendations with source citations that CSMs approve or dismiss inline.

## Goals

- Structured, queryable environment data per account (replacing stale free-text in architecture docs)
- Track Solo products, platform dependencies, versions, and operational scale
- Organize customer contacts into teams linked to environments
- AI-generated suggestions with human-in-the-loop approval (PR-like workflow)
- Direct edit capability alongside suggestion-driven updates

## Data Model

### account_environments

One row per known environment for a company.

| Field | Type | Notes |
|-------|------|-------|
| id | UUID | PK |
| company_id | UUID | FK to companies |
| name | TEXT | "production", "staging", "dev", or custom |
| cloud_provider | TEXT | AWS, GCP, Azure, on-prem, nullable |
| platform | TEXT | EKS, GKE, AKS, OpenShift, vanilla, nullable |
| kubernetes_version | TEXT | nullable |
| node_count | INT | nullable |
| mesh_size | INT | nullable (number of services in mesh) |
| call_volume_estimate | TEXT | nullable, free-text like "~50k RPM" |
| notes | TEXT | nullable, free-form CSM notes |
| created_at | TIMESTAMPTZ | |
| updated_at | TIMESTAMPTZ | |
| updated_by_user_id | UUID | FK to users, nullable |

### environment_products

Products running in an environment.

| Field | Type | Notes |
|-------|------|-------|
| id | UUID | PK |
| environment_id | UUID | FK to account_environments |
| product_name | TEXT | "Gloo Mesh Enterprise", "Istio", etc. |
| product_version | TEXT | nullable |
| distribution | TEXT | "solo", "upstream", nullable |
| is_solo_product | BOOLEAN | Distinguishes licensed products from dependencies |
| features | TEXT[] | Detected feature usage, nullable |
| created_at | TIMESTAMPTZ | |
| updated_at | TIMESTAMPTZ | |
| updated_by_user_id | UUID | FK to users, nullable |

### environment_clusters

Optional cluster-level detail within an environment.

| Field | Type | Notes |
|-------|------|-------|
| id | UUID | PK |
| environment_id | UUID | FK to account_environments |
| name | TEXT | "prod-us-east-1", etc. |
| region | TEXT | nullable |
| kubernetes_version | TEXT | nullable |
| node_count | INT | nullable |
| notes | TEXT | nullable |
| created_at | TIMESTAMPTZ | |
| updated_at | TIMESTAMPTZ | |

### account_teams

Teams within a customer organization. Lives at the account level with optional links to environments.

| Field | Type | Notes |
|-------|------|-------|
| id | UUID | PK |
| company_id | UUID | FK to companies |
| name | TEXT | "Platform Engineering", "SRE", etc. |
| function | TEXT | nullable — "engineering", "ops", "security" |
| notes | TEXT | nullable |
| created_at | TIMESTAMPTZ | |
| updated_at | TIMESTAMPTZ | |
| updated_by_user_id | UUID | FK to users, nullable |

### account_team_members

Junction: contacts assigned to teams.

| Field | Type | Notes |
|-------|------|-------|
| team_id | UUID | FK to account_teams |
| contact_id | UUID | FK to contacts |
| role | TEXT | nullable — "lead", "member" |
| PK | | (team_id, contact_id) |

### account_team_environments

Junction: teams linked to environments.

| Field | Type | Notes |
|-------|------|-------|
| team_id | UUID | FK to account_teams |
| environment_id | UUID | FK to account_environments |
| relationship | TEXT | "manages", "uses", "owns" |
| PK | | (team_id, environment_id) |

### environment_suggestions

Unified suggestion queue for all environment, team, and contact suggestions.

| Field | Type | Notes |
|-------|------|-------|
| id | UUID | PK |
| company_id | UUID | FK to companies |
| suggestion_type | TEXT | See types below |
| target_id | UUID | nullable — existing record being updated |
| proposed_data | JSONB | The suggested changes |
| reasoning | TEXT | LLM-generated explanation |
| source_type | TEXT | "gong_call", "zendesk_ticket", "gmail_email", etc. |
| source_id | UUID | FK to the interaction that provided evidence |
| confidence | FLOAT | 0.0 to 1.0 |
| status | TEXT | "pending", "approved", "dismissed" |
| dismissed_reason | TEXT | nullable — optional reason when dismissed |
| reviewed_by_user_id | UUID | nullable, FK to users |
| reviewed_at | TIMESTAMPTZ | nullable |
| created_at | TIMESTAMPTZ | |

**Suggestion types:**
- `create_environment` — Proposes a new environment
- `update_environment` — Updates fields on an existing environment
- `create_product` — Adds a product to an environment
- `update_product` — Updates product version/features
- `remove_product` — Suggests removing a product
- `create_cluster` — Adds a cluster to an environment
- `update_cluster` — Updates cluster details
- `create_team` — Proposes a new team
- `update_team` — Updates team details
- `add_team_member` — Adds a contact to a team
- `remove_team_member` — Removes a contact from a team
- `create_contact` — Proposes adding a new contact
- `remove_contact` — Proposes removing a contact

**`proposed_data` examples:**

Environment update:
```json
{"kubernetes_version": "1.30", "node_count": 24}
```

New contact:
```json
{"name": "Jake Chen", "email": "jake@acme.com", "title": "Platform Engineer"}
```

New team with members:
```json
{"name": "DevEx Team", "function": "engineering", "member_contact_ids": ["uuid1", "uuid2"]}
```

## Suggestion Workflow

### Lifecycle

```
Pipeline detects signal → Creates suggestion (pending)
                              ↓
              CSM sees inline on account page
                    ↓              ↓              ↓
               [Approve]    [Approve & Edit]   [Dismiss]
                    ↓              ↓              ↓
            Apply proposed    Pre-fill form    Mark dismissed
            data directly     for CSM edits    (optional reason)
                    ↓              ↓
            Record updated    CSM saves edits
```

### Competing Suggestions

When multiple suggestions target the same field on the same record:
- They appear stacked, sorted by confidence (highest first)
- Approving one auto-dismisses the others for that field
- Each shows its own source citation and reasoning

### Manual Edits

CSMs can directly add/edit/delete environments, products, teams, and contacts without going through the suggestion system. All edits are tracked with `updated_by_user_id` and `updated_at` for audit purposes.

## Sweep Worker

### Architecture

New subcommand on the `ai-worker` binary: `./bin/ai-worker environment-sweep`

Follows the sentiment worker convention:
- Job queue pattern with lease-based distributed locking
- Configurable worker pool size
- Batch and watch modes

### Execution Flow

1. **Select accounts due for sweep** — Query accounts not swept in N days (default: 7). Prioritize accounts with recent interaction activity.

2. **Gather context per account:**
   - Current environment data (environments, products, clusters, teams)
   - Recent interaction chunks (last 30 days of tickets, calls, emails)
   - Architecture doc content
   - Current contacts and team memberships

3. **LLM analysis** — Send gathered context to Gemini with structured prompt requesting:
   - New or changed environment details
   - Product version updates
   - Team structure changes
   - New contacts discovered
   - Feature usage signals
   - JSON output with confidence scores and source citations

4. **Deduplication** — Check for existing pending suggestions covering the same field/value. Skip duplicates; update confidence if a new source corroborates an existing suggestion.

5. **Store suggestions** — Write directly to `environment_suggestions` table via sqlc queries (direct DB access, no MCP/REST).

### Configuration

```bash
./bin/ai-worker environment-sweep \
  --workers 3 \              # concurrent account sweeps (default: 3)
  --sweep-interval 7 \       # days between sweeps per account
  --watch \                   # continuous mode (vs. one-time batch)
  --interval 60s              # poll interval in watch mode
```

### Job Tracking

A company-level sweep tracker (either a new table or reusing `interaction_chunk_jobs` with job_type `"environment_sweep"` scoped per company) tracks:
- Last sweep timestamp per company
- Sweep status (queued, processing, completed, failed)
- Number of suggestions generated

## API Endpoints

### Environments

```
GET    /companies/{id}/environments          — List with products, clusters, linked teams
POST   /companies/{id}/environments          — Create environment
PUT    /environments/{id}                     — Update environment
DELETE /environments/{id}                     — Delete environment
```

### Products

```
POST   /environments/{id}/products            — Add product to environment
PUT    /environment-products/{id}             — Update product
DELETE /environment-products/{id}             — Remove product
```

### Clusters

```
POST   /environments/{id}/clusters            — Add cluster to environment
PUT    /environment-clusters/{id}             — Update cluster
DELETE /environment-clusters/{id}             — Remove cluster
```

### Teams

```
GET    /companies/{id}/teams                  — List teams with members
POST   /companies/{id}/teams                  — Create team
PUT    /teams/{id}                            — Update team
DELETE /teams/{id}                            — Delete team
POST   /teams/{id}/members                    — Add member (contact_id + role)
DELETE /teams/{id}/members/{contactId}        — Remove member
POST   /teams/{id}/environments               — Link team to environment
DELETE /teams/{id}/environments/{envId}       — Unlink team from environment
```

### Suggestions

```
GET    /companies/{id}/suggestions            — List pending (filterable by type)
GET    /companies/{id}/suggestions/count      — Pending count (for tab badges)
PUT    /suggestions/{id}/approve              — Approve and apply changes
PUT    /suggestions/{id}/dismiss              — Dismiss (with optional reason body)
```

## MCP Tools

For the kagent agent to read environment data when answering CSM questions in chat:

- `get_account_environments` — Returns structured environment, product, and cluster data
- `get_account_teams` — Returns teams with members and environment links

The sweep worker does NOT use MCP — it writes directly to the database.

## Frontend

### Environments Tab

New tab at `/accounts/{id}/environments` in the existing account detail tab bar.

**Layout:**
- Header: Tab title + `[+ Add Environment]` button + pending suggestion count badge
- Body: Vertical stack of environment cards

**Environment card:**
- **CardHeader**: Environment name (with colored dot indicator), cloud/platform/k8s badges, team link tag, Edit and overflow menu buttons
- **Metrics row**: Node count, mesh size, call volume as compact metric chips
- **Products table**: Product name, version, distribution badge, Solo product badge, feature tags
- **Clusters**: Collapsible section showing cluster cards when expanded
- **Inline suggestions**: Amber left-border accent on `bg-amber-50/50`, showing proposed change, source citation (clickable deep-link to interaction), confidence badge, and Approve / Approve & Edit / Dismiss buttons

**New environment suggestion**: Dashed-border card at bottom of list with amber accent, Approve & Edit creates pre-filled environment form.

### Contacts Tab — Teams Section

Added above the existing contacts table on `/accounts/{id}/contacts`.

**Layout:**
- Section header: "Teams" + `[+ Add Team]` button
- Team cards in a grid (responsive: 1 col mobile, 2 col desktop)

**Team card:**
- Team name, function badge, environment link tags
- Member chips (avatar + name), role indicator for leads
- Edit and overflow menu buttons
- Inline suggestions for team changes (same amber pattern)

**Contact suggestions**: Appear inline near the contacts table — "New contact detected" with source citation and Add Contact / Dismiss actions.

### Suggestion UX Pattern (Shared)

All suggestions share a consistent visual pattern:
- Left border: `border-l-2 border-amber-500`
- Background: `bg-amber-50/50` (light mode)
- Icon: Sparkles or Lightbulb from lucide-react
- Content: Proposed change description, source type + date (clickable), confidence as small badge
- Actions: Approve (check icon), Approve & Edit (pencil icon), Dismiss (x icon)
- Competing suggestions stack vertically; approving one auto-dismisses siblings

## Database Migrations

New migration files:

- `XXX_create_account_environments.up.sql` — environments, products, clusters tables with indexes
- `XXX_create_account_teams.up.sql` — teams, team_members, team_environments junction tables
- `XXX_create_environment_suggestions.up.sql` — suggestion queue table with indexes on (company_id, status)

## Implementation Sequence

1. **Database**: Migrations + sqlc queries for all new tables
2. **REST API**: CRUD handlers for environments, products, clusters, teams, suggestions
3. **Frontend — Environments tab**: Environment cards, product display, cluster collapsible, manual CRUD
4. **Frontend — Teams on Contacts tab**: Team cards, member management, environment links
5. **Suggestion display**: Inline suggestion components on both tabs, approve/dismiss actions
6. **MCP tools**: `get_account_environments`, `get_account_teams` for kagent
7. **Sweep worker**: Environment analysis worker with LLM integration, job queue, dedup logic
8. **Suggestion approval logic**: Backend handlers that apply proposed_data to target records on approve
