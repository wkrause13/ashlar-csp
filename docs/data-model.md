# Data Model Reference

> **Generated:** 2026-01-05 | **Source:** `db/migrations/001_baseline.up.sql`

## Database Overview

- **Engine:** PostgreSQL 17
- **Extensions:** pgcrypto, pgvector
- **Tables:** 30+ entities
- **Custom Types:** `index_status`, `sync_direction`

## Entity Relationship Diagram

```
┌──────────────────────────────────────────────────────────────────────────────┐
│                               CORE ENTITIES                                   │
└──────────────────────────────────────────────────────────────────────────────┘

┌─────────────────┐         ┌─────────────────┐         ┌─────────────────┐
│   companies     │◀───────▶│   end_users     │         │      users      │
│ (Accounts)      │  1:N    │  (Contacts)     │         │ (Internal)      │
├─────────────────┤         ├─────────────────┤         ├─────────────────┤
│ id (UUID)       │         │ id (UUID)       │         │ id (UUID)       │
│ source_id       │         │ company_id (FK) │         │ email           │
│ name            │         │ email           │         │ name            │
│ csm_owner       │         │ first_name      │         │ role            │
│ csm_health_score│         │ last_name       │         │ is_active       │
│ custom_fields   │         │ title           │         │ last_login_at   │
└────────┬────────┘         └─────────────────┘         └─────────────────┘
         │
         │ 1:N
         ▼
┌─────────────────┐         ┌─────────────────┐         ┌─────────────────┐
│ opportunities   │         │     assets      │         │     tasks       │
├─────────────────┤         ├─────────────────┤         ├─────────────────┤
│ id (UUID)       │         │ id (UUID)       │         │ id (UUID)       │
│ company_id (FK) │         │ company_id (FK) │         │ company_id (FK) │
│ name            │         │ family_name     │         │ action          │
│ stage           │         │ production_stat │         │ status          │
│ amount          │         │ utilization     │         │ due_date        │
│ close_date      │         │ cores_entitled  │         │ priority        │
└─────────────────┘         └─────────────────┘         └─────────────────┘

┌──────────────────────────────────────────────────────────────────────────────┐
│                           INTERACTION SYSTEM                                  │
└──────────────────────────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────────────────────────┐
│                            interactions                                      │
│  Unified view of all customer touchpoints                                   │
├─────────────────────────────────────────────────────────────────────────────┤
│ id (UUID)                 │ company_id (FK)          │ source_type          │
│ source_record_id (UUID)   │ occurred_at              │ title                │
│ preview                   │ is_pinned                │ sentiment            │
│ external_sentiment        │ ticket_severity_max      │                      │
└────────────────────────────────────────┬────────────────────────────────────┘
                                         │ 1:N
                                         ▼
┌─────────────────────────────────────────────────────────────────────────────┐
│                         interaction_chunks                                   │
│  Chunked content with AI embeddings and sentiment                           │
├─────────────────────────────────────────────────────────────────────────────┤
│ id (BIGINT)               │ interaction_id (FK)      │ company_id (FK)      │
│ chunk_index               │ chunk_kind               │ content              │
│ embedding (vector(1536))  │ sentiment (REAL)         │ sentiment_label      │
│ sentiment_quote           │ severity_score           │ severity_label       │
│ speaker                   │ search_vector (tsvector) │                      │
└─────────────────────────────────────────────────────────────────────────────┘

┌──────────────────────────────────────────────────────────────────────────────┐
│                          SOURCE RECORDS                                       │
└──────────────────────────────────────────────────────────────────────────────┘

┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐  ┌──────────────┐
│  gmail_emails   │  │   gong_calls    │  │ calendar_events │  │zendesk_ticket│
├─────────────────┤  ├─────────────────┤  ├─────────────────┤  ├──────────────┤
│ id              │  │ id              │  │ id              │  │ id           │
│ integration_id  │  │ gong_call_id    │  │ integration_id  │  │ zendesk_id   │
│ message_id      │  │ title           │  │ event_id        │  │ subject      │
│ thread_id       │  │ started_at      │  │ title           │  │ status       │
│ subject         │  │ duration_seconds│  │ start_time      │  │ priority     │
│ body_clean      │  │ transcript      │  │ end_time        │  │ company_id   │
│ company_id      │  │ ai_summary      │  │ attendees       │  │              │
│ search_vector   │  │ search_vector   │  │ company_id      │  │              │
└─────────────────┘  └─────────────────┘  └─────────────────┘  └──────────────┘
```

## Core Tables

### companies

