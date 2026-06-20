# GitHub Actions CI/CD

Automated Docker image builds and deployments using GitHub Actions with Google Workload Identity Federation.

## Overview

The CI/CD pipeline automatically builds and pushes Docker images to Google Artifact Registry:

- **Merge to main** → Builds all images tagged as `latest`
- **Push version tag** (e.g., `v1.2.3`) → Builds all images with version tag + updates GitOps repo

```
┌─────────────────────────────────────────────────────────────────┐
│                    GitHub Actions Workflow                       │
│                                                                 │
│  Trigger: push to main OR push tag v*                           │
│                                                                 │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Stage 1: Build Web Assets                                │    │
│  │   - npm ci                                               │    │
│  │   - npm run build                                        │    │
│  │   - Upload artifact                                      │    │
│  └─────────────────────────────────────────────────────────┘    │
│                           ↓                                      │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Stage 2: Build Docker Images (5 parallel jobs)          │    │
│  │   [api] [sync] [ai-worker] [cli] [web]                  │    │
│  │   - GCP auth via Workload Identity Federation           │    │
│  │   - Build with layer caching                            │    │
│  │   - Push to Artifact Registry                           │    │
│  └─────────────────────────────────────────────────────────┘    │
│                           ↓                                      │
│  ┌─────────────────────────────────────────────────────────┐    │
│  │ Stage 3: Update GitOps (only for version tags)          │    │
│  │   - Update kustomization.yaml with new tag              │    │
│  │   - Commit and push to GitOps repo                      │    │
│  └─────────────────────────────────────────────────────────┘    │
└─────────────────────────────────────────────────────────────────┘
                           ↓
              Argo CD auto-syncs (for version tags)
```

## Prerequisites

Before the workflow can run, you need to set up:

1. **Google Workload Identity Federation** - For secure authentication
2. **GitHub Secrets** - Workflow configuration
3. **GitOps Repository Access** - For updating deployment manifests

## GCP Workload Identity Federation Setup

Workload Identity Federation allows GitHub Actions to authenticate to GCP without storing service account keys.

### Step 1: Create Workload Identity Pool

```bash
gcloud iam workload-identity-pools create "github-actions" \
  --project="customer-success-386314" \
  --location="global" \
  --display-name="GitHub Actions"
```

### Step 2: Create OIDC Provider

```bash
gcloud iam workload-identity-pools providers create-oidc "github-provider" \
  --project="customer-success-386314" \
  --location="global" \
  --workload-identity-pool="github-actions" \
  --display-name="GitHub Provider" \
  --attribute-mapping="google.subject=assertion.sub,attribute.actor=assertion.actor,attribute.repository=assertion.repository,attribute.repository_owner=assertion.repository_owner" \
  --attribute-condition="assertion.repository_owner == 'solo-io'" \
  --issuer-uri="https://token.actions.githubusercontent.com"
```

### Step 3: Create Service Account

```bash
gcloud iam service-accounts create "github-actions-customer360" \
  --project="customer-success-386314" \
  --display-name="GitHub Actions - Customer360"
```

### Step 4: Grant Artifact Registry Permissions

```bash
gcloud artifacts repositories add-iam-policy-binding apps \
  --project="customer-success-386314" \
  --location="us-central1" \
  --member="serviceAccount:github-actions-customer360@customer-success-386314.iam.gserviceaccount.com" \
  --role="roles/artifactregistry.writer"
```

### Step 5: Bind Workload Identity to Service Account

```bash
# Get project number
PROJECT_NUMBER=$(gcloud projects describe customer-success-386314 --format="value(projectNumber)")

# Bind identity
gcloud iam service-accounts add-iam-policy-binding \
  "github-actions-customer360@customer-success-386314.iam.gserviceaccount.com" \
  --project="customer-success-386314" \
  --role="roles/iam.workloadIdentityUser" \
  --member="principalSet://iam.googleapis.com/projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/github-actions/attribute.repository/solo-io/customer360"
```

### Step 6: Get Provider Resource Name

```bash
gcloud iam workload-identity-pools providers describe "github-provider" \
  --project="customer-success-386314" \
  --location="global" \
  --workload-identity-pool="github-actions" \
  --format="value(name)"
```

