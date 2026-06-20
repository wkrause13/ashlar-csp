# Hivemind_web Capabilities and Account360 Mapping

This document lists hivemind_web API capabilities relevant to Account360, **how they are used in context inside hivemind_web** (so we can extend the same patterns into Customer360), and design choices: stored vs run, engagement summary vs ask, and theme generation.

---

## 0. How hivemind_web uses these capabilities in context

### 0.1 Engagement summary pipeline (the “most useful” artifact)

When you run **engagementSummary** in hivemind_web, the pipeline does **not** just “summarize text.” It:

1. **Loads the account(s)** from Firebase (and opportunities from Firestore).
2. **Pinecone (account-scoped):** Pulls from **account-calls** and **account-content** (with `account_id` / `likely_account_id` filter) to get call and content context for that account.
3. **Tavily:** Runs a **web search** per account (company name + “recent news earnings financial results … digital transformation …”).
4. **CRM:** Uses the opportunity list (stage, close date, ARR, etc.) as context.
5. **LLM:** Combines all of the above into a single context and calls **generateEngagementAnalysis** with a structured prompt (account status, business context, engagement analysis, recommendations, etc.).
6. **Output:** Returns a **clear history with recommendations** (one markdown summary per account).

So the engagement summary is a **full research artifact**: Firebase + Pinecone + live web + opportunities → one narrative with recommendations. That is the anchor for “what’s going on with this account” in GTM terms.

**Where it’s stored:** The pipeline itself only returns results. In hivemind_web, the **Accounts UI** (or bulk flow) then calls **POST /api/accounts** with `{ id, updates: { engagement_summary, engagement_summary_updated_at } }`, and Firebase **accounts** collection is updated. So the canonical “stored” version lives on the **account document** in hivemind_web Firebase.

**Implication for Customer360:** We already proxy **GET /api/accounts/{id}**, which returns the **full account doc** (including `engagement_summary` and `engagement_summary_updated_at`). So we can **leverage what is stored** and show it without running a new request. We should **prefer showing stored** when present, and offer **“Refresh summary”** when the user wants an updated run; after a refresh we **persist back to hivemind** (POST /api/accounts) so the next read is updated and hivemind_web stays the source of truth.

### 0.2 Engagement summary vs Ask — better together

- **Engagement summary:** One-off **cached narrative** per account. Built from Pinecone (account-calls, account-content) + Tavily + opportunities → LLM → stored on the account doc. **Ask does not read this stored text**; it uses live retrieval.
- **Ask (assistant/ask):** **Live Q&A**. Uses the **same Pinecone indexes** (account-calls, account-content) plus web-kb, ideation, and Tavily, plus **account/opportunity metadata** from Firestore (but **not** the `engagement_summary` blob). Scoped by **@AccountName** and owner.

So they are **complementary**: the summary is the **anchor** (structured history + recommendations); Ask is the **extension** (ad-hoc questions with live retrieval). Both are needed: show the (stored or freshly refreshed) summary, and offer “Ask a follow-up” with ask scoped to the same account so the rep can go deeper without re-running the full pipeline.

### 0.3 Home view: themes on “all Gong calls in the window”

In the **Home view** (marketing dashboard), hivemind_web shows **campaign theme clusters** built from:

- **Gong calls** (Pinecone `account-calls`), optionally **notes** (`account-content`), **prospect nav history**, and optionally **account engagement summaries**, all filtered by a **time window** (e.g. 30 / 90 / all days).

The **build** is triggered by admin or marketing UI (e.g. “Build Campaign Theme Clusters” with checkboxes for Gong Calls, Account Notes, Prospect Nav History, Engagement summaries). The result is saved to Firestore **campaign_theme_clusters/latest** and the **Home view reads that doc** to display the snapshot.

So “themes on all Gong calls in the window” = **territory-wide** theme clusters from signals in that window. That’s different from **account-scoped** theme suggestions.

