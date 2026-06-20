# Territory MQL & Signals Panel — Data Sources vs Design (Alignment Doc)

**Purpose:** Clarify what data we are using today for the MQL & Signals panel, what the design expects, and where the correct data lives so we can align before changing implementation.

---

## 1. What the current implementation uses (Contract 4 today)

The **territory-mqls-signals** endpoint (`GET /api/account360/territory-mqls-signals`) currently uses:

| Step | Source | What it is |
|------|--------|------------|
| Prospect/signal rows | BQ **sfdc_key_prospect_append_fields** | **Person-level:** Contact + Lead union, scoped by ProspectOwnedById (owner). Rows with ProspectLastActivityDate or ProspectMQLDate in window_days. Fields: ProspectId, Name, Title, AccountId/Name, MQLDate, MQLAction/Campaign, ProductOfInterest, NavHistory, InferedInterest. |

We **are** using **sfdc_key_prospect_append_fields** for person-level prospects and signals. **Not** used for this endpoint: Firebase prospects/prospect_signals, solo_account_activity_context, Outreach/Sales Navigator (tabled for future).

**Prospects in Hivemind / Account360:** BQ **sfdc_key_prospect_append_fields** is the prospects table. The join with the crawled enrichment table (hivemind_web_dev.prospects) is **tabled**. Today the endpoint returns person-level name, company, role, signal summary, product tags from this BQ table; **score** is null (not in table). The UI therefore shows **account + activity context + date** (and optionally recency as “score”), not **person + score + company + role + signal description + product tag** as in the design.

**Activity and email:** "Activity" in the panel means the prospect has **ProspectLastActivityDate** (or campaign response in 30/90/180d) but no MQL/nav/campaign detail. Activity can include **email engagement** when a BQ column (e.g. LastEmailDate or email activity from Outreach/Sales Nav) is available; that source is TBD, so today we label such rows "Activity" and surface whatever detail we have (nav, inferred interest, or a fallback message).

**Empty activity:** Rows that are "Activity" with **no** ProspectNavHistory, ProspectMQLAction, ProspectMQLCampaign, or inferred interest are **excluded** from the response. They are noise and not worth LLM cost or UI space; only activity with some usable detail is returned.

---

## 2. What the design expects (from Meridian / your screenshots)

**Panel 1 — Person-level MQLs & signals**
- **Score** (e.g. 82, 71, 68) in a circle
- **Name & company** (e.g. “Srini Gog” / “Delta”)
- **Role** (e.g. “Sr. API Developer”)
- **Signal description** (e.g. “Downloaded Apigee-to-KGateway Migration Playbook + 3 comparison visits”)
- **Product/topic tags** (e.g. KGateway, Ambient Mesh)
- **Date** (e.g. Feb 14)

So the design is **person-level** (contact/lead), with a **lead score**, **human-readable signal summary**, and **product/topic tags**.

**Panel 2 — Email / Outreach / Sales Navigator**
- Company name
- Channel tags: e.g. `[Outreach] [Email] [In/Out]`, “Message response from Sales Navigator”
- Subject, From/To, body snippet, timestamp

So there is a second notion of “signals”: **email and LinkedIn message traffic** (Outreach, Sales Navigator), not just content engagement.

---

## 3. Where the correct MQL/signal data lives (as far as we know)

**Confirmed:** MQL data should be in **sfdc_key_prospect_append_fields** (BQ). Firebase “prospects” may or may not be all prospects (or all for an account); identification across datasets and in hivemind_web is required before relying on Firebase for territory MQL — see **§7**.

### Person-level MQLs (design Panel 1)

| Source | Location | Scope | Relevant fields (examples) |
|--------|----------|--------|-----------------------------|
| **sfdc_key_prospect_append_fields** | gtmo_transforms → BQ | **Person** (Contact + Lead union). ProspectId, OwnerId, AccountId. | ProspectName, ProspectFirstName, ProspectLastName, ProspectTitle, ProspectEmail, ProspectAccountId, ProspectAccountName, ProspectOwnedById, ProspectMQLDate, ProspectMQLAction, ProspectMQLCampaign, ProspectProductOfInterest, ProspectNavHistory, ProspectLastActivityDate, nav inference (e.g. Agentic, Cloud Connectivity). |
| **sfdc_mqls_with_campaign_influence** | gtmo_transforms → BQ | Subset of prospects with ProspectMQLDate IS NOT NULL + campaign influence. | Same person-level + influence/campaign. |
| **Firebase `prospects`** | hivemind_web | App/cache layer; used by GET /api/prospects, getProspectsByAccount. | id, account_id, account_name, company, score (prospect_score), last_seen, etc. Sorted by score. |
| **Firebase `prospect_signals`** | hivemind_web | Written by upsertProspectSignals; read by listProspectSignals. | ProspectId, ProspectLastActivityDate; other fields from whatever sync writes here. |

