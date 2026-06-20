# Architecture Overview

> **Generated:** 2026-01-05 | **Source:** Exhaustive codebase scan

## System Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              EXTERNAL SERVICES                               │
├──────────────┬──────────────┬──────────────┬──────────────┬─────────────────┤
│  Salesforce  │    Gmail     │   Zendesk    │     Gong     │     Asana       │
│   (CRM)      │  (Email)     │  (Support)   │   (Calls)    │    (Tasks)      │
└──────┬───────┴──────┬───────┴──────┬───────┴──────┬───────┴────────┬────────┘
       │              │              │              │                │
       ▼              ▼              ▼              ▼                ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                           SYNC BINARY (./bin/sync)                          │
│  ┌─────────────┐ ┌─────────────┐ ┌─────────────┐ ┌─────────────┐ ┌────────┐ │
│  │ salesforce/ │ │   google/   │ │  zendesk/   │ │    gong/    │ │ asana  │ │
│  │   client    │ │   client    │ │   client    │ │   client    │ │ client │ │
│  └─────────────┘ └─────────────┘ └─────────────┘ └─────────────┘ └────────┘ │
└─────────────────────────────────────┬───────────────────────────────────────┘
                                      │
                                      ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                        PostgreSQL 17 + pgvector                             │
│  ┌──────────────────────────────────────────────────────────────────────┐   │
│  │ companies │ end_users │ opportunities │ assets │ interactions │ etc │   │
│  └──────────────────────────────────────────────────────────────────────┘   │
│  ┌──────────────────────────────────────────────────────────────────────┐   │
│  │ interaction_chunks (embeddings: vector(1536), sentiment: real)       │   │
│  └──────────────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────┬───────────────────────────────────────┘
                                      │
                    ┌─────────────────┼─────────────────┐
                    │                 │                 │
                    ▼                 ▼                 ▼
┌─────────────────────────┐ ┌─────────────────┐ ┌───────────────────────────┐
│  API BINARY (./bin/api) │ │ AI WORKER       │ │ CLI BINARY (./bin/c360)   │
│  ┌────────────────────┐ │ │ (./bin/ai-wkr)  │ │ ┌───────────────────────┐ │
│  │ internal/api/      │ │ │ ┌─────────────┐ │ │ │ salesforce commands   │ │
│  │ - 95+ endpoints    │ │ │ │ Embedding   │ │ │ │ migrate commands      │ │
│  │ - JWT auth         │ │ │ │ Sentiment   │ │ │ │ status, gmail, etc    │ │
│  │ - CORS middleware  │ │ │ │ (Vertex AI) │ │ │ └───────────────────────┘ │
│  └────────────────────┘ │ │ └─────────────┘ │ └───────────────────────────┘
└───────────┬─────────────┘ └─────────────────┘
            │
            ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                        REACT FRONTEND (web/)                                │
