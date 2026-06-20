# Account360 ↔ Hivemind Web API bridge

The customer360 UI (Account360 territory and account views) can use **hivemind_web** as the source of account and territory KPI data. The Go backend should act as a **bridge**: it proxies requests to hivemind_web with a customer360-scoped API key and passes the **logged-in user’s email** for owner scoping.

## Env (Go backend)

- **HIVEMIND_WEB_API_BASE_URL** — Base URL of hivemind_web (e.g. `https://hivemind.example.com` or `http://localhost:3000` for local).
- **HIVEMIND_API_KEY** — API key created in hivemind_web Admin → API Keys (e.g. name “customer360”). Stored in customer360 `.env`; do not expose to the frontend. The Go proxy should send this as the `x-api-key` header when calling hivemind_web.

## Endpoints to implement (Go proxy)

All of these should require an authenticated session and forward the **current user’s email** for owner scoping.

1. **GET /api/account360/accounts?page=1&rows=50**  
   - Proxy to: `GET {HIVEMIND_WEB_API_BASE_URL}/api/accounts?page=1&rows=50&ownerEmail={userEmail}`  
   - Headers: `x-api-key: {HIVEMIND_API_KEY}`  
   - Return the JSON body (e.g. `{ records, pages }`).

2. **GET /api/account360/territory-kpis**  
   - Proxy to: `GET {HIVEMIND_WEB_API_BASE_URL}/api/account360/territory-kpis?owner_email={userEmail}`  
   - Headers: `x-api-key: {HIVEMIND_API_KEY}`  
   - Return the JSON body (e.g. `{ ownerId, pipelineByStage, totalPipeline, totalOpportunities }`).

3. **GET /api/account360/owner?user_email=...** (optional; frontend can use this to resolve owner)  
   - Proxy to: `GET {HIVEMIND_WEB_API_BASE_URL}/api/account360/owner?user_email={userEmail}`  
   - Headers: `x-api-key: {HIVEMIND_API_KEY}`  
   - Return the JSON body (e.g. `{ ownerId, ownerName, userEmail }`).

## Frontend

The web app already calls:

- `GET /api/account360/accounts?page=1&rows=50` for the territory list (with fallback to `GET /api/companies` if the bridge is not implemented).
- `GET /api/account360/territory-kpis` and `GET /api/account360/owner` are available on the API client for future use.

Once the Go proxy is in place and env is set, the Account360 territory view will use hivemind-sourced accounts scoped to the logged-in user.
