# Sentiment Analysis System

This document describes the architecture and behavior of the sentiment analysis system in Customer360, including how it processes interaction data and handles incremental updates.

## Overview

The sentiment analysis system analyzes customer interactions (Zendesk tickets, Gong calls, emails) to extract:

- **Customer Sentiment** - Tone and attitude of the customer (-1.0 to +1.0)
- **Severity Score** - Business impact assessment (0.0 to 1.0)
- **Affect Strength** - Emotional intensity (0.0 to 1.0)

## Architecture

```
┌─────────────────┐     ┌──────────────────┐     ┌─────────────────┐
│   Sync Worker   │────►│  PostgreSQL      │◄────│   AI Worker     │
│  (Zendesk/Gong) │     │                  │     │  (Sentiment)    │
└─────────────────┘     │  - interactions  │     └────────┬────────┘
                        │  - chunks        │              │
                        │  - chunk_jobs    │              │
                        └──────────────────┘              │
                                                          ▼
                                               ┌──────────────────┐
                                               │  Google Vertex   │
                                               │  AI (Gemini)     │
                                               └──────────────────┘
```

### Key Components

| Component | Location | Responsibility |
|-----------|----------|----------------|
| Zendesk Sync | `internal/zendesk/sync.go` | Sync tickets and comments |
| Sentiment Worker | `internal/ai/sentiment_worker.go` | Analyze sentiment via LLM |
| Thread Context Builder | `internal/ai/sentiment_worker.go:500-535` | Build conversation context |
| Aggregation Queries | `db/queries/zendesk_comments.sql` | Ticket-level metrics |

## Data Model

### Chunk-Level Sentiment Fields

Each interaction chunk stores sentiment analysis results:

```sql
-- Sentiment (customer tone)
sentiment REAL,                    -- [-1.0, 1.0]
sentiment_label TEXT,              -- 'negative', 'neutral', 'positive'
sentiment_confidence REAL,         -- [0.0, 1.0]
sentiment_evidence JSONB,          -- [{segment_index, excerpt}]

-- External sentiment (customer-only for Zendesk)
external_sentiment REAL,           -- nullable
external_sentiment_label TEXT,     -- nullable
external_sentiment_confidence REAL,-- nullable
external_sentiment_evidence JSONB, -- nullable

-- Severity (business impact)
severity_score REAL,               -- [0.0, 1.0]
severity_label TEXT,               -- 'low', 'medium', 'high', 'critical'
severity_confidence REAL,          -- [0.0, 1.0]
severity_evidence JSONB,

-- Affect strength (emotional intensity)
affect_strength REAL,              -- [0.0, 1.0]
affect_label TEXT,                 -- 'calm', 'moderate', 'intense'

-- Provenance
sentiment_model TEXT,              -- 'gemini-3-flash-preview'
sentiment_model_version TEXT,      -- '001'
sentiment_prompt_version TEXT,     -- 'v4' (cache invalidation key)
schema_version TEXT,               -- 'sentiment_v4'
thread_context_meta JSONB,         -- metadata about context used
sentiment_computed_at TIMESTAMPTZ  -- timestamp of analysis
```

### Score Definitions

#### Customer Sentiment (-1.0 to +1.0)

Measures **customer tone**, not problem severity.

| Range | Label | Description |
|-------|-------|-------------|
| < -0.2 | negative | Frustrated, angry, disappointed |
| -0.2 to +0.2 | neutral | Matter-of-fact, businesslike |
| > +0.2 | positive | Appreciative, satisfied, friendly |

#### Severity Score (0.0 to 1.0)

Measures **business impact**, independent of customer tone.

| Range | Label | Description |
|-------|-------|-------------|
| 0.0 - 0.25 | low | Minor issue, workaround exists |
| 0.25 - 0.50 | medium | Significant but not blocking |
| 0.50 - 0.75 | high | Blocking issue, needs prompt attention |
| 0.75 - 1.0 | critical | Business-critical, immediate escalation |

#### Affect Strength (0.0 to 1.0)

Measures **emotional intensity**, not direction.

| Range | Label | Description |
|-------|-------|-------------|
| 0.0 - 0.33 | calm | Reserved, measured communication |
| 0.33 - 0.66 | moderate | Some emotion present |
| 0.66 - 1.0 | intense | Strong emotional expression |

## Processing Flow

### 1. Sync Phase (Decoupled from Sentiment)

When new Zendesk comments are synced:

```
Zendesk API
    │
    ▼
Sync Worker (internal/zendesk/sync.go:467-579)
    │
    ├─► UpsertZendeskComment (stores raw data)
    │
    ├─► CreateInteractionJob (marks for processing)
    │
    └─► CreateFromComment (creates interaction + chunk)
            │
            └─► CreateChunkJob (job_type='embed')
                    │
                    ▼
            Embedding job created (NOT sentiment)
```

**Key Point**: Sync creates **embed** jobs, not sentiment jobs. Sentiment analysis is decoupled.

### 2. Sentiment Analysis Phase

The sentiment worker processes chunks independently:

