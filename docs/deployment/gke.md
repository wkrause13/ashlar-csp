# GKE Deployment Guide

Production deployment for Customer360 uses Google Kubernetes Engine (GKE) with ArgoCD for GitOps-based continuous deployment.

## Prerequisites

- **gcloud CLI** - [Install](https://cloud.google.com/sdk/docs/install)
- **kubectl** - `gcloud components install kubectl`
- **argocd CLI** - [Install](https://argo-cd.readthedocs.io/en/stable/cli_installation/)
- **Access to GKE cluster** - Configured in `customer-success-386314` GCP project
- **Access to GitOps repo** - `customer-success-shared-infrastructure`

## Infrastructure Overview

```
┌─────────────────────────────────────────────────────────────┐
│                        GCP Project                          │
│                   customer-success-386314                   │
│                                                            │
│  ┌──────────────────────────────────────────────────────┐  │
│  │                    GKE Cluster                        │  │
│  │  ┌────────────────────────────────────────────────┐  │  │
│  │  │           Argo CD (argocd namespace)            │  │  │
│  │  └────────────────────────────────────────────────┘  │  │
│  │  ┌────────────────────────────────────────────────┐  │  │
│  │  │       customer360 namespace                    │  │  │
│  │  │  - API Deployment                               │  │  │
│  │  │  - Web Deployment                               │  │  │
│  │  │  - AI Worker Deployment                         │  │  │
│  │  │  - Sync CronJobs                                │  │  │
│  │  │  - Services, HTTPRoutes                         │  │  │
│  │  └────────────────────────────────────────────────┘  │  │
│  └──────────────────────────────────────────────────────┘  │
│                                                            │
│  ┌──────────────────────────────────────────────────────┐  │
│  │         Artifact Registry (Docker images)            │  │
│  │   us-central1-docker.pkg.dev/.../customer360/        │  │
│  └──────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────────────────┐
│              customer-success-shared-infrastructure          │
│                      GitOps Repository                       │
│  gitops/apps/customer360/                                   │
│    ├── kustomization.yaml                                   │
│    ├── api-deployment.yaml                                  │
│    ├── web-deployment.yaml                                  │
│    ├── ai-worker-deployment.yaml                            │
│    ├── sync-cronjobs.yaml                                   │
│    └── ...                                                  │
└─────────────────────────────────────────────────────────────┘
```

## Initial Setup

### 1. Configure kubectl

```bash
# Get GKE credentials
gcloud container clusters get-credentials <cluster-name> \
  --region us-central1 \
  --project customer-success-386314

# Verify connection
kubectl cluster-info
kubectl get namespaces
```

### 2. Configure Argo CD CLI

```bash
# Login to Argo CD
argocd login <argocd-server-url> --grpc-web

# Or port-forward for local access
kubectl port-forward svc/argocd-server -n argocd 8443:443
# Open https://localhost:8443
```

### 3. Create Namespace and Secrets

```bash
# Create namespace (if not exists)
kubectl create namespace customer360

# Create secrets from templates
# See: ~/development/customer-success-shared-infrastructure/gitops/apps/customer360/customer360-secrets.yaml.copy.example
kubectl apply -f customer360-secrets.yaml
```

Required secrets:
- `database-url` - PostgreSQL connection string
- `jwt-secret` - JWT signing key
- `google-client-id` / `google-client-secret` - OAuth
- `salesforce-*` - Salesforce credentials
- `zendesk-*` - Zendesk credentials
- `vertex-project-id` - Google Vertex AI project

## Deployment Workflow

### Standard Deploy (Latest Tag)

Use for regular deployments after merging to main:

```bash
# Build and push images
make docker-build TAG=latest
make docker-push TAG=latest

# Deploy and restart pods
make deploy TAG=latest
```

This:
1. Builds Docker images for `linux/amd64`
2. Pushes to Artifact Registry
3. Restarts deployments to pull latest images
4. Pods restart with new image

### Versioned Deploy (Production)

Use for tagged releases:

```bash
# Deploy specific version
make deploy-version VERSION=v1.2.3
```

This:
1. Builds and pushes with version tag
2. Updates GitOps repo `kustomization.yaml` with new tag
3. Argo CD auto-syncs from the GitOps repo change

### Quick Deploy (No Rebuild)

Restart deployments to pull existing images:

```bash
make deploy-quick
```

## GitOps Process

The system uses ArgoCD for GitOps-based deployment:

1. **Manifests stored separately** - Kubernetes YAML files live in `customer-success-shared-infrastructure` repo
2. **ArgoCD watches GitOps repo** - Automatically syncs when manifests change
3. **Two deploy modes**:
   - **Latest tag**: Manual restart (`kubectl rollout restart`)
   - **Version tag**: Update GitOps manifests, ArgoCD syncs automatically

### GitOps Repo Structure

```
~/development/customer-success-shared-infrastructure/gitops/apps/customer360/
├── kustomization.yaml          # Defines image tags
├── namespace.yaml
├── api-deployment.yaml
├── web-deployment.yaml
├── ai-worker-deployment.yaml
├── sync-cronjobs.yaml          # Salesforce, Zendesk, etc.
├── ai-cronjobs.yaml
├── migrate-job.yaml
├── configmap.yaml
├── customer360-secrets.yaml
├── api-service.yaml
├── web-service.yaml
├── httproute.yaml              # Gateway API routing
└── pdb.yaml                    # Pod disruption budget
```

### Manual Argo CD Sync

```bash
# Force immediate sync
argocd app sync customer360 --prune

# Open Argo CD UI (port-forward)
make argo-ui
# Access at https://localhost:8443
```

## Monitoring and Operations

### Check Deployment Status

```bash
# Pod status
make deploy-status
# Or:
kubectl -n customer360 get pods

# Service status
kubectl -n customer360 get svc

# Argo CD app status
argocd app get customer360 --refresh
```

### View Logs

```bash
# API logs
make deploy-logs-api
# Or:
kubectl -n customer360 logs -l app.kubernetes.io/name=customer360-api -f

# Web logs
kubectl -n customer360 logs -l app.kubernetes.io/name=customer360-web -f

# AI worker logs
kubectl -n customer360 logs -l app.kubernetes.io/name=customer360-ai-worker -f

# Sync worker logs (from cronjob)
kubectl -n customer360 logs -l app=salesforce-sync --tail=100
```

### Debugging Pods

```bash
# Describe pod (events, resources)
kubectl -n customer360 describe pod <pod-name>

# Execute into pod
kubectl -n customer360 exec -it <pod-name> -- sh

# Check pod resource usage
kubectl -n customer360 top pods
```

## Rollback

### Rollback to Previous Image

```bash
# View rollout history
kubectl -n customer360 rollout history deployment/customer360-api

# Rollback to previous revision
kubectl -n customer360 rollout undo deployment/customer360-api

# Rollback to specific revision
kubectl -n customer360 rollout undo deployment/customer360-api --to-revision=3
```

### Rollback via Argo CD

```bash
# In Argo CD UI, click "Sync" then "History and Rollback"
# Or use CLI:
argocd app rollback customer360 <revision-id>
```

## CronJobs

Sync workers run as Kubernetes CronJobs:

| CronJob | Schedule | Purpose |
|---------|----------|---------|
| `salesforce-sync` | Hourly | Sync Salesforce data |
| `zendesk-sync` | Hourly | Sync Zendesk tickets |
| `asana-sync` | Hourly | Sync Asana tasks |
| `gong-sync` | Hourly | Sync Gong calls |
| `google-sync` | Hourly | Sync Google data |
| `ai-embeddings` | Every 6 hours | Generate embeddings |

View cronjobs:
```bash
kubectl -n customer360 get cronjobs
```

View cronjob history:
```bash
kubectl -n customer360 get jobs --sort-by=.metadata.creationTimestamp
```

## Application Access

- **Production URL**: https://customer360.cs.solo.io
- **Route via**: Gateway API HTTPRoute
- **TLS**: Managed at gateway level

## Related

- [Architecture Overview](../architecture/overview.md) - System architecture
- [Getting Started](../development/getting-started.md) - Local development
