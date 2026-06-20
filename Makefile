.PHONY: help db-up db-down db-logs db-proxy migrate-up migrate-down migrate-status migrate-force sqlc \
	swagger swagger-fmt \
	build build-api build-sync build-ai build-cli build-web build-mcp-server build-insights-agent run serve \
	sync sync-all sync-object sync-google sync-zendesk sync-asana sync-gong sync-slack-catchup sync-slack-catchup-48h \
	describe describe-json list-objects list-custom-objects status \
	reset-cursors reset-cursor clean \
	docker-build docker-build-web docker-push deploy deploy-version deploy-quick deploy-status deploy-restart \
	gitops-update-tag argo-sync argo-ui deploy-logs-api deploy-logs-web \
	docker-build-mcp-server docker-build-insights-agent docker-build-kagent \
	docker-push-mcp-server docker-push-insights-agent docker-push-kagent \
	gitops-update-kagent-tag deploy-kagent argo-sync-kagent kagent-status kagent-logs-mcp kagent-logs-agent kagent-test \
	seed-sync seed-load seed-export seed-diff check-deps setup-minimal

# Container registry settings
REGISTRY := us-central1-docker.pkg.dev/customer-success-386314/apps/customer360
TAG ?= latest

# Default target
help:
	@echo "Available targets:"
	@echo ""
	@echo "Local Development:"
	@echo "  db-up         - Start Postgres container"
	@echo "  db-down       - Stop Postgres container"
	@echo "  db-logs       - Show Postgres logs"
	@echo "  db-proxy      - Start Cloud SQL Proxy on port 5444"
	@echo "  migrate-up      - Apply database migrations"
	@echo "  migrate-down    - Rollback database migrations"
	@echo "  migrate-status  - Show migration status"
	@echo "  sqlc            - Generate Go code from SQL queries"
	@echo "  swagger         - Generate OpenAPI spec from annotations"
	@echo "  swagger-fmt     - Format Swagger annotation comments"
	@echo "  build           - Build all binaries"
	@echo "  build-api       - Build API binary"
	@echo "  build-sync      - Build sync binary"
	@echo "  build-ai        - Build AI worker binary"
	@echo "  build-cli       - Build CLI binary"
	@echo "  build-mcp-server - Build MCP server binary (kagent)"
	@echo "  build-insights-agent - Build insights agent binary (kagent)"
	@echo "  build-web       - Build web frontend"
	@echo "  serve           - Build and run API server"
	@echo "  run             - Build and run CLI with args"
	@echo "  sync            - Run Salesforce sync (Account by default)"
	@echo "  sync-all      - Run Salesforce sync for all objects"
	@echo "  sync-google   - Run Google Workspace sync (Gmail + Calendar)"
	@echo "  sync-zendesk  - Run Zendesk ticket sync"
	@echo "  sync-asana    - Run Asana task sync"
	@echo "  sync-gong     - Run Gong call sync"
	@echo "  sync-slack-catchup     - Run Slack catch-up sync (default 24h window)"
	@echo "  sync-slack-catchup-48h - Run Slack catch-up sync (48h window)"
	@echo "  describe      - Describe a Salesforce object (use: make describe OBJECT=Account)"
	@echo "  status        - Show sync status"
	@echo "  clean         - Clean build artifacts"
	@echo ""
	@echo "Deployment (GKE via Argo CD):"
	@echo "  docker-build    - Build Docker images for API, Sync, AI, CLI, and Web"
	@echo "  docker-build-web - Build just the Web Docker image"
	@echo "  docker-push     - Push Docker images to Artifact Registry"
	@echo "  deploy          - Full deploy: build, push, restart (uses 'latest' tag)"
	@echo "  deploy-version  - Deploy with version tag (e.g., make deploy-version VERSION=v1.2.3)"
	@echo "  deploy-quick    - Restart deployments to pull latest images (no rebuild)"
	@echo "  deploy-status   - Show pod status and Argo CD sync state"
	@echo "  deploy-restart  - Restart deployments"
	@echo "  argo-sync       - Force Argo CD to sync immediately"
	@echo "  argo-ui         - Port-forward Argo CD UI to localhost:8443"
	@echo ""
	@echo "GitOps Workflow:"
	@echo "  Manifests are in: ~/development/customer-success-shared-infrastructure/gitops/apps/customer360"
	@echo "  Argo CD auto-syncs when the infra repo main branch is updated"
	@echo ""
	@echo "Kagent Deployment (via GitOps):"
	@echo "  docker-build-kagent       - Build MCP server and insights agent Docker images"
	@echo "  docker-push-kagent        - Push kagent images to Artifact Registry"
	@echo "  deploy-kagent             - Build, push, and deploy via GitOps (recommended)"
	@echo "  gitops-update-kagent-tag  - Update image tags in GitOps repo"
	@echo "  argo-sync-kagent          - Force Argo CD sync for kagent"
	@echo "  kagent-status             - Check kagent deployment status"
	@echo "  kagent-logs-mcp           - View MCP server logs"
	@echo "  kagent-logs-agent         - View insights agent logs"
	@echo "  kagent-test               - Run kagent deployment validation tests"

