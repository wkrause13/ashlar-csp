# Modular Customer Success Platform Framework — Design Document

**Date:** 2026-03-28
**Status:** Draft
**Author:** Will Krause + Claude

## Executive Summary

Recreate the Customer360 application as a modular, open-architecture framework for building custom CRM and customer success platforms. The framework provides a fixed CRM-shaped core with pluggable integrations, an AI pipeline, a git-backed configuration system, and a component-based frontend — designed to be deployed as single-tenant instances that can be customized and maintained per customer over time.

**Business thesis:** Companies increasingly want bespoke software now that tools like Claude Code exist. This framework solves the baseline data integration, auth, and reporting requirements, enabling rapid customization per customer with low ongoing maintenance cost and recurring maintenance revenue.

---

## 1. Architecture Overview

The framework is structured as three layers:

### 1.1 Core Engine (single Go binary)

- HTTP API server with auth, routing, middleware
- Database schema management (migrations, sqlc)
- AI pipeline (chunking, embedding, sentiment, search)
- Trigger scheduler and evaluator
- Plugin manager (discovers, health-checks, and orchestrates plugins)
- Interaction stream publisher (webhooks/events for external consumers)
- MCP server (exposes platform data to AI agents)
- Git-backed configuration reconciler
- Dashboard engine

### 1.2 Plugins (separate processes, any language, HTTP API contract)

- **Entity adapters** — Pull entity data (companies, contacts, etc.) from external systems
- **Interaction adapters** — Pull interaction data (emails, tickets, calls) from external systems
- **Communication adapters** — Push outbound messages through external channels (email, Slack, Marketo)
- **Trigger actions** — Execute side effects when triggers fire (Slack, webhooks, custom)

### 1.3 Frontend (React app)

- Component library of reusable UI primitives and domain widgets
- Page templates for common views
- Configurable dashboard system with admin-managed widgets
- Three-tier theming (design tokens, className overrides, render slots)
- Per-customer composition and customization

**Key constraint:** The core engine is the only component that talks to the database. Plugins never touch the database directly — they push/pull data through the core's API. This keeps the data layer clean and makes plugins truly swappable.

---

## 2. Two-Repo Model

### 2.1 Core Framework Repo (shared, versioned)

Published as a versioned Go module. All customers consume the same core. No forks, no per-customer patches.

```
cs-framework/
├── cmd/
│   └── c360/              # CLI binary
├── pkg/
│   ├── engine/            # Core engine (API server, auth, plugin manager)
│   ├── ai/                # AI pipeline
│   ├── mcp/               # MCP server
│   ├── ingest/            # Ingest API
│   ├── triggers/          # Trigger engine
│   ├── dashboards/        # Dashboard engine
│   ├── permissions/       # RBAC system
│   ├── reconciler/        # Git → DB config reconciler
│   └── ui/                # Frontend component library + templates
├── db/
│   ├── migrations/
│   └── queries/
└── go.mod                 # github.com/yourorg/cs-framework
```

### 2.2 Customer Project Repo (one per customer)

Each customer gets their own repo containing all customizations, configuration, and runtime config.

```
acme-cs-platform/
├── main.go                 # Entry point — imports core, registers customizations
├── go.mod                  # requires github.com/yourorg/cs-framework v1.4.0
│
├── config/
│   └── platform.yaml       # Developer-managed platform config
│
├── custom/
│   ├── adapters/           # Custom adapter source code (if any)
│   ├── mcp/                # Custom MCP tools
│   ├── chunking/           # Custom chunking strategies
│   ├── frontend/
│   │   ├── components/     # Custom React components
│   │   ├── widgets/        # Custom dashboard widgets
│   │   ├── pages/          # Page compositions
│   │   └── theme.css       # Brand theme
│   └── manifest.yaml       # Declares all customizations
│
├── runtime-config/         # Git-backed admin config (managed by UI)
│   ├── triggers/
│   ├── field-mappings/
│   ├── activity-types/
│   ├── dashboards/
│   ├── roles/
│   └── campaigns/
│
├── Dockerfile
├── docker-compose.yaml
└── README.md
```

### 2.3 Customer Project Entry Point

```go
// main.go
package main

import (
    "github.com/yourorg/cs-framework/pkg/engine"
    custommcp "acme-cs-platform/custom/mcp"
    customchunk "acme-cs-platform/custom/chunking"
)

func main() {
    app := engine.New(
        engine.WithConfig("config/platform.yaml"),
        engine.WithRuntimeConfigRepo("runtime-config/"),
        engine.WithCustomMCPTools(custommcp.Register),
        engine.WithCustomChunking(customchunk.Register),
        engine.WithFrontendDir("custom/frontend/"),
    )
    app.Run()
}
```

