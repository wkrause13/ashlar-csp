# MCP Activity Log Creation Design

## Goal

Add MCP support for:

1. Discovering the active activity log types that can be used for an account.
2. Creating an activity log for an account.
3. Attributing the created log to the authenticated user behind MCP auth whenever identity is available.

The agent behavior should always be:

1. Call `list_activity_types`.
2. Map the user's intent to one of the available types.
3. Call `create_activity_log` with the selected type and the user-supplied content.

## Current State

### Existing backend capabilities

The Go HTTP API already supports the two backend primitives that MCP needs:

- `GET /api/activity-types` in `internal/api/activity_type_handlers.go`
- `POST /api/companies/{id}/activity-logs` in `internal/api/activity_log_handlers.go`

The database layer already exposes the required queries via sqlc:

- `ListActivityTypes`
- `CreateActivityLog`
- `AddInternalAttendee`
- `AddExternalAttendee`
- `GetUserByEmail`

No schema change is required for the feature itself.

### Existing MCP capabilities

The MCP server currently exposes only read-oriented portfolio and account tools in `internal/mcp/server.go`. There is no MCP tool for:

- listing activity types
- creating activity logs

### Existing identity flow

The public MCP endpoint is protected by Agentgateway MCP auth. In the current GitOps config, the policy issuer is Keycloak, not a Customer360-issued JWT:

- `/Users/wkrause/development/customer-success-shared-infrastructure/gitops/apps/agentgateway-resources/mcp-auth-policy.yaml`

Agentgateway docs state that once JWT validation and authorization succeed, the request is forwarded to the MCP backend:

- https://docs.solo.io/agentgateway/2.2.x/mcp/mcp-access/

The Customer360 web app uses its own cookie-based JWT path for HTTP APIs, but that JWT validation code in `internal/auth/jwt.go` only supports Customer360's HS256 token format. It cannot validate the Keycloak-issued bearer token that protects the MCP edge.

The current account chat path also passes user context into kagent as:

- `user_id = user.Email`
- `user_name = user.Name`

This is visible in:

- `internal/api/chat_kagent_handler.go`
- `internal/api/kagent_client.go`

That context is useful as a fallback, but it is not the same thing as deriving identity from the MCP auth token.

## Requirements

### Functional

- The MCP server must expose a read-only tool that lists active activity types.
- The MCP server must expose a write tool that creates an activity log for an account.
- The write tool must support the core fields already used by the web UI:
  - `company_id`
  - `activity_type_id`
  - `subject`
  - `content`
  - `activity_date`
  - `custom_field_values`
  - `internal_attendees`
  - `external_attendees`
- The account-details agent must be able to use the new tools.
- The account-details agent instructions must explicitly say:
  - always call `list_activity_types` first
  - map the user request to an available type
  - then call `create_activity_log`

### Identity / attribution

- The created activity log should be attributed to the acting user when MCP auth provides an identity that can be mapped to a Customer360 user record.
- The preferred identity source should come from the authenticated MCP bearer token, not from free-form prompt text.
- If token-based attribution is unavailable, the implementation may fall back to the existing session user email if present.
- If neither source resolves to a Customer360 user, log creation should still succeed, but `created_by_user_id` should remain unset.

### Non-functional

- No database migration.
- No change to the existing HTTP API contract.
- No dependency on Agentgateway injecting custom identity headers.
- Keep the first implementation minimal and compatible with the current deployment topology.

## Approaches Considered

### Approach 1: Rely on Agentgateway-injected headers for identity

The MCP server would trust identity headers added upstream by Agentgateway and use those headers to set `created_by_user_id`.

#### Pros

- Small amount of server-side code.
- No need for local token verification in the MCP server.

#### Cons

- The current config does not inject identity headers.
- Agentgateway docs for MCP auth clearly document JWT validation and forwarding, but not a clean MCP-auth-specific identity-header contract for this path.
- Internal Agentgateway discussions indicate JWT claims are not a stable basis for every transformation/header-forwarding use case.

#### Decision

Rejected as the primary design. It is too configuration-dependent and not strong enough as the source of truth for attribution.

### Approach 2: Verify the forwarded bearer token inside the MCP server

The MCP server reads the forwarded `Authorization: Bearer ...` header from the inbound HTTP request, validates it against the OIDC issuer/JWKS, extracts `email` and optionally `name`, and maps that email to a Customer360 user via `GetUserByEmail`.

#### Pros

- Identity is derived from the same SSO token that protected the MCP request.
- No trust in ad hoc forwarded headers.
- Works even if Agentgateway only validates and forwards the request unchanged.

#### Cons

- Requires OIDC/JWKS verification code and configuration in the MCP server.
- Adds a small auth-specific dependency surface to the MCP binary.

#### Decision

Recommended and selected.

### Approach 3: Use only kagent/session user context

