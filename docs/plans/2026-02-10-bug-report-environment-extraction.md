# Bug Report Environment Data Extraction

**Date:** 2026-02-10
**Status:** Approved

## Overview

Extract structured environment data from Istio/Gloo bug report archives downloaded from Zendesk tickets, and insert it directly into the Customer360 environment schema. Bug reports are machine-generated artifacts containing precise cluster configuration, version information, feature usage, and mesh topology — making them the highest-confidence data source available for populating account environments.

## Data Sources

### Istio Bug Report (`istioctl bug-report`)

| File | Data Extracted |
|------|---------------|
| `cluster/cluster-context` | Cluster name, API server URL → cloud provider, region, platform |
| `cluster/kubectl-version` | Kubernetes server version |
| `cluster/nodes` | Node count, instance types, architecture (arm64/amd64), OS, container runtime, CNI |
| `cluster/crs` | CRD inventory — count of each Istio/Gloo CR kind → feature usage signals |
| `gloo-mesh/gloo-versions` | Gloo Mesh product versions (agent, analyzer, mgmt-server) |
| `istio/*/debug/syncz` | Proxy count by type (sidecar, gateway, ztunnel), Istio version |
| `istio/*/debug/mesh` | MeshConfig — mTLS mode, tracing, DNS capture, outbound policy |
| `istio/*/debug/ambientz` | Ambient mode state, waypoint details |

### Meshctl Debug Bundle (variant structure)

Same data, different directory layout. Parser handles both formats.

## Schema Changes

### New columns on `environment_clusters`

```sql
cni                TEXT,
cni_version        TEXT,
container_runtime  TEXT,
architecture       TEXT,      -- "arm64", "amd64", "mixed"
instance_types     TEXT[],
proxy_count        INT,
sidecar_count      INT,
gateway_count      INT,
ztunnel_count      INT,
api_server_url     TEXT,
snapshot_date      DATE,
source_ticket_id   TEXT
```

### New columns on `environment_products`

```sql
dataplane_mode     TEXT,      -- "sidecar", "ambient", "mixed"
mtls_mode          TEXT,      -- "STRICT", "PERMISSIVE", "DISABLE"
outbound_policy    TEXT,      -- "ALLOW_ANY", "REGISTRY_ONLY"
dns_capture        BOOLEAN,
ambient_enabled    BOOLEAN,
tracing_provider   TEXT,
source_ticket_id   TEXT
```

### New table `environment_feature_usage`

```sql
CREATE TABLE environment_feature_usage (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id   UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    category         TEXT NOT NULL,
    feature_name     TEXT NOT NULL,
    resource_count   INT NOT NULL,
    last_seen_at     DATE NOT NULL,
    source_ticket_id TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(environment_id, feature_name)
);
```

Feature categories:

| Category | CRDs / Signals |
|----------|---------------|
| `traffic_management` | VirtualService, RouteTable, DestinationRule, ServiceEntry, Sidecar |
| `security` | AuthorizationPolicy, PeerAuthentication, JWTPolicy, RequestAuthentication |
| `gateway` | Gateway (istio), Gateway (k8s API), HTTPRoute, GRPCRoute |
| `observability` | Telemetry CRD, extension providers in MeshConfig |
| `advanced` | EnvoyFilter, WasmPlugin, ProxyConfig |
| `dataplane` | sidecar_proxy, gateway_proxy, ztunnel, waypoint |

## Parsing Logic

### Step 1: Extract archive
- `.tar.gz` / `.tgz` → tar extract
- `.zip` → zip extract
- Detect root directory (`bug-report/` or `currentContext/`)
- Skip unrecognized formats with warning

### Step 2: Parse files
In priority order: cluster-context → kubectl-version → nodes → gloo-versions → syncz → mesh → ambientz → crs

Cloud provider inference from API server URL:
- `*.eks.amazonaws.com` → AWS/EKS
- `*.azmk8s.io` → Azure/AKS
- `*.pkg.dev` or GKE patterns → GCP/GKE
- OpenShift version string → OpenShift

Dataplane mode detection:
- **sidecar**: sidecar_count > 0, ztunnel_count = 0
- **ambient**: ztunnel_count > 0, sidecar_count = 0
- **mixed**: both present

Waypoint detection:
- Gateway resources with `gatewayClassName: istio-waypoint` in CRs
- Entries in `debug/ambientz` output

### Step 3: Match to account
- `_metadata.json` → `customer_name` → match to `companies.name` in DB
- Fail loudly if no match

### Step 4: Match or create environment
- Query existing environments for the account
- Match by `is_production` flag (from folder naming)
- Existing → update with latest versions, add clusters
- None → create new environment

### Step 5: Upsert clusters, products, features
- Cluster: match by `name` (from cluster-context), upsert infra fields
- Products: match by `product_name`, update to latest version
- Features: upsert `environment_feature_usage` rows (UNIQUE constraint handles upsert)
- Latest version wins — no ranges

### Step 6: Audit trail
- `source_ticket_id` on cluster, product, and feature rows links back to Zendesk ticket
- Log summary per account: created/updated entities

## UI Changes

### Environment Card Header (always visible)
- Existing: name, prod badge, cloud/platform/k8s badges
- New: Istio version badge, Gloo version badge
- New: Scale summary — "4 clusters, 13 nodes, 35 proxies"
- New: Stale indicator if data >90 days old

### Expanded Detail — Three Sections

**1. Technology Stack** (table)

| Component | Version | Detail |
|-----------|---------|--------|
| Kubernetes | 1.33.4 | EKS, eu-central-1 |
| Istio | 1.26.4-solo | Solo distribution |
| Gloo Mesh | 2.9.2 | Agent + Analyzer |
| CNI | Cilium | — |
| Runtime | containerd | arm64 |

**2. Mesh Topology** (compact)
- Dataplane mode (Sidecar / Ambient / Mixed) prominently displayed
- Proxy breakdown: N sidecars, N gateways, N ztunnels, N waypoints
- mTLS mode, outbound policy, DNS capture, tracing provider

**3. Feature Usage** (grouped by category, counts descending)
- Traffic Management: 874 ServiceEntry, 54 DestinationRule, ...
- Security: 38 AuthorizationPolicy, 25 JWTPolicy, ...
- Advanced: 112 EnvoyFilter (highlighted — support complexity signal)

### Per-Cluster Breakdown
Collapsible sub-section when environment has multiple clusters, showing tech stack per cluster.

## Scope

- **In scope:** Parsing script, DB migrations, sqlc queries, API response updates, frontend UI updates
- **Out of scope:** Data pipeline automation (Zendesk webhook, worker integration) — will be addressed separately
- **Data:** 43 bug report directories already downloaded in `snapshots-bug-reports/`