│  ┌───────────────────────────────────────────────────────────────────────┐  │
│  │ React 19 │ TanStack Query │ React Router v7 │ Tailwind │ Radix UI    │  │
│  └───────────────────────────────────────────────────────────────────────┘  │
│  ┌───────────────────────────────────────────────────────────────────────┐  │
│  │ 18 Pages │ 95+ Components │ Auth/Theme Context │ API Client          │  │
│  └───────────────────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────────────────┘
```

## Binary Architecture

### API Server (`cmd/api/`)

The main HTTP server providing REST endpoints for the frontend.

**Key Responsibilities:**
- JWT cookie-based authentication
- CORS handling with credential support
- Route registration and middleware
- Background indexer worker

**Location:** `internal/api/server.go`

```go
type Server struct {
    pool        *pgxpool.Pool
    queries     db.Querier
    logger      *slog.Logger
    mux         *http.ServeMux
    auditLogger *audit.Logger
    sfClient    salesforce.SalesforceClient
    mappings    *salesforce.MappingService
    cache       *salesforce.MappingCache
    indexer     *salesforce.IndexerService
    authConfig  *AuthConfig
    jwtManager  *auth.JWTManager
    // OAuth clients
    googleOAuthClient            *google.OAuthClient
    googleIntegrationOAuthClient *google.OAuthClient
}
```

### Sync Binary (`cmd/sync/`)

Data synchronization workers for external services.

**Sync Commands:**
- `sync salesforce` - Salesforce Account, Contact, Opportunity, Asset
- `sync google` - Gmail emails, Calendar events
- `sync zendesk` - Tickets and comments
- `sync gong` - Calls and transcripts
- `sync asana` - Tasks (mapped to github_issues)

**Key Patterns:**
- Cursor-based incremental sync
- Company domain matching for email assignment
- Interaction creation triggers for AI processing

### AI Worker (`cmd/ai-worker/`)

Processes AI embedding and sentiment analysis jobs.

**Job Types:**
- `embedding` - Generate vector embeddings via Vertex AI
- `sentiment` - Analyze sentiment per interaction chunk

**Processing Flow:**
1. Worker polls `interaction_chunk_jobs` table
2. Loads chunk content from `interaction_chunks`
3. Calls Vertex AI API (gemini-pro)
4. Updates chunk with embedding/sentiment
5. Marks job complete

### CLI Binary (`cmd/cli/`)

Administrative and development utilities.

**Commands:**
- `migrate up/down/status` - Database migrations
- `salesforce describe/list-objects` - SF schema exploration
- `status` - Show sync status
- `gmail` - Gmail debugging tools

## Package Architecture

### Internal Packages

| Package | Purpose |
|---------|---------|
| `internal/api` | HTTP handlers, server, middleware |
| `internal/ai` | AI worker, embedding, sentiment |
| `internal/audit` | Audit logging service |
| `internal/auth` | JWT management, user types |
| `internal/config` | Environment configuration |
| `internal/db` | Generated sqlc code (DO NOT EDIT) |
| `internal/google` | Google OAuth and sync |
| `internal/gong` | Gong API client and sync |
| `internal/interactions` | Interaction processing |
| `internal/migrate` | Migration runner |
| `internal/salesforce` | SF client, sync, mappings |
| `internal/sync` | Sync engine utilities |
| `internal/test` | Test helpers and mocks |
| `internal/zendesk` | Zendesk client and sync |

### Database Layer

**Query Generation:** sqlc

```yaml
# sqlc.yaml
sql:
  - engine: "postgresql"
    queries: "db/queries"
    schema: "db/migrations"
    gen:
      go:
        package: "db"
        out: "internal/db"
        sql_package: "pgx/v5"
```

**Pattern:** Type-safe SQL queries with generated Go code

```sql
-- db/queries/companies.sql
-- name: GetCompanyByID :one
SELECT * FROM companies WHERE id = $1;

-- name: ListCompanies :many
SELECT * FROM companies ORDER BY name LIMIT $1 OFFSET $2;
```

## Authentication Flow

```
┌────────┐      ┌─────────┐      ┌─────────────┐      ┌──────────┐
│ Client │──1──▶│ /login  │──2──▶│ Google OAuth│──3──▶│ Callback │
└────────┘      └─────────┘      └─────────────┘      └────┬─────┘
                                                           │
    ┌──────────────────────────────────────────────────────┘
    │ 4. Verify domain, create/update user, set JWT cookie
    ▼
┌────────────────────────────────────────────────────────────────┐
│ JWT Cookie (auth_token, 7-day expiry, HttpOnly, SameSite=Lax) │
└────────────────────────────────────────────────────────────────┘
```

**User Roles:**
- `admin` - Full access, user management
- `user` - Standard access
- `pending` - Awaiting admin approval

**Auth Middleware:** `internal/api/server.go:authenticateRequest()`

## Data Sync Architecture

### Incremental Sync Pattern

```go
// Cursor-based sync with LastModifiedDate tracking
cursor := getSyncCursor(objectName)
query := fmt.Sprintf("SELECT * FROM %s WHERE LastModifiedDate > %s", objectName, cursor)
records := sfClient.Query(query)
for _, record := range records {
    upsertRecord(record)
}
updateSyncCursor(objectName, lastRecord.LastModifiedDate)
```

### Interaction Processing

When sync creates/updates records with communication content:

1. **Trigger:** Record insert/update fires trigger
2. **Job Creation:** `interaction_jobs` row created
3. **Chunking:** Content split into processable chunks
4. **Embedding:** AI worker generates embeddings
5. **Sentiment:** AI worker analyzes sentiment
6. **Search Ready:** Chunks indexed for vector search

### Company Matching

Email/calendar events matched to companies via:
1. Email domain extraction
2. `company_domains` field matching
3. `end_users.company_id` relationship

## Frontend Architecture

### State Management

| Type | Solution | Usage |
|------|----------|-------|
| Server State | TanStack Query | API data, caching |
| Auth State | React Context | User, roles, tokens |
| Theme State | React Context | Dark/light mode |
| UI State | Local state/hooks | Forms, modals, filters |

### Component Organization

```
web/src/
├── components/
│   ├── ui/              # Radix-based primitives
│   ├── account/         # Account detail components
│   │   ├── tabs/        # Tab content components
│   │   ├── drawer/      # Side drawer views
│   │   └── activity/    # Timeline components
│   ├── data-table/      # Generic data table
│   ├── sentiment-reporting/  # Analytics components
│   └── home/            # Dashboard components
├── pages/               # Route-level components
├── context/             # React contexts
├── hooks/               # Custom hooks
└── api/                 # API client and types
```

### Routing Structure

```tsx
// App.tsx routes
<Route path="/" element={<ProtectedLayout />}>
  <Route index element={<HomePage />} />
  <Route path="accounts/:id/*" element={<AccountLayout />}>
    <Route path="overview" element={<OverviewTab />} />
    <Route path="contacts" element={<PeopleTab />} />
    <Route path="assets" element={<ProductsTab />} />
    <Route path="support" element={<SupportTab />} />
    <Route path="opportunities" element={<OpportunitiesTab />} />
    <Route path="sentiment" element={<SentimentTab />} />
  </Route>
  <Route path="data/:entityType" element={<DataTablePage />} />
  <Route path="sentiment" element={<SentimentReportingPage />} />
  // ... admin routes