So for **person-level MQL/signals** (score, name, company, role, signal summary, product tag, date), the intended source is **person-level**: e.g. **sfdc_key_prospect_append_fields** (and optionally MQL/campaign model) in BQ, and/or Firebase prospects/prospect_signals, **scoped by territory** (e.g. by ProspectOwnedById = owner, or by account in owner’s territory).

### Email / Outreach / Sales Navigator (design Panel 2)

- **Your note:** You also have **LinkedIn Sales Nav** data; the second screenshot shows Outreach and “Message response from Sales Navigator.”
- **In codebase:** We have not yet found a single “Outreach + Sales Navigator” API or BQ table. Customer360 may hold some of this (e.g. activities, integrations); hivemind has **prospect_outreach_queue** (addProspectOutreachQueue) but that looks like queue-for-outreach, not the stored feed of email/InMail.
- So: **where Outreach and LinkedIn Sales Navigator message/email data is stored (Customer360 vs hivemind vs elsewhere) is still an open question** and needs your input.

**Planned (feature request):** Email and **Gong calls** as LLM-derived signals — not raw “email opened” or “call happened,” but the **lighter LLM** reading **inbound email** (prospect responses) + nav history, and **Gong call** transcripts, to deduce insights worth surfacing in this view. See **docs/feature-requests/MQL_SIGNALS_EMAIL_AND_GONG_LLM.md**.

**Slack as a first-class signal (same treatment as Gong/email):** Slack context for prospects and customers lives in **gtmo_transforms** (e.g. `solo_cse_slack_context`, CSE/support Slack joined to account/owner) and in **Customer360** (`slack_messages`, channel→company mapping, interactions with `source_type = 'slack_message'`). We treat Slack like Gong and email: a **first-class signal** in the MQL & Signals panel. A **light LLM** (same pattern as Activity summarization in hivemind — e.g. `gpt-4o-mini`) is used to produce a one-line **signal summary** from recent Slack thread/message content so reps see actionable Slack-derived signals. Implementation: optional BQ query for a Slack signals table (gtmo model or extension) scoped by owner/account, map rows to the same signal shape with `signalType: 'slack'`, `source: 'slack'`, then run `summarizeSlackRows()`; and/or a Customer360 API that returns owner-scoped Slack-derived rows for merge.

---

## 4. Understanding of “MQL signaling information”

Interpretation we’re using for alignment:

1. **MQL (Marketing Qualified Lead)**  
   A **person** (contact or lead) who has been qualified as an MQL (e.g. has ProspectMQLDate, MQL actions/campaigns in sfdc_key_prospect_append_fields). So MQL is **person-level**.

2. **Signal**  
   An observable **event** tied to that person (or their account) that indicates interest or intent, e.g.:
   - Content engagement: downloads, visits, repo stars (often derived from Product_Interest, Navigation_History, or similar).
   - Email/outreach: outbound/inbound emails, Sales Navigator messages (source TBD).

3. **Territory MQL & Signals panel**  
   Should show **people** in the owner’s territory who are MQLs or have recent signals, with:
   - **Who:** name, company, role (person-level).
   - **Score:** lead/prospect score (from prospect model or Firebase).
   - **What happened:** short signal description (e.g. “Downloaded X + 3 visits”).
   - **Topic/product:** tags (e.g. KGateway, Ambient Mesh) from product interest / nav inference.
   - **When:** date of the signal or last activity.

So “MQL signaling information” = **person-level MQL + recent signals (content and/or email/InMail)**, not only account-level activity rows.

---

## 5. Summary: what we use vs what we need

| Item | Current implementation | Design / correct source (intended) |
|------|------------------------|-------------------------------------|
| **Entity level** | Account | **Person** (prospect/contact/lead) |
| **List source** | Owner’s accounts (account append or opportunity table) | Owner’s **prospects** (ProspectOwnedById or territory accounts → prospects) |
| **Signal rows** | BQ `solo_account_activity_context` (account_id, day, type, context, recency) | Person-level MQL/signals: **sfdc_key_prospect_append_fields** (and related) + signal summary + product tags; and optionally email/Outreach/Sales Nav (source TBD) |
| **Score** | recency from activity context (or null) | **Prospect/lead score** (e.g. from Firebase or BQ prospect model) |
| **Name, company, role** | Account name only | **Prospect name, account/company, title/role** |
| **Signal description** | context (activity/next_step text) | Human-readable **signal summary** (e.g. “Downloaded X + 3 visits”) |
| **Product/topic tags** | None | **Product/topic tags** (e.g. from Product_Interest, nav inference, or tags) |
| **Email / Sales Nav** | Not used | **Outreach / LinkedIn Sales Navigator** (data source to be confirmed) |