Primary account entity synced from Salesforce.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `source` | TEXT | Origin system (default: 'salesforce') |
| `source_id` | TEXT | External ID (SF Account ID) |
| `name` | TEXT | Company name |
| `website` | TEXT | Company website |
| `csm_owner` | TEXT | Assigned CSM name |
| `csm_owner_external_id` | TEXT | CSM's Salesforce user ID |
| `csm_health_score` | INTEGER | Manual health score (1-5) |
| `company_domains` | TEXT | Comma-separated email domains |
| `custom_fields` | JSONB | Dynamic custom field values |
| `sf_last_modified` | TIMESTAMPTZ | Last SF sync timestamp |
| `local_last_modified` | TIMESTAMPTZ | Last local update |
| `deleted_at` | TIMESTAMPTZ | Soft delete timestamp |

**Indexes:**
- `companies_source_id_key` (UNIQUE)
- `companies_name_idx` (B-tree)
- GIN index on `custom_fields`

### end_users (Contacts)

Customer contacts linked to companies.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `company_id` | UUID | FK to companies |
| `source_id` | TEXT | SF Contact ID |
| `email` | TEXT | Contact email |
| `first_name` | TEXT | First name |
| `last_name` | TEXT | Last name |
| `title` | TEXT | Job title |
| `gloo_edge_support_contact` | BOOLEAN | Support flag |
| `custom_fields` | JSONB | Custom field values |

### interactions

Unified view of all customer touchpoints.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `company_id` | UUID | FK to companies |
| `source_type` | TEXT | 'gmail_email', 'gong_call', etc. |
| `source_record_id` | UUID | FK to source table |
| `conversation_key` | TEXT | Thread/conversation grouping |
| `occurred_at` | TIMESTAMPTZ | When interaction happened |
| `title` | TEXT | Subject/title |
| `preview` | TEXT | Snippet/preview |
| `is_pinned` | BOOLEAN | User pinned flag |
| `sentiment` | REAL | Aggregated sentiment (-1 to 1) |
| `external_sentiment` | REAL | External/support sentiment |

**Source Types:**
- `gmail_email`
- `gong_call`
- `calendar_event`
- `zendesk_comment`
- `activity_log`

### interaction_chunks

Chunked content for AI processing.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGINT | Primary key (auto-increment) |
| `interaction_id` | UUID | FK to interactions |
| `company_id` | UUID | Denormalized for queries |
| `chunk_index` | INTEGER | Order within interaction |
| `chunk_kind` | TEXT | 'message', 'segment', etc. |
| `content` | TEXT | Chunk text content |
| `content_hash` | BYTEA | Deduplication hash |
| `embedding` | vector(1536) | AI embedding |
| `sentiment` | REAL | Sentiment score |
| `sentiment_label` | TEXT | 'positive', 'negative', 'neutral' |
| `sentiment_quote` | TEXT | Supporting quote |
| `severity_score` | REAL | Issue severity |
| `search_vector` | tsvector | Full-text search |

### opportunities

Sales opportunities from Salesforce.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `company_id` | UUID | FK to companies |
| `source_id` | TEXT | SF Opportunity ID |
| `name` | TEXT | Opportunity name |
| `stage` | TEXT | Sales stage |
| `amount` | NUMERIC | Deal value |
| `close_date` | DATE | Expected close |
| `probability` | NUMERIC | Win probability |
| `type` | TEXT | 'New Business', 'Renewal', etc. |
| `renewal_type` | TEXT | Renewal classification |

### assets

Product/license assets from Salesforce.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `company_id` | UUID | FK to companies |
| `source_id` | TEXT | SF Asset ID |
| `family_name` | TEXT | Product family |
| `production_status` | TEXT | Deployment status |
| `cores_entitled` | NUMERIC | Licensed cores |
| `cores_utilized` | NUMERIC | Used cores |
| `overall_utilization` | NUMERIC | Usage percentage |

## Communication Tables

### gmail_emails

Synced Gmail messages.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `integration_id` | UUID | FK to google_integrations |
| `message_id` | TEXT | Gmail message ID |
| `thread_id` | TEXT | Gmail thread ID |
| `from_address` | TEXT | Sender email |
| `to_addresses` | TEXT[] | Recipients |
| `subject` | TEXT | Email subject |
| `body_text` | TEXT | Plain text body |
| `body_clean` | TEXT | Stripped quoted text |
| `company_id` | UUID | Matched company |
| `search_vector` | tsvector | Full-text search |

### gong_calls

Synced Gong call recordings.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `gong_call_id` | TEXT | Gong's call ID |
| `title` | TEXT | Call title |
| `started_at` | TIMESTAMPTZ | Call start time |
| `duration_seconds` | INTEGER | Call length |
| `transcript` | JSONB | Full transcript |
| `ai_summary` | TEXT | Generated summary |
| `company_id` | UUID | Matched company |
| `search_vector` | tsvector | Full-text search |

### zendesk_tickets

