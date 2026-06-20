# System Architecture Overview

Customer360 is a distributed system that aggregates CRM data from multiple sources into a unified PostgreSQL database. The system is split into multiple specialized binaries for modularity and scalability.

## Components

```
┌─────────────────────────────────────────────────────────────────────┐
│                          GKE Cluster                                 │
│                                                                      │
│  ┌─────────────┐  ┌──────────────┐  ┌─────────────────────────┐   │
│  │    Web      │  │     API      │  │      Sync Workers       │   │
│  │  (Nginx +   │  │   (Go)       │  │  ┌──────────────────┐   │   │
│  │   React)    │◄─┤   HTTP/JSON  │──┤──│  Salesforce      │   │   │
│  │             │  │   :8080      │  │  │  Zendesk         │   │   │
│  └─────────────┘  └──────┬───────┘  │  │  Asana           │   │   │
│                          │           │  │  Gong            │   │   │
│                          │           │  │  Google Workspace│   │   │
│                          │           │  └──────────────────┘   │   │
│                          │           │                          │   │
│                          │           │  ┌──────────────────┐   │   │
│                          │           │  │   AI Worker      │   │   │
│                          │           │  │   (embeddings)   │   │   │
│                          │           │  └──────────────────┘   │   │
│                          │           └──────────┬───────────────┘   │
│                          └──────────────────────┼───────────────┘   │
│                                                 │                   │
│                                                 ▼                   │
│                          ┌─────────────────────────────────────┐   │
│                          │         PostgreSQL 17               │   │
│                          │    (with pgvector extension)        │   │
│                          └─────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────┘
```

## Binaries

### API Server (`cmd/api`)

The main HTTP server that serves both the frontend and API endpoints.

- **Port**: 8080
- **Responsibilities**:
  - Serve static frontend files
  - REST API for CRUD operations
  - JWT authentication
  - CORS handling
- **Routes**:
  - `GET /api/*` - API endpoints
  - `GET /*` - Frontend static files

### Sync Worker (`cmd/sync`)

Handles data synchronization from external sources.

- **Run via**: CronJobs in GKE, or `./bin/sync sync <source>` locally
- **Sources**: Salesforce, Zendesk, Asana, Gong, Google Workspace
- **Sync Strategy**:
  - Incremental using `LastModifiedDate` cursors
  - Upsert pattern (create or update)
  - Stores both typed columns and raw JSON

### AI Worker (`cmd/ai-worker`)

Processes AI-related tasks such as generating embeddings.

- **Run via**: CronJobs in GKE, or `./bin/ai-worker embed` locally
- **Responsibilities**:
  - Generate embeddings via Google Vertex AI
  - Process embedding job queue
- **Uses**: pgvector for similarity search

### CLI (`cmd/cli`)

Command-line utilities for operations and management.

- **Binary name**: `c360`
- **Commands**:
  - `c360 migrate up/down` - Database migrations
  - `c360 status` - Sync status
  - `c360 salesforce describe` - Metadata inspection
  - `c360 reset-cursor` - Reset sync cursors

## Data Flow

### Sync Flow

```
External API (Salesforce/Zendesk/etc.)
         │
         ▼
    Sync Worker
         │
         ├─► Query for changes since last cursor
         ├─► Fetch and paginate records
         ├─► Transform to internal model
         └─► Upsert to PostgreSQL
              │
              ├─► Insert/update typed columns
              ├─► Store raw JSON (for flexibility)
              └─► Update sync cursor
```

### API Flow

```
React Frontend
     │
     ▼
API Server (Go)
     │
     ├─► JWT authentication
     ├─► Request validation
     ├─► PostgreSQL query (via sqlc)
     └─► JSON response
```

## Deployment Topology (GKE)

```
customer360 namespace:
│
├── Deployment: customer360-api
│    └── Pods: API server (replicas: 2)
│
├── Deployment: customer360-web
│    └── Pods: Nginx + React static files (replicas: 2)
│
├── Deployment: customer360-ai-worker
│    └── Pods: AI embedding worker (replicas: 1)
│
├── CronJob: customer360-sync-salesforce
├── CronJob: customer360-sync-zendesk
├── CronJob: customer360-sync-asana
├── CronJob: customer360-sync-gong
├── CronJob: customer360-sync-google
│
├── Service: customer360-api (ClusterIP)
├── Service: customer360-web (ClusterIP)
│
└── HTTPRoute: customer360 (via Gateway API)
     └── Host: customer360.cs.solo.io
```

## Technology Choices

| Component | Technology | Rationale |
|-----------|-----------|-----------|
| Backend | Go 1.25+ | Performance, strong typing, great concurrency |
| Database | PostgreSQL 17 | Relational reliability, JSONB, pgvector |
| Query Builder | sqlc | Type-safe SQL from queries, no ORM overhead |
| Frontend | React 19 | Component architecture, large ecosystem |
| Build Tool | Vite 7 | Fast dev server, optimized builds |
| State | TanStack Query | Server state management, caching |
| Styling | Tailwind CSS 4 | Utility-first, small bundle size |
| Deployment | GKE + ArgoCD | GitOps, self-healing, scalability |

## Related

- [Data Model](data-model.md) - Database schema details
- [Sentiment Analysis](sentiment-analysis.md) - AI-powered sentiment scoring system
- [GKE Deployment](../deployment/gke.md) - Production deployment guide