---

## 6. What we need from you before changing the panel

1. **Confirm** that the intended source for the **person-level** MQL list and signal summary is **sfdc_key_prospect_append_fields** (and optionally Firebase prospects/prospect_signals), scoped by owner or by territory accounts.
2. **Where do Outreach and LinkedIn Sales Navigator message/email data live?** (Customer360, hivemind, another store?) so we can plan how to feed the “email/InMail” view of signals.
3. **How is “signal summary” produced today?** (e.g. from ProspectNavHistory, Product_Interest, a dedicated signals table, or an enrichment pipeline?) so we can map it to “Downloaded X + 3 comparison visits” style text.
4. **Score:** Is the number in the circle (82, 71, …) the same as `score` / `prospect_score` in Firebase prospects, or from BQ (e.g. a computed MQL/engagement score)? If different, which one should the Territory panel use?

Once we have this, we can:
- Redefine the territory-mqls-signals endpoint (or add a person-level one) from **sfdc_key_prospect_append_fields** (and/or Firebase) and optionally email/Sales Nav,
- Keep or repurpose the current account-level activity feed only if we still want an account-level view in addition to the person-level one.

---

## 7. Identification across datasets (findings — complete before decisions)

**Confirmed:** MQL data should be in **sfdc_key_prospect_append_fields** (BQ). Firebase may expose “prospects” but they may not be all prospects in the system or for an account; identification work across datasets and in hivemind_web is required before answering further questions or making implementation decisions. Below is what the codebase shows.

### 7.1 BQ: sfdc_key_prospect_append_fields (gtmo_transforms)

| Item | Detail |
|------|--------|
| **Identity** | **ProspectId** = Contact.Id (from SFDC Contact) or Lead.Id (from SFDC Lead). Union of Contact + unconverted Lead. |
| **Owner scoping** | **ProspectOwnedById** = Contact.OwnerId or Lead.OwnerId; joined to sfdc_key_user_append_fields for ProspectOwnedByName. Use for “territory = owner’s prospects.” |
| **Account link** | **ProspectAccountId** = Contact.AccountId or Lead.Possible_Account_Match__c; **ProspectAccountName** from sfdc_key_account_append_fields. Use for “territory = owner’s accounts → prospects in those accounts.” |
| **MQL fields** | ProspectMQLDate, ProspectMQLAction, ProspectMQLCampaign, ProspectProductOfInterest, ProspectNavHistory, ProspectLastActivityDate, ProspectInferedNavInterest, ProspectInferedInterest, etc. |

So in BQ we can scope by **ProspectOwnedById** (owner) or by **ProspectAccountId IN (owner’s account list)**. No in-repo dependency on Firebase for this table.

### 7.2 Firebase: `prospects` collection (hivemind_web)

| Item | Detail |
|------|--------|
| **How it’s read** | **getProspects(page, pageSize):** orders by **row_num**, paginates. **getProspectsByAccount:** filters by account_id, accountId, account_name, company, domain, company_domain. **getProspectSummaries(accountIds):** uses cache `account_prospect_summary` then falls back to prospects where account_id in chunk. |
| **Fields seen in code** | id, account_id, accountId, account_name, company, domain, company_domain, score, prospect_score, last_seen, updated_at, created_at, **row_num** (used for ordering). Campaign-related fields used in getProspectSummaries. |
| **Who writes it** | **rETL push** (gtmo_transforms): config **`configs/firebase_flows/upload_hivemind_prospects.json`** — `pushLocalToFirebase` to collection `prospects`, batch 200. The **source** of the pushed data is the **LinkedIn crawl** pipeline: BQ **hivemind_web_dev.prospects** (or a file produced from it, e.g. via query **query_flows/prospect_listing.json**). The **trigger** that runs “pull from BQ → push to Firebase” is not in gtmo_transforms workflows (may be manual or in hivemind_infrastructure). So Firebase prospects = **crawl/enrichment** data, not the full SFDC prospect set. |
| **Doc id** | Used as `id` in records; could be ProspectId (SFDC Id) or another key — not confirmed in repo. |

