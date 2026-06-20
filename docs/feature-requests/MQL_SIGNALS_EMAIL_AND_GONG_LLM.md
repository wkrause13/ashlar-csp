# Feature request: Email + Gong as LLM-derived signals in MQL/signals view

**Status:** Future / not implemented  
**Area:** Account360 Territory — Inbound MQLs & Signals panel  
**Created:** 2026-02

---

## Summary

Expose **email activity** and **Gong call** content as signal sources in the Territory “Inbound MQLs & Signals” view. The goal is not “email activity for its own sake,” but **LLM-derived insights** that are worth surfacing as signals. Use the same **lighter LLM** (e.g. gpt-4o-mini) already used for activity summarization to:

1. **Email:** Read the prospect’s **nav history** + **inbound email** (responses from the prospect, not us sending) and deduce insights worth surfacing as a signal in this view.
2. **Gong:** Read **Gong call** content/transcript and extract language that should be “called out” as an insight worth surfacing in this view.

There should be enough data to pull from (email store, Gong API) to feed the LLM and surface these as first-class signals alongside MQL, campaign, and nav-based signals.

---

## Context

- **Current state:** The MQL/signals panel uses BQ **sfdc_key_prospect_append_fields** for person-level rows (nav history, MQL, campaign, inferred interest). Email and Gong are **not** yet wired as signal sources. The design doc (ACCOUNT360_TERRITORY_MQL_SIGNALS_DATA_AND_DESIGN.md) notes that “where Outreach and LinkedIn Sales Navigator message/email data is stored” is TBD; Gong is available via API (e.g. hivemind_web env: GONG_API_BASE_URL, GONG_ACCESS_KEY).
- **User intent:** Email and Gong are “ripe to expose” and use the lighter LLM to parse out signals — i.e. not raw “email opened” or “call happened,” but **interpreted insights** (e.g. “Prospect responded with interest in X given their nav history,” or “Call highlighted concern Y”) that belong in this view.

---

## Proposed behavior

### Email as signal (LLM-derived)

- **Source:** Inbound email from the prospect (responses to us), not outbound. Where that data lives (Customer360, hivemind_web, Outreach, etc.) to be confirmed.
- **Inputs to LLM:** Prospect’s **nav history** (e.g. ProspectNavHistory from BQ or equivalent) + **email content** (body/snippet, thread context if available).
- **LLM role:** Deduce insights worth surfacing — e.g. intent, topics, alignment with content they’ve viewed — and produce a short **signal summary** (and optionally **action type** e.g. “Email response”) to show on the card.
- **Surfacing:** Same card row format as today: date, action type chip (e.g. “Email”), product/interest tags if inferred, and the LLM-generated insight as the signal detail. Caching (e.g. by prospect + email id) to avoid re-running the LLM on every load.

### Gong as signal (LLM-derived)

- **Source:** Gong call content/transcripts (and possibly metadata) for calls involving the prospect or their account. Gong API (or an existing hivemind_web integration) should provide enough to pull transcripts or key moments.
- **Inputs to LLM:** Call transcript (or selected segments), optionally prospect/account context.
- **LLM role:** Extract language that should be “called out” — e.g. strong interest, objection, competitor mention, timeline — and produce a short **signal summary** (and optionally **action type** e.g. “Gong call”) to show on the card.
- **Surfacing:** Same card row format: date (call date), action type chip (e.g. “Gong call”), and the LLM-generated insight as the signal detail. Caching by prospect/account + call id.

---

## Requirements (to be confirmed at implementation)

- **Data plumbing:** Identify where inbound email (prospect responses) and Gong call/transcript data live and how to query them by prospect/account/owner.
- **Lighter LLM:** Reuse the same small model and caching approach used for activity summarization; add prompts (and cache keys) for “email + nav → insight” and “Gong transcript → call-out insight.”
- **Deduplication:** If the same email or call is already represented as “Activity” or another type, avoid duplicate rows or merge into a single signal with the LLM insight.
- **Scoping:** Only prospects in the owner’s territory; only emails/calls that are relevant to that prospect or their account.

---

## Out of scope for this doc

- Exact API endpoints, schemas, or auth.
- Whether email is from Outreach, Gmail sync, or another store.
- Full Gong integration design (only the “call-out insight → signal” slice for this view).

---

## References

- Territory MQL/signals panel: `customer360/web/src/pages/account360-territory.tsx`
- Data/design: `customer360/docs/ACCOUNT360_TERRITORY_MQL_SIGNALS_DATA_AND_DESIGN.md` (§2 Email/Outreach/Sales Navigator, §4 Signals)
- Activity summarization LLM: `hivemind_web/src/app/api/account360/territory-mqls-signals/route.js` (summarizeActivityRows, cache, gpt-4o-mini)
- Gong: hivemind_web env (GONG_*); Gong API usage in codebase to be located when implementing.