### 2.4 Framework Upgrades

```bash
# In customer project repo
go get github.com/yourorg/cs-framework@v1.5.0
go build ./...          # Compiler catches breaking changes
c360 migrate up         # Apply new migrations
c360 config validate    # Check runtime config against new schema
# Test, then deploy
```

---

## 3. Plugin System

### 3.1 Design Principles

- Plugins are separate processes communicating via HTTP/JSON
- Plugins can be written in any language (Go preferred for code reuse)
- Adapters are autonomous — they manage their own sync schedule and state
- Core controls nothing about how adapters fetch data; it only receives normalized data on its ingest API
- No dynamic discovery or hot-loading — plugins are declared in config and require restart

### 3.2 Two Data Types, Two Adapter Patterns

**Entity data** (companies, contacts, opportunities, assets, renewals, teams):
- Multiple sources can contribute entity data simultaneously
- Each source is authoritative for specific entity types or fields (field-level authority)
- Bidirectional sync is supported (adapters can accept pushes back to external systems)
- Examples: Salesforce owns company.name and company.arr; a product database owns company.assets

**Interaction data** (emails, calls, tickets, meetings, messages):
- Many sources simultaneously
- Unidirectional, append-mostly
- All normalize into a common shape: text content, participants, timestamp, source metadata
- Relationship to entities resolved by participant matching (email, domain, phone)
- Feed the AI pipeline: chunking → embeddings → sentiment

### 3.3 Entity Adapter Contract

```
GET  /schema
  Returns:
  - entity_types: What types this adapter provides (company, contact, etc.)
  - field_authority: Which fields this adapter is authoritative for, per entity type
  - capabilities: { bidirectional: true/false }

GET  /health
  Returns: { status: "healthy" | "degraded" | "unhealthy" }

POST /sync  (optional — for force-sync from UI)
  Triggers the adapter to sync immediately
  Adapter pushes results to core's ingest API

POST /push/{entity_type}  (optional — for bidirectional sync)
  Receives records changed locally, pushes to external system
```

Adapters manage their own sync schedule (polling interval, webhook listeners, etc.) and push data to core's ingest API when they have it.

### 3.4 Interaction Adapter Contract

```
GET  /schema
  Returns:
  - source_types: What interaction sources this adapter provides (e.g., "zendesk_ticket")
  - participant_matching: How to resolve participants to entities (email, phone, domain)
  - default_chunking: Recommended chunking strategy for this source

GET  /health

POST /sync  (optional — for force-sync from UI)
```

### 3.5 Communication Adapter Contract (Outbound)

```
GET  /schema
  Returns:
  - channel_name: "gmail", "marketo", "slack"
  - capabilities: [send_html, send_plain, attachments, open_tracking, bulk]
  - rate_limit: { max_per_second: 10, max_per_day: 2000 }
  - recipient_format: "email" | "slack_user_id" | "phone"

GET  /health

POST /send
  Receives:
  - recipient (resolved to channel-specific format)
  - rendered message (subject, body, format)
  - campaign_id (for tracking)
  Returns:
  - delivery_id, status: queued|sent|failed, error

POST /status
  Receives: delivery_ids
  Returns: per-delivery status updates (delivered, opened, bounced)
```

### 3.6 Trigger Action Contract

```
GET  /schema
  Returns:
  - action_name, description
  - config_schema: JSON Schema defining action configuration
  - permissions: Additional RBAC permissions this action introduces

GET  /health

POST /execute
  Receives: trigger context (entity, condition match, action config)
  Returns: success/failure + details
```

### 3.7 Core Ingest API

The central data entry point that all adapters push to:

```
POST /ingest/entities
  Accepts: Batch of normalized entity records with source and authority metadata
  Core handles: upsert, deduplication, field authority resolution, audit trail

POST /ingest/interactions
  Accepts: Batch of normalized interactions
  Core handles: upsert, deduplication, AI pipeline dispatch (chunking, embedding, sentiment)
```

### 3.8 Plugin Registration

Plugins are declared in `config/platform.yaml`:

```yaml
adapters:
  - name: salesforce
    type: entity
    url: http://localhost:9001
    auth:
      method: bearer
      token: "${SF_ADAPTER_TOKEN}"

  - name: zendesk
    type: interaction
    url: http://localhost:9002
    auth:
      method: bearer
      token: "${ZD_ADAPTER_TOKEN}"

  - name: gmail
    type: communication
    url: http://localhost:9003
    auth:
      method: oauth2_client_credentials
      token_url: "https://oauth2.googleapis.com/token"
      client_id: "${GOOGLE_CLIENT_ID}"
      client_secret: "${GOOGLE_CLIENT_SECRET}"

trigger_actions:
  - name: slack-notify
    url: http://localhost:9010
    auth:
      method: bearer
      token: "${SLACK_ACTION_TOKEN}"
```