```
Sentiment Worker (internal/ai/sentiment_worker.go)
    │
    ├─► ListChunksForSentimentBackfill
    │       Finds chunks where:
    │       - sentiment IS NULL, OR
    │       - sentiment_prompt_version IS NULL, OR
    │       - sentiment_prompt_version != current_version
    │
    ├─► ClaimSentimentJobs (lease-based locking)
    │
    ├─► Build thread context (all comments in ticket)
    │
    ├─► Call Vertex AI with prompt
    │
    └─► Update ONLY the target chunk's sentiment fields
```

### 3. Speaker-Aware Analysis

For Zendesk tickets, comments are labeled by speaker role:

```
[CUSTOMER] I've been waiting for 3 days and still no response!
[AGENT] I apologize for the delay. Let me look into this.
[CUSTOMER] Thank you, I appreciate the quick follow-up.
```

The `external_sentiment` field captures **only customer sentiment**, filtering out agent responses.

## Behavior: New Comments on Previously Analyzed Tickets

This is the critical design behavior to understand:

### What Happens

1. **New comment syncs** → New chunk created with `sentiment = NULL`
2. **Previous comments** → **Sentiment scores PRESERVED** (not re-analyzed)
3. **Sentiment backfill runs** → Only the new chunk gets analyzed
4. **Thread context** → New chunk analysis uses all previous comments as context

### Score Preservation Rules

| Scenario | Previous Chunk Scores | New Chunk Scores |
|----------|----------------------|------------------|
| New comment added | PRESERVED | Analyzed with thread context |
| Prompt version bumped | RE-ANALYZED (cache invalidation) | Analyzed |
| Schema version change | RE-ANALYZED | Analyzed |
| Manual backfill | RE-ANALYZED (if query matches) | Analyzed |

### Why This Design?

1. **Efficiency** - Avoids re-processing entire ticket history on every new comment
2. **Consistency** - Historical sentiment reflects how customer felt at that moment
3. **Auditability** - Each chunk's sentiment is tied to a specific analysis timestamp
4. **Cache Invalidation** - Prompt version changes trigger re-analysis when needed

## Ticket-Level Aggregation

Individual chunk scores are aggregated for ticket-level metrics:

```sql
-- From db/queries/zendesk_comments.sql:126-165
SELECT
    COALESCE(AVG(external_sentiment), 0) AS customer_sentiment_avg,
    MIN(external_sentiment) AS customer_sentiment_min,
    PERCENTILE_CONT(0.1) WITHIN GROUP (ORDER BY external_sentiment) AS customer_sentiment_p10,
    MAX(severity_score) AS max_severity_score,
    MAX(affect_strength) AS max_affect_strength,
    COUNT(*) FILTER (WHERE external_sentiment < -0.2) AS negative_comment_count
FROM interaction_chunks ic
JOIN interactions i ON ic.interaction_id = i.id
WHERE i.zendesk_ticket_id = $1
  AND ic.schema_version = 'sentiment_v4'
  AND author_role = 'end-user';
```

### Aggregation Metrics

| Metric | Purpose |
|--------|---------|
| `customer_sentiment_avg` | Overall ticket sentiment |
| `customer_sentiment_min` | Worst moment in conversation |
| `customer_sentiment_p10` | 10th percentile (filters outliers) |
| `max_severity_score` | Highest business impact mentioned |
| `max_affect_strength` | Peak emotional intensity |
| `negative_comment_count` | Count of negative interactions |

## Cache Invalidation

Sentiment results are cached with version tracking:

- **`sentiment_prompt_version`** - Current: `v4`
- **`schema_version`** - Current: `sentiment_v4`

When the prompt or schema changes:

1. Update constants in `internal/ai/sentiment_worker.go`
2. Run backfill query (finds outdated `sentiment_prompt_version`)
3. Worker re-processes affected chunks

## Configuration

### Worker Settings

| Setting | Default | Description |
|---------|---------|-------------|
| Batch size | 10 | Chunks per processing batch |
| Retry limit | 5 | Max retry attempts |
| Lease duration | 5 min | Job lock timeout |

### Model Settings

| Setting | Value |
|---------|-------|
| Model | `gemini-3-flash-preview` |
| Temperature | 0.1 (deterministic) |
| Max tokens | 1024 |

## Monitoring

### Key Queries

```sql
-- Chunks pending sentiment analysis
SELECT COUNT(*) FROM interaction_chunks
WHERE sentiment IS NULL
   OR sentiment_prompt_version IS NULL
   OR sentiment_prompt_version != 'v4';

-- Failed sentiment jobs
SELECT COUNT(*) FROM interaction_chunk_jobs
WHERE job_type = 'sentiment'
  AND status = 'failed';

-- Sentiment distribution for a ticket
SELECT sentiment_label, COUNT(*)
FROM interaction_chunks ic
JOIN interactions i ON ic.interaction_id = i.id
WHERE i.zendesk_ticket_id = $1
GROUP BY sentiment_label;
```

## Related

- [System Overview](overview.md) - Component architecture
- [Data Model](data-model.md) - Database schema details