**Account-scoped themes:** The **suggestThemes** action (account-overlay) is **scoped to an account set**. It uses **getEnrichedAccountsForWorkflow(accountIds)**, which loads account docs including **engagement_summary**, **top_content**, **top_gong_calls**, **content_strategy**, and bucket/notes. So suggestThemes is already “themes grounded in this account’s intel” (the snapshot of the account’s signal data). For Account360, calling **suggestThemes([accountId])** gives themes derived from that account’s stored context. The **style** of the Home snapshot (signal-based, informative) is also injected into the suggestThemes prompt as **homeSnapshotSection** so suggested themes feel consistent with the territory view.

**Implication for Customer360:** We can:

- Use **suggestThemes** for the **account’s** content themes (already scoped to that account’s engagement summary, top content, Gong, etc.).
- Optionally surface **GET /api/marketing/campaign-themes** (the “latest” territory snapshot) in Account360 so the rep sees what themes are trending across the window — same “style” as Home, useful for aligning one account with territory themes.

### 0.4 Stored vs run: when to do what

| Scenario | Prefer | Reason |
|----------|--------|--------|
| Account has `engagement_summary` and `engagement_summary_updated_at` | **Show stored** | No extra latency; single source of truth in hivemind Firebase. |
| User wants a fresher narrative (new web, new Pinecone, new LLM) | **Run pipeline** (“Refresh summary”) | Then **persist** to hivemind via POST /api/accounts so next time we (and hivemind_web) read stored. |
| Ad-hoc question about the account | **Ask** with @AccountName | Live retrieval; no need to re-run full summary. |

So: **default to stored**; **run when the user asks for a refresh**; **persist after run** so we’re not “net new every time” and hivemind_web stays consistent.

---

## 1. Hivemind_web API surface (account-relevant)

### 1.1 Already proxied by Customer360

| Hivemind path | Method | Purpose | Customer360 route |
|---------------|--------|---------|--------------------|
| `/api/accounts` | GET | List/search accounts (owner-scoped) | `GET /api/account360/accounts` |
| `/api/accounts/{id}` | GET | Single account by id | `GET /api/account360/accounts/{id}` |
| `/api/accounts/{id}/signals` | GET | Account signals (web, content, campaign, timeline) | `GET /api/account360/accounts/{id}/signals` |
| `/api/account360/territory-kpis` | GET | Territory KPIs (pipeline, totals) | `GET /api/account360/territory-kpis` |
| `/api/account360/owner` | GET | Resolve user email → SFDC owner id/name | `GET /api/account360/owner` |
| `/api/assistant/ask` | POST | Assistant Q&A; optional owner + @-token scoping | `POST /api/account360/assistant/ask` |

### 1.2 Account-level capabilities added for “do it correctly”

| Hivemind path | Method | Purpose | Customer360 route |
|---------------|--------|---------|--------------------|
| `/api/marketing/account-overlay` | POST | `action: engagementSummary` — LLM engagement summary for given accounts | `POST /api/account360/engagement-summary` (single account) |
| `/api/marketing/account-overlay` | POST | `action: suggestThemes` — campaign theme suggestions for account set | `POST /api/account360/suggest-themes` |
| `/api/assistant/top-content` | POST | Top content by semantic query (query, topK, sinceDays) | `POST /api/account360/assistant/top-content` |
| `/api/assistant/top-gong-calls` | POST | Top Gong calls by query; optional accountId/accountIds | `POST /api/account360/assistant/top-gong-calls` |

### 1.3 Other hivemind routes (reference only; not proxied for Account360)

- **Source-level:** `POST /api/marketing/source-engagement-summary` (Gong summary for a *source*, not single account).
- **Campaign-level:** `POST /api/marketing/account-overlay` with `action: campaignEngagementSummary` (bucket/account set).
- **Content planning:** `POST /api/marketing/content-planning` (topic-based article/social drafts; global).
- **Discovery / overlay run:** `action: discover`, `run`, `useCaseAnalysis` on account-overlay.