### 3.9 Pre-Built Adapters

Common integrations ship as versioned container images:

- `cs-adapter-salesforce`
- `cs-adapter-hubspot`
- `cs-adapter-zendesk`
- `cs-adapter-gmail`
- `cs-adapter-gong`
- `cs-adapter-slack`

Customers reference the version they want in `docker-compose.yaml` or K8s manifests.

---

## 4. Core Data Model

### 4.1 Primary Entities

| Table | Core Fields | Notes |
|-------|-------------|-------|
| `companies` | name, domain, health_status, arr, owner, territory, renewal_date, custom_fields (JSONB) | Central entity |
| `contacts` | name, email, phone, title, company_id, custom_fields (JSONB) | People |
| `opportunities` | name, stage, amount, close_date, company_id, custom_fields (JSONB) | Deals |
| `assets` | name, product_family, status, company_id, custom_fields (JSONB) | Products owned |
| `renewals` | company_id, renewal_date, amount, status, custom_fields (JSONB) | Renewal tracking |
| `teams` | company_id, members, roles | Account teams |
| `tasks` | title, description, status, assignee, company_id, due_date | Action items |
| `activity_logs` | company_id, type, subject, content, date | Custom activities |

### 4.2 Interaction Layer

| Table | Purpose |
|-------|---------|
| `interactions` | Unified interaction records: company_id, source_type, source_id, content, participants, timestamp, sentiment, severity |
| `interaction_chunks` | Chunked content with pgvector embeddings for semantic search |
| `source_data` | JSONB storage for source-specific structured data linked to the interaction |

### 4.3 System Tables

| Table | Purpose |
|-------|---------|
| `users` | Internal platform users |
| `roles` | RBAC role definitions |
| `role_permissions` | Permissions assigned to roles |
| `user_roles` | Role assignments |
| `field_mappings` | External field → core schema mappings, per adapter |
| `sync_cursors` | Adapter-managed sync state |
| `triggers` | Automation rules |
| `dashboards` | Dashboard definitions |
| `dashboard_widgets` | Widget configurations |
| `campaigns` | Outbound communication campaigns |
| `campaign_recipients` | Per-recipient delivery tracking |
| `activity_types` | Custom activity type definitions |
| `api_keys` | API authentication (scoped) |
| `audit_logs` | Change tracking with attribution |

### 4.4 Extension via JSONB

Every primary entity has a `custom_fields JSONB` column. This allows per-customer field extensions without schema changes. Custom fields are:
- Defined via field mappings (admin-managed)
- Queryable in the dashboard builder
- Subject to field-level RBAC
- Automatically registered with permission pattern `view:field:{entity}:custom:{field_name}`

---

## 5. AI Pipeline

### 5.1 Pipeline Stages

1. **Chunking** — Split interaction content into chunks (strategy varies by source)
2. **Embedding** — Generate vector embeddings, store in pgvector
3. **Sentiment** — Analyze for sentiment, severity, affect via LLM
4. **Indexing** — Update search indexes and materialized views

### 5.2 Provider Configuration

```yaml
ai:
  providers:
    embedding:
      provider: vertex    # or openai, ollama
      model: text-embedding-004
    sentiment:
      provider: vertex
      model: gemini-2.0-flash
  search:
    similarity_threshold: 0.75
```

### 5.3 Per-Source Pipeline Configuration

Each interaction source can be individually configured for AI processing:

```yaml
ai:
  pipeline:
    default: enabled

    sources:
      zendesk_ticket:
        enabled: true
        chunking: thread       # Chunk by message boundary
        embed: true
        sentiment: true
        weight: 1.0

      gong_call:
        enabled: true
        chunking: speaker      # Chunk by speaker turn
        embed: true
        sentiment: true
        weight: 1.5            # Higher search relevance

      gmail_email:
        enabled: true
        chunking: message      # One chunk per email, strip quoted text
        embed: true
        sentiment: false
        weight: 1.0

      slack_message:
        enabled: true
        chunking: window       # Aggregate into time-windowed chunks
        window_size: 30m
        embed: true
        sentiment: false
        weight: 0.5

      calendar_event:
        enabled: false         # Skip AI entirely
```

### 5.4 Built-In Chunking Strategies

| Strategy | Behavior | Best For |
|----------|----------|----------|
| `thread` | Split on message/reply boundaries | Tickets, threaded conversations |
| `speaker` | Split on speaker changes | Call transcripts |
| `message` | One chunk per message, strip quotes | Email |
| `window` | Aggregate into time-windowed chunks | Chat, Slack |
| `fixed` | Token-count splitting with sentence boundaries | Fallback |

