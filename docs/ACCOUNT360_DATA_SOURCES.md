# Account360: Where Data Comes From (Hivemind vs Customer360)

This doc clarifies **where** the email, activity, and signals data in Account360 comes from, and **why** Customer360 data sometimes doesn’t appear — so we can leverage both systems correctly.

---

## 1. Hivemind Signals tab (FIRE, campaign, timeline, Outreach-style emails)

**What you see:** Pipe FIRE, Land FIRE, web/content paths, campaign activity, product interest, and the **engagement timeline** (including items like `[Outreach] [Email] [Out]` with subject and sender).

**Source:** **Hivemind (BigQuery only).**

- **API:** Customer360 proxies `GET /api/account360/accounts/{id}/signals` → hivemind_web `GET /api/accounts/[id]/signals`.
- **Implementation:** `hivemind_web/src/app/api/accounts/[id]/signals/route.js` reads only BigQuery:
  - **FIRE scores:** `account_engagement_ds` (pipe_fire, land_fire).
  - **Web paths, content engagement, campaign activity, product interest:** `account_engagement_ds` (thirty_day_page_paths, contact_navigation_history, prospect_campaign_history, prospect_product_interest).
  - **Engagement timeline (including Outreach-style rows):** `solo_account_activity_context` (day, type, context, labels). That BQ table is populated by ETL (e.g. from Outreach, web, campaigns), **not** by Customer360.

So the **email/activity you see in the Signals tab** (e.g. “[Outreach] [Email] [Out] …”) is from **BigQuery** (Hivemind ETL), not from Customer360 Postgres or Gmail sync.

---

## 2. Customer360 data (Gmail, calendar, meetings, activity logs)

**What it has:** Companies, contacts, **company activities** (Gmail, calendar events, meetings, activity logs), renewals, sentiment, tasks, etc.

**APIs (all in Customer360):**

- **Resolve account → company:** `GET /api/companies/by-source-id?source=salesforce&source_id={salesforceAccountId}`. Returns the Customer360 company whose `source_id` matches the Salesforce account ID. **If no company has that source_id, you get 404** — that’s the “link” between Account360 (SFDC id) and Customer360 (company).
- **Company activities (the place that has Gmail/calendar):** `GET /api/companies/{id}/activities` (limit, sort). Returns activities for that company (email, meeting, etc.).
- **Other:** `GET /api/companies/{id}`, contacts, renewals, sentiment, activity-logs, etc.

**Where it’s used in Account360:**

- **Overview tab:** When the account is **linked** (company found by source_id), we show “Account activity (Customer360)” and “Contacts snapshot” using `getCompanyBySourceId("salesforce", id)` and `getCompanyActivities(company.id)`.
- **Company, Tech Stack, Contacts, Opportunity & Sentiment tabs:** All require a linked company; they call Customer360 companies/contacts/renewals/sentiment.
- **Signals tab:** Today it shows **only** Hivemind/BQ data. It does **not** yet show Customer360 activities in that tab (we added a “From Customer360” section so it can).

---

## 3. Why Customer360 “never shows anything” in some views

- **15 vs 18 character Salesforce IDs:** Both BQ and Customer360 use the same Salesforce Account IDs, but IDs can be stored as **15-char** (common in BQ/exports) or **18-char** (case-safe form from the Salesforce API). Customer360’s sync stores whatever the SF API returns (typically 18). The lookup used to require an **exact** string match, so a 15-char id from hivemind didn’t match an 18-char `source_id` in `companies`. **Fix:** `GET /api/companies/by-source-id` now tries an exact match, then for `source=salesforce` a **prefix match** (normalize to 15 chars and match `source_id = $2 OR source_id LIKE $2 || '%'`), so 15-char and 18-char IDs both resolve to the same company.
- **Account not linked:** If no Customer360 company has that Salesforce account ID (in either form), `getCompanyBySourceId("salesforce", id)` returns 404 and `company` is null. Then:
  - No “Account activity (Customer360)” in Overview.
  - No Company / Contacts / Opportunity & Sentiment tabs (they’re disabled).
  - No Customer360 activity in the Signals tab until the account is linked.
- **Linking:** Ensure the company in Customer360 has the correct **source** (e.g. `salesforce`) and **source_id** (the Salesforce account 15/18-char ID). Sync or mapping must set that; otherwise the app has no way to know which company corresponds to this account.

---

## 4. How we use both (best result)

- **Hivemind (BQ):** FIRE, web/campaign/product signals, and the engagement timeline that includes Outreach/campaign-driven rows. Stay as-is; it’s the right source for that.
- **Customer360:** Gmail, calendar, meetings, and activity logs for **linked** accounts. We **do** use it:
  - Overview tab: “Account activity (Customer360)” when `company` exists.
  - Signals tab: “From Customer360” section added so when the account is linked, we also show company activities (Gmail, calendar, etc.) in the same place as the BQ timeline. When not linked, we show a short note that linking is required to see Customer360 activity here.

So we **are** using Customer360; it only appears when the Account360 account is linked to a Customer360 company via Salesforce source_id.