This outputs something like:
```
projects/123456789/locations/global/workloadIdentityPools/github-actions/providers/github-provider
```

Save this value for the GitHub secret `GCP_WORKLOAD_IDENTITY_PROVIDER`.

## GitHub Secrets Configuration

Add these secrets to the repository (`Settings → Secrets and variables → Actions`):

| Secret Name | Description | Example Value |
|-------------|-------------|---------------|
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | Full provider resource name from Step 6 | `projects/123.../providers/github-provider` |
| `GCP_SERVICE_ACCOUNT` | Service account email | `github-actions-customer360@customer-success-386314.iam.gserviceaccount.com` |
| `GITOPS_PAT` | GitHub Personal Access Token with `repo` scope for the GitOps repository | `ghp_xxxx...` |

### Creating the GitOps PAT

1. Go to [GitHub Settings → Developer Settings → Personal Access Tokens](https://github.com/settings/tokens)
2. Click "Generate new token (classic)"
3. Name: `customer360-gitops`
4. Scopes: Select `repo` (Full control of private repositories)
5. Generate and copy the token
6. Add as `GITOPS_PAT` secret in the customer360 repository

## Usage

### Automatic Builds (Merge to Main)

Every merge to `main` automatically:
1. Builds all 5 Docker images
2. Tags them as `latest`
3. Pushes to Artifact Registry

To deploy the new images:
```bash
# Restart pods to pull latest
make deploy-quick
```

### Versioned Releases (Git Tags)

To create a versioned release:

```bash
# Create and push tag
git tag v1.2.3
git push origin v1.2.3
```

This automatically:
1. Builds all 5 Docker images
2. Tags them as `v1.2.3`
3. Pushes to Artifact Registry
4. Updates `kustomization.yaml` in GitOps repo
5. Argo CD auto-syncs the new version

### Monitoring Workflow Runs

View workflow runs at:
```
https://github.com/solo-io/customer360/actions/workflows/docker-build.yml
```

## Images Built

| Image | Dockerfile | Description |
|-------|------------|-------------|
| `api` | `deploy/Dockerfile.api` | Go API server with embedded web frontend |
| `sync` | `deploy/Dockerfile.sync` | Data sync workers (Salesforce, etc.) |
| `ai-worker` | `deploy/Dockerfile.ai-worker` | AI/embedding processing |
| `cli` | `deploy/Dockerfile.cli` | CLI utilities (c360) |
| `web` | `deploy/Dockerfile.web` | React frontend (nginx) |

All images are pushed to:
```
us-central1-docker.pkg.dev/customer-success-386314/apps/customer360/{image}:{tag}
```

## Build Times

| Stage | Initial (no cache) | With cache |
|-------|-------------------|------------|
| Web assets | 3-5 min | 1-2 min |
| Docker images (5 parallel) | 10-15 min | 3-5 min |
| GitOps update | <1 min | <1 min |
| **Total** | **15-20 min** | **5-8 min** |

## Troubleshooting

### Authentication Errors

If you see "Unable to authenticate to Google Cloud":
1. Verify `GCP_WORKLOAD_IDENTITY_PROVIDER` secret is correct
2. Verify `GCP_SERVICE_ACCOUNT` secret is correct
3. Check that the repository name matches the Workload Identity binding

### GitOps Update Fails

If the GitOps update step fails:
1. Verify `GITOPS_PAT` has `repo` scope
2. Check the token hasn't expired
3. Verify you have push access to `customer-success-shared-infrastructure`

### Build Failures

View detailed logs in GitHub Actions:
1. Go to the workflow run
2. Click on the failed job
3. Expand the failed step

For image-specific issues, check the matrix job for that image.

## Comparison with Manual Deploy

| Aspect | GitHub Actions | Manual (`make deploy`) |
|--------|---------------|------------------------|
| Trigger | Automatic on push/tag | Manual command |
| Auth | Workload Identity Federation | Local `gcloud auth` |
| Build location | GitHub runners | Local machine |
| Build time | ~5-8 min (cached) | ~10-15 min |
| GitOps update | Automatic for tags | Manual for tags |

## Related

- [GKE Deployment Guide](./gke.md) - Manual deployment and operations
- [Architecture Overview](../architecture/overview.md) - System architecture
