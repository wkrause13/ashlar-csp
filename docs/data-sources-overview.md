# Customer360 Data Sources & Data Flow

## Data Sources

| Source | What's Synced | Auth Method | Sync Mode |
|--------|--------------|-------------|-----------|
| **Salesforce** | Accounts, Contacts, Opportunities, Line Items, Assets | OAuth2 or SF CLI | Cursor-based incremental; bidirectional for Accounts |
| **Gmail** | Email messages + attachments | Google OAuth2 | Per-integration, domain-matched to companies |
| **Google Calendar** | Events + attendees | Google OAuth2 | Incremental via sync tokens |
| **Zendesk** | Tickets, comments, attachments | Basic Auth (API token) | Full fetch, domain-matched to companies |
| **Gong** | Calls, transcripts, AI summaries, participants | API key pair | Rolling time window (default 30min–24h ago) |
| **Asana** | Tasks + GitHub issues (via Asana project) | Bearer token | Bidirectional (pull then push) |
| **Slack** | Channel messages + threads | Bot token | Real-time webhook + historical catch-up |

## Processing Pipeline

### 1. Sync

Each source has a dedicated sync package (`internal/<source>/`) invoked via CLI (`./bin/sync sync <source>`). Sync state is tracked in the `sync_cursors` table.

- **Salesforce** uses SOQL with `LastModifiedDate` cursors, distributed locking, and `QueryAll` for deleted records. Accounts are bidirectional — local changes are pushed before pulling remote changes. All records in a batch succeed or fail atomically.
- **Google Workspace** syncs per connected email via OAuth2 refresh tokens stored in `google_integrations`. Calendar uses sync tokens for incremental updates.
- **Zendesk** fetches all tickets/comments and links to companies by domain matching.
- **Gong** uses a rolling time window by default with backfill support via `--from`/`--to` flags. Skips calls without AI summaries (waits for Gong processing).
- **Asana** is bidirectional — pulls from Asana first, then pushes local changes back. Links to companies via a "Customers" custom field.
- **Slack** primarily uses the Events API webhook for real-time ingestion, with a catch-up mode for historical sync.

### 2. Normalization

All synced records are transformed into a unified **Interaction** model by source-specific processors in `internal/interactions/processors/`. Each interaction is linked to a company via domain matching or direct foreign keys.

### 3. Chunking

Chunking strategy varies by data source, using two distinct implementations:

**TextChunker** — sliding-window split at sentence boundaries (`. ! ?` or `\n\n`) with 200-char overlap, targeting ~1200 chars per chunk.

**TranscriptChunker** — speaker-turn-based segmentation targeting ~300 tokens, with timing metadata and no overlap between chunks.

| Source | Chunker | Chunks per Record | Overlap | Chunk Kind |
|--------|---------|-------------------|---------|------------|
| **Gmail** | TextChunker | Multiple if >1200 chars | 200 chars | `Paragraph` or `Full` |
| **Activity Logs** | TextChunker | Multiple if >1200 chars | 200 chars | `Paragraph` or `Full` |
| **Zendesk Comments** | Manual (single chunk) | Always 1 | N/A | `Full` |
| **Calendar Events** | Manual (single chunk) | Always 1 | N/A | `Full` |
| **Gong Calls** | TranscriptChunker | Multiple (summary + speaker turns) | None | `Summary` + `SpeakerTurn` |

- **Gong** is the most complex. A `Summary` chunk is created first (from AI summary or Gong's brief/highlights/action items), then the transcript is chunked by speaker turns — respecting who's talking rather than arbitrary character boundaries. Each chunk carries `StartMs`/`EndMs` timestamps and speaker IDs. An optional affiliation enrichment path labels speakers as Internal/External and tracks `ExternalTokenCount` for signal quality analysis.
- **Gmail and Activity Logs** use the full TextChunker pipeline: normalize content, then split at sentence boundaries past the halfway point of each 1200-char window with 200-char overlap for context continuity.
- **Zendesk Comments and Calendar Events** skip the TextChunker — each record becomes a single `Full` chunk. Comments are typically short and self-contained; calendar events concatenate title + description + location and have special leniency on minimum chunk length since meeting metadata is inherently valuable.

### 4. AI Processing

Processed asynchronously via `./bin/ai-worker`:

- **Sentiment analysis** — Gemini API scores each chunk with evidence quotes, stored on `interaction_chunks.sentiment`. Dual scoring (internal + external sentiment).
- **Embeddings** — Vertex AI generates 1536-dim vectors stored via pgvector in `interaction_chunks.embedding` for semantic search.

### 5. Full-Text Indexing

PostgreSQL `tsvector` columns on emails, tickets, calls, and calendar events enable keyword search alongside vector similarity search.

## Storage

PostgreSQL 17 with pgvector. Key tables:

| Domain | Tables |
|--------|--------|
| **Salesforce** | `companies` (100+ columns), `contacts`, `opportunities`, `opportunity_line_items`, `assets` |
| **Gmail** | `gmail_emails`, `gmail_attachments` |
| **Calendar** | `calendar_events` |
| **Zendesk** | `zendesk_tickets`, `zendesk_ticket_comments`, `zendesk_attachments` |
| **Gong** | `gong_calls` |
| **Asana** | `tasks`, `github_issues`, `github_issue_comments` |
| **Slack** | `slack_messages` |
| **Unified** | `interactions` (normalized model across all sources), `interaction_chunks` (chunked content + embeddings + sentiment) |
| **Sync State** | `sync_cursors`, `field_mappings`, `google_integrations` |

All queries are defined in `db/queries/*.sql` and code-generated via sqlc into `internal/db/`.

## Access Layer

- **REST API** (`internal/api/`, port 8080) — Company listing/search, interaction timeline, full-text and semantic search, AI streaming, dashboard endpoints. Secured with JWT.
- **React Frontend** (`web/`, port 5174) — TanStack Query for data fetching, Tailwind + Radix UI.
- **MCP Server** (`internal/mcp/`) — Exposes portfolio tools (filter accounts, search interactions, sentiment trends, account details) for AI agents via the Model Context Protocol.
- **Insights Agent** (`cmd/insights-agent/`) — AI agent that consumes the MCP server for automated portfolio analysis.
