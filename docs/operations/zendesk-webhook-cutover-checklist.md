# Zendesk Webhook Cutover Checklist

Run through this checklist in order. Do NOT proceed to the next step until the previous one is green.

Companion document: `docs/operations/zendesk-webhook-setup.md` (the configuration runbook). This document is the staged rollout gate; that document is the detailed how-to.

GitOps repo: `customer-success-shared-infrastructure`.

**Cutover status — 2026-05-19:** Stages 1, 2, 3, 4 complete. Webhook is the primary ingest path; polling reconciles every 6 hours; hourly comment-author backfill cron drains gaps. Stage 5 (alerting + IAM-in-IaC) is the formal close.

## Stage 1: Deploy api binary with wiring  ✅ COMPLETE

- [x] GCP Secret Manager key `customer360-zendesk-webhook-secret` seeded (v3 — Zendesk-generated signing secret; v1/v2 superseded during validation)
- [x] ExternalSecret `customer360-zendesk-webhook` in customer360 namespace materializes the K8s Secret of the same name
- [x] PR `customer-success-shared-infrastructure#6`: "feat(customer360): Zendesk webhook receiver wiring (Stage 1)" merged 2026-05-14
- [x] PR `customer-success-shared-infrastructure#7`: "fix(customer360): wire Zendesk API credentials into api Deployment" merged 2026-05-14 (added `ZENDESK_SUBDOMAIN` / `ZENDESK_EMAIL` / `ZENDESK_API_TOKEN` env vars; required for the webhook processor's enrichment + ticket fetch)
- [x] PR `customer-success-shared-infrastructure#8`: "fix(customer360): cloud-sql-proxy as native sidecar in api Deployment" merged 2026-05-14 (eliminates the cloud-sql-proxy startup race that was disabling webhook wiring on pod restart)
- [x] PR `customer-success-shared-infrastructure#9`: "fix(customer360): use cloud-sql-proxy /startup http probe" merged 2026-05-15 (corrected the sidecar startupProbe — tcpSocket dialed pod IP, the proxy binds loopback)
- [x] Argo CD has reconciled the api deployment; new pods are running with `ZENDESK_WEBHOOK_SECRET_C360` populated
- [x] `curl -X POST https://customer360.cs.solo.io/api/zendesk/webhooks -d '{}'` returns `401`
- [x] `curl https://customer360.cs.solo.io/api/health/zendesk-webhook` returns `200` with `{"last_event_received_at": null, "seconds_since_last_event": null}` (validated before any events arrived)

## Stage 2: Configure Zendesk admin  ✅ COMPLETE

Configured via the Zendesk Webhooks API rather than the admin UI — same result, captured here for future reference.

- [x] Webhook created (Zendesk id `01KRM7Y0T6C564GHAPYRFNGSDX`, name "customer360 webhook receiver")
- [x] Endpoint set to `https://customer360.cs.solo.io/api/zendesk/webhooks`
- [x] HMAC signing secret retrieved from Zendesk and synced into GCP Secret Manager (v3 of `customer360-zendesk-webhook-secret`); api pods rolled to pick up the new value
- [x] Subscriptions: `zen:event-type:ticket.created`, `zen:event-type:ticket.comment_added`
  - Note: `zen:event-type:ticket.updated` is NOT a Zendesk direct-subscription event — it returns `InvalidWebhookSubscriptions` from `POST /api/v2/webhooks`. Other ticket-field updates (status, tag, priority, assignee, custom_fields) flow via the polling reconcile only; this is the documented design.
- [x] Live validation: test ticket created via Zendesk API → `ticket.created` event landed in inbox with `status='processed'`; test comments on the same ticket fired `ticket.comment_added` events that also processed cleanly. End-to-end HMAC verify + parse + upsert verified.
- [x] Test data cleaned up post-validation (tickets, inbox rows, comment rows, interaction rows).

Implementation notes that landed during Stage 2 (carry forward for future operators):

- **Insert-first contract** (commit `121d494`): the handler persists the raw payload to the inbox BEFORE parsing. Parse failures land the row at `status='failed'` with the parser error captured, never lose the body. This was load-bearing for discovering the actual Zendesk payload shape.
- **Parser rewrite** (commit `ec80467` — `feat(zendesk): rewrite webhook parser for real Zendesk payload shape`): the original parser assumed `event.ticket` and integer IDs. Real Zendesk webhooks put ticket fields under `detail.*` with stringified IDs and uppercase enums. For `ticket.created`/`ticket.updated`, the processor now calls `client.GetTicket` to get the canonical Ticket including `custom_fields` (the migration-related flag stays in real-time sync). For `ticket.comment_added`, the processor uses the webhook payload directly — Zendesk only carries `id`/`body`/`is_public`/`author{id,name,is_staff}` — and reconstructs `html_body` server-side as `<div class="zd-comment" dir="auto"><p dir="auto">{escaped body}</p></div>` to match Zendesk's plain-text-comment format. Attachments are NOT in the webhook payload at all; the polling reconcile's existing `syncCommentAttachments` flow continues to back them in.

## Stage 3: Soak — 24 hours  ✅ COMPLETE

Soak ran 2026-05-15 ~15:19 UTC through 2026-05-18 ~16:36 UTC (~73 hours, well past the 24h gate). Final numbers from the soak window:

- [x] First real production event arrived within seconds of reactivation — confirmed via the inbox query.
- [x] Across the entire soak: 246+ events received, 100% `status='processed'`, zero failures, zero parse errors, zero signature failures, zero stuck rows, zero `zendesk_webhook_panic` log lines. Zendesk-side invocations API reported 100/100 = HTTP 200 on the last 100 deliveries.
- [x] Processing latency: p50 = 62 ms (comment_added) / 1.07 s (ticket.created — includes the `client.GetTicket` callback by design). p95 = 1.66 s.
- [x] api pod restarts since Stage 1 rollout: 0.
- [x] Spot-checks on multiple tickets confirmed `zendesk_tickets` populated (status/priority lowercase via API fetch, company_id resolved via domain lookup), `zendesk_ticket_comments` populated (author_role mapped correctly from `is_staff`, `html_body` reconstructed wrapper present).

### Bug discovered during soak (resolved before Stage 4)

`author_email` was empty on 100% of webhook-era comments (vs 94.6% on the pre-soak baseline). Root cause: Zendesk's webhook payload only carries `author.id` / `author.name` / `author.is_staff` — no email. The polling reconcile would normally fill the gap via `GetUser`, but `canSkipCommentFetch` (the comment-count optimization) short-circuits polling when DB count matches Zendesk count, which is always true after the webhook inserts the row. Fix landed before Stage 4:

- Commit `a975c6c` (v0.3.83 — note: this tag pointed at a pre-rebase orphan commit and got rebuilt as v0.3.84 from `ba554fc`): `UpsertZendeskComment` ON CONFLICT clause now uses `NULLIF + COALESCE` for `author_name` and `author_email` so webhook upserts no longer clobber populated values; `ListCommentsWithMissingAuthors` WHERE clause broadened to also match missing email.

## Stage 4: Reduce polling frequency  ✅ COMPLETE

- [x] PR `customer-success-shared-infrastructure#22`: "chore(customer360): zendesk polling becomes 6-hourly reconcile" merged 2026-05-19.
- [x] PR `customer-success-shared-infrastructure#21`: "feat(customer360): hourly Zendesk comment-author backfill CronJob" merged 2026-05-19 (paired with the SQL-side fix above).
- [x] Argo reconciled: `kubectl -n customer360 get cronjob customer360-sync-zendesk -o jsonpath='{.spec.schedule}'` → `0 */6 * * *`; `customer360-zendesk-backfill-authors` cronjob also live on `15 * * * *`.
- [x] Polling-on-new-schedule run completed successfully.

### Backfill cron bugs discovered + fixed during Stage 4

The newly-scheduled `BackfillCommentAuthors` ran straight into two latent infinite-loop bugs that the old manual-only invocation had hidden:

- **Deleted-user trap** — when `GetUsers` returned no result for an author id (deleted Zendesk account), the old code `continue`d without updating the row, so `ListCommentsWithMissingAuthors` returned the same 100 rows forever. ~7,296 chronic pre-soak rows in this state. Fix in commit `f43b21d` (v0.3.85): tombstone deleted-user rows with `author_name = "(deleted)"` / `author_email = "deleted@zendesk.invalid"` (RFC 6761 reserved TLD), but only when `GetUsers` succeeded (positive miss vs. transient API error are distinguished).
- **Email-less-user trap** — Zendesk Talk callers (author_name = `"Caller +1 (xxx) xxx-xxxx"`) exist as user records but have no email. `UpdateCommentAuthor` wrote NULL email, the WHERE clause re-matched the row, infinite loop. 29 rows in this state. Fix in commit `cf3bfd4` (v0.3.86): when `user.Email == ""` write the `(no email)` sentinel via `pgtype.Text{Valid: true}` so the row drops out of the missing-authors set.

Both fixes also include a belt-and-suspenders `if batchProgress == 0 { break }` guard so any future regression that reintroduces the same shape of bug bails out within one batch instead of looping until the activeDeadline kills the pod.

Post-fix backfill runtime: ~12 seconds per cron invocation (vs. the previous activeDeadline-killed 15-minute runs). Steady-state missing-authors set is ~30–100 rows (matches the recent-arrivals window between cron runs).

## Stage 5: Post-cutover monitoring (ongoing)  📌 OPEN

- [ ] Alerting rules added per `docs/operations/zendesk-webhook-setup.md` "Alerting recommendations" — page on `seconds_since_last_event > 1800` (or `null` for > 1 hour), failed-event accumulation rate, rows stuck at `status='received'` > 5 minutes, and the stable log substrings `zendesk_webhook_panic` / `zendesk_webhook_mark_error` / `zendesk_webhook_health_query_error`.
- [ ] Apply the `external-secrets@customer-success-386314.iam.gserviceaccount.com` → `roles/secretmanager.secretAccessor` IAM binding on `customer360-zendesk-webhook-secret` via IaC. The binding was added imperatively during Stage 1; without IaC capture it will not survive a clean reapply of cluster IAM.
- [ ] Fix the GitOps auto-bump CI race. The `Update GitOps Repo` step in the Docker Build workflow does `git fetch` → `git commit` → `git push` without a retry loop, so it fails every time a concurrent commit lands between fetch and push (observed on v0.3.79, v0.3.81, v0.3.83, v0.3.84, v0.3.85). Workaround so far has been manual `gh run rerun --failed`. Either a retry loop or a `git fetch && git rebase && git push --force-with-lease` is the right shape.
- [ ] (Nice to have) Replace the sentinel pattern in `BackfillCommentAuthors` with a `comment_author_last_attempted_at` column on `zendesk_ticket_comments`, plus an `IS NULL OR last_attempted_at < NOW() - INTERVAL '1 day'` filter in `ListCommentsWithMissingAuthors`. The sentinel values (`(deleted)`, `(no email)`, `deleted@zendesk.invalid`) are functionally correct but ugly in the UI — a real `last_attempted_at` column would let us keep `author_email = NULL` and not pollute the data with markers.
- [ ] Document any failures observed during cutover for follow-up (see "Bugs discovered" subsections in Stages 3 and 4 above).

## Coordination Notes  (resolved during Stage 1)

Recorded for posterity — both concerns were addressed before Stage 1 merge.

### 1. ZENDESK_WEBHOOK_SECRET_C360 wiring (resolved)

The api Deployment did not previously reference any Zendesk webhook secret. Resolution: a dedicated ESO-managed Secret (`customer360-zendesk-webhook`) holds the value, synced from GCP Secret Manager (`customer360-zendesk-webhook-secret`). The api Deployment env references this Secret directly with `optional: true` so pods boot before ESO has synced. See `gitops/apps/customer360/zendesk-webhook-externalsecret.yaml` and `api-deployment.yaml` for the wiring.

### 2. incident-workspace zendesk-bridge consumer (resolved)

The pre-existing `incident-workspace-zendesk-bridge` deployment uses `ZENDESK_WEBHOOK_SECRET` (no suffix). Our env var was renamed to `ZENDESK_WEBHOOK_SECRET_C360` everywhere to disambiguate; the two consumers run in separate namespaces (`customer360` vs `incident-workspace`) with separate Secret resources, separate signing secrets, and separate Zendesk webhooks pointing at separate URLs (`customer360.cs.solo.io/api/zendesk/webhooks` vs `issue-workspace.cs.solo.io/webhooks/zendesk`). No coordination footgun remains.