Custom chunking strategies are Go interfaces registered in the customer project.

### 5.5 Weighting

The `weight` field is a multiplier applied during semantic search scoring. Higher-weighted sources rank higher in search results without changing the embedding model.

### 5.6 Processing Flow

```
Interaction ingested via ingest API
    → Is source type enabled? (allow/block)
        → No: store interaction, skip AI. Done.
        → Yes: select chunking strategy (source config or adapter default)
            → Chunk the content
            → Embed? (per-source config)
                → Yes: generate embeddings with configured provider
            → Sentiment? (per-source config)
                → Yes: analyze with configured provider
            → Apply weight for search scoring
```

### 5.7 Interaction Stream (Export)

For customers needing custom processing, the core publishes enriched interaction events:

- **Webhook mode** — POST enriched payloads (interaction + related entity data + AI enrichments) to configured URLs
- **Pull mode** — `/stream/interactions` endpoint with cursor-based pagination

```yaml
stream:
  webhooks:
    - url: https://customer-system.example.com/webhook
      events: [interaction.created, interaction.enriched]
```

No message broker required. If a customer outgrows HTTP webhooks, they add a broker on their receiving side.

---

## 6. Authentication & Authorization

### 6.1 User Authentication (OIDC)

The core supports OIDC as the identity protocol. Any OIDC-compliant provider works (Google, Microsoft, Okta, Auth0, Keycloak).

```yaml
auth:
  session:
    type: jwt
    secret: "${JWT_SECRET}"
    expiry: 24h

  identity:
    provider: oidc
    issuer_url: "https://accounts.google.com"
    client_id: "${OIDC_CLIENT_ID}"
    client_secret: "${OIDC_CLIENT_SECRET}"
    redirect_uri: "${OIDC_REDIRECT_URI}"
    scopes: [openid, email, profile]

    claims_filter:
      email_domain: acme.com        # Optional restriction
```

Non-OIDC protocols (SAML, LDAP) are handled by an auth adapter — a separate process that handles the protocol-specific handshake and issues tokens the core understands.

### 6.2 Service Authentication (Core ↔ Adapter)

Each adapter connection declares its auth method:

```yaml
auth:
  method: bearer
  token: "${ADAPTER_TOKEN}"

# or
auth:
  method: mtls
  cert: /certs/client.pem
  key: /certs/client-key.pem
  ca: /certs/ca.pem

# or
auth:
  method: oauth2_client_credentials
  token_url: "https://partner.example.com/oauth/token"
  client_id: "${CLIENT_ID}"
  client_secret: "${CLIENT_SECRET}"
  scopes: [read]
```

Adapters authenticate to core's ingest API using scoped API keys.

### 6.3 RBAC — Permission Model

Permissions are `resource:action` strings organized in a hierarchy:

```
permissions
├── resource:action                    # What you can do
│   ├── companies:read
│   ├── companies:update
│   ├── triggers:create
│   ├── triggers:update
│   ├── triggers:delete
│   ├── dashboards:create
│   ├── dashboards:update
│   ├── dashboards:delete
│   ├── dashboards:share
│   ├── field_mappings:manage
│   ├── campaigns:create
│   ├── campaigns:send
│   ├── campaigns:delete
│   ├── adapters:force_sync
│   ├── settings:manage
│   └── roles:manage
│
├── view:page:{page}                   # What pages you see
│   ├── view:page:accounts
│   ├── view:page:reporting
│   ├── view:page:triggers
│   ├── view:page:campaigns
│   └── view:page:settings
│
├── view:tab:{context}:{tab}           # What tabs within a page
│   ├── view:tab:account:interactions
│   ├── view:tab:account:opportunities
│   └── view:tab:account:sentiment
│
├── view:widget:{widget}               # What dashboard widgets
│   ├── view:widget:nps_score
│   └── view:widget:churn_model
│
└── view:field:{entity}:{field}        # What data fields
    ├── view:field:company:arr
    ├── view:field:contact:email
    └── view:field:company:custom:nps_score
```

Wildcards supported at every level: `view:field:company:*`, `view:page:*`, `view:tab:account:*`.

### 6.4 Permission Registration

**Core registers its permissions at startup.** Custom code registers additional permissions:

```go
// Custom MCP tool
permissions.Register("churn_report", []string{"read", "export"})
```

```tsx
// Custom widget
registerWidget({
  type: "nps_score",
  permissions: ["nps_data:read"],
  viewPermission: "view:widget:nps_score",
});
```

Adapters declare their permissions in their `/schema` response:

```json
{
  "permissions": [
    { "resource": "jira", "actions": ["force_sync", "configure"] }
  ]
}
```

### 6.5 Field-Level Enforcement

