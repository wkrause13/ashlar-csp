# API Reference

> **Generated:** 2026-01-05 | **Base URL:** `/api` | **Auth:** JWT Cookie

## Overview

The Customer360 API provides RESTful endpoints for accessing CRM data, managing integrations, and performing administrative tasks. All endpoints (except public routes) require authentication via JWT cookie.

## Authentication

### Public Routes (No Auth Required)
- `GET /api/health`
- `GET /api/auth/login`
- `POST /api/auth/callback`

### Authentication Flow

```
1. GET /api/auth/login → Redirect to Google OAuth
2. User authenticates with Google
3. POST /api/auth/callback { code } → Sets auth_token cookie
4. Subsequent requests include cookie automatically
```

### Auth Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/auth/login` | Get Google OAuth URL |
| `POST` | `/api/auth/callback` | Exchange OAuth code for token |
| `GET` | `/api/auth/me` | Get current user info |
| `POST` | `/api/auth/logout` | Clear auth cookie |

## Companies (Accounts)

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/companies` | List companies (paginated) |
| `GET` | `/api/companies/{id}` | Get company details |
| `PATCH` | `/api/companies/{id}` | Update company fields |
| `GET` | `/api/companies/{id}/activities` | Get company activities |
| `GET` | `/api/companies/{id}/activities/{activityId}` | Get single activity |
| `GET` | `/api/companies/{id}/tickets` | Get Zendesk tickets |
| `GET` | `/api/companies/{id}/tasks` | Get company tasks |
| `GET` | `/api/companies/{id}/github-issues` | Get GitHub issues (Asana) |
| `GET` | `/api/companies/{id}/contacts` | Get company contacts |
| `GET` | `/api/companies/{id}/renewals` | Get renewal opportunities |
| `GET` | `/api/companies/{id}/sentiment-trends` | Get sentiment analytics |
| `GET` | `/api/companies/{id}/activity-logs` | List activity logs |
| `POST` | `/api/companies/{id}/activity-logs` | Create activity log |
| `GET` | `/api/companies/{id}/activity-logs/{logId}` | Get activity log |
| `PUT` | `/api/companies/{id}/activity-logs/{logId}` | Update activity log |
| `DELETE` | `/api/companies/{id}/activity-logs/{logId}` | Delete activity log |

### List Companies

```
GET /api/companies?limit=50&offset=0&search=acme
```

**Query Parameters:**
- `limit` (int, default: 50): Max results
- `offset` (int, default: 0): Pagination offset
- `search` (string): Search by name

**Response:**
```json
{
  "companies": [
    {
      "id": "uuid",
      "name": "Acme Corp",
      "csmOwner": "John Smith",
      "csmHealthScore": 4,
      "website": "https://acme.com",
      "customFields": {}
    }
  ],
  "total": 150
}
```

### Get Company Activities

```
GET /api/companies/{id}/activities?type=call,email&sortBy=relevance&search=issue
```

**Query Parameters:**
- `type` (string): CSV of types (call, email, meeting, ticket, activity_log)
- `contactId` (string): Filter by contact IDs (CSV)
- `userId` (string): Filter by user IDs (CSV)
- `dateFrom` (string): ISO date string
- `dateTo` (string): ISO date string
- `sortBy` (string): 'date_asc', 'date_desc', 'relevance'
- `cursor` (string): Pagination cursor
- `limit` (int): Max results
- `search` (string): Search query
- `searchMode` (string): 'hybrid', 'exact', 'semantic'

## Contacts

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/contacts/{id}` | Get contact details |
| `PATCH` | `/api/contacts/{id}` | Update contact |
| `GET` | `/api/contacts/{id}/activities` | Get contact activities |

## Opportunities

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/opportunities/{id}` | Get opportunity details |
| `PATCH` | `/api/opportunities/{id}` | Update opportunity |
| `GET` | `/api/opportunities/{id}/line-items` | Get line items |
| `PATCH` | `/api/opportunities/line-items/{id}` | Update line item |

## Assets

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/assets/{id}` | Get asset details |
| `PATCH` | `/api/assets/{id}` | Update asset |

