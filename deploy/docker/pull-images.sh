#!/usr/bin/env bash
#
# pull-images.sh - Pre-pull all Docker images used by reproduction playbooks.
#
# This script pulls container images to the local Docker daemon so they are
# available for kind load when running playbook jobs. Run it periodically or
# before starting the reproduction server to warm the image cache.
#
# Usage:
#   ./pull-images.sh              # Pull all images
#   ./pull-images.sh --product istio   # Pull only images for a specific product
#   ./pull-images.sh --dry-run    # Show what would be pulled without pulling
#
set -euo pipefail

DRY_RUN=false
PRODUCT_FILTER=""

usage() {
    echo "Usage: $0 [OPTIONS]"
    echo ""
    echo "Pre-pull Docker images for all reproduction playbooks."
    echo ""
    echo "Options:"
    echo "  --product PRODUCT   Only pull images for a specific product"
    echo "  --dry-run           Show images without pulling"
    echo "  -h, --help          Show this help message"
}

while [[ $# -gt 0 ]]; do
    case $1 in
        --product) PRODUCT_FILTER="$2"; shift 2 ;;
        --dry-run) DRY_RUN=true; shift ;;
        -h|--help) usage; exit 0 ;;
        *) echo "Unknown option: $1"; usage; exit 1 ;;
    esac
done

# ──────────────────────────────────────────────────────────────────────────────
# Image definitions by product and version
#
# Each function echoes image references, one per line.
# Template variables are expanded inline for each supported version.
# ──────────────────────────────────────────────────────────────────────────────

images_common() {
    # Sample app images used across multiple playbooks
    echo "mccutchen/go-httpbin:v2.15.0"
    echo "curlimages/curl:8.12.1"
    echo "kennethreitz/httpbin:latest"
    echo "hashicorp/http-echo:latest"
    echo "node:20-alpine"
    echo "soloio/petstore-example:latest"
    echo "ghcr.io/astral-sh/uv:debian"
}

images_istio() {
    # Istio OSS control plane and data plane images
    for v in 1.26.8 1.27.5 1.28.3; do
        echo "docker.io/istio/pilot:$v"
        echo "docker.io/istio/proxyv2:$v"
    done

    # Ambient-specific images (ztunnel, CNI) - only for versions that support ambient
    for v in 1.27.5 1.28.3; do
        echo "docker.io/istio/ztunnel:$v"
        echo "docker.io/istio/install-cni:$v"
    done
}

_solo_istio_images() {
    local tag="$1"
    local key="$2"
    echo "us-docker.pkg.dev/gloo-mesh/istio-${key}/pilot:${tag}"
    echo "us-docker.pkg.dev/gloo-mesh/istio-${key}/proxyv2:${tag}"
    echo "us-docker.pkg.dev/gloo-mesh/istio-${key}/ztunnel:${tag}"
    echo "us-docker.pkg.dev/gloo-mesh/istio-${key}/install-cni:${tag}"
}

images_istio_solo() {
    # Solo distribution of Istio (requires GCR access)
    # repo_key maps: 1.25→e038d180f90a, 1.26→d4cba2aff3ef, 1.27→d11c80c0c3fc, 1.28→594e990587b9
    _solo_istio_images "1.25.5-solo" "e038d180f90a"
    _solo_istio_images "1.26.8-solo" "d4cba2aff3ef"
    _solo_istio_images "1.27.5-solo" "d11c80c0c3fc"
    _solo_istio_images "1.28.1-solo" "594e990587b9"
    _solo_istio_images "1.28.3-solo" "594e990587b9"
}

images_metallb() {
    # MetalLB for LoadBalancer support in kind clusters
    echo "quay.io/metallb/controller:v0.14.9"
    echo "quay.io/metallb/speaker:v0.14.9"
}

images_bookinfo() {
    # Istio Bookinfo sample application
    echo "docker.io/istio/examples-bookinfo-productpage-v1:1.20.2"
    echo "docker.io/istio/examples-bookinfo-details-v1:1.20.2"
    echo "docker.io/istio/examples-bookinfo-reviews-v1:1.20.2"
    echo "docker.io/istio/examples-bookinfo-reviews-v2:1.20.2"
    echo "docker.io/istio/examples-bookinfo-reviews-v3:1.20.2"
    echo "docker.io/istio/examples-bookinfo-ratings-v1:1.20.2"
}

# ──────────────────────────────────────────────────────────────────────────────
# Collect images based on product filter
# ──────────────────────────────────────────────────────────────────────────────

collect_images() {
    # Always include common images
    images_common

    case "$PRODUCT_FILTER" in
        "")
            # Pull everything
            images_istio
            images_istio_solo
            images_metallb
            images_bookinfo
            ;;
        istio)
            images_istio
            images_metallb
            images_bookinfo
            ;;
        gloo-mesh)
            images_istio_solo
            images_bookinfo
            ;;
        gloo-edge|kgateway|enterprise-kgateway|enterprise-agentgateway|enterprise-kagent)
            ;; # Only common images needed
        *)
            echo "WARNING: Unknown product '$PRODUCT_FILTER', pulling common images only" >&2
            ;;
    esac
}

# ──────────────────────────────────────────────────────────────────────────────
# Main
# ──────────────────────────────────────────────────────────────────────────────

# Collect and deduplicate into an array (bash 3.2 compatible)
ALL_IMAGES=()
while IFS= read -r line; do
    ALL_IMAGES+=("$line")
done < <(collect_images | sort -u)

echo "=== Reproduction Image Pre-Pull ==="
echo "Images to process: ${#ALL_IMAGES[@]}"
if [[ -n "$PRODUCT_FILTER" ]]; then
    echo "Product filter: $PRODUCT_FILTER"
fi
echo ""

if $DRY_RUN; then
    echo "--- Dry Run (no images will be pulled) ---"
    for img in "${ALL_IMAGES[@]}"; do
        if docker image inspect "$img" >/dev/null 2>&1; then
            echo "  [cached] $img"
        else
            echo "  [missing] $img"
        fi
    done
    exit 0
fi

# Pull images
PULLED=0
SKIPPED=0
FAILED=0
FAIL_LIST=()

for img in "${ALL_IMAGES[@]}"; do
    if docker image inspect "$img" >/dev/null 2>&1; then
        echo "  [cached] $img"
        SKIPPED=$((SKIPPED + 1))
    elif docker pull "$img" >/dev/null 2>&1; then
        echo "  [pulled] $img"
        PULLED=$((PULLED + 1))
    else
        echo "  [FAILED] $img" >&2
        FAILED=$((FAILED + 1))
        FAIL_LIST+=("$img")
    fi
done

echo ""
echo "=== Summary ==="
echo "  Pulled:  $PULLED"
echo "  Cached:  $SKIPPED"
echo "  Failed:  $FAILED"

if [[ $FAILED -gt 0 ]]; then
    echo ""
    echo "Failed images (may require registry authentication):"
    for img in "${FAIL_LIST[@]}"; do
        echo "  - $img"
    done
    echo ""
    echo "For Solo/Enterprise images, authenticate first:"
    echo "  gcloud auth configure-docker us-docker.pkg.dev"
fi

echo ""
echo "Total images available: $((PULLED + SKIPPED))/${#ALL_IMAGES[@]}"