So Firebase “prospects” is the **LinkedIn crawl enrichment** dataset pushed for the app; it is **not** representative of all prospects. **Current state:** Prospects in Hivemind / Account360 **are** **sfdc_key_prospect_append_fields** (BQ). Territory-mqls-signals and any prospect list for Account360 use this table, scoped by ProspectOwnedById. **Join with enrichment tabled:** The join of sfdc_key_prospect_append_fields and the crawled enrichment table (hivemind_web_dev.prospects) is **tabled** — it is unclear if we can join on crawled data today; we do not rely on it. Firebase `prospects` today is populated from the enrichment table only (rETL); for Territory we use BQ directly.

### 7.3 BQ: hivemind_web_dev.prospects (enrichment table — join with SFDC prospects for Hivemind)

| Item | Detail |
|------|--------|
| **Location** | BQ **hivemind_web_dev.prospects**. Filled by **hivemind_infrastructure** LinkedIn/Sales Nav crawl: `src/crawlDad/uploadToBigQuery.js` → `uploadToProspectsTable()` → dataset `hivemind_web_dev`, table `prospects`. |
| **Shape** | Crawl output schema: `value.name`, `value.record_name`, `value.result` (first_name, last_name, email, linkedin_url, current_role, experience_history, skills, etc.). **LinkedIn-style enrichment**, not the SFDC Contact/Lead union. |
| **Relation to Firebase** | **Firebase `prospects` collection** is pushed from this BQ table (or from a file produced from it) via **gtmo_transforms** rETL: config **`src/rETL/configs/firebase_flows/upload_hivemind_prospects.json`** (`jobType: pushLocalToFirebase`, `collectionName: prospects`, `databaseId: hivemind`). So Firebase “prospects” = **Today: push from this table only (enrichment). Join with sfdc_key_prospect_append_fields **tabled** for future. |
| **dbt** | gtmo_transforms model **crawled_prospects** reads from `hivemind_web_dev.prospects`. rETL **query_flows/prospect_listing.json** queries this table. |

So: **Prospects in Hivemind / Account360** = **sfdc_key_prospect_append_fields** (BQ). The join with hivemind_web_dev.prospects is **tabled** for future implementation when/if join keys are clear.

### 7.4 Firebase: `prospect_signals` collection

| Item | Detail |
|------|--------|
| **Write** | **upsertProspectSignals(records):** doc id = record.ProspectId \|\| record.prospect_id \|\| record.id. So **ProspectId (or prospect_id/id) is the link key.** |
| **Read** | **listProspectSignals(limit, since):** optional filter by ProspectLastActivityDate >= since. |
| **Who writes it** | Callers of upsertProspectSignals are not visible in the repo (e.g. external job or another service). So **prospect_signals** is populated by an external process; structure and coverage are TBD. |

### 7.5 Identity and join summary

| From | To | Join / scope key | Notes |
|------|-----|-------------------|--------|
| BQ sfdc_key_prospect_append_fields | Territory (owner) | ProspectOwnedById = owner_id, or ProspectAccountId IN (owner’s account list) | Clear in BQ. |
| BQ hivemind_web_dev.prospects | Firebase prospects | rETL push from this table only (enrichment). Join with sfdc_key_prospect_append_fields tabled. |
| Firebase prospects | Firebase prospect_signals | prospect_signals.doc id = prospects.id (if id = ProspectId) | Only if Firebase prospect id is ProspectId. |
| BQ sfdc_key_prospect_append_fields | Firebase prospect_signals | ProspectId | If prospect_signals is populated from BQ or from records that carry ProspectId. |

### 7.6 Open questions (for team / ETL owner)

1. **Firebase `prospects` population:** What process writes to the `prospects` collection? Is it a full export of sfdc_key_prospect_append_fields (or equivalent), a subset by owner/account, or a different source (e.g. crawl only)?
2. **Firebase doc id:** Is the document id in `prospects` the same as BQ ProspectId (Contact.Id / Lead.Id)?
3. **Subset or full set:** For a given account or owner, does Firebase currently hold “all” prospects for that account/owner, or only a subset? If subset, what defines it (e.g. has_score, has_signal, MQL only)?
4. **hivemind_web_dev.prospects:** What pipeline fills this table, and how does it relate to Firebase prospects and/or sfdc_key_prospect_append_fields?
5. **prospect_signals:** What pipeline calls upsertProspectSignals, and what is the schema of the records (e.g. do they align with BQ prospect + signal fields)?

