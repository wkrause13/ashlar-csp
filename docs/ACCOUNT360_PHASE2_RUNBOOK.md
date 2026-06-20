# Account360 Phase 2 — Territory KPIs in UI & Failure Modes

Phase 2 adds **territory-level pipeline KPIs** to the Account360 territory view: total pipeline, total opportunities, and pipeline by stage (with optional avg days in stage). The data comes from hivemind_web (`GET /api/account360/territory-kpis`), sourced from BQ `sfdc_key_opportunity_append_fields` and cached in Firestore.

---

## 1. Scope (Phase 2)

- **Territory page:** Display KPIs above the account list: total pipeline ($), total opportunities (count), and a table or cards for pipeline by stage (stage name, count, amount, avg days in stage).
- **Owner context (optional):** Call `GET /api/account360/owner?user_email=...` to show "Your territory: {ownerName}" or handle 404 (email not in BQ) gracefully.
- **Graceful degradation:** If territory-kpis returns 4xx/5xx or times out, show a message (e.g. "Pipeline data unavailable") and still show the account list. If owner returns 404, show KPIs without owner label.
- **No new backend endpoints:** Go proxy and hivemind_web endpoints already exist; frontend calls them and renders the data.

---

## 2. Failure Modes & Mitigations

| Area | Failure mode | Symptom / how to detect | Mitigation |
|------|----------------|--------------------------|------------|
| **Territory KPIs – missing owner** | Go proxy does not send `owner_email` (e.g. session user has no email) | hivemind_web returns 400 "owner_id or owner_email query parameter is required" | Ensure customer360 auth provides user email; proxy adds it from `getUserFromContext`. |
| **Territory KPIs – owner not in BQ** | User email not in `sfdc_key_user_append_fields` | resolveOwnerByEmail returns null → 400 from territory-kpis (owner_id required) | Either show "Pipeline data unavailable" in UI or have backend return 200 with empty pipeline when owner unknown; currently hivemind returns 400. |
| **Territory KPIs – BQ dataset/table missing** | `HIVEMIND_BQ_DATASET` unset or `sfdc_key_opportunity_append_fields` missing | 500 from hivemind_web; error in logs (table not found, permission) | Set BQ_DATASET; run gtmo_transforms so the table exists; check BQ permissions. |
| **Territory KPIs – BQ query / permissions** | BQ job fails (quota, permission, syntax) | 500 "Failed to load territory KPIs"; logBQError in hivemind logs | Check BQ credentials and table schema; fix SQL or permissions. |
| **Territory KPIs – cache write fails** | Firestore write for cache fails (perms, collection) | First request works (X-Cache: miss), subsequent requests still hit BQ (no cache hit) | Check Firebase credentials; ensure app can write to `territory_kpis_cache` collection. |
| **Territory KPIs – empty pipeline** | Owner has no open opportunities | 200 with `pipelineByStage: []`, `totalPipeline: 0`, `totalOpportunities: 0` | Not an error. UI should show zeros / "No open opportunities" and not treat as failure. |
| **Territory KPIs – 18-char OwnerId** | BQ and Firestore use 18-char Salesforce IDs; using 15-char or mixed formats breaks matching | Pipeline shows $0; accounts-by-owner empty; data "not working" | Owner resolution and territory-kpis normalize to **18-char** (15→18 conversion when needed). Cache key and opportunity query use 18-char. Ensure sync/transforms write `owner_id` / `OpportunityOwnerId` as 18-char for consistency. |
| **Owner endpoint – 404** | User email not in `sfdc_key_user_append_fields` | 404 "Owner not found for this email" | Expected for some users. UI should not block on owner; show KPIs if available or "Pipeline data unavailable" without owner label. |
| **Owner endpoint – BQ unset** | `HIVEMIND_BQ_DATASET` / `BQ_DATASET` not set in hivemind_web | 500 from GET /api/account360/owner | Set dataset in hivemind_web `.env`. |
| **Proxied request – searchParams** | hivemind_web receives request from Go proxy; `request.nextUrl` undefined or `request.url` relative | 500 "Cannot read properties of undefined (reading 'get')" in territory-kpis or owner route | Use defensive getSearchParams(request) (or safe URL parsing) in both routes so they work when called via proxy. |
| **UI – slow first load** | First request is cache miss; BQ query can be slow | Territory page shows loading then KPIs after 2–10s | Acceptable; consider showing skeleton or "Loading pipeline…". Second load (cache hit) is fast. |
| **UI – network/502** | hivemind_web down or Go proxy returns 502 | fetch throws or non-2xx; UI shows error or fallback message | Show "Pipeline data unavailable"; keep account list usable. |

---

## 3. Test Cases (Phase 2)

### 3.1 Hivemind_web (direct)

- **GET /api/account360/territory-kpis?owner_email=KNOWN_USER_EMAIL** with valid x-api-key  
  - **Expect:** 200, first call `X-Cache: miss`, second call `X-Cache: hit`; body has `ownerId`, `pipelineByStage`, `totalPipeline`, `totalOpportunities`. Empty arrays/zeros are valid.
- **GET /api/account360/territory-kpis** (no owner_email)  
  - **Expect:** 400 "owner_id or owner_email query parameter is required".
- **GET /api/account360/owner?user_email=KNOWN_USER_EMAIL**  
  - **Expect:** 200 with `ownerId`, `ownerName`, `userEmail`.  
- **GET /api/account360/owner?user_email=unknown@example.com**  
  - **Expect:** 404 "Owner not found for this email".

### 3.2 Customer360 (via proxy)

- Log in, open Account360 territory page.  
  - **Expect:** KPIs section shows totals and pipeline-by-stage (or "Pipeline data unavailable" if 4xx/5xx). Account list still loads.
- If owner resolves: optional "Your territory: {ownerName}" or similar.  
- If territory-kpis returns 400 (owner not in BQ): UI shows message, no crash.  
- Second load of territory page: KPIs load from cache (faster).

### 3.3 Edge cases

- **Empty pipeline:** Owner has no open opportunities → 200 with zeros; UI shows $0 and 0 opportunities, table empty or "No stages".  
- **Proxy down / bad key:** KPIs fail; UI shows fallback message; account list still works (or fallback to companies).

---

## 4. Pre–Phase 3 Checklist

Before moving to Phase 3, complete:

- [ ] Territory KPIs display on Account360 territory page (totals + by stage).
- [ ] Graceful degradation: KPIs failure does not break the page; message or hide section.
- [ ] Owner 404 handled (no crash; optional owner label).
- [ ] Hivemind_web territory-kpis and owner routes work when called via Go proxy (no searchParams undefined errors).
- [ ] At least one successful E2E: open Account360 → see KPIs (or clear "unavailable" message) and account list.
- [ ] Document any new failure modes discovered during Phase 2 and add to this runbook.

Phase 3 (later) can add: account-level pipeline, deeper account dashboard, or other deep-dive views.

---

## 5. Implementation summary (Phase 2)

- **customer360/web:** Account360 territory page calls `getAccount360TerritoryKpis()` and optionally `getAccount360Owner(userEmail)`; displays total pipeline, total opportunities, and pipeline-by-stage table; shows "Pipeline data unavailable" on error and "Your territory: {ownerName}" when owner resolves.
- **hivemind_web:** `territory-kpis` and `owner` routes use defensive `getSearchParams(request)` so they work when the request is proxied (no `request.nextUrl`).
- **customer360 Go proxy:** No changes; already forwards `/api/account360/territory-kpis` and `/api/account360/owner` with session user email.
