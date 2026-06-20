# Account360 Phase 1 — Failure Modes & Local Test Cases

Use this runbook to verify the hivemind_web API key, owner resolution, accounts-by-owner, territory KPIs (with Firestore cache), and customer360 bridge locally.

---

## Pre–Phase 2: What to test beforehand

Before moving to the next implementation phase, run these in order:

1. **Hivemind_web (direct)**  
   - Start hivemind_web. Use the same API key you put in customer360 as `HIVEMIND_API_KEY`.  
   - **Owner:** `curl -s -H "x-api-key: $HIVEMIND_API_KEY" "http://localhost:3000/api/account360/owner?user_email=YOUR_SFDC_EMAIL"` → expect 200 and `ownerId` (or 404 if that email isn’t in BQ `sfdc_key_user_append_fields`).  
   - **Accounts by owner:** `curl -s -H "x-api-key: $HIVEMIND_API_KEY" "http://localhost:3000/api/accounts?ownerEmail=YOUR_SFDC_EMAIL&rows=10"` → expect 200 and `records`/`pages` (empty is ok if sync hasn’t run or you have no accounts).  
   - **Territory KPIs:** Same header and `.../api/account360/territory-kpis?owner_email=YOUR_SFDC_EMAIL` → first call `X-Cache: miss`, second call `X-Cache: hit`.  
   - **Bad key:** Omit the header or use a wrong key → expect 401.

2. **Customer360 (with bridge)**  
   - customer360 `.env` has `HIVEMIND_API_KEY` and (for local) `HIVEMIND_WEB_API_BASE_URL` (e.g. `http://localhost:3000`).  
   - Start the customer360 Go backend so it reads those and proxies `/api/account360/*` to hivemind_web with `x-api-key`.  
   - Log in to customer360, open **Account360**. Expect the territory list to come from hivemind_web (owner-scoped by your session email), or a clear error if the proxy isn’t implemented yet.

3. **If the Go proxy isn’t built yet**  
   - You can still proceed to Phase 2. Phase 2 work (territory KPIs in the UI, pipeline, etc.) can assume the bridge will be added; the frontend already calls `/api/account360/accounts` and `/api/account360/territory-kpis`.  
   - Before *relying* on Account360 in production, the proxy must be implemented and tested with `HIVEMIND_API_KEY`.

4. **Process**  
   - BQ checklist (Phase 1.3): dataset and tables confirmed, hivemind_web can read them; sign-off per your process.

---

## 1. Failure modes (what can go wrong)

| Area | Failure mode | Symptom / how to detect | Mitigation |
|------|----------------|--------------------------|------------|
| **API key auth** | No `x-api-key` and no Firebase session | `401 Unauthorized` or `Invalid API key` | Use Admin → API Keys to create a key; send `x-api-key: <key>` (or sign in to hivemind_web for Firebase auth). |
| **API key auth** | Wrong or revoked key | `401 Invalid API key` | Regenerate key in Admin → API Keys; update customer360 `.env`. |
| **Owner resolution** | `user_email` not in BQ `sfdc_key_user_append_fields` | `404 Owner not found for this email` | Ensure the email exists in SFDC User and dbt has synced `sfdc_key_user_append_fields`; use a known-good email for tests. |
| **Owner resolution** | BQ dataset missing or wrong | `500 HIVEMIND_BQ_DATASET or BQ_DATASET is not set` or BQ query error | Set `HIVEMIND_BQ_DATASET` (or `BQ_DATASET`) in hivemind_web `.env` to the dataset that contains `sfdc_key_user_append_fields`. |
| **Accounts by owner** | Firebase accounts missing `owner_id` | Empty list when filtering by `ownerEmail` / `ownerId` | Run accounts sync: POST `/api/accounts/sync` (admin) so Firestore docs get `owner_id` from BQ `sfdc_key_account_append_fields`. |
| **Accounts by owner** | Firestore index missing for `owner_id` + `row_num` | BQ/Firestore error in logs: "The query requires an index" | Create composite index in Firebase Console (link usually in the error) for collection `accounts`, fields `owner_id` (Asc), `row_num` (Asc); or add `became_customer` if you filter by it. |
| **Territory KPIs** | BQ table/dataset wrong or not built | `500` and BQ error in logs (table not found, permission, etc.) | Ensure `sfdc_key_opportunity_append_fields` exists in the same BQ dataset; run gtmo_transforms if needed. |
| **Territory KPIs cache** | Firestore write fails (perms or collection) | First request works (BQ), subsequent still hit BQ and no `X-Cache: hit` | Check Firebase credentials and that the app can create/write to `territory_kpis_cache`. |
| **Customer360 bridge** | Go proxy not implemented | Account360 territory page shows companies from `listCompanies` (customer360 DB) or "Failed to load accounts" if no fallback | Implement Go proxy per `ACCOUNT360_HIVEMIND_BRIDGE.md`; set `HIVEMIND_WEB_API_BASE_URL` and `HIVEMIND_WEB_API_KEY` in customer360 backend env. |
| **Customer360 bridge** | Wrong API key or base URL in Go | 401/502 from customer360 when opening Account360 | Verify key in customer360 `.env` matches a key created in hivemind_web Admin; verify base URL is reachable from Go (e.g. `http://localhost:3000` for local hivemind_web). |
| **Customer360 bridge** | hivemind_web returns 500 on GET /api/accounts | UI shows 500; request fails in hivemind_web | Check **customer360 Go backend logs** for `account360 proxy: upstream 5xx` (body includes hivemind error). Check **hivemind_web** logs for full stack. Common cause: Firestore composite index missing for `(owner_id, row_num)` on collection `accounts` — create it in Firebase Console or use the link in a 503 response. |

