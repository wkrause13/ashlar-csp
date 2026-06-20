# Zendesk Webhook Setup Runbook

This runbook walks an operator through enabling real-time Zendesk ingestion: generating the signing secret, configuring the webhook in Zendesk admin, subscribing to event types, and verifying that deliveries flow through the receiver into the database.

## Scope

The receiver this runbook configures handles **forward-only** ticket and comment events from Zendesk. Historical data is not backfilled by the webhook; the existing polling sync (`cmd/sync zendesk`) continues to run as a low-frequency reconcile job that covers any gaps (missed deliveries, attachments not carried by webhooks, organization changes). Do not change the polling cron schedule as part of this runbook — that cutover is Task 11 of the implementation plan and happens only after 24 hours of clean webhook traffic.

Components touched:

- `zendesk_webhook_events` — durable inbox table. Every delivery lands here before processing.
- `POST /api/zendesk/webhooks` — public receiver. Verifies HMAC, persists the inbox row, acks 200 immediately, processes async.
- `GET /api/health/zendesk-webhook` — public freshness probe. Reports `last_event_received_at` and `seconds_since_last_event`.
- `WebhookProcessor` — in-process consumer that upserts tickets and comments via the same code path as the polling sync.
- Polling sync — still runs, will move to a 6-hour reconcile cadence after cutover.

## Prerequisites

- Admin access to the Zendesk instance at `solo-io.zendesk.com` (Admin Center -> Apps and integrations -> Webhooks).
- Ability to add or update the `ZENDESK_WEBHOOK_SECRET_C360` key in the `customer360-secrets` Kubernetes Secret. The Secret manifest lives at `gitops/apps/customer360/customer360-secrets.yaml` in the `customer-success-shared-infrastructure` repo; commit through the normal GitOps flow.
- Ability to roll the `customer360-api` Deployment in the `customer360` namespace.
- `kubectl` access to the prod cluster.
- `psql` (or equivalent) access to the customer360 PostgreSQL database, e.g. via `make psql` or the cloud-sql-proxy sidecar.

Before starting, confirm the api binary already exposes the receiver. The endpoint is wired but inactive until `ZENDESK_WEBHOOK_SECRET_C360` is set:

```bash
curl -s https://<api-host>/api/health/zendesk-webhook
```

A 200 with `{"last_event_received_at":null,"seconds_since_last_event":null}` confirms the build is deployed. Anything else (404, 502, connection refused) means stop and verify the deploy is healthy first.

## Generate the Signing Secret

Generate a 32-byte random secret. Either of these works:

```bash
openssl rand -base64 32
```

```bash
head -c 32 /dev/urandom | base64
```

Treat the output as a credential. Do not paste it into chat, tickets, or PR descriptions. Store it in two places, in this order:

1. The `customer360-secrets` Kubernetes Secret under key `ZENDESK_WEBHOOK_SECRET_C360`. Update the manifest, commit through GitOps, and let Argo CD reconcile.
2. Zendesk's webhook config (covered in the next section).

Once the Secret is reconciled, add a `ZENDESK_WEBHOOK_SECRET_C360` env var to the `customer360-api` Deployment (the same pattern used for `SLACK_SIGNING_SECRET`):

```yaml
- name: ZENDESK_WEBHOOK_SECRET_C360
  valueFrom:
    secretKeyRef:
      name: customer360-secrets
      key: ZENDESK_WEBHOOK_SECRET_C360
      optional: true
```

Roll the Deployment so pods pick up the new env var:

```bash
kubectl -n customer360 rollout restart deployment/customer360-api
kubectl -n customer360 rollout status deployment/customer360-api
```

Verify the receiver is now refusing un-signed requests rather than returning the "not configured" stub:

```bash
curl -s -o /dev/null -w "%{http_code}\n" -X POST -d '{}' https://<api-host>/api/zendesk/webhooks
```

