# Getting Started

Local development setup for Customer360.

## Prerequisites

- **Go 1.25+** - [Install](https://go.dev/doc/install)
- **Node.js 20+** - [Install](https://nodejs.org/)
- **Docker & Docker Compose** - [Install](https://docs.docker.com/desktop/)
- **sqlc** - `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`
- **Salesforce CLI** (optional) - `brew install --cask salesforcedx-sfdx-cli`

## Clone and Setup

```bash
# Clone the repository
git clone <repository-url>
cd customer360

# Install Go dependencies
go mod download

# Copy environment template
cp .env.example .env

# Edit .env with your credentials
# For local dev, you typically need:
# - DATABASE_URL (or use default for docker-compose)
# - Salesforce credentials (SF_ORG_ALIAS or OAuth2)
```

## Full Setup (One Command)

```bash
make setup
```

This runs: `deps` → `db-up` → `migrate-up` → `sqlc` → `build`

## Start Services

### Database

```bash
# Start PostgreSQL in Docker
make db-up

# Check database is running
docker compose ps

# View database logs
make db-logs
```

The database runs on `localhost:5433` with:
- **User**: `customer360`
- **Password**: `customer360`
- **Database**: `customer360`

### Migrations

```bash
# Apply migrations
make migrate-up

# Check migration status
make migrate-status

# Rollback one migration
make migrate-down
```

### Build

```bash
# Build all binaries
make build

# Build individual components
make build-api      # API server
make build-sync     # Sync worker
make build-ai       # AI worker
make build-cli      # CLI (c360)
```

### Run API Server

```bash
# Start API server on port 8080
./bin/api serve

# Or use the Makefile target
make serve
```

The API server:
- Serves frontend static files on `/*`
- Serves API on `/api/*`
- Runs on `http://localhost:8080`

### Run Frontend (Dev Mode)

```bash
cd web

# Install dependencies (first time only)
npm install

# Start Vite dev server on port 5173
npm run dev
```

The Vite dev server:
- Runs on `http://localhost:5173`
- Hot module replacement enabled
- Proxies API requests to `http://localhost:8080`

## First Sync

### Configure Salesforce

**Option A: Salesforce CLI (Recommended)**

```bash
# Login to Salesforce
sf org login web --alias MyOrg

# Set in .env
SF_ORG_ALIAS=MyOrg
```

**Option B: OAuth2 Connected App**

Edit `.env` with your credentials:
```bash
SF_CLIENT_ID=your_client_id
SF_CLIENT_SECRET=your_client_secret
SF_USERNAME=your_username
SF_PASSWORD=your_password+security_token
```

### Discover Field Mappings

```bash
# Describe Account object to see available fields
./bin/c360 salesforce describe Account

# Filter to find specific fields
./bin/c360 salesforce describe Account --filter="ICP"
./bin/c360 salesforce describe Account --filter="Churn"
```

### Run Sync

```bash
# Sync Salesforce Accounts (default)
make sync

# Sync all Salesforce objects
make sync-all

# Sync specific objects
./bin/sync sync salesforce --objects Account,Contact

# Other sources
make sync-google    # Gmail + Calendar
make sync-zendesk   # Zendesk tickets
make sync-asana     # Asana tasks
make sync-gong      # Gong calls
```

### Check Status

```bash
./bin/c360 status
```

Output:
```
Sync Status:
--------------------------------------------------------------------------------
Source    Object      Last Modified Cursor      Last Sync               Records
--------  --------    --------------------      ---------               ------
salesforce Account     2024-12-25T10:00:00Z     2024-12-25T10:05:00Z    1523
salesforce Contact     2024-12-25T09:55:00Z     2024-12-25T09:58:00Z    3421

Record Counts:
----------------------------------------
companies: 1523
end_users: 3421
opportunities: 0
assets: 0
tasks: 0
```

## Development Workflow

### Making Code Changes

**Backend (Go):**

```bash
# Edit code in internal/
# Rebuild
make build-api

# Server restarts automatically if using a runner like air
# Otherwise, restart manually
./bin/api serve
```

**Frontend (React):**

```bash
cd web
# Vite dev server has hot reload, just save your file
npm run dev
```

**Database Queries:**

```bash
# 1. Edit query in db/queries/*.sql
# 2. Regenerate Go code
make sqlc

# 3. Implement handler using new query
# 4. Rebuild
make build-api
```

### Running Tests

```bash
# Run all tests
go test ./...

# Run specific package
go test ./internal/api

# Run with coverage
go test -cover ./...

# Short tests (skip integration)
go test ./... -short
```

### Useful Commands

```bash
make help              # Show all available commands
make db-down           # Stop PostgreSQL
make db-reset          # Reset database (down + up)
make clean             # Clean build artifacts
make sqlc              # Regenerate sqlc code
```

## Troubleshooting

### Database Connection Issues

```bash
# Check if Postgres is running
docker compose ps

# Restart Postgres
make db-down
make db-up

# Check logs
make db-logs
```

### sqlc Generation Issues

```bash
# Verify sqlc is installed
sqlc version

# Regenerate explicitly
make sqlc

# Check sqlc.yaml configuration
cat sqlc.yaml
```

### Port Already in Use

```bash
# Check what's using the port
lsof -i :8080   # API server
lsof -i :5173   # Vite dev server
lsof -i :5433   # PostgreSQL

# Kill the process if needed
kill -9 <PID>
```

## Next Steps

- Read the [Architecture Overview](../architecture/overview.md) to understand the system
- See [CLAUDE.md](../../CLAUDE.md) for code conventions and patterns
- Check [GKE Deployment](../deployment/gke.md) for production deployment