# Database
db-up:
	docker compose up -d postgres
	@echo "Waiting for Postgres to be ready..."
	@sleep 3
	@docker compose exec postgres pg_isready -U customer360 -d customer360 || (echo "Postgres not ready" && exit 1)
	@echo "Postgres is ready!"

db-down:
	docker compose down

db-logs:
	docker compose logs -f postgres

db-proxy:
	cloud-sql-proxy customer-success-386314:us-central1:customer360 --port 5444

# Migrations
# Sync migrations to internal directory (for embedding)
migrate-sync:
	@echo "Syncing migration files..."
	rm -rf internal/migrate/migrations
	mkdir -p internal/migrate/migrations
	cp db/migrations/*.sql internal/migrate/migrations/

migrate-up: migrate-sync build-cli
	@echo "Applying migrations..."
	./bin/c360 migrate up

migrate-down: migrate-sync build-cli
	@echo "Rolling back migration..."
	./bin/c360 migrate down

migrate-status: migrate-sync build-cli
	./bin/c360 migrate status

migrate-force: migrate-sync build-cli
	./bin/c360 migrate force $(VERSION)

# Reset database (down + up)
db-reset: migrate-down migrate-up
	@echo "Database reset complete!"

# sqlc
sqlc:
	@echo "Generating Go code from SQL..."
	sqlc generate
	@echo "sqlc generation complete!"

# Swagger/OpenAPI
# Note: Ensure swag is installed: go install github.com/swaggo/swag/cmd/swag@latest
SWAG := $(shell which swag 2>/dev/null || echo $(HOME)/go/bin/swag)

swagger:
	@echo "Generating OpenAPI spec..."
	$(SWAG) init -g internal/api/docs/doc.go -o docs --parseDependency --parseInternal
	@echo "Swagger generation complete! Spec at docs/swagger.json"
	@echo "Start server and view at http://localhost:8080/docs/"

swagger-fmt:
	@echo "Formatting Swagger comments..."
	$(SWAG) fmt -g internal/api/docs/doc.go
	@echo "Swagger formatting complete!"

# Build
build-api:
	@echo "Building API binary..."
	go build -o bin/api ./cmd/api
	@echo "Build complete: bin/api"

build-sync:
	@echo "Building sync binary..."
	go build -o bin/sync ./cmd/sync
	@echo "Build complete: bin/sync"

build-ai:
	@echo "Building AI worker binary..."
	go build -o bin/ai-worker ./cmd/ai-worker
	@echo "Build complete: bin/ai-worker"

build-cli:
	@echo "Building CLI binary..."
	go build -o bin/c360 ./cmd/cli
	@echo "Build complete: bin/c360"

build-mcp-server:
	@echo "Building MCP server binary..."
	go build -o bin/mcp-server ./cmd/mcp-server
	@echo "Build complete: bin/mcp-server"

build-insights-agent:
	@echo "Building insights agent binary..."
	go build -o bin/insights-agent ./cmd/insights-agent
	@echo "Build complete: bin/insights-agent"

build: build-api build-sync build-ai build-cli build-mcp-server build-insights-agent
	@echo "All binaries built successfully"

# Build web frontend
build-web:
	@echo "Building web frontend..."
	cd web && npm install && npm run build
	@echo "Web build complete: web/dist/"

# Run (build + execute CLI)
run: build-cli
	./bin/c360 $(ARGS)

# Serve API
serve: build-api
	./bin/api serve

# Sync commands
sync: build-sync
	./bin/sync sync salesforce

sync-all: build-sync
	./bin/sync sync salesforce --all

sync-object: build-sync
	./bin/sync sync salesforce --objects $(OBJECT)

sync-google: build-sync
	./bin/sync sync google

sync-zendesk: build-sync
	./bin/sync sync zendesk

sync-zendesk-backfill-migration-flag: build-sync
	./bin/sync sync zendesk backfill-migration-flag

sync-asana: build-sync
	./bin/sync sync asana

sync-gong: build-sync
	./bin/sync sync gong

sync-slack-catchup: build-sync
	./bin/sync sync slack --catch-up

sync-slack-catchup-48h: build-sync
	./bin/sync sync slack --catch-up --window 48h

# Describe Salesforce object
describe: build-cli
	./bin/c360 salesforce describe $(OBJECT)

describe-json: build-cli
	./bin/c360 salesforce describe $(OBJECT) --json

list-objects: build-cli
	./bin/c360 salesforce list-objects

list-custom-objects: build-cli
	./bin/c360 salesforce list-objects --custom

# Status
status: build-cli
	./bin/c360 status

# Reset sync cursors
reset-cursors: build-cli
	./bin/c360 reset-cursor

reset-cursor: build-cli
	./bin/c360 reset-cursor $(OBJECT)

# Development
dev: db-up migrate-up sqlc build
	@echo "Development environment ready!"

# Clean
clean:
	rm -rf bin/
	rm -rf internal/db/*.go

# Install dependencies
deps:
	go mod download
	go mod tidy

# Full setup for first time
setup: check-deps deps db-up migrate-up seed-load sqlc build
	@echo ""
	@echo "Setup complete! Your local database has seed data from ~20 real accounts."
	@echo "Next steps:"
	@echo "1. Copy .env.example to .env and fill in your credentials"
	@echo "2. Run 'make serve' to start the API server"
	@echo "3. Run 'cd web && npm run dev' to start the frontend"

# Minimal setup (API + frontend + seeded DB, no sync/AI workers)
setup-minimal: check-deps deps db-up migrate-up seed-load sqlc build-api build-cli
	@echo ""
	@echo "Minimal setup complete! API and CLI built with seed data."
	@echo "Run 'make serve' and 'cd web && npm run dev' to start developing."

# Seed data management
seed-sync:
	@echo "Syncing seed files for embedding..."
	@mkdir -p internal/seed
	@cp db/seed/seed.sql internal/seed/seed.sql 2>/dev/null || echo "-- no seed data yet" > internal/seed/seed.sql

# Streams db/seed/seed.sql into the local docker postgres via psql so it works
# at any size (the in-process c360 loader dies on Postgres's ~1GB message limit
# for the full ~1.15GB dump). Override the file with SEED_FILE=path.
seed-load:
	@bash scripts/seed-load.sh

seed-export: migrate-sync build-cli
	@echo "Exporting seed data from connected database..."
	./bin/c360 seed export
	@echo "Seed data exported to db/seed/"
	@echo "Review changes with: git diff db/seed/"

seed-diff:
	@git diff db/seed/

# Prerequisites check
check-deps:
	@echo "Checking prerequisites..."
	@command -v go >/dev/null 2>&1 || (echo "ERROR: Go is not installed. Install Go 1.25+ from https://go.dev/dl/" && exit 1)
	@command -v docker >/dev/null 2>&1 || (echo "ERROR: Docker is not installed." && exit 1)
	@docker info >/dev/null 2>&1 || (echo "ERROR: Docker is not running. Start Docker Desktop." && exit 1)
	@command -v node >/dev/null 2>&1 || (echo "ERROR: Node.js is not installed. Install Node 20+ from https://nodejs.org/" && exit 1)
	@command -v sqlc >/dev/null 2>&1 || (echo "WARNING: sqlc not installed. Install: go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest")
	@echo "All prerequisites OK!"

# ==========================================
# Deployment Targets (GKE via Argo CD)
# ==========================================

# GitOps infrastructure repo settings
INFRA_REPO := $(HOME)/development/customer-success-shared-infrastructure
GITOPS_PATH := gitops/apps/customer360
KAGENT_GITOPS_PATH := gitops/apps/kagent

# Build Docker images (for linux/amd64 to run on GKE)
docker-build:
	@echo "Building API image for linux/amd64..."
	docker build --platform linux/amd64 -f deploy/Dockerfile.api -t $(REGISTRY)/api:$(TAG) .
	@echo "Building Sync image for linux/amd64..."
	docker build --platform linux/amd64 -f deploy/Dockerfile.sync -t $(REGISTRY)/sync:$(TAG) .
	@echo "Building AI Worker image for linux/amd64..."
	docker build --platform linux/amd64 -f deploy/Dockerfile.ai-worker -t $(REGISTRY)/ai-worker:$(TAG) .
	@echo "Building CLI image for linux/amd64..."
	docker build --platform linux/amd64 -f deploy/Dockerfile.cli -t $(REGISTRY)/cli:$(TAG) .
	@echo "Building Web image for linux/amd64..."
	docker build --platform linux/amd64 -f deploy/Dockerfile.web -t $(REGISTRY)/web:$(TAG) .
	@echo "Docker images built successfully!"

# Build just the web Docker image
docker-build-web:
	@echo "Building Web image for linux/amd64..."
	docker build --platform linux/amd64 -f deploy/Dockerfile.web -t $(REGISTRY)/web:$(TAG) .
	@echo "Web Docker image built successfully!"

# Push Docker images to Artifact Registry
docker-push:
	@echo "Authenticating to Artifact Registry..."
	gcloud auth configure-docker us-central1-docker.pkg.dev --quiet
	@echo "Pushing API image..."
	docker push $(REGISTRY)/api:$(TAG)
	@echo "Pushing Sync image..."
	docker push $(REGISTRY)/sync:$(TAG)
	@echo "Pushing AI Worker image..."
	docker push $(REGISTRY)/ai-worker:$(TAG)
	@echo "Pushing CLI image..."
	docker push $(REGISTRY)/cli:$(TAG)
	@echo "Pushing Web image..."
	docker push $(REGISTRY)/web:$(TAG)
	@echo "Images pushed successfully!"

# Update image tag in GitOps repo (for tagged releases)
gitops-update-tag:
	@if [ "$(TAG)" = "latest" ]; then \
		echo "Skipping tag update - using 'latest' (Argo CD will sync on rollout restart)"; \
	else \
		echo "Updating image tag to $(TAG) in GitOps repo..."; \
		cd $(INFRA_REPO) && \
		sed -i '' 's/newTag: .*/newTag: $(TAG)/' $(GITOPS_PATH)/kustomization.yaml && \
		git add $(GITOPS_PATH)/kustomization.yaml && \
		git commit -m "chore(customer360): update image tag to $(TAG)" && \
		git push origin main && \
		echo "GitOps repo updated - Argo CD will sync automatically"; \
	fi