Expect `401` (signature missing). Before the rollout this would return `503` (Zendesk webhook not configured). If you still see `503`, the env var did not land — check the rollout and the Secret manifest.

## Configure the Webhook in Zendesk

1. Sign in to Zendesk admin at `https://solo-io.zendesk.com/admin`.
2. Navigate to **Admin Center -> Apps and integrations -> Webhooks -> Webhooks**.
3. Click **Create webhook**, choose **Trigger or automation** as the connection type, click **Next**.
4. Fill in the form:
   - **Name:** `customer360 ingest (prod)` (or `(staging)` if configuring a non-prod instance).
   - **Description:** `Real-time ticket and comment ingest for customer360.`
   - **Endpoint URL:** `https://<api-host>/api/zendesk/webhooks`
   - **Request method:** `POST`
   - **Request format:** `JSON`
   - **Authentication:** Select the signing-secret option. In Zendesk's current UI this is labeled along the lines of "Signing secret" or "Webhook signing secret"; the exact dropdown label has shifted across Zendesk admin redesigns. The field you want is the one that accepts a shared secret and produces the `X-Zendesk-Webhook-Signature` and `X-Zendesk-Webhook-Signature-Timestamp` headers on outgoing deliveries. Paste the secret you generated above. If the UI offers no signing-secret option directly on the create form, save the webhook first, then open it and configure signing under the webhook's **Settings** or **Security** subsection.
5. Click **Create webhook** (or **Save**). Zendesk shows the webhook id (typically `whk_…`). Record it for incident traceability.
6. Click **Test webhook**. Zendesk sends a synthetic payload to the endpoint. Expect a `200 OK` response in the test result panel.

If the test response is `401`, the signing secret in Zendesk does not match the secret in `customer360-secrets`. Regenerate, re-paste, retry. If the test response is `503`, the env var still has not reached the running pods — re-check the rollout.

## Subscribe the Webhook to Event Types

Open the newly-created webhook's detail page and locate the **Subscriptions** (sometimes labeled **Event types**) section. Subscribe to exactly these three:

- `zen:event-type:ticket.created`
- `zen:event-type:ticket.updated`
- `zen:event-type:ticket.comment_added`

Save. The receiver tolerates any other event type Zendesk sends (the inbox row is persisted and marked `ignored`), but extra subscriptions waste delivery budget — only subscribe to the three above.

## Verify the Receiver Is Working

Trigger a real event. Create or update a test ticket in Zendesk, e.g. update the subject of an existing ticket or post a public comment.

Within 5-10 seconds the health endpoint should report a fresh delivery:

```bash
curl -s https://<api-host>/api/health/zendesk-webhook | jq
```

Expect `seconds_since_last_event` to be a small number (under 60) and `last_event_received_at` to be an ISO-8601 timestamp from the last few seconds.

Then check the inbox table directly:

```sql
SELECT event_id, event_type, zendesk_ticket_id, received_at, processed_at, status, error
FROM zendesk_webhook_events
ORDER BY received_at DESC
LIMIT 10;
```

Expect the most recent row to have:

- `status = 'processed'` for a ticket.created / ticket.updated / ticket.comment_added event.
- `status = 'ignored'` for any event type outside the three subscribed types — harmless.
- `status = 'failed'` for a processing error. Inspect `error` for the cause; see the troubleshooting matrix below.
- `status = 'received'` is transient (sub-second). If a row stays there for more than a few seconds, the async processor goroutine died or the api pod restarted mid-process. See the troubleshooting matrix.

## Verify the Ticket Landed in the Database

After processing, the test ticket should be in `zendesk_tickets`:

```sql
SELECT id, ticket_id, subject, status, company_id, zendesk_updated_at
FROM zendesk_tickets
WHERE ticket_id = '<zendesk_ticket_numeric_id>';
```

`<zendesk_ticket_numeric_id>` is the numeric id Zendesk shows in the URL when viewing the ticket. Expect one row with the current subject and status. If the ticket is associated with a known company domain, `company_id` will be populated; otherwise it will be NULL — that is normal for tickets from unrecognized requesters.

