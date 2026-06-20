# Customer360

A multi-tenant customer success and revenue operations platform, aggregating data from multiple sources (Salesforce, Zendesk, Asana, Gong, Google Workspace, Slack) into a unified PostgreSQL database with a React frontend for visualization and management.

## Status

🚧 **Under active development** — This is a fork in progress. The platform is being productized from an internal tool into a generalizable CS/RevOps data platform.

## Architecture

- **Backend**: Go 1.25+ with PostgreSQL 17, pgx/v5, sqlc
- **Frontend**: React 19, TypeScript, Vite 7, TanStack Query v5
- **5 Services**: api, sync, ai-worker, mcp-server, insights-agent

## Roadmap

The productization plan targets a multi-tenant SaaS MVP + open-source UI launch in ~16–24 calendar months. Key planned features:

- Multi-tenancy via Row-Level Security (RLS)
- Per-tenant extensibility (AI-generated custom objects via extension schemas)
- Out-of-process connectors for safe data ingestion
- Bidirectional Salesforce sync

See [docs/plans](docs/plans/) for detailed technical planning.

## Development

```bash
# Start development database
make db-up

# Run migrations
make migrate-up

# Generate database code from SQL
make sqlc

# Build all binaries
make build

# Start API server
./bin/api serve

# Start frontend (in separate terminal)
cd web && npm run dev
```

## License

AGPL-3.0 + enterprise carve-out (planned, following Twenty CRM precedent).

## Acknowledgments

Derived from the original Customer360 project at Solo.io.