Field visibility is enforced at the API layer, not just the UI. If a user lacks `view:field:company:arr`, the API strips that field from the response before sending it. Dashboard widgets, table columns, exports, and MCP tools all respect field permissions automatically.

### 6.6 Roles

Roles are admin-managed collections of permissions, git-backed via the UI:

```yaml
# runtime-config/roles/admin.yaml
name: Admin
description: Full platform access
permissions:
  - "*"

# runtime-config/roles/cs-manager.yaml
name: CS Manager
description: Full account access, no system config
permissions:
  - companies:read
  - companies:update
  - contacts:read
  - contacts:update
  - triggers:create
  - triggers:update
  - dashboards:create
  - dashboards:update
  - dashboards:share
  - campaigns:create
  - campaigns:send
  - view:page:accounts
  - view:page:reporting
  - view:page:triggers
  - view:page:campaigns
  - view:tab:account:*
  - view:widget:*
  - view:field:company:*
  - view:field:contact:*

# runtime-config/roles/executive.yaml
name: Executive
description: Read-only reporting access
permissions:
  - companies:read
  - contacts:read
  - view:page:accounts
  - view:page:reporting
  - view:field:company:name
  - view:field:company:health_status
  - view:field:company:renewal_date

# runtime-config/roles/support-rep.yaml
name: Support Rep
description: Account and contact access, no financials
permissions:
  - companies:read
  - contacts:read
  - view:page:accounts
  - view:field:company:name
  - view:field:company:health_status
  - view:field:contact:name
  - view:field:contact:email
```

Framework ships with three default roles: `admin`, `user`, `viewer`.

---

## 7. Git-Backed Configuration (Netlify Model)

### 7.1 Principle

Admin-managed configuration uses the UI as a facade over git. Every admin action produces a git commit. The database is a runtime cache; git is the source of truth.

### 7.2 Flow

```
Admin clicks "Create Trigger" in UI
    → API validates the config
    → Writes trigger as YAML to runtime-config/triggers/
    → Commits: "Create trigger: at-risk-slack-alert (admin@acme.com)"
    → Reconciler syncs git → database
    → Runtime picks up the change
```

### 7.3 Config Repo Structure

```
runtime-config/
├── triggers/
│   ├── at-risk-slack-alert.yaml
│   ├── renewal-reminder.yaml
│   └── high-severity-ticket.yaml
├── field-mappings/
│   ├── salesforce-company.yaml
│   └── salesforce-contact.yaml
├── activity-types/
│   ├── customer-call.yaml
│   └── internal-review.yaml
├── dashboards/
│   ├── executive-overview.yaml
│   └── cs-team-daily.yaml
├── roles/
│   ├── admin.yaml
│   ├── cs-manager.yaml
│   └── executive.yaml
└── campaigns/
    └── renewal-reminder.yaml
```

Each admin-managed object is a single YAML file named by slug. Diffs are clean — creates are added files, edits are single-file changes, deletes remove files.

### 7.4 Git Backend

Default: local git repo on disk managed by the platform. No external hosting required.

```yaml
config_repo:
  type: local
  path: /data/config
```

Optional: GitHub or GitLab for PR workflows and external visibility.

```yaml
config_repo:
  type: github
  repo: acme-corp/cs-platform-config
  branch: main
  token: "${GITHUB_TOKEN}"
```

### 7.5 Reconciler

A lightweight loop in the core platform:
1. Watches the config repo for new commits
2. Diffs current database state against git
3. Applies changes to the database
4. Runs on startup (full sync) and on every commit (incremental)

The database is always rebuildable from git.

### 7.6 Source of Truth Split

| Config | Managed By | Source of Truth | History |
|--------|-----------|----------------|---------|
| Platform settings | Developer | Git (platform.yaml) | Git history |
| Adapter config | Developer | Git (platform.yaml) | Git history |
| AI pipeline config | Developer | Git (platform.yaml) | Git history |
| Auth config | Developer | Git (platform.yaml) | Git history |
| Theme | Developer | Git (theme.css) | Git history |
| Triggers | Customer admin | Git (via UI) | Git history + audit trail |
| Field mappings | Customer admin | Git (via UI) | Git history + audit trail |
| Activity types | Customer admin | Git (via UI) | Git history + audit trail |
| Dashboards | Customer admin | Git (via UI) | Git history + audit trail |
| Roles | Customer admin | Git (via UI) | Git history + audit trail |
| Campaigns | Customer admin | Git (via UI) | Git history + audit trail |
| Saved views | End user | Database | None needed |
| User sessions | System | Database | None needed |
| Sync cursors | Adapters | Database | None needed |

---

## 8. Trigger System

### 8.1 Trigger Structure