If the event was a comment, check `zendesk_ticket_comments`. Note `zendesk_ticket_comments.ticket_id` is the internal UUID FK to `zendesk_tickets.id`, not the Zendesk numeric id, so the lookup joins via `zendesk_tickets.ticket_id`:

```sql
SELECT c.comment_id, c.author_id, c.is_public, c.zendesk_created_at, c.body
FROM zendesk_ticket_comments c
JOIN zendesk_tickets t ON t.id = c.ticket_id
WHERE t.ticket_id = '<zendesk_ticket_numeric_id>'
ORDER BY c.zendesk_created_at DESC
LIMIT 5;
```

## Operational Queries

Use these against the prod database (read-only is fine).

**Failures in the last hour:**

```sql
SELECT id, event_id, event_type, zendesk_ticket_id, error, received_at, attempts
FROM zendesk_webhook_events
WHERE status = 'failed' AND received_at > NOW() - INTERVAL '1 hour'
ORDER BY received_at DESC;
```

**Events stuck in `received` longer than 5 minutes (should be empty in steady state):**

```sql
SELECT id, event_id, event_type, received_at
FROM zendesk_webhook_events
WHERE status = 'received' AND received_at < NOW() - INTERVAL '5 minutes'
ORDER BY received_at;
```

A non-empty result here means the async goroutine for that row never completed. The most common cause is an api pod restart mid-process. The row will not retry on its own; the polling reconcile is the safety net.

**Event count by status over the last 24 hours:**

```sql
SELECT status, COUNT(*)
FROM zendesk_webhook_events
WHERE received_at > NOW() - INTERVAL '24 hours'
GROUP BY status;
```

**Most recent delivery and its age:**

```sql
SELECT MAX(received_at) AS last_received,
       NOW() - MAX(received_at) AS age
FROM zendesk_webhook_events;
```

## Alerting Recommendations

The implementation does not ship with alerts wired. The following are recommendations for the team to configure once webhook traffic is steady.

- **Freshness page:** poll `GET /api/health/zendesk-webhook`. Page when `seconds_since_last_event > 1800` (30 minutes) during business hours, or when `last_event_received_at` is `null` for more than 1 hour after the cutover. A `null` after cutover means the webhook config in Zendesk is broken (trigger disabled, subscriptions detached, signing secret rotated without updating the api env var).
- **Failure rate page:** query `SELECT COUNT(*) FROM zendesk_webhook_events WHERE status = 'failed' AND received_at > NOW() - INTERVAL '1 hour'`. Page when the count exceeds approximately 5/hour. A single failure is usually a deleted Zendesk user or a transient enrichment error and not actionable; a sustained rate is.
- **Stuck-received page:** query `SELECT COUNT(*) FROM zendesk_webhook_events WHERE status = 'received' AND received_at < NOW() - INTERVAL '5 minutes'`. Page when the count is non-zero. This means an api pod died mid-process or the processor was not configured.
- **Log-based alerts:** scrape api pod logs for these stable substrings:
  - `zendesk_webhook_panic` — the async processor goroutine panicked. Every occurrence is actionable.
  - `zendesk_webhook_mark_error` — the inbox row could not be transitioned out of `received`/`failed`. Indicates a DB write problem distinct from event-processing failures.
  - `zendesk_webhook_health_query_error` — the health endpoint failed to read `MAX(received_at)` from the inbox. Probably a connection-pool issue.

## Secret Rotation

Zendesk allows updating a webhook's signing secret in-place. The rotation has a brief window where one of the two sides has the new secret and the other still has the old one; Zendesk retries a failed delivery up to three times over a few minutes, so rotations that complete inside that window do not lose events. Confirm the current Zendesk retry policy in the Zendesk admin docs before relying on a precise number; use approximately 5 minutes as a conservative ceiling for the rotation window.