Support tickets from Zendesk.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `zendesk_id` | BIGINT | Zendesk ticket ID |
| `subject` | TEXT | Ticket subject |
| `description` | TEXT | Ticket description |
| `status` | TEXT | open/pending/solved/closed |
| `priority` | TEXT | low/normal/high/urgent |
| `company_id` | UUID | Matched company |
| `requester_email` | TEXT | Customer email |

### google_calendar_events

Synced calendar events.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `integration_id` | UUID | FK to google_integrations |
| `event_id` | TEXT | Google event ID |
| `title` | TEXT | Event title |
| `start_time` | TIMESTAMPTZ | Event start |
| `end_time` | TIMESTAMPTZ | Event end |
| `attendees` | JSONB | Attendee list |
| `company_id` | UUID | Matched company |

## Administrative Tables

### users

Internal application users.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `email` | TEXT | User email (unique) |
| `name` | TEXT | Display name |
| `role` | TEXT | 'admin', 'user', 'pending' |
| `is_active` | BOOLEAN | Account status |
| `last_login_at` | TIMESTAMPTZ | Last login time |

### audit_logs

User action audit trail.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `user_email` | TEXT | Actor email |
| `action` | TEXT | create/update/delete |
| `resource_type` | TEXT | Entity type |
| `resource_id` | TEXT | Entity ID |
| `details` | JSONB | Change details |
| `created_at` | TIMESTAMPTZ | Action timestamp |

### field_mappings

Salesforce field sync configuration.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `object_name` | TEXT | SF object (Account, Contact) |
| `sf_field_name` | TEXT | Salesforce field API name |
| `local_field_name` | TEXT | Local column/custom field |
| `direction` | sync_direction | receive/send/bidirectional |
| `is_custom` | BOOLEAN | Custom field flag |
| `is_active` | BOOLEAN | Enabled for sync |
| `is_searchable` | BOOLEAN | Include in search index |
| `index_status` | index_status | Index build status |

### views

Saved data table views.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `name` | TEXT | View name |
| `entity_type` | TEXT | companies/contacts/etc. |
| `columns` | JSONB | Column configuration |
| `filters` | JSONB | Filter rules |
| `sort` | JSONB | Sort configuration |
| `is_default` | BOOLEAN | Default view flag |
| `created_by` | TEXT | Creator email |

## Job Tables

### interaction_jobs

Pending interaction processing.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGINT | Primary key |
| `source_type` | TEXT | Source record type |
| `source_record_id` | UUID | Source record ID |
| `company_id` | UUID | Company FK |
| `status` | TEXT | pending/processing/completed/failed |
| `attempts` | INTEGER | Retry count |
| `last_error` | TEXT | Error message |

### interaction_chunk_jobs

AI processing jobs per chunk.

| Column | Type | Description |
|--------|------|-------------|
| `id` | BIGINT | Primary key |
| `chunk_id` | BIGINT | FK to interaction_chunks |
| `job_type` | TEXT | 'embedding', 'sentiment' |
| `status` | TEXT | queued/processing/completed/failed |
| `locked_by` | TEXT | Worker lock ID |
| `lock_expires_at` | TIMESTAMPTZ | Lock expiry |

## Materialized Views

### account_health_status

Aggregated sentiment and health scores per company.

```sql
CREATE MATERIALIZED VIEW account_health_status AS
WITH ... -- Complex sentiment aggregation
SELECT
    c.id AS company_id,
    c.csm_health_score,
    avg_sentiment,
    avg_support_sentiment,
    slope_per_week,
    health_status -- 'healthy', 'needs_attention', 'at_risk'
FROM companies c
LEFT JOIN ...
```

**Refresh:** Manual via `REFRESH MATERIALIZED VIEW account_health_status`

## Custom Types

### sync_direction

```sql
CREATE TYPE sync_direction AS ENUM (
    'receive',      -- Salesforce → Local
    'send',         -- Local → Salesforce
    'bidirectional',-- Both directions
    'none'          -- No sync
);
```

### index_status

```sql
CREATE TYPE index_status AS ENUM (
    'pending',  -- Index not created
    'creating', -- Index being built
    'ready',    -- Index active
    'error',    -- Index failed
    'dropping'  -- Index being removed
);
```

## Database Functions

### Triggers

| Function | Purpose |
|----------|---------|
| `update_updated_at_column()` | Auto-update `updated_at` |
| `update_local_last_modified()` | Track local vs sync updates |
| `set_deleted_at_on_sf_delete()` | Handle SF soft deletes |
| `delete_interactions_for_source()` | Cascade delete interactions |
| `*_search_vector_trigger()` | Update tsvector on changes |

### Utility Functions

| Function | Purpose |
|----------|---------|
| `build_custom_fields(object, raw_data)` | Extract custom fields from JSONB |
| `extract_gong_transcript_text(transcript)` | Flatten transcript JSONB to text |