# Trigger Argo CD sync (force immediate sync)
argo-sync:
	@echo "Triggering Argo CD sync for customer360..."
	@argocd app sync customer360 --prune 2>/dev/null || \
		(echo "Note: argocd CLI not available or not logged in. Argo CD will sync automatically within 3 minutes." && \
		echo "To force sync, run: argocd app sync customer360")

# Full deployment: build, push, and trigger sync
# For 'latest' tag: pushes image and restarts deployments
# For versioned tags: pushes image and updates GitOps repo
deploy: docker-build docker-push
	@echo ""
	@if [ "$(TAG)" = "latest" ]; then \
		echo "Restarting deployments to pull latest images..."; \
		kubectl -n customer360 rollout restart deployment customer360-api; \
		kubectl -n customer360 rollout restart deployment customer360-ai-worker; \
		kubectl -n customer360 rollout restart deployment customer360-web; \
		echo ""; \
		echo "Deployment complete! Pods are restarting with latest images."; \
	else \
		$(MAKE) gitops-update-tag TAG=$(TAG); \
		echo ""; \
		echo "Deployment triggered! Argo CD will sync the new tag."; \
	fi
	@echo "Application available at: https://customer360.cs.solo.io"

# Deploy with a specific version tag (recommended for production)
deploy-version:
	@if [ -z "$(VERSION)" ]; then \
		echo "Usage: make deploy-version VERSION=v1.2.3"; \
		exit 1; \
	fi
	$(MAKE) deploy TAG=$(VERSION)

