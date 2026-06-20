# Customer360 Documentation

Customer360 is a CRM data aggregation platform that syncs data from multiple sources (Salesforce, Zendesk, Asana, Gong, Google Workspace) into a unified PostgreSQL database, with a React frontend for visualization and management.

## Documentation

### Architecture
- [Overview](architecture/overview.md) - System architecture, components, and data flows
- [Data Model](architecture/data-model.md) - Database schema and entity relationships
- [Sentiment Analysis](architecture/sentiment-analysis.md) - AI-powered sentiment scoring system

### Development
- [Getting Started](development/getting-started.md) - Local development setup guide

### Deployment
- [GKE Deployment](deployment/gke.md) - Production deployment guide for GKE/ArgoCD
- [GitHub Actions CI/CD](deployment/github-actions.md) - Automated builds and deployments

## Quick Start

```bash
# Clone and setup
git clone <repo-url>
cd customer360
make setup

# Start services
make db-up    # Start PostgreSQL
make serve    # Start API server
cd web && npm run dev  # Start frontend
```

## Tech Stack

- **Backend**: Go 1.25+, PostgreSQL 17, pgx/v5, sqlc
- **Frontend**: React 19, TypeScript, Vite 7, TanStack Query, Tailwind CSS
- **AI/ML**: Google Vertex AI (embeddings via Gemini)
- **Deployment**: GKE, ArgoCD, Docker

## See Also

- [CLAUDE.md](../CLAUDE.md) - AI assistant guide with code conventions and patterns
- [README.md](../README.md) - Project overview and quick reference