1. Generate a new secret (`openssl rand -base64 32`).
2. Stage the new value in the Secret manifest under a temporary key (e.g. `ZENDESK_WEBHOOK_SECRET_NEW`). Do not overwrite `ZENDESK_WEBHOOK_SECRET_C360` yet. Commit and let Argo CD reconcile.
3. In Zendesk admin, open the webhook, update the signing secret to the new value, save. Zendesk now signs new deliveries with the new secret. Existing deliveries already in flight will fail signature verification.
4. In the api Deployment, switch the `ZENDESK_WEBHOOK_SECRET_C360` env var to reference the new key. Roll the Deployment.
5. Expect a small burst of 401s in the api logs during the rollout window — these are the deliveries Zendesk signed with the new secret while the old pods were still running. Zendesk's retry will redeliver them once the new pods are up.
6. After the rollout completes and traffic is steady (verify via the freshness probe), remove the old key from the Secret manifest and commit again.

## Cutover Sequence Pointer

The polling sync schedule is **not** changed by this runbook. The plan's Task 11 documents the cron-schedule change (from the current cadence to `0 */6 * * *`). Do not modify the polling CronJob until every verification step above has passed in prod and the system has run cleanly for at least 24 hours.

## Troubleshooting Matrix

| Symptom | Likely cause | Action |
| --- | --- | --- |
| `503` on the receiver | `ZENDESK_WEBHOOK_SECRET_C360` env var missing on the api pods | Verify the Secret manifest, then `kubectl rollout restart deployment/customer360-api`. |
| `401` on every delivery | Signing secret in Zendesk does not match the api env var | Re-sync: regenerate, paste into Zendesk, update the Secret, roll the Deployment. |
| `401` on some deliveries | Clock skew > 5 minutes between Zendesk and the api pod | Check pod NTP / node time sync. The signature verifier rejects timestamps outside ±5 minutes of `now`. |
| `413 Payload Too Large` | Body exceeds the 5 MiB cap | Real Zendesk payloads are well under 100 KiB. A 413 is unusual — capture the payload from Zendesk's delivery log and figure out why. An oversized inline attachment in a comment is the most common cause. |
| Receiver returns `200` but health endpoint reports `null` for > 1 hour | Webhook trigger in Zendesk disabled, or subscriptions detached | Open the webhook in Zendesk admin. Confirm it is active and the three event types are still subscribed. |
| Rows arrive with `status='failed'` and error mentions "fetching requester" or "user not found" | Zendesk user was deleted between event creation and our processing | The polling reconcile may eventually re-resolve this. No replay tool exists yet — flag to ENG if the volume is non-trivial. |
| Rows stuck at `status='received'` for > 5 minutes | The async processor goroutine died (panic with recover already logged, or api pod restart mid-process) | Search logs for `zendesk_webhook_panic`. The row will not retry; the next polling reconcile is the backstop. |
| Health endpoint returns `500` | `zendesk_webhook_health_query_error` in logs — DB connection issue | Check the cloud-sql-proxy sidecar and pgxpool stats. |

## Known Limitations

- **No replay tool.** Rows with `status='failed'` cannot be re-processed from the inbox today. They remain as a permanent audit record; the polling reconcile is the only mechanism that will eventually re-fetch the underlying ticket state. A replay CLI is deliberately out of scope for the initial cutover (see the plan's "What's deliberately NOT in this plan" section).
- **Forward-only.** Webhooks deliver new events only. Historical data is not backfilled. The polling reconcile (running every 6 hours after cutover) covers gaps.
- **No attachments.** Zendesk webhook payloads do not include comment attachments. A comment may land via webhook and become visible in `zendesk_comments`, but its attachment metadata will not appear until the next polling reconcile sync runs.
- **Shared process resources.** The receiver runs in the same api binary that serves user-facing traffic. A sudden burst of webhook deliveries shares pool capacity with user requests; sustained high webhook volume can affect latency on `/api/*` endpoints.