</Route>
```

## Deployment Architecture

### Container Images

| Image | Source | Purpose |
|-------|--------|---------|
| `api:latest` | `deploy/Dockerfile.api` | HTTP API server |
| `sync:latest` | `deploy/Dockerfile.sync` | Data sync workers |
| `ai-worker:latest` | `deploy/Dockerfile.ai-worker` | AI processing |
| `cli:latest` | `deploy/Dockerfile.cli` | CLI tools |
| `web:latest` | `deploy/Dockerfile.web` | Frontend (nginx) |

### GitOps Workflow

```
┌──────────────┐    ┌───────────────────────┐    ┌─────────┐
│ Push to main │───▶│ GitHub Actions builds │───▶│ Push to │
│ or tag       │    │ Docker images         │    │ GCR     │
└──────────────┘    └───────────────────────┘    └────┬────┘
                                                      │
┌─────────────────────────────────────────────────────┘
│
▼
┌─────────────────────────────────────────────────────────────┐
│ customer-success-shared-infrastructure repo                  │
│ └── gitops/apps/customer360/                                │
│     ├── kustomization.yaml (image tags)                     │
│     ├── deployment.yaml                                     │
│     └── service.yaml                                        │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
                    ┌───────────────┐
                    │   Argo CD     │ ◀── Auto-sync
                    │   (GKE)       │
                    └───────────────┘
```

## Performance Considerations

### Database Optimizations

- **Indexes:** Full-text search vectors, B-tree on foreign keys
- **Materialized Views:** `account_health_status` for sentiment aggregation
- **Connection Pooling:** pgxpool with configurable pool size
- **Vector Search:** pgvector HNSW indexes for similarity queries

### Caching Strategy

- **Frontend:** TanStack Query with 1-minute stale time
- **Backend:** Field mapping cache (in-memory)
- **API Responses:** No server-side caching (stateless)

### Background Processing

- **Sync Jobs:** Cobra commands with incremental cursors
- **AI Jobs:** Polling-based worker with lock mechanism
- **Indexer:** Background worker checking field mappings

## Triggers Architecture

The triggers system enables automated workflows based on entity state changes, firing actions when conditions become true.

### System Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                         Scheduler                                │
│  - Runs on configurable interval (default 1 min tick)           │
│  - Processes retries before evaluations                         │
│  - Bounded worker pool for concurrent trigger evaluation        │
└─────────────────────┬───────────────────────────────────────────┘
                      │
                      ▼
┌─────────────────────────────────────────────────────────────────┐
│                    TriggerEngine                                 │
│  - Single source of truth for trigger logic                     │
│  - Orchestrates query building, execution, state tracking       │
└──────────┬──────────────┬─────────────────┬─────────────────────┘
           │              │                 │
           ▼              ▼                 ▼
┌──────────────┐  ┌───────────────┐  ┌─────────────────┐
│ QueryBuilder │  │ActionExecutor │  │  StateTracker   │
│ Condition→SQL│  │ Run + retry   │  │ Transition det. │
└──────────────┘  └───────────────┘  └─────────────────┘
```

