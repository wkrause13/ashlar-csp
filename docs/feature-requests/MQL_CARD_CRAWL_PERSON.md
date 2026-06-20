# Feature request: “Crawl” button on MQL/signal card rows

**Status:** Future / not implemented  
**Area:** Account360 Territory — Inbound MQLs & Signals panel  
**Created:** 2026-02

---

## Summary

Add a **per-card action** on each MQL/signal row in the Territory “Inbound MQLs & Signals” view that lets MQL users **crawl** that person. The crawl would be executed via **hivemind_web’s API** and would cover the web, LinkedIn, and other supported means.

---

## Context

- **Where:** Each card row in the MQLs & Signals list (both the popdown “Inbound MQLs & Signals Across Territory” and the lower “Inbound MQLs & Signals” card).
- **Who:** MQL/territory users viewing their prospects and signals.
- **Current state:** Cards show name, company, date, action type, product interest, and detail; there is no action to trigger enrichment or crawl for that person.

---

## Proposed behavior

- **Button:** One button per card row (e.g. “Crawl” or “Enrich”) that is clearly an action to crawl that prospect/person.
- **Backend:** Call hivemind_web’s existing API that crawls people on the web and via LinkedIn (and any other means that API supports). No new crawl engine in Customer360; Customer360 is a client of hivemind_web.
- **Scope:** Trigger a crawl for the **person** represented by that row (e.g. identified by prospect/contact id or by name+company/email as required by the hivemind_web API).
- **UX:** Optional: loading state, success/failure toast or inline message, and possibly a note that results will appear in hivemind or a linked system once the crawl completes (per product decisions).

---

## Out of scope for this doc

- Implementation details (endpoints, payloads, auth).
- Whether the button is shown to all users or only certain roles.
- Rate limiting, permissions, or cost controls (to be defined when implementing).

---

## Dependencies

- **hivemind_web:** Existing (or future) API that accepts a request to crawl a person (web + LinkedIn + other means). Customer360 will call this API; no crawl logic lives in Customer360.
- **Customer360:** UI only — add the button and wire it to the hivemind_web crawl API.

---

## References

- Territory MQL/signals panel: `customer360/web/src/pages/account360-territory.tsx` (card rows in MQLs & Signals popdown and lower card).
- Data/design: `customer360/docs/ACCOUNT360_TERRITORY_MQL_SIGNALS_DATA_AND_DESIGN.md`.
- Crawl capability: hivemind_web (and related crawl/LinkedIn services); exact API to be confirmed at implementation time.