## Tasks

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/tasks/{id}` | Get task details |
| `POST` | `/api/tasks` | Create task |
| `PATCH` | `/api/tasks/{id}` | Update task |
| `DELETE` | `/api/tasks/{id}` | Delete task |

### Create Task

```
POST /api/tasks
Content-Type: application/json

{
  "companyId": "uuid",
  "title": "Follow up on renewal",
  "description": "Discuss pricing options",
  "dueDate": "2026-01-15",
  "priority": "high",
  "assignee": "user@company.com"
}
```

## Support (Zendesk)

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/tickets/{id}/comments` | Get ticket comments |
| `GET` | `/api/tickets/{id}/sentiment` | Get ticket sentiment |
| `GET` | `/api/github-issues/{id}/comments` | Get issue comments |

## Entity Queries (Generic)

Flexible query API for data tables.

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/entities/{type}` | Simple entity list |
| `GET` | `/api/entities/{type}/{id}` | Get entity by ID |
| `POST` | `/api/entities/{type}/query` | Advanced query |
| `GET` | `/api/entities/{type}/metadata` | Get field metadata |
| `GET` | `/api/entities/{type}/default-view` | Get default view |

**Entity Types:** `companies`, `contacts`, `opportunities`, `assets`, `tasks`

### Query Entities

```
POST /api/entities/companies/query
Content-Type: application/json

{
  "columns": ["id", "name", "csmOwner", "csmHealthScore"],
  "filters": [
    {
      "field": "csmHealthScore",
      "operator": "gte",
      "value": 3
    }
  ],
  "sort": {
    "field": "name",
    "direction": "asc"
  },
  "limit": 50,
  "offset": 0
}
```

**Response:**
```json
{
  "data": [...],
  "total": 150,
  "limit": 50,
  "offset": 0
}
```

## Views

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/views?entity_type=companies` | List views |
| `GET` | `/api/views/{id}` | Get view |
| `POST` | `/api/views` | Create view |
| `PUT` | `/api/views/{id}` | Update view |
| `DELETE` | `/api/views/{id}` | Delete view |
| `POST` | `/api/views/{id}/duplicate` | Duplicate view |
| `POST` | `/api/views/{id}/set-default` | Set as default |

## View Categories

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/view-categories?entity_type=companies` | List categories |
| `GET` | `/api/view-categories/{id}` | Get category |
| `POST` | `/api/view-categories` | Create category |
| `PUT` | `/api/view-categories/{id}` | Update category |
| `DELETE` | `/api/view-categories/{id}` | Delete category |
| `POST` | `/api/view-categories/reorder` | Reorder categories |

## Google Integrations

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/integrations/google/auth-url` | Get OAuth URL |
| `POST` | `/api/integrations/google/connect` | Connect account |
| `GET` | `/api/integrations/google` | List integrations |
| `GET` | `/api/integrations/google/{id}` | Get integration |
| `DELETE` | `/api/integrations/google/{id}` | Disconnect |
| `GET` | `/api/integrations/google/attachments/{id}` | Get attachment |
| `GET` | `/api/integrations/google/threads/{id}` | Get email thread |

## Sync Status

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/sync/status` | Get sync status |
| `GET` | `/api/sync/cursors` | List sync cursors |
| `POST` | `/api/sync/cursors/{object}/reset` | Reset cursor |

## Activity Types (Admin)

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/activity-types` | List activity types |
| `GET` | `/api/activity-types/{id}` | Get activity type |
| `POST` | `/api/activity-types` | Create activity type |
| `PUT` | `/api/activity-types/{id}` | Update activity type |
| `DELETE` | `/api/activity-types/{id}` | Delete activity type |

### Activity Type Schema

```json
{
  "id": "uuid",
  "name": "Customer Call",
  "description": "Phone call with customer",
  "icon": "phone",
  "color": "blue",
  "defaultContent": "## Summary\n\n## Action Items\n",
  "customFields": [
    {
      "name": "outcome",
      "label": "Outcome",
      "type": "select",
      "options": ["Positive", "Neutral", "Negative"]
    }
  ]
}
```