The create tool would ignore bearer tokens and use only the user email already passed through the chat/kagent path (`user_id` today is actually email).

#### Pros

- Very small change.
- Easy to wire for the existing kagent account-details path.

#### Cons

- Not actually derived from the MCP-authenticated identity.
- Does not cover direct MCP clients that connect through the protected MCP edge.
- Weakens attribution integrity by relying on higher-level context instead of the authenticated request.

#### Decision

Keep only as a fallback when no bearer-token identity is available.

## Chosen Design

### Tool surface

Add two MCP tools:

#### `list_activity_types`

Read-only tool that returns all active activity types from `ListActivityTypes`, including:

- `id`
- `name`
- `description`
- `defaultContent`
- `customFields`
- `icon`
- `color`

This tool gives the agent enough structured information to map the user's intent to a valid type before creation.

#### `create_activity_log`

Write tool that creates an activity log using existing database queries.

Input shape:

- `company_id` (required)
- `activity_type_id` (optional but expected for normal agent usage)
- `subject` (optional)
- `content` (optional)
- `activity_date` (optional RFC3339, default now)
- `custom_field_values` (optional object)
- `internal_attendees` (optional array of user UUIDs)
- `external_attendees` (optional array of end-user UUIDs)

Output shape:

- created log identifiers and timestamps
- resolved activity type metadata if available
- attribution fields:
  - `createdByUserId`
  - `createdByName`
  - `createdByEmail`
- lightweight `attributionSource` field for debugging:
  - `bearer_token`
  - `session_user`
  - `none`

## Identity Attribution Design

### Primary source: forwarded bearer token

For HTTP/SSE MCP requests:

1. Wrap the MCP HTTP handler so the inbound `Authorization` header is placed into request context for tool handlers.
2. In the create tool path, extract the bearer token from context.
3. Validate the token against the configured OIDC issuer and audience.
4. Read the `email` claim, and `name` if present.
5. Resolve the user in Customer360 by email with `GetUserByEmail`.
6. Use the resolved `User.ID` as `created_by_user_id`.

### Why issuer validation should target Keycloak, not Google

The current public MCP auth policy is configured with a Keycloak issuer:

- `https://keycloak.apps.cs.solo.io/realms/kagent-dev`

So even if Google is the upstream IdP for the human login flow, the token presented to the MCP server is expected to be a Keycloak-issued token. The MCP server should therefore validate the token against the OIDC issuer actually configured at the MCP edge.

### Fallback source: session user email

If no usable bearer token identity is available:

1. Read `s.userID` from the existing MCP server session context.
2. Treat it as an email only if it looks email-like and `GetUserByEmail` resolves successfully.
3. Attribute the activity log to that resolved user.

This keeps the existing kagent path useful while still preferring the stronger SSO-derived identity.

### Final fallback: unattributed creation

If neither method resolves a valid Customer360 user:

- create the activity log with an empty `created_by_user_id`
- return `attributionSource = "none"`
- do not fail the write only because attribution could not be resolved

## Agent Changes

The account-details agent should gain access to:

- `list_activity_types`
- `create_activity_log`

Its system instructions should explicitly require this sequence:

1. Call `list_activity_types`.
2. Pick the best matching activity type for the user's intent.
3. Create the log with `create_activity_log`.
4. Tell the user which type was selected if the mapping might be ambiguous.

The insights agent does not need the write tool for this feature.

## Error Handling

### `list_activity_types`

- Database failure: surface MCP tool error.

### `create_activity_log`

- Invalid `company_id`: MCP tool error.
- Invalid `activity_type_id`: MCP tool error.
- Invalid attendee IDs: MCP tool error.
- Invalid `activity_date`: MCP tool error.
- Unknown `activity_type_id`: MCP tool error.
- Identity token missing or unverifiable:
  - do not fail the request by default
  - continue with fallback identity resolution
- User email resolves to no DB user:
  - continue without attribution

## Testing Strategy

### Unit tests

- `list_activity_types` returns active types in the expected shape.
- `create_activity_log` persists the expected fields.
- `create_activity_log` adds internal and external attendees.
- bearer-token identity resolves `created_by_user_id`.
- fallback session email resolves `created_by_user_id`.
- missing identity still creates the log with empty attribution.
- invalid IDs/dates fail with clear MCP tool errors.

### Integration-level verification

- MCP tool registration includes the new tools.
- Account-details agent manifest exposes the new tools.
- Manual smoke test through MCP:
  - list types
  - create an activity log
  - retrieve the created log through existing account activity surfaces if needed

## Implementation Notes

- No SQL changes are required.
- The implementation should prefer adding small, focused tool handlers under `internal/mcp/tools/`.
- The first iteration should avoid over-generalizing identity middleware beyond what this tool path needs.
- Because repo rules forbid commits without an explicit request, any implementation work should not auto-commit the design or code changes.
