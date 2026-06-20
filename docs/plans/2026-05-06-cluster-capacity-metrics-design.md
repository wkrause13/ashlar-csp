# Cluster Capacity Metrics — Design

**Date:** 2026-05-06
**Topic:** Capture CPU, memory, pod, namespace, and call volume metrics at the cluster level on `account_environments`.

## Motivation

Today, environments track `node_count` at both the environment and per-cluster level, plus aggregated `service_count`, `deployment_count`, `namespace_count`, and `workspace_count` at the environment level. There is no way to record cluster-level CPU, memory, pod count, or call volume — fields that customer success and SAs need when sizing or supporting an account.

## Decisions

- **Granularity:** new metrics live on `environment_clusters` (not `account_environments`). The environment-level summary in the UI sums cluster values when present.
- **Units:** integer cores for CPU, integer GiB for memory, integer count for pods and namespaces. Sub-cluster precision (millicores, MiB) is not needed for the use case.
- **Call volume:** `TEXT` to match the existing env-level `call_volume_estimate` (freeform like "~7-8k RPS peak").
- **Nullability:** all new columns nullable. Partial data (e.g., known nodes but unknown memory) must be allowed.
- **No env-level changes:** existing env-level `namespace_count` stays for backward compatibility. UI prefers summed cluster values when any cluster has them.

## Data model

Migration `068_add_cluster_capacity_metrics`:

```sql
ALTER TABLE environment_clusters
  ADD COLUMN cpu_cores            INT,
  ADD COLUMN memory_gib           INT,
  ADD COLUMN pod_count            INT,
  ADD COLUMN namespace_count      INT,
  ADD COLUMN call_volume_estimate TEXT;
```

Down migration drops the same columns.

`db/queries/environments.sql`: extend `CreateEnvironmentCluster` and `UpdateEnvironmentCluster` to accept the five new params. Run `make sqlc` to regenerate.

## Backend API

`internal/api/environment_handlers.go`:

- Add to `EnvironmentClusterResponse`:
  ```go
  CPUCores            *int32  `json:"cpuCores,omitempty"`
  MemoryGiB           *int32  `json:"memoryGiB,omitempty"`
  PodCount            *int32  `json:"podCount,omitempty"`
  NamespaceCount      *int32  `json:"namespaceCount,omitempty"`
  CallVolumeEstimate  *string `json:"callVolumeEstimate,omitempty"`
  ```
  Pointers preserve null vs. zero.
- Extend create/update cluster request bodies and handlers to accept the new fields.
- Update the cluster-row → response mapper.

No new endpoints.

## Frontend

`web/src/api/types.ts`: add the five optional fields to `EnvironmentCluster`.

`web/src/components/account/tabs/EnvironmentsTab.tsx`:

1. Cluster create/edit form: add four numeric inputs (cpuCores, memoryGiB, podCount, namespaceCount) and one text input (callVolumeEstimate) after `nodeCount`. Wire them into the create and update mutation payloads.
2. Cluster detail (expanded card): render each non-null metric as a labeled value. Memory rendered as `"{n} GiB"`. Skip the entire metrics row if all five are null.
3. Summary bar: extend the aggregation to sum cpuCores, memoryGiB, podCount, and namespaceCount across all clusters of all environments. For namespaces, prefer the cluster sum when any cluster has it; otherwise fall back to env-level `namespace_count`. Call volume is freeform text and not aggregated.

## Testing

- Backend: extend `internal/api/environment_handlers_test.go` with a round-trip test (POST cluster with new fields, GET, assert values).
- Frontend: manual verification at `/accounts/{id}/environments` — fill, save, reload; leave blank, save, confirm no empty rows; confirm summary tiles aggregate.
- Migration: `make migrate-up && make migrate-down && make migrate-up` locally to confirm both directions.

## Out of scope

- Automated discovery from real clusters (e.g., a Kubernetes scraper). All values remain manual entry, consistent with the rest of the environments model today.
- Memory in MiB or bytes; CPU in millicores. If sub-unit precision is ever needed, schema can be migrated.
