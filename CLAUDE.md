# CLAUDE.md

This file provides guidance to AI assistants (Claude, Cursor, etc.) working with the Customer360 codebase.

## Project Overview

Customer360 is a CRM data aggregation platform that syncs data from multiple sources (Salesforce, Zendesk, Asana, Gong, Google Workspace) into a unified PostgreSQL database, with a React frontend for visualization and management.

## Tech Stack

### Backend (Go 1.25+)
- **CLI Framework**: Cobra (`github.com/spf13/cobra`)
- **Database**: PostgreSQL 17 with pgvector extension
- **Database Driver**: pgx/v5 (`github.com/jackc/pgx/v5`)
- **Query Generation**: sqlc (type-safe SQL queries)
- **Migrations**: golang-migrate/v4
- **Logging**: `log/slog` (structured logging)
- **Auth**: JWT with `golang-jwt/jwt/v5`
- **AI/ML**: Google Vertex AI (embeddings via Gemini)
- **MCP**: Model Context Protocol SDK (`github.com/modelcontextprotocol/go-sdk`)

### Frontend (React 19 + TypeScript)
- **Build Tool**: Vite 7
- **Routing**: React Router v7
- **State/Data**: TanStack Query v5
- **Styling**: Tailwind CSS v4 with `@tailwindcss/vite`
- **UI Primitives**: Radix UI components
- **Icons**: Lucide React
- **Class Utils**: clsx + tailwind-merge (via `cn()` helper)

## Quick Reference Commands

```bash
# Development setup
make setup              # Full first-time setup (includes seed data)
make setup-minimal      # Setup without seed data
make check-deps         # Verify required tools are installed
make dev                # Start dev environment (db + migrations + sqlc + build)

# Database
make db-up              # Start PostgreSQL container
make db-down            # Stop PostgreSQL container
make migrate-up         # Apply migrations
make sqlc               # Regenerate Go code from SQL
make seed-load          # Load seed data into local DB
make seed-export        # Export seed data from production (requires prod access)

# Build & Run
make build              # Build all binaries
make build-api          # Build only API binary
make build-sync         # Build only sync binary
make build-ai           # Build only AI worker binary
make build-cli          # Build only CLI binary
make build-mcp-server   # Build MCP server binary
make build-insights-agent # Build insights agent binary

./bin/api serve         # Start API server on :8080
./bin/sync sync salesforce  # Sync Salesforce accounts
./bin/ai-worker embed   # Process embedding jobs
./bin/c360 status       # Show sync status

# Frontend
cd web && npm run dev   # Start Vite dev server (port 5173)
cd web && npm run build # Production build

# Sync commands
make sync               # Sync Salesforce Account data
make sync-all           # Sync all Salesforce objects
make sync-google        # Sync Gmail + Calendar
make sync-zendesk       # Sync Zendesk tickets
make sync-gong          # Sync Gong calls

# Testing
go test ./...           # Run all Go tests
go test ./internal/api  # Run specific package tests

# Deployment (GKE via Argo CD)
make deploy             # Build, push, and deploy Customer360
make deploy-status      # Check pod status

# Kagent Deployment (MCP + Insights Agent)
make deploy-kagent      # Build, push, and deploy Kagent components
make kagent-status      # Check Kagent pod status
make kagent-logs-mcp    # View MCP server logs
make kagent-logs-agent  # View insights agent logs
```

## CI/CD

GitHub Actions automatically builds and pushes Docker images:

- **Merge to main** → Builds all images tagged as `latest`
- **Push version tag** (e.g., `v1.2.3`) → Builds versioned images + updates GitOps repo

```bash
# Create a versioned release
git tag v1.2.3
git push origin v1.2.3
```

See [docs/deployment/github-actions.md](docs/deployment/github-actions.md) for setup and configuration.

## Project Structure

```
customer360/
├── cmd/
│   ├── api/            # API server binary
│   ├── sync/           # Data sync binary
│   ├── ai-worker/      # AI processing worker binary
│   ├── cli/            # CLI utilities binary (c360)
│   ├── mcp-server/     # MCP server binary (kagent)
│   ├── insights-agent/ # Insights agent binary (kagent)
│   └── app/            # Legacy monolithic (deprecated, can be removed)
├── db/
│   ├── migrations/     # SQL migration files (###_name.up.sql, ###_name.down.sql)
│   └── queries/        # sqlc query definitions (.sql files)
├── internal/
│   ├── api/            # HTTP handlers and server
│   ├── agent/          # Insights agent logic
│   ├── ai/             # AI/embedding workers
│   ├── audit/          # Audit logging
│   ├── auth/           # JWT authentication
│   ├── config/         # Environment configuration
│   ├── db/             # Generated sqlc code (DO NOT EDIT)
│   ├── google/         # Google Workspace OAuth & sync
│   ├── gong/           # Gong API client & sync
│   ├── interactions/   # Interaction processing
│   ├── mcp/            # MCP server implementation
│   ├── migrate/        # Migration runner
│   ├── salesforce/     # Salesforce API client
│   ├── sync/           # Sync engine
│   ├── test/           # Test helpers and mocks
│   └── zendesk/        # Zendesk API client
├── web/
│   └── src/
│       ├── api/        # API client (client.ts, types.ts)
│       ├── components/ # React components
│       │   ├── ui/     # Reusable UI primitives
│       │   ├── account/# Account detail components
│       │   └── data-table/ # Data table components
│       ├── context/    # React contexts (Auth, Theme)
│       ├── hooks/      # Custom React hooks
│       ├── lib/        # Utilities (utils.ts with cn())
│       └── pages/      # Route page components
└── deploy/             # Docker and deployment configs
```