# Quick deploy: just restart to pull latest images (no rebuild)
deploy-quick:
	@echo "Restarting deployments to pull latest images..."
	kubectl -n customer360 rollout restart deployment customer360-api
	kubectl -n customer360 rollout restart deployment customer360-ai-worker
	kubectl -n customer360 rollout restart deployment customer360-web
	@echo "Pods restarting - check status with: make deploy-status"

# Check deployment status
deploy-status:
	@echo "Checking deployment status..."
	kubectl -n customer360 get pods
	@echo ""
	kubectl -n customer360 get svc
	@echo ""
	@echo "Argo CD Application status:"
	@argocd app get customer360 --refresh 2>/dev/null | head -15 || \
		kubectl get application customer360 -n argocd -o jsonpath='{.status.sync.status}' 2>/dev/null && echo "" || \
		echo "(argocd CLI not available - check Argo CD UI)"

# View logs
deploy-logs-api:
	kubectl -n customer360 logs -l app.kubernetes.io/name=customer360-api -f --all-containers

deploy-logs-web:
	kubectl -n customer360 logs -l app.kubernetes.io/name=customer360-web -f

# Restart deployments (alias for deploy-quick)
deploy-restart: deploy-quick

# Open Argo CD UI (if port-forward is needed)
argo-ui:
	@echo "Port-forwarding Argo CD server..."
	@echo "Access at: https://localhost:8443"
	kubectl port-forward svc/argocd-server -n argocd 8443:443