### Key Design Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Evaluation mode | Scheduled only | Simplifies architecture; no real-time requirements |
| Condition evaluation | SQL-first | Database filters entities; minimal data transfer |
| Repeated firing prevention | State-transition tracking | Fires on entry to matched state, not while in state |
| Failed action handling | Database-backed retry queue | Simple, transactional, no new infrastructure |

### Core Components

| Component | Location | Responsibility |
|-----------|----------|----------------|
| `Scheduler` | `internal/triggers/scheduler.go` | Tick loop, worker pool, retry processing |
| `TriggerEngine` | `internal/triggers/engine.go` | Orchestration, trigger loading |
| `QueryBuilder` | `internal/triggers/query_builder.go` | Condition tree → SQL |
| `StateTracker` | `internal/triggers/state_tracker.go` | Transition detection |
| `ActionExecutor` | `internal/triggers/executor.go` | Action execution, retry queueing |
| `TriggerValidator` | `internal/triggers/validator.go` | Creation-time validation |
| Conditions | `internal/triggers/conditions/*.go` | Per-type SQL generation |
| Actions | `internal/triggers/actions/*.go` | Slack, field mutation, agent invocation |

### Scheduler Flow

```
Every tick (1 minute default):
│
├─1. Process pending retries
│   └─ SELECT * FROM action_retries WHERE next_retry_at <= NOW()
│   └─ For each: execute action, update or delete retry record
│
├─2. Find triggers due for evaluation
│   └─ SELECT * FROM triggers
│      WHERE is_enabled AND last_evaluated_at <= NOW() - interval
│
└─3. For each trigger (concurrent, bounded worker pool):
    │
    ├─ Check rate limit (skip if exceeded)
    ├─ Build SQL query from conditions
    ├─ Execute query → matching entities
    │
    ├─ For each matching entity:
    │   ├─ Check trigger_entity_state
    │   ├─ If was_matched=false → FIRE, set was_matched=true
    │   └─ If was_matched=true → skip (already fired)
    │
    ├─ Reset state for entities that no longer match
    └─ Update trigger.last_evaluated_at
```

### Condition Types

Conditions translate to SQL WHERE clauses:

| Condition Type | SQL Output |
|---------------|------------|
| `field_equals` | `column = $N` |
| `field_not_equals` | `column != $N` |
| `time_before_date` | `column <= NOW() + INTERVAL '$N days'` |
| `time_after_date` | `column >= NOW() - INTERVAL '$N days'` |
| `time_in_stage` | `column = $N AND updated_at <= NOW() - INTERVAL '$M days'` |
| `sentiment_threshold` | Subquery join to interaction_sentiments |
| `severity_threshold` | Subquery join to interaction_sentiments |
| `affect_threshold` | Subquery join to interaction_sentiments |

AND/OR groups become nested SQL with parentheses:

```sql
-- Example: (lifecycle_phase = 'At Risk') AND (renewal within 30 days OR health_score < 50)
SELECT * FROM companies
WHERE (lifecycle_phase = $1)
  AND (
    (next_renewal_date <= NOW() + INTERVAL '30 days')
    OR (csm_health_score < $2)
  )
```

### Action Types

| Action Type | Description |
|-------------|-------------|
| `slack_message` | Send formatted message to Slack webhook |
| `field_mutation` | Update entity field value |
| `agent_invocation` | Trigger AI agent task (future) |

### Safety Mechanisms

1. **Creation-time validation** - Verify webhooks exist, parse configs, generate SQL to catch typos
2. **Rate limiting** - Per-trigger `max_fires_per_hour` (default: 100)
3. **State-transition tracking** - Fires only on false → true transition, prevents repeated firing
4. **Bounded concurrency** - Worker pool limits concurrent evaluations (default: 10 workers)
5. **Retry with backoff** - Failed actions retry: 1m, 2m, 4m, 8m, 16m, then give up

### Database Tables

| Table | Purpose |
|-------|---------|
| `triggers` | Trigger definitions, scheduling config |
| `trigger_conditions` | Hierarchical condition tree |
| `trigger_actions` | Actions to execute when fired |
| `trigger_executions` | Execution history and results |
| `trigger_entity_state` | Per-entity state for transition detection |
| `action_retries` | Queue for failed action retries |
| `slack_webhooks` | Slack webhook configurations |
