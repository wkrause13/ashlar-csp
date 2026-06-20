# Customer360 Documentation

> **Generated:** 2026-01-05 | **Scan Level:** Exhaustive | **Version:** 1.2.0

Customer360 is a CRM data aggregation platform that syncs data from multiple sources (Salesforce, Zendesk, Asana, Gong, Google Workspace) into a unified PostgreSQL database, with a React frontend for visualization and management.

## Quick Links

| Document | Description |
|----------|-------------|
| [Architecture Overview](./architecture.md) | System architecture, components, and data flow |
| [Data Model](./data-model.md) | Database schema, entities, and relationships |
| [API Reference](./api-reference.md) | REST API endpoints and usage |
| [Frontend Guide](./frontend.md) | React components, state management, and patterns |
| [Development Guide](./development/getting-started.md) | Setup, build, and deployment instructions |

## Project Structure

```
customer360/
├── cmd/                    # Binary entry points
│   ├── api/               # HTTP API server
│   ├── sync/              # Data sync workers
│   ├── ai-worker/         # AI/ML processing
│   └── cli/               # CLI utilities (c360)
├── internal/              # Application code
│   ├── api/               # HTTP handlers (95+ endpoints)
│   ├── ai/                # AI/embedding workers
│   ├── auth/              # JWT authentication
│   ├── db/                # Generated sqlc code
│   ├── salesforce/        # Salesforce sync
│   ├── zendesk/           # Zendesk sync
│   ├── google/            # Google Workspace sync
│   └── gong/              # Gong call sync
├── db/
│   ├── migrations/        # SQL migrations (squashed to baseline)
│   └── queries/           # sqlc query definitions
├── web/                   # React frontend
│   └── src/
│       ├── api/           # API client
│       ├── components/    # 95+ React components
│       ├── context/       # Auth, Theme contexts
│       ├── hooks/         # Custom hooks
│       └── pages/         # 18 route pages
└── deploy/                # Docker and K8s configs
```

## Technology Stack

### Backend (Go 1.25+)
- **Framework:** Cobra CLI, net/http
- **Database:** PostgreSQL 17 + pgvector
- **ORM/Query:** pgx/v5, sqlc (type-safe SQL)
- **Auth:** JWT (golang-jwt/v5)
- **AI:** Google Vertex AI (embeddings, sentiment)
- **Observability:** OpenTelemetry, Prometheus

### Frontend (React 19)
- **Build:** Vite 7
- **Language:** TypeScript 5.9
- **Styling:** Tailwind CSS v4
- **Data:** TanStack Query v5
- **Routing:** React Router v7
- **UI:** Radix UI primitives

### Infrastructure
- **Container:** Docker (multi-stage builds)
- **Orchestration:** GKE (Google Kubernetes Engine)
- **CI/CD:** GitHub Actions + Argo CD
- **Registry:** GCP Artifact Registry

## Key Features

1. **Multi-Source Data Sync**
   - Salesforce (Accounts, Contacts, Opportunities, Assets)
   - Google Workspace (Gmail, Calendar)
   - Zendesk (Tickets, Comments)
   - Gong (Calls, Transcripts)
   - Asana (Tasks as GitHub Issues)

2. **AI-Powered Analytics**
   - Interaction embeddings (pgvector)
   - Sentiment analysis per interaction
   - Portfolio health scoring
   - AI chat/search with source citations

3. **Customer 360 Views**
   - Unified activity timeline
   - Sentiment trends and risk scoring
   - CSM dashboards and renewals pipeline
   - Configurable data tables with saved views

4. **Admin Features**
   - Field mapping configuration (Salesforce sync)
   - User role management (admin/user/pending)
   - Activity type configuration
   - Audit logging

## Getting Started

```bash
# First-time setup
make setup

# Start development
make dev

# Run API server
./bin/api serve

# Start frontend
cd web && npm run dev
```

See [Development Guide](./development/getting-started.md) for detailed instructions.

## Deployment

```bash
# Full deployment (build + push + deploy)
make deploy

# Versioned release
make deploy-version VERSION=v1.2.3

# Check status
make deploy-status
```

See [Deployment Guide](./deployment/gke.md) for GKE and GitOps details.

## Related Documentation

- [CLAUDE.md](../CLAUDE.md) - AI assistant instructions
- [conductor/product.md](../conductor/product.md) - Product definition
- [conductor/tech-stack.md](../conductor/tech-stack.md) - Technology choices
- [conductor/workflow.md](../conductor/workflow.md) - Development workflow