Until these are answered, we should not assume Firebase prospects = BQ prospects or that “prospects for an account” in Firebase is complete. Territory MQL/signals can be implemented from **BQ sfdc_key_prospect_append_fields** (scoped by ProspectOwnedById or by owner’s account list) without depending on Firebase; Firebase can be added or used for caching once the above identification is done.

---

## 8. Other signals: Qualified and Gong (research summary)

### 8.1 Qualified

| Item | Detail |
|------|--------|
| **Crawl** | **gtmo_transforms** `src/crawlDad` **QualifiedCrawl** (workflow **qualified_web_traffic_crawl.yml**). Crawls Qualified account pages; parses timeline (date, visitor, time, visit_index, pages, url) and page visits (url, duration, last_visit_date). |
| **BQ / dbt** | Raw → **vendor_src_dev.qualified_crawl**; dbt **qualified_traffic**, **qualified_traffic_today**. Account-level Qualified data pushed to SF. |
| **Gap** | The **full Qualified page** (scrollable panel) is **not** fully captured; we can **surface what we have** (timeline, page visits) as signals; full panel would need crawl changes. |

### 8.2 Gong / call conversational signals

| Item | Detail |
|------|--------|
| **Customer360 (Postgres)** | **sync_gong.go** syncs: **Brief**, **Highlights**, **Outline**, **ActionItems**, **Transcript**, **Parties**, **Raw**. Highlights and Brief are the main snippets; no precomputed "buying/detraction" label in repo. |
| **gtmo_transforms (BQ)** | dbt **account_transcripts** (in airbyte_trigger): **gong_cube.CALL_TRANSCRIPTS** + **gong_cube.CALLS**. Per-call: **context**, **spotlight_brief**, **outcome**, **type**, **next_steps**. Joins **icp_fire_aggregate_tp_wr** for **engagement_sentiment_label**, **intent_label** — call-level sentiment/intent for "signals" (e.g. buying potential, detraction). |

Gong-style signals can be surfaced via BQ **account_transcripts** or Customer360 API (highlights/brief) keyed by account when we add this to the Territory panel.

---

## 9. Current implementation (Contract 4) — done for this step

- **Prospects table in Hivemind / Account360:** BQ **sfdc_key_prospect_append_fields** (no join with enrichment table; that join is tabled).
- **territory-mqls-signals:** Uses this table only, scoped by **ProspectOwnedById** (owner), window on ProspectLastActivityDate / ProspectMQLDate. Returns person-level rows: prospectId, accountId/Name, contactOrLeadName, role, signalDate, signalType (mql/activity), signalSummary (nav, MQL action/campaign), productTags (ProductOfInterest, InferedInterest), source, score (null today).
- All data we can get today from this table for the endpoint is shored up. Move on; future work is documented in §10.

---

## 10. Future implementations (documented, not in scope now)

1. **Join of sfdc_key_prospect_append_fields + enrichment table (hivemind_web_dev.prospects)** — Tabled. When/if join keys are clear, consider a BQ view or pipeline that joins SFDC prospects with crawled enrichment and (optionally) push to Firebase for app/cache.
2. **Prospect/lead score** — Not in BQ prospect table today. Add to Territory MQL/signals when a score source exists (e.g. Firebase, BQ model, or enrichment).
3. **Email / InMail responses** — Outreach and LinkedIn Sales Navigator message/email data; source and schema TBD. Feed into Territory panel when available.
4. **Qualified** — Surface what we already capture (timeline, page visits from qualified crawl). Full Qualified page/panel capture would require crawl changes (scrollable panel).
5. **Gong-style call signals** — BQ **account_transcripts** (engagement_sentiment_label, intent_label, spotlight_brief) or Customer360 (Highlights, Brief); surface in Territory MQL/signals when we add this to the panel.
6. **Slack signals** — Treat Slack like Gong/email: first-class signal in the MQL panel. Data in **gtmo_transforms** (e.g. solo_cse_slack_context, modeled extensions) and **Customer360** (slack_messages, interactions). Use a **light LLM** (same as Activity: gpt-4o-mini) to produce a one-line signal summary from Slack thread/message context; optional BQ table (env-guarded) or Customer360 API for owner-scoped Slack rows; merge into territory-mqls-signals with `signalType: 'slack'`, `source: 'slack'`, `actionTypeLabel: 'Slack'`.
7. **Scoping by territory accounts** — Optionally scope prospects by ProspectAccountId IN (owner's account list) in addition to or instead of ProspectOwnedById, if product requires it.