---

## 2. Prerequisites (local)

- **hivemind_web**: `.env` (or `.env.local`) with `FIREBASE_PRIVATE_KEY`, `HIVEMIND_BQ_DATASET` (or `BQ_DATASET`), and BQ credentials (`GOOGLE_APPLICATION_CREDENTIALS` or `BQ_PRIVATE_KEY`). Firebase project has Firestore and the `accounts` collection (populated by sync).
- **customer360**: Backend (Go) running (e.g. port 8080); if testing bridge, set `HIVEMIND_WEB_API_BASE_URL` and `HIVEMIND_WEB_API_KEY`. Frontend proxies `/api` to the backend.

---

## 3. Test cases (hivemind_web)

Run hivemind_web locally (e.g. `yarn dev` → http://localhost:3000). Replace `YOUR_API_KEY` with a key from Admin → API Keys and `KNOWN_USER_EMAIL` with an email that exists in `sfdc_key_user_append_fields`.

### 3.1 API key lifecycle (Admin)

1. **List keys**  
   - Sign in as admin → Admin → scroll to API Keys section at bottom.  
   - **Expect:** Table shows "No API keys yet" or existing keys (masked).

2. **Create key**  
   - Enter name (e.g. `customer360`), click "Create key".  
   - **Expect:** Raw key shown once in yellow box; "Copy" works; table shows new row with that name and prefix.

3. **Create key without name**  
   - Leave name empty, click "Create key".  
   - **Expect:** Error message (name required).

4. **List keys (unauthenticated)**  
   - Log out or use a session with no admin role.  
   - Open `/admin/roles` and scroll to API Keys.  
   - **Expect:** "Admin access required" or no API Keys section.

### 3.2 Owner resolution

5. **GET /api/account360/owner?user_email=... (valid email)**  
   ```bash
   curl -s -H "x-api-key: YOUR_API_KEY" "http://localhost:3000/api/account360/owner?user_email=KNOWN_USER_EMAIL"
   ```  
   - **Expect:** `200` and `{ "ownerId": "...", "ownerName": "...", "userEmail": "..." }`.

6. **GET /api/account360/owner (missing user_email)**  
   ```bash
   curl -s -H "x-api-key: YOUR_API_KEY" "http://localhost:3000/api/account360/owner"
   ```  
   - **Expect:** `400` and `user_email query parameter is required`.

7. **GET /api/account360/owner?user_email=unknown@example.com**  
   - **Expect:** `404` and `Owner not found for this email`.

8. **GET /api/account360/owner (no auth)**  
   ```bash
   curl -s "http://localhost:3000/api/account360/owner?user_email=KNOWN_USER_EMAIL"
   ```  
   - **Expect:** `401` (or redirect if Firebase auth required).

### 3.3 Accounts by owner

9. **GET /api/accounts with ownerEmail**  
   ```bash
   curl -s -H "x-api-key: YOUR_API_KEY" "http://localhost:3000/api/accounts?ownerEmail=KNOWN_USER_EMAIL&page=1&rows=10"
   ```  
   - **Expect:** `200` and `{ "records": [...], "pages": N }`; records are only for that owner. If sync has not run or no accounts for that owner, `records` may be empty.

10. **GET /api/accounts with ownerId**  
    Use `ownerId` from test 5 in place of `ownerEmail`.  
    - **Expect:** Same shape; same owner scoping.

11. **GET /api/accounts without owner (Firebase auth)**  
    Sign in to hivemind_web, then open or curl with cookie:  
    `http://localhost:3000/api/accounts?page=1&rows=25`  
    - **Expect:** `200` and full (unscoped) list if no owner filter.

12. **GET /api/accounts with invalid API key**  
    ```bash
    curl -s -H "x-api-key: wrong" "http://localhost:3000/api/accounts?page=1&rows=5"
    ```  
    - **Expect:** `401 Invalid API key`.

### 3.4 Territory KPIs and cache

13. **GET /api/account360/territory-kpis (first call — cache miss)**  
    ```bash
    curl -s -i -H "x-api-key: YOUR_API_KEY" "http://localhost:3000/api/account360/territory-kpis?owner_email=KNOWN_USER_EMAIL"
    ```  
    - **Expect:** `200`, header `X-Cache: miss`, body with `ownerId`, `pipelineByStage`, `totalPipeline`, `totalOpportunities`. If BQ has no data for that owner, `pipelineByStage` may be `[]` and totals 0.

14. **GET /api/account360/territory-kpis (second call — cache hit)**  
    Same curl again within TTL (default 15 min).  
    - **Expect:** `200`, header `X-Cache: hit`, body includes `cachedAt`; response should be fast (no BQ).

15. **GET /api/account360/territory-kpis (missing owner)**  
    ```bash
    curl -s -H "x-api-key: YOUR_API_KEY" "http://localhost:3000/api/account360/territory-kpis"
    ```  
    - **Expect:** `400` and `owner_id or owner_email query parameter is required`.

16. **Territory KPIs after TTL**  
    Wait until `ACCOUNT360_TERRITORY_KPIS_CACHE_TTL` seconds have passed (or set to 60 for testing), then call again.  
    - **Expect:** `X-Cache: miss` again; cache refreshed.

### 3.5 Accounts sync (owner_id in Firebase)

17. **Run accounts sync (admin)**  
    POST `/api/accounts/sync` with admin auth (e.g. from Admin → Roles page or curl with Firebase token), body e.g. `{}` or `{ "limit": 100 }`.  
    - **Expect:** `200` and `{ "success": true, "written": N, "total": N }`. After this, GET accounts with `ownerEmail`/`ownerId` can return non-empty lists if BQ has owner data.

---

## 4. Test cases (customer360)

- **Prerequisite:** Go backend running with env pointing at hivemind_web (or skip bridge tests if proxy not implemented).

18. **Account360 territory page (bridge not implemented)**  
    Open customer360 web → Account360.  
    - **Expect:** Fallback to `listCompanies`; companies from customer360 DB are shown (or "No accounts to show" if empty). No 5xx.

19. **Account360 territory page (bridge implemented)**  
    Set `HIVEMIND_WEB_API_BASE_URL` and `HIVEMIND_WEB_API_KEY` in Go; restart. Open Account360.  
    - **Expect:** List from hivemind_web (owner-scoped by session email); each row links to `/account360/accounts/:id`.

20. **Account360 with wrong API key in Go**  
    Set invalid `HIVEMIND_WEB_API_KEY`, restart, open Account360.  
    - **Expect:** Fallback to companies or error message (depending on how Go proxy handles 401).

---

## 5. E2E: Go proxy through customer360 UI (required before Phase 2)

Run this end-to-end test to confirm the Go proxy works through the customer360 UI before moving on.

### 5.1 Prerequisites

- **hivemind_web**: API key created in Admin → API Keys; BQ/Firestore configured so at least owner resolution works for your email (see §3).
- **customer360**: `.env` in repo root must have:
  - `HIVEMIND_API_KEY` = same key as in hivemind_web (e.g. from Admin → API Keys).
  - `HIVEMIND_WEB_API_BASE_URL` or `HIVEMIND_BASE_URL` = base URL of hivemind_web (e.g. `http://localhost:3000` for local).
- **Logged-in user**: Use an email that exists in BQ `sfdc_key_user_append_fields` (or you’ll get empty list / 404 owner), and that is allowed by customer360 auth (e.g. `ALLOWED_EMAIL_DOMAIN`).

### 5.2 Steps

1. **Start hivemind_web** (so the Go backend can reach it):
   ```bash
   cd /path/to/hivemind_web && yarn dev
   ```
   Expect server on http://localhost:3000 (or your configured port).

2. **Start customer360 Go API** (reads `.env`; proxy enabled if both Hivemind vars set):
   ```bash
   cd /path/to/customer360 && make serve
   ```
   Expect API on http://localhost:8080. Log line: `Account360 proxy configured base_url=...` if proxy is on.

3. **Start customer360 frontend** (proxies `/api` to backend):
   ```bash
   cd /path/to/customer360/web && npm run dev
   ```
   Expect dev server on http://localhost:5173 (or the port Vite prints).

4. **Log in to customer360**  
   Open the frontend URL (e.g. http://localhost:5173), sign in with Google (or configured auth). Use an email that is in BQ `sfdc_key_user_append_fields` if you want a non-empty territory list.

5. **Open Account360**  
   In the app, go to **Account360** (territory view). The UI calls `GET /api/account360/accounts?page=1&rows=50` (and may call territory-kpis / owner). These hit the Go backend, which proxies to hivemind_web with `x-api-key` and the session user’s email for owner scoping.

### 5.3 What to expect

- **Success:** Territory list loads; data comes from hivemind_web (owner-scoped). Rows may be empty if that owner has no accounts in Firestore/BQ. No 502/503 in UI; backend logs show no proxy errors.
- **503:** “Account360 proxy not configured” — backend env missing base URL or `HIVEMIND_API_KEY`.
- **502 / “Upstream request failed”:** hivemind_web not reachable (wrong URL, or hivemind_web not running), or TLS/network issue.
- **401 from upstream:** API key wrong or revoked; fix key in customer360 `.env` to match hivemind_web Admin → API Keys.
- **Empty list but 200:** Normal if your user’s email has no accounts in hivemind (or owner resolution returns 404 and UI falls back). Verify with curl to hivemind_web (see §3) using the same email.

### 5.4 Optional: verify proxy with curl (same session user)

After logging in to customer360 in the browser, copy the auth cookie and call the Go backend:

```bash
# Replace COOKIE_VALUE with your session cookie from browser DevTools → Application → Cookies
curl -s -b "auth_token=COOKIE_VALUE" "http://localhost:8080/api/account360/accounts?page=1&rows=5"
```

Expect 200 and JSON `{ "records": [...], "pages": N }` from hivemind_web (or empty records). Unauthenticated: 401.

---

## 6. Quick checklist (copy-paste)

- [ ] hivemind_web: Create API key in Admin → API Keys; copy key.
- [ ] hivemind_web: `GET /api/account360/owner?user_email=<known email>` → 200 + ownerId.
- [ ] hivemind_web: `GET /api/accounts?ownerEmail=<same>&rows=10` → 200 + records (or empty if none).
- [ ] hivemind_web: `GET /api/account360/territory-kpis?owner_email=<same>` → 200, first time X-Cache: miss, second time X-Cache: hit.
- [ ] hivemind_web: No auth / bad key → 401 on account360 and accounts endpoints.
- [ ] customer360: Open Account360 → page loads (fallback or bridge); no crash.
- [ ] customer360 E2E: Set HIVEMIND_WEB_API_BASE_URL (or HIVEMIND_BASE_URL) + HIVEMIND_API_KEY in backend; run §5 (hivemind_web → Go API → web UI → Account360) → hivemind-sourced list.

---

## 7. Phase 1 sign-off: next steps to test and validate

Once the territory list and account detail are working in the UI, run these to validate before Phase 2.

### Done already (you’ve confirmed)

- [x] Account360 territory list loads (unscoped, 50–200 accounts from hivemind).
- [x] Clicking an account opens the detail page; GET `/api/account360/accounts/:id` returns 200 and the card shows name, owner, ID.

### Recommended before Phase 2

1. **Single-account by ID (already working)**  
   - Click 2–3 different accounts from the list.  
   - **Expect:** Each loads with correct name and ID; no "invalid company ID" or 500.

2. **Optional: owner-scoped list (no unscoped)**  
   - In `account360-territory.tsx` temporarily set `unscoped: false` (or remove the option) so the list uses session-owner scoping.  
   - Reload Account360.  
   - **Expect:** List is owner-scoped (may be empty if your user has no accounts); no 500. Restore `unscoped: true` after if you prefer it for UI work.

3. **Optional: territory-kpis and owner via proxy**  
   - If your UI or scripts will use them: with customer360 running, call (with auth cookie or session):  
     - `GET /api/account360/territory-kpis`  
     - `GET /api/account360/owner`  
   - **Expect:** 200 and JSON (or 404 for owner if email not in BQ). See §3 and §5.4 for curl examples.

4. **Quick regression**  
   - **Proxy off:** Stop hivemind_web or clear `HIVEMIND_WEB_API_BASE_URL`; restart customer360 API. Open Account360 → **Expect:** Fallback to customer360 companies or clear error, no crash.  
   - **Bad key:** Set invalid `HIVEMIND_API_KEY`, restart API, open Account360 → **Expect:** Fallback or 401-style error, no crash.

5. **BQ / data (if you care for production)**  
   - Per your process: confirm BQ dataset and tables (`sfdc_key_user_append_fields`, `sfdc_key_opportunity_append_fields`, etc.); hivemind_web can read them; accounts sync has run if you need owner-scoped data.

### Sign-off

- [ ] Single-account detail works for multiple IDs.
- [ ] (Optional) Owner-scoped list and/or territory-kpis/owner tested.
- [ ] (Optional) Fallback and bad-key behavior confirmed.
- [ ] Ready for Phase 2 (territory KPIs in UI, pipeline, etc.).

**After Phase 2:** See [ACCOUNT360_PHASE2_RUNBOOK.md](ACCOUNT360_PHASE2_RUNBOOK.md) for Phase 2 failure modes, test cases, and Pre–Phase 3 checklist.