# ==========================================
# Kagent Deployment Targets
# ==========================================

# Build MCP server Docker image for kagent
docker-build-mcp-server:
	@echo "Building MCP server image for linux/amd64..."
	docker build --platform linux/amd64 -f deploy/docker/Dockerfile.mcp-server -t $(REGISTRY)/mcp-server:$(TAG) .
	@echo "MCP server Docker image built successfully!"

# Build insights agent Docker image for kagent
docker-build-insights-agent:
	@echo "Building insights agent image for linux/amd64..."
	docker build --platform linux/amd64 -f deploy/docker/Dockerfile.insights-agent -t $(REGISTRY)/insights-agent:$(TAG) .
	@echo "Insights agent Docker image built successfully!"

# Build all kagent images
docker-build-kagent: docker-build-mcp-server docker-build-insights-agent
	@echo "All kagent Docker images built successfully!"

# Push MCP server image to Artifact Registry
docker-push-mcp-server:
	@echo "Authenticating to Artifact Registry..."
	gcloud auth configure-docker us-central1-docker.pkg.dev --quiet
	@echo "Pushing MCP server image..."
	docker push $(REGISTRY)/mcp-server:$(TAG)
	@echo "MCP server image pushed successfully!"

# Push insights agent image to Artifact Registry
docker-push-insights-agent:
	@echo "Authenticating to Artifact Registry..."
	gcloud auth configure-docker us-central1-docker.pkg.dev --quiet
	@echo "Pushing insights agent image..."
	docker push $(REGISTRY)/insights-agent:$(TAG)
	@echo "Insights agent image pushed successfully!"