## 2. Account360 view → capability mapping

| Account360 view / block | Hivemind capability | Notes |
|-------------------------|---------------------|--------|
| **Overview** | `GET /api/accounts/{id}/signals` | Already used: profile, signals, timeline. |
| **Overview** | Engagement summary (LLM) | `POST account-overlay` action `engagementSummary` for this account; show in Overview. |
| **Overview** (optional) | Top content | `POST /api/assistant/top-content` with query scoped to account (e.g. account name) for “content this account engaged with”. |
| **Overview** (optional) | Top Gong calls | `POST /api/assistant/top-gong-calls` with `accountId` for “recent calls with this account”. |
| **Plan on a Page** | `POST /api/assistant/ask` | Full GTM plan; prompt must include **@AccountName** so hivemind injects account context. |
| **Plan on a Page** / Content ideas | `POST account-overlay` action `suggestThemes` | Theme suggestions for this account (single-account: `accountIds: [id]`). |
| **Company & Tech** | Customer360 + (optional) Gong/content | Operational data from Customer360; top-gong-calls can augment. |

## 3. Prompt convention: @-token for account scoping

- Hivemind’s `/api/assistant/ask` resolves **@-mentions** in the prompt (e.g. `@Acme Corp`) to inject account context (Pinecone, BQ, etc.).
- For Plan on a Page “Generate (full GTM)”, the frontend must prepend the account scope so the assistant has context, e.g.:
  - **Recommended:** `@${account.name} — Generate a one-page account plan...`
  - Or: `For account @${account.name}: ...`
- Session `ownerEmail` is sent by Customer360 so hivemind can scope to the user’s territory when resolving @-mentions.

## 4. Caching (future)

- Per MERIDIAN_ACCOUNT360_IMPLEMENTATION_PLAN.md §6.5: consider caching hivemind responses (e.g. engagement summary, top content) in Postgres to reduce latency and upstream load; not implemented in initial integration.

## 5. Extensibility: more dots to connect

So we don’t undersell what hivemind_web can do, here are other capabilities used in context and how they could extend into Customer360:

- **GET /api/accounts/{id}** — Returns the **full account doc**, including `engagement_summary`, `engagement_summary_updated_at`, `top_content`, `top_gong_calls`, `content_strategy`, bucket fields, etc. Customer360 already proxies this; we should **surface stored summary first** and use it for suggestThemes input (enriched account).
- **GET /api/marketing/campaign-themes** — Returns the **latest** territory theme snapshot (same as Home view). Could be shown in Account360 (e.g. sidebar or “Territory themes” block) so the rep sees what’s trending and can align the account with those themes.
- **POST /api/marketing/target-set-paths** — **Top paths for this target set** (cohort content view). Body: `{ accountIds, windowDays? }`. Returns paths, campaigns, sources, pipeline conversion. Implemented: territory list shows a "Top paths for this target set" panel (same idea as hivemind_web Account Hub). If we ever have “this account + similar” or a small cohort, this could feed “paths this set took” in Account360.
- **Campaign engagement summary** — `action: campaignEngagementSummary` on account-overlay (bucket or account set). For a rep managing a segment or campaign, this could be a future tab (e.g. “Campaign view” for this account’s bucket).
- **Content strategy / top content / top Gong** — Already proxied; can be used to add “Top content for this account” and “Top Gong calls” blocks so the rep has the same intel as in hivemind_web without leaving Customer360.

The goal is to mirror how hivemind_web uses these in its own app (Accounts, Home, overlay flows) and extend that into Account360, not to add one-off endpoints in isolation.

## 6. Auth and proxy behavior

- All Customer360 → hivemind proxies require an authenticated user (session or API key).
- Customer360 sends `x-api-key` (configured server-side) to hivemind_web; for `/api/assistant/ask` it also sends `ownerEmail` from the session user.
- After a successful **engagement-summary** run, the Customer360 backend **persists** the new summary to hivemind_web via **POST /api/accounts** with `{ id, updates: { engagement_summary, engagement_summary_updated_at } }`, so the account doc in Firebase is updated and the next GET account (in Customer360 or hivemind_web) returns the stored summary.