```yaml
# runtime-config/triggers/at-risk-slack-alert.yaml
name: at-risk-slack-alert
description: Notify #cs-alerts when an account goes at-risk
enabled: true
created_by: admin@acme.com

condition:
  type: field_change
  entity: company
  field: health_status
  to: at_risk

actions:
  - type: slack_message
    channel: "#cs-alerts"
    template: |
      :warning: *{{ .company.name }}* is now at-risk
      ARR: ${{ .company.arr }}
      Owner: {{ .company.owner }}

  - type: create_task
    title: "Review at-risk account: {{ .company.name }}"
    assignee: "{{ .company.owner }}"
    due_in: 3d
```

### 8.2 Built-In Condition Types

| Condition | Behavior |
|-----------|----------|
| `field_change` | A field changed to/from a specific value |
| `threshold` | A numeric field crosses a boundary |
| `time_based` | Something hasn't happened within a window (inactivity) |
| `interaction_created` | A new interaction matches criteria (source, sentiment, keywords) |

### 8.3 Built-In Action Types

| Action | Behavior |
|--------|----------|
| `slack_message` | Send templated message to Slack channel/DM |
| `webhook` | POST payload to a URL |
| `create_task` | Create a task in the platform |
| `update_field` | Mutate a field on the entity |

Custom trigger actions are plugin processes (Section 3.6).

### 8.4 Evaluation

The trigger engine runs on a configurable interval (default 5 minutes). For `field_change` and `threshold`, it compares current state against previous evaluation. For `time_based`, it queries inactivity windows. For `interaction_created`, it processes new interactions since last run.

---

## 9. Communication System (Outbound)

### 9.1 Campaign Model

Campaigns are the core abstraction for outbound communication:

```yaml
# runtime-config/campaigns/renewal-reminder.yaml
name: renewal-reminder
channel: gmail
status: draft

audience:
  filter:
    renewal_date_within: 30d
    contact_role: [primary, executive_sponsor]

template:
  subject: "Upcoming renewal for {{ .company.name }}"
  body: |
    Hi {{ .contact.first_name }},

    Your {{ .company.name }} renewal is coming up
    on {{ .company.renewal_date | date "Jan 2, 2006" }}.

    Let's schedule time to discuss.

schedule:
  type: manual   # or "cron: 0 9 * * MON"
```

### 9.2 Flow

```
Admin creates campaign in UI
    → Selects channel (Gmail, Marketo, Slack)
    → Defines audience filter
    → Writes template with variable substitution
    → Previews with sample data
    → Sends

Core resolves recipients
    → Renders template per recipient
    → Calls communication adapter POST /send (batched, respecting rate limits)
    → Tracks delivery status
    → Periodically polls adapter POST /status for updates
```

### 9.3 Interaction Loop

Outbound messages sent through communication adapters can flow back in as interactions. The Gmail interaction adapter picks up sent emails on its next sync. The platform tracks both sides of the conversation.

---

## 10. Dashboard System

### 10.1 Widget Types

| Widget | Purpose |
|--------|---------|
| KPI Card | Single number with trend |
| Table | Filtered, sorted entity list with selectable columns |
| Bar Chart | Grouped aggregation |
| Line Chart | Metric over time |
| Pie/Donut | Distribution |
| List | Ranked items |

### 10.2 Widget Configuration

```yaml
widget:
  type: bar_chart
  title: "Accounts by Health Status"

  data:
    entity: company
    filters:
      - field: arr
        op: gte
        value: 50000
    group_by: health_status
    aggregate: count

  display:
    colors:
      healthy: green
      needs_attention: amber
      at_risk: red
```

### 10.3 Query Builder UI

1. Pick entity type (Companies, Contacts, Opportunities, Interactions, Tasks)
2. Add filters (field + operator + value — UI knows field types, offers appropriate operators)
3. Choose visualization (table, chart type, KPI)
4. Configure grouping/aggregation (group by field, count/sum/avg)
5. Pick time range (for time-series charts)

**No arbitrary SQL.** The query builder works against known entity types with known relationships. Every query is generated by the framework and guaranteed safe.

### 10.4 Dashboard Layout

Dashboards use a grid layout. Admins drag widgets to arrange, resize as needed.

```yaml
# runtime-config/dashboards/executive-overview.yaml
name: Executive Overview
created_by: admin@acme.com
layout:
  columns: 12
  widgets:
    - id: total-arr
      type: kpi_card
      position: { x: 0, y: 0, w: 3, h: 2 }
      config: { ... }

    - id: health-distribution
      type: bar_chart
      position: { x: 3, y: 0, w: 5, h: 4 }
      config: { ... }

    - id: at-risk-accounts
      type: table
      position: { x: 0, y: 4, w: 12, h: 6 }
      config: { ... }
```

