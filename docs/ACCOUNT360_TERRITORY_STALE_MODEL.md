# Territory Staleness Model — Opportunity Shelf Life (Contract 3)

**Purpose:** Define how we flag “stale” (and “at risk”) **opportunities** in the **Opportunity Shelf Life** panel so the model is simple and explainable. This model applies to **shelf life**, not to the “Upcoming Meetings & Activity Gaps” panel.

---

## 1. Where it applies

- **Opportunity Shelf Life (Contract 3):** Status (Healthy / At Risk / Stale) is derived using ratio and **median(ratio)** so anyone worse than the median is flagged. **Needs-activity compliance:** when the shelf-life API returns `needsActivityComplianceBad` (14+ days past last-in-needs-activity for that account), the row is treated as **Stale**.
- **Activity Gaps (Contract 7):** Staleness there is **not** this model. Activity Gaps use the simple rule: **stale = days_since_last_activity >= 14** (threshold only, no composite or median).

---

## 2. What is the ratio?

Each opportunity has:

- **Stage** (e.g. Discovery, Meeting Booked, Technical Alignment).
- **Stage limit** = max days we allow in that stage before it’s “over limit” (e.g. Discovery 90, Meeting Booked 30, Technical Alignment 180). Defined in `THRESHOLD_DAYS_BY_STAGE` (API and UI).
- **daysInCurrentStage** = how long it’s been in that stage (from BQ `CurrentStageDurationDays` or derived).

Then:

- **ratio = daysInCurrentStage / stageLimitDays**

So **ratio is “how far through the allowed time”** for that stage:

- **0.5** = halfway to the limit (e.g. 45 days in Discovery with 90-day limit).
- **1.0** = at the limit (e.g. 90 days in Discovery).
- **> 1.0** = over the limit (e.g. 100 days in Discovery → 100/90 ≈ 1.11).

Using ratio lets us compare across stages: “90 days in Discovery” and “30 days in Meeting Booked” are both at 100% of their respective limits (ratio = 1.0).

---

## 2b. Inputs (shelf life)

| Input | Source | Description |
|-------|--------|-------------|
| **daysInStage** | BQ / entities | Days in current stage. |
| **stageLimitDays** | Stage-based limit (e.g. Meeting Booked 30d, Discovery 90d). | Max days before considered over limit. |
| **ratio** | `daysInStage / stageLimitDays` | How far through the stage limit (e.g. 1.2 = 20% over). |

**Needs-activity (wired, optional):** Per-account from **sfdc_key_prospect_append_fields** (ProspectStatus, ProspectLastInNeedsActivity). Shelf-life API joins to prospects by AccountId + owner; for accounts with prospects in “Needs Activity”, it computes `daysPastNeedsActivity` and sets `needsActivityComplianceBad` when ≥ 14. Territory page can treat compliance bad as Stale (can be disabled if not desired).

---

## 3. Stale / At Risk rule (shelf life) — ratio-only, median stage limit

- **Stage limit** = **median** of `daysInCurrentStage` for that stage across the owner’s cohort (data-driven). Fallback to fixed `THRESHOLD_DAYS_BY_STAGE` when a stage has no data or median is 0.
- **ratio** = `daysInCurrentStage / stageLimitDays` (so the limit is the median time others have spent in that stage).
- **Stale:** `ratio >= 1` (at or over the stage limit). No “worse than median” rule.
- **At Risk:** `ratio >= 0.7` and not Stale.
- **Healthy:** otherwise.

Implemented in the shelf-life API (per-stage median of days, then ratio-only status) and in the Territory page (API rows used as-is; entities fallback computes per-stage median and ratio-only).

---

## 4. Compliance (shelf life — implemented)

- Shelf-life API joins to **sfdc_key_prospect_append_fields** by AccountId and owner; for each account it takes the max **ProspectLastInNeedsActivity** among prospects where **ProspectStatus** is “Needs Activity”.
- **days_past_needs_activity** = `DATE_DIFF(CURRENT_DATE(), LastInNeedsActivity, DAY)`; **needsActivityComplianceBad** = `days_past_needs_activity >= 14`.
- Territory page: when a shelf-life row has **needsActivityComplianceBad === true**, status is set to **Stale** (overriding ratio/median).

---

## 5. Activity Gaps (Contract 7) — separate rule

- **Stale** there means only: `days_since_last_activity >= staleActivityDays` (default 14). No composite, no median. Simple threshold so “Upcoming Meetings & Activity Gaps” stays straightforward.

---

## 6. Alternative ways to calculate Stale

Current rule mixes two ideas: **(1)** absolute “over limit” (ratio ≥ 1) and **(2)** relative “worse than median” (ratio > median). So someone at ratio 0.5 can be Stale if the median is 0.4 (“worse than half the deals”), which can feel redundant or harsh.

**Options:**

| Approach | Stale when | At Risk when | Pros | Cons |
|----------|------------|--------------|------|------|
| **Ratio only** | ratio ≥ 1 | ratio ≥ 0.7 | Simple, explainable: “over your stage limit = Stale.” No cohort effect. | Ignores how this rep’s deals compare to each other. |
| **Median only** | ratio > median(ratio) | e.g. ratio > 0.7×median or a percentile | Purely relative: “worse than your typical deal.” | If everyone is stuck, half are still “Healthy.” Need a separate At Risk rule. |
| **Current (ratio + median)** | ratio ≥ 1 **or** ratio > median | ratio ≥ 0.7 and not Stale | Catches both “over limit” and “worse than half.” | Two rules; “worse than median” can mark people under 1.0 as Stale. |

**Recommendation:** If you want one clear rule, **ratio only** is easiest to explain: “Stale = over your stage limit (ratio ≥ 1); At Risk = 70% of the way there (ratio ≥ 0.7).” If you want cohort-relative only, use **median only** (e.g. Stale if ratio > median; optionally At Risk if ratio > some lower percentile). The code can be switched to either without changing the API.

---

## 7. Possible extensions

- **Shelf life:** Needs-activity compliance (14d past) is implemented; optional: use it or drop it for Stale; optional future: combine with ratio in a weighted composite.
- **Weights:** If we add a composite (e.g. ratio + days_past_needs_activity), weights could be configurable.
- **System-wide median:** Use system-wide median ratio for shelf life if available.