## Code Conventions

### Go Backend

**Package Organization:**
- `cmd/` for binary entry points (api, sync, ai-worker, cli)
- `internal/` for all application code (not importable externally)
- Keep packages focused and small

**Naming:**
- Use camelCase for unexported, PascalCase for exported
- Handler functions: `handleXxx` (e.g., `handleListCompanies`)
- Sync functions: `runXxxSync` (e.g., `runSyncSalesforce`)

**Error Handling:**
```go
if err != nil {
    return fmt.Errorf("descriptive context: %w", err)
}
```

**Logging (use slog):**
```go
logger.Info("operation completed", "count", n, "duration", d)
logger.Error("operation failed", "error", err)
```

**Database Queries (sqlc):**
1. Define queries in `db/queries/*.sql`
2. Run `make sqlc` to regenerate `internal/db/*.sql.go`
3. Never edit generated files directly

**Testing (table-driven):**
```go
func TestXxx(t *testing.T) {
    tests := []struct {
        name     string
        input    T
        expected U
    }{
        {"case 1", input1, expected1},
        {"case 2", input2, expected2},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := functionUnderTest(tt.input)
            if result != tt.expected {
                t.Errorf("got %v, want %v", result, tt.expected)
            }
        })
    }
}
```

**Server Options Pattern:**
```go
type ServerOption func(*Server)

func WithAuthConfig(cfg AuthConfig) ServerOption {
    return func(s *Server) {
        s.authConfig = &cfg
    }
}

func NewServer(pool *pgxpool.Pool, logger *slog.Logger, opts ...ServerOption) *Server {
    s := &Server{...}
    for _, opt := range opts {
        opt(s)
    }
    return s
}
```

### React Frontend

**Component Organization:**
- Pages in `src/pages/` (route-level components)
- Reusable components in `src/components/`
- UI primitives in `src/components/ui/`
- Feature components grouped by domain (e.g., `components/account/`)

**Component Patterns:**
```tsx
// Functional components with TypeScript
interface Props {
  id: string;
  onUpdate?: (data: Data) => void;
}

export function ComponentName({ id, onUpdate }: Props) {
  // hooks first
  const { data, isLoading } = useQuery({...});
  
  // handlers
  const handleClick = () => {...};
  
  // early returns for loading/error states
  if (isLoading) return <Loader2 className="animate-spin" />;
  
  // main render
  return <div>...</div>;
}
```

**Data Fetching (TanStack Query):**
```tsx
// Use api client from src/api/client.ts
import { api } from "@/api";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";

// Queries
const { data, isLoading, error } = useQuery({
  queryKey: ["companies", id],
  queryFn: () => api.getCompany(id),
});

// Mutations with cache invalidation
const queryClient = useQueryClient();
const mutation = useMutation({
  mutationFn: (data) => api.updateCompany(id, data),
  onSuccess: () => {
    queryClient.invalidateQueries({ queryKey: ["companies"] });
  },
});
```

**Styling (Tailwind + cn helper):**
```tsx
import { cn } from "@/lib/utils";

<div className={cn(
  "base-classes",
  condition && "conditional-classes",
  className
)} />
```

**Path Aliases:**
- `@/` maps to `src/` (configured in tsconfig and vite.config)

### Database

**Migrations:**
- Location: `db/migrations/`
- Naming: `###_description.up.sql` and `###_description.down.sql`
- Always provide both up and down migrations
- Run `make migrate-sync` to copy to embedded location

**sqlc Queries:**
- Location: `db/queries/*.sql`
- Use named parameters: `$1`, `$2`, etc.
- Include `-- name: QueryName :one|:many|:exec` comments

```sql
-- name: GetCompanyByID :one
SELECT * FROM companies WHERE id = $1;

-- name: ListCompanies :many
SELECT * FROM companies ORDER BY name LIMIT $1 OFFSET $2;

-- name: UpdateCompanyName :exec
UPDATE companies SET name = $2 WHERE id = $1;
```

**pgtype for nullable fields:**
```go
// Use pgtype types for nullable columns
import "github.com/jackc/pgx/v5/pgtype"

type Company struct {
    ID          pgtype.UUID
    Name        string           // NOT NULL
    Description pgtype.Text      // nullable
    CreatedAt   pgtype.Timestamptz
}
```

## Environment Variables

Key environment variables (see `.env.example`):