### 10.5 Cross-Entity Queries

The dashboard builder understands entity relationships. Admins can build widgets like "interaction count per company, filtered to companies with ARR > $100k." Constrained to one level of relationship depth to prevent expensive queries.

### 10.6 Custom Widgets

Custom dashboard widgets live in the customer repo and register with the framework:

```tsx
// custom/frontend/widgets/NpsScoreWidget.tsx
import { registerWidget } from "@cs-framework/dashboards";

registerWidget({
  type: "nps_score",
  name: "NPS Score Tracker",
  icon: "gauge",
  permissions: ["nps_data:read"],
  viewPermission: "view:widget:nps_score",
  configSchema: {
    time_range: { type: "date_range", default: "90d" },
  },
  component: NpsScoreWidget,
});
```

Custom widgets appear in the widget picker alongside built-in types.

---

## 11. Frontend Architecture

### 11.1 Three Layers

**UI Primitives** (`components/ui/`) — Buttons, dialogs, dropdowns, tables, inputs. Built on Radix UI. Domain-agnostic.

**Domain Components** (`components/domain/`) — Reusable widgets that understand the core data model:
- CompanyList, CompanyDetail, InteractionTimeline, SentimentChart
- ContactList, TaskBoard, OpportunityPipeline, ActivityLog
- SearchResults, TriggerBuilder, CampaignComposer, DashboardBuilder

Each fetches its own data via TanStack Query and is self-contained.

**Page Templates** (`pages/templates/`) — Pre-built layouts composing domain components:
- DashboardTemplate, AccountDetailTemplate, ListTemplate
- ReportingTemplate, SettingsTemplate

### 11.2 Theming — Three Tiers

**Tier 1: Design Tokens** (zero code changes)

```css
/* custom/frontend/theme.css */
:root {
  --color-primary: 262 80% 50%;
  --color-background: 0 0% 100%;
  --color-surface: 0 0% 98%;
  --color-border: 0 0% 90%;
  --color-text: 0 0% 9%;
  --color-text-muted: 0 0% 45%;
  --color-success: 142 76% 36%;
  --color-warning: 38 92% 50%;
  --color-danger: 0 84% 60%;
  --radius-sm: 0.25rem;
  --radius-md: 0.5rem;
  --radius-lg: 0.75rem;
  --font-sans: "Söhne", system-ui, sans-serif;
  --font-mono: "JetBrains Mono", monospace;
}
```

**Tier 2: className Props** (per-instance Tailwind overrides)

```tsx
<CompanyList className="border-none shadow-lg" />
<InteractionTimeline companyId={id} itemClassName="border-b-0 gap-4" />
```

**Tier 3: Render Slots** (structural customization)

```tsx
<CompanyDetail
  companyId={id}
  renderHeader={(company) => <CustomHeader company={company} />}
  renderHealthBadge={(status) => <CustomBadge status={status} />}
/>
```

### 11.3 Per-Customer Page Composition

```tsx
// custom/frontend/pages/account-detail.tsx
import { AccountDetailTemplate } from "@cs-framework/templates";
import { CustomRiskScore } from "../components/CustomRiskScore";

export function AccountDetail({ id }: { id: string }) {
  return (
    <AccountDetailTemplate
      companyId={id}
      tabs={["interactions", "contacts", "opportunities", "tasks"]}
      headerExtras={<CustomRiskScore companyId={id} />}
    />
  );
}
```

---

## 12. MCP Server

### 12.1 Core Tools

| Tool | Purpose |
|------|---------|
| `get_portfolio_stats` | Account counts, ARR, health distribution |
| `filter_accounts` | Query by health, ARR, renewal, territory, products, owner |
| `get_account_details` | Deep account info (contacts, tasks, interactions, sentiment) |
| `search_portfolio_interactions` | Semantic search using pgvector |
| `select_accounts` | Curate account subsets from search results |
| `get_negative_interactions` | Surface negative sentiment interactions |

### 12.2 Custom MCP Tools

Registered in the customer project as Go functions:

```go
// custom/mcp/tools.go
func Register(s *mcp.Server) {
    permissions.Register("churn_report", []string{"read", "export"})
    s.RegisterTool("get_churn_risk_report", churnRiskHandler)
    s.RegisterTool("find_upsell_candidates", upsellHandler)
}
```

### 12.3 Transport

- stdio for local development (Claude Code, CLI agents)
- HTTP for deployed environments

Optional component — customers not using AI agents don't deploy it.

---

## 13. Customization Tracking

### 13.1 Manifest File

Every customization is declared in `custom/manifest.yaml`:

