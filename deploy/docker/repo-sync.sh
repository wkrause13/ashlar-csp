#!/bin/bash
# Keeps product source repos up to date via git fetch.
# Run via cron on the host VM:
#   */30 * * * * /opt/solo-repos/sync.sh
#
# Initial setup (run once per repo):
#   cd /opt/solo-repos
#   git clone https://github.com/solo-io/gloo-mesh.git
#   git clone https://github.com/solo-io/kgateway.git
#   git clone https://github.com/solo-io/solo-projects.git
#   git clone https://github.com/solo-io/solo-istio.git
#   git clone https://github.com/solo-io/agentgateway.git

REPOS_DIR="${REPOS_DIR:-/opt/solo-repos}"
LOG_TAG="repo-sync"

for repo in "$REPOS_DIR"/*/; do
    [ -d "$repo/.git" ] || continue
    name=$(basename "$repo")
    cd "$repo"
    if git fetch --all --tags --prune 2>&1 | logger -t "$LOG_TAG"; then
        logger -t "$LOG_TAG" "synced $name"
    else
        logger -t "$LOG_TAG" -p user.err "failed to sync $name"
    fi
done