---

## 7. Accounts view parity: Fire buckets, engagement status, campaign and content

In hivemind_web the **Accounts view** (`/accounts`) provides:

- **FIRE buckets (quartiles):** Four segments — Hot, Warm, Cool, Cold. Stored as **`icp_fire_label`** (synced from BQ). Used for segment selection and list filtering (`fireQuartile`, or multi-segment `segments` with `qualifiedCondition` / `qualifiedTrend`).
- **Overlay bucket (assignment bucket):** **`bucket_label`**, **`bucket_explanation`**, **`bucket_notes`**, **`bucket_override`** (manual), **`bucket_confidence`**. **`campaign_buckets`** = array of campaign memberships `{ id, label, updated_at }`. Set via account detail “Campaign Bucket” panel and POST `/api/accounts` or POST `/api/marketing/buckets` (setMembership).
- **Engagement status:** **`engagement_status`** (or **`AccountEngagementStatus`**) used in the scatter/heatmap (Fit × engagement status). Returned on each account doc; no dedicated filter param in the list API.
- **Campaign/content display:** Table columns show **Campaigns** (from **`campaign_buckets`** — campaign bucket memberships set in hivemind_web — or prospect **`campaign_histories`** from journey data) and Bucket (`bucket_label`). So the gray campaign chips on account cards (e.g. "AI-Driven Security Acceleration") are **campaign themes/buckets** this account is associated with in hivemind. Content fields (**`content_strategy`**, **`top_content`**, **`top_gong_calls`**, **`engagement_summary`**) are shown in the **account detail** panel, not as list columns.

**GET /api/accounts** supports: **page**, **rows**, **fireQuartile** (Hot|Warm|Cool|Cold), **qualifiedTrend**, **qualifiedCondition**, **segments** (JSON array), **query** (text or structured e.g. `FIRE > 90`), **excludeCustomers**, **accountIds**, **ownerId** / **owner_email**, **unscoped**, **includeSummaries**. Response includes full normalized doc per record (bucket_label, icp_fire_label, campaign_buckets, engagement_status, etc.).

### Implementing in Meridian (Account360)

- **Territory list (`/account360`):**
  - **Filters:** Pass **fireQuartile**, **query**, **excludeCustomers** (and optionally **qualifiedTrend**, **qualifiedCondition**, **segments**) through the existing proxy so the list is filtered server-side. Add a simple filter bar: FIRE quartile dropdown, search input, “Exclude customers” checkbox.
  - **Cards/table:** For each account record, display **FIRE** (e.g. `icp_fire_label` or `fire_score`), **Bucket** (`bucket_label`), **Engagement status** (`engagement_status`), and **Campaigns** (pills from `campaign_buckets`). Same fields as hivemind_web list; card layout can show badges/chips.
- **Account detail (`/account360/accounts/:id`):**
  - **Segment & bucket card:** Show **FIRE** (`icp_fire_label`), **Bucket** (`bucket_label`, `bucket_explanation`, `bucket_notes`, “Manual” when `bucket_override`), **Engagement status** (`engagement_status`), and **Campaign buckets** (list or pills from `campaign_buckets`). Read-only in v1; editing (bucket label, notes, add to campaign) would require proxying POST `/api/accounts` and GET/POST `/api/marketing/buckets` and a small form.
- **Content specs on detail:** We already show engagement summary and suggestThemes. Optionally add indicators for “Has content strategy,” “Has top content,” “Has top Gong” (presence of `content_strategy`, `top_content`, `top_gong_calls`) so the rep sees at a glance what intel exists for the account.

No new hivemind APIs are required; the account list and GET account by id already return these fields. Implementation is UI and optional filter query params on the existing Customer360 → GET /api/accounts proxy.