```yaml
customer: acme-corp
framework_version: 1.4.0
last_upgraded: 2026-03-15

customizations:
  config:
    - path: config/platform.yaml
      description: "Platform config with Salesforce + Zendesk adapters"

  theme:
    - path: frontend/theme.css
      description: "Acme brand colors, Söhne font"

  backend:
    - path: backend/mcp/churn_tools.go
      type: mcp_tool
      registers: [get_churn_risk_report, find_upsell_candidates]
      description: "Custom churn analysis tools"

    - path: backend/chunking/jira_chunker.go
      type: chunking_strategy
      registers: [jira_ticket]
      description: "Jira-specific chunking"

  frontend:
    - path: frontend/components/AcmeRiskScore.tsx
      type: component
      description: "Custom risk score widget on account detail"

    - path: frontend/widgets/NpsScoreWidget.tsx
      type: dashboard_widget
      registers: [nps_score]
      description: "NPS score tracking widget"

    - path: frontend/pages/account-detail.tsx
      type: page_override
      overrides: account-detail
      description: "Account detail with custom risk score tab"

  permissions:
    - resource: churn_report
      actions: [read, export]
      source: backend/mcp/churn_tools.go

    - resource: nps_data
      actions: [read]
      source: frontend/widgets/NpsScoreWidget.tsx

  adapters:
    - name: salesforce
      source: adapters/salesforce/
      language: go
      description: "Salesforce adapter with custom field mappings"

    - name: jira
      source: adapters/jira/
      language: python
      description: "Custom Jira integration"
```

### 13.2 CLI Tooling

```bash
c360 manifest validate     # Check all declared files exist, all custom/ files are declared
c360 manifest diff         # Show what changed since last framework upgrade
c360 config validate       # Check runtime config against current framework schema
c360 config export --all   # Snapshot runtime config to YAML
c360 config import         # Restore runtime config from snapshot
```

---

## 14. Deployment & Provisioning

### 14.1 Customer Project Scaffolding

```bash
c360 init acme-cs-platform
```

Generates a working instance with zero customization — PostgreSQL, migrations, API server, frontend running with core defaults.

### 14.2 Local Development

```bash
cd acme-cs-platform
docker compose up -d          # Start postgres + adapters
c360 migrate up               # Apply schema
c360 dev                      # Start API + frontend dev servers
```

### 14.3 docker-compose.yaml

```yaml
services:
  app:
    build: .
    ports: ["8080:8080"]

  postgres:
    image: pgvector/pgvector:pg17

  salesforce-adapter:
    image: ghcr.io/yourorg/cs-adapter-salesforce:v1.2.0
    environment:
      - SF_CLIENT_ID=${SF_CLIENT_ID}
      - CORE_INGEST_URL=http://app:8080/ingest

  zendesk-adapter:
    image: ghcr.io/yourorg/cs-adapter-zendesk:v1.0.0
    environment:
      - ZD_API_TOKEN=${ZD_API_TOKEN}
      - CORE_INGEST_URL=http://app:8080/ingest
```

### 14.4 Production

The framework is unopinionated about deployment target. Dockerfile builds a single binary + frontend. Deploy to K8s, Cloud Run, a VM, etc.

---

## 15. Scope — What's In and What's Out

### In Scope (Framework)

- Companies, contacts, opportunities, assets, renewals, teams
- Interaction ingestion + unified timeline
- AI pipeline (embeddings, sentiment, semantic search)
- Tasks and activity logs
- Trigger/automation engine
- Auth (OIDC + RBAC with field-level permissions)
- MCP server for AI agent access
- Field mappings
- Communication campaigns (outbound messaging)
- Configurable dashboards with query builder
- Git-backed configuration system
- CLI tooling (init, migrate, config, manifest)

### Out of Scope (Solo.io-Specific, Dropped)

- Environment tracking (clusters, products, feature usage)
- Bug report parsing
- Snapshot ingestion
- Architecture docs
- Account360/Hivemind proxy
- Investigations

---

## 16. Design Principles

1. **Simplicity over flexibility** — Every feature should be the simplest version that solves the problem. Add complexity only when a customer demands it.
2. **Core never forks** — All customers run the same framework. Customization happens through extension points, never by editing core.
3. **Git is the source of truth** — All configuration is version-controlled, diffable, and reproducible.
4. **Plugins are processes** — No shared memory, no dynamic loading. HTTP/JSON between components. Simple to debug, test, and replace.
5. **The database is a runtime cache** — For admin-managed config, git owns the truth. The database is rebuildable from git + adapters.
6. **AI is configurable, not optional** — The AI pipeline is a core differentiator but every aspect is configurable per source and can be disabled entirely.
7. **YAGNI** — Build for current requirements. Multi-tenancy, plugin marketplaces, and custom entity types are future work, not day-one features.