# Push all kagent images
docker-push-kagent: docker-push-mcp-server docker-push-insights-agent
	@echo "All kagent images pushed successfully!"

# Update kagent image tags in GitOps repo (for tagged releases)
gitops-update-kagent-tag:
	@if [ "$(TAG)" = "latest" ]; then \
		echo "Skipping tag update - using 'latest' (Argo CD will sync on rollout restart)"; \
	else \
		echo "Updating kagent image tags to $(TAG) in GitOps repo..."; \
		cd $(INFRA_REPO) && \
		sed -i '' 's/newTag: .*/newTag: $(TAG)/' $(KAGENT_GITOPS_PATH)/kustomization.yaml && \
		git add $(KAGENT_GITOPS_PATH)/kustomization.yaml && \
		git commit -m "chore(kagent): update customer360 image tags to $(TAG)" && \
		git push origin main && \
		echo "GitOps repo updated - Argo CD will sync automatically"; \
	fi

# Full kagent deployment: build, push, and trigger GitOps sync
# For 'latest' tag: pushes image and restarts deployments
# For versioned tags: pushes image and updates GitOps repo
deploy-kagent: docker-build-kagent docker-push-kagent
	@echo ""
	@if [ "$(TAG)" = "latest" ]; then \
		echo "Restarting kagent deployments to pull latest images..."; \
		kubectl -n kagent rollout restart deployment portfolio-mcp 2>/dev/null || echo "Note: portfolio-mcp deployment not found"; \
		echo ""; \
		echo "Kagent images deployed! Argo CD will sync the manifests from GitOps repo."; \
		echo "GitOps manifests location: $(INFRA_REPO)/$(KAGENT_GITOPS_PATH)/"; \
	else \
		$(MAKE) gitops-update-kagent-tag TAG=$(TAG); \
		echo ""; \
		echo "Deployment triggered! Argo CD will sync the new tag."; \
	fi
	@echo "Check status with: make kagent-status"

# Trigger Argo CD sync for kagent (force immediate sync)
argo-sync-kagent:
	@echo "Triggering Argo CD sync for kagent..."
	@argocd app sync kagent --prune 2>/dev/null || \
		(echo "Note: argocd CLI not available or not logged in. Argo CD will sync automatically within 3 minutes." && \
		echo "To force sync, run: argocd app sync kagent")

# Check kagent deployment status
kagent-status:
	@echo "Checking kagent deployment status..."
	kubectl -n kagent get pods -l app.kubernetes.io/name=portfolio-mcp
	kubectl -n kagent get pods -l app=insights-agent
	@echo ""
	kubectl -n kagent get svc portfolio-mcp
	@echo ""
	kubectl -n kagent get agent insights-agent 2>/dev/null || echo "(Agent CRD not found - kagent may not be installed)"

# View kagent logs
kagent-logs-mcp:
	kubectl -n kagent logs -l app.kubernetes.io/name=portfolio-mcp -f

kagent-logs-agent:
	kubectl -n kagent logs -l app=insights-agent -f

# Run kagent deployment validation tests
kagent-test:
	@echo "Running kagent deployment validation..."
	./test/e2e/kagent/deploy_test.sh