```bash
DATABASE_URL=postgres://customer360:customer360@localhost:5433/customer360?sslmode=disable

# Authentication
JWT_SECRET=your-secret-key
ALLOWED_EMAIL_DOMAIN=solo.io

# Google OAuth (for login and integrations)
GOOGLE_CLIENT_ID=...
GOOGLE_CLIENT_SECRET=...
GOOGLE_REDIRECT_URI=http://localhost:5174/login

# Salesforce (use SF_ORG_ALIAS for CLI auth, or OAuth2 credentials)
SF_ORG_ALIAS=MyOrg

# AI Features
VERTEX_PROJECT_ID=your-gcp-project
```

## Common Tasks

### Adding a New API Endpoint

1. Add SQL query in `db/queries/<entity>.sql`
2. Run `make sqlc`
3. Add handler in `internal/api/<entity>_handlers.go`
4. Register route in `internal/api/server.go` (`registerRoutes()`)
5. Add TypeScript types in `web/src/api/types.ts`
6. Add API method in `web/src/api/client.ts`

### Adding a New Database Table

1. Create migration files in `db/migrations/`:
   - `###_create_tablename.up.sql`
   - `###_create_tablename.down.sql`
2. Run `make migrate-up`
3. Add queries in `db/queries/tablename.sql`
4. Run `make sqlc`

### Adding a New Sync Source

1. Create package in `internal/<source>/`
2. Implement `client.go` for API interactions
3. Implement `sync.go` with sync logic
4. Add CLI command in `cmd/sync/main.go`
5. Add Makefile target

### Adding a New Playbook

Playbooks live in `playbooks/<product>/<scenario>.yaml` and define reproducible install/setup/verify steps for a product.

**Standalone playbook:**
```yaml
name: single-cluster
product: my-product
versions: ["1.0", "1.1"]
description: Short description of what this sets up
defaults:
  "1.0":
    chart_version: "1.0.5"
  "1.1":
    chart_version: "1.1.2"
install:
  - helm install my-product repo/chart --version {{ chart_version }}
setup:
  - kubectl apply -f sample-app.yaml
verify:
  - command: kubectl get pods -n my-product --no-headers
    expect: "Running"
```

**Composing with a base playbook:**

Use the `base` field to build on an existing playbook. The base playbook's install/setup/verify steps run first, then the child's. This avoids duplicating infrastructure setup across related products.

```yaml
name: single-cluster
product: my-addon
base: my-product/single-cluster    # <product>/<scenario> of the base
versions: ["1.0", "1.1"]
description: My addon on top of my-product
install:
  - helm install my-addon repo/addon-chart
setup:
  - kubectl apply -f addon-config.yaml
verify:
  - command: kubectl get pods -n my-addon --no-headers
    expect: "Running"
```

Composition rules:
- **Step ordering**: base install, child install, base setup, child setup, base verify, child verify
- **Chaining**: bases can reference their own base (A -> B -> C), max depth 10
- **Cross-product**: a child can reference a base from a different product (e.g., `gloo-portal` using `gloo-edge/single-cluster`)
- **Defaults merge**: child defaults override base on key conflict; non-conflicting keys are preserved
- **SkipAutoCluster**: inherited from the root of the chain
- **Circular references**: detected and rejected at resolution time
- The existing `dependencies` field (for external tools like cert-manager) is unrelated to composition

## Observability

### Adding a New Metric

1. Define the metric in `internal/otel/metrics.go`:
   ```go
   var myCounter metric.Int64Counter

   func InitMetrics(ctx context.Context) error {
       var err error
       myCounter, err = meter.Int64Counter(
           "customer360_my_metric",
           metric.WithDescription("Description"),
       )
       return err
   }
   ```

2. Create a helper function:
   ```go
   func RecordMyEvent(label string) {
       if !enabled || myCounter == nil { return }
       myCounter.Add(context.Background(), 1, metric.WithAttributes(
           attribute.String("label", label),
       ))
   }
   ```

3. Use in code:
   ```go
   otel.RecordMyEvent("some_value")
   ```

### Testing Metrics

Run locally and verify:
```bash
# Build and run service
go build ./cmd/api && ./bin/api serve

# In another terminal
curl http://localhost:9090/metrics | grep customer360
```

## Important Notes

- **Never edit files in `internal/db/`** - they are generated by sqlc
- **Run `make sqlc` after changing queries** - generates Go code
- **Frontend runs on port 5174** (Vite dev server)
- **API runs on port 8080** by default
- **No auto-commits** - never automatically commit changes

## Active Technologies

This project uses the following key technologies. Adhere to their patterns and conventions:

- **Language**: Go 1.25+
- **Database**: PostgreSQL 17 with `pgvector` extension
- **ORM**: `sqlc` (Type-safe SQL) + `pgx/v5`
- **Frontend**: React 19, TypeScript, Vite 7
- **UI Framework**: Tailwind CSS v4, Radix UI, TanStack Query v5
- **AI/Agents**: Google Vertex AI (Gemini), Model Context Protocol (MCP)