## AI / Search

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/search?q=query` | Global search |
| `POST` | `/api/ai/search` | AI-powered search |
| `POST` | `/api/ai/chat` | AI chat (non-streaming) |
| `POST` | `/api/ai/chat/stream` | AI chat (streaming) |
| `GET` | `/api/ai/source/{type}/{id}` | Get source for citation |

### Global Search

```
GET /api/search?q=renewal%20discussion
```

**Response:**
```json
{
  "companies": [
    { "id": "uuid", "name": "Acme Corp", "highlight": "..." }
  ],
  "contacts": [...],
  "interactions": [...]
}
```

### AI Chat

```
POST /api/ai/chat
Content-Type: application/json

{
  "companyId": "uuid",
  "message": "What were the main issues discussed in recent calls?",
  "conversationHistory": []
}
```

**Response:**
```json
{
  "response": "Based on recent Gong calls...",
  "sources": [
    {
      "sourceType": "gong_call",
      "sourceRecordId": "uuid",
      "title": "Q4 Review Call",
      "relevance": 0.95
    }
  ]
}
```

## Interactions

| Method | Endpoint | Description |
|--------|----------|-------------|
| `PATCH` | `/api/interactions/{id}/pinned` | Set pinned status |
| `GET` | `/api/interactions/{id}/pinned` | Get pinned status |

## Sentiment Reporting

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/sentiment/portfolio` | Portfolio sentiment |
| `GET` | `/api/sentiment/accounts` | Accounts sentiment list |
| `GET` | `/api/sentiment/accounts/{id}/negative-interactions` | Negative interactions |
| `GET` | `/api/sentiment/source-weights` | Source weight config |

### Portfolio Sentiment

```
GET /api/sentiment/portfolio?window=90&source_types=gong_call,gmail_email
```

**Response:**
```json
{
  "avgSentiment": 0.15,
  "avgSupportSentiment": -0.05,
  "trendSlope": 0.02,
  "distribution": {
    "positive": 45,
    "neutral": 35,
    "negative": 20
  },
  "topRiskAccounts": [...]
}
```

## Dashboard

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/dashboard/csm` | CSM dashboard data |
| `GET` | `/api/filter-options/csm-owners` | CSM owner list |

## Admin: Users

**Requires admin role**

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/admin/users` | List all users |
| `PATCH` | `/api/admin/users/{id}/role` | Update user role |
| `DELETE` | `/api/admin/users/{id}` | Delete user |

### Update User Role

```
PATCH /api/admin/users/{id}/role
Content-Type: application/json

{
  "role": "admin"  // admin | user | pending
}
```

## Admin: Field Mappings

**Requires admin role**

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/admin/field-mappings?object=Account` | List mappings |
| `POST` | `/api/admin/field-mappings` | Create mapping |
| `GET` | `/api/admin/field-mappings/{id}` | Get mapping |
| `PUT` | `/api/admin/field-mappings/{id}` | Update mapping |
| `DELETE` | `/api/admin/field-mappings/{id}` | Delete mapping |
| `GET` | `/api/admin/sf-available-fields?object=Account` | Discover SF fields |

## Audit Logs

**Requires admin role**

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/audit-logs` | List audit logs |

```
GET /api/audit-logs?user=john&action=update&resource_type=company&limit=50
```

## Users

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/users` | List users (for attendee selection) |

## Stats

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/api/stats` | Get record counts |

## Error Responses

All errors return JSON:

```json
{
  "error": "Error message here"
}
```

**Status Codes:**
- `400` Bad Request - Invalid parameters
- `401` Unauthorized - Authentication required
- `403` Forbidden - Admin access required / Account pending
- `404` Not Found - Resource not found
- `500` Internal Server Error

**Pending User Response:**
```json
{
  "error": "Account pending approval",
  "pending": true,
  "message": "Your account is pending admin approval."
}
```
