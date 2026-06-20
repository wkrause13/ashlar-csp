#!/bin/bash
set -e

# Authenticate Salesforce CLI if SFDX_AUTH_URL is provided
if [ -n "$SFDX_AUTH_URL" ]; then
    echo "Authenticating Salesforce CLI..."
    echo "$SFDX_AUTH_URL" | sf org login sfdx-url --sfdx-url-stdin --set-default --alias "$SF_ORG_ALIAS"

    echo "Salesforce CLI authentication complete"
fi

# Run the main application
exec /app/app "$@"
