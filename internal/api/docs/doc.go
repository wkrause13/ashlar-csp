// Package docs provides OpenAPI/Swagger documentation for Customer360 API
//
//	@title						Customer360 API
//	@version					1.0
//	@description				CRM data aggregation platform API that syncs data from Salesforce, Zendesk, Asana, Gong, and Google Workspace.
//	@description
//	@description				## Authentication
//	@description				This API uses cookie-based JWT authentication. Authenticate via Google OAuth at `/api/auth/login` to receive session cookies.
//	@description				The `auth_token` cookie is automatically included in requests when using Swagger UI.
//
//	@contact.name				Solo.io Customer Success Team
//	@contact.email				customer-success@solo.io
//
//	@license.name				Apache 2.0
//	@license.url				http://www.apache.org/licenses/LICENSE-2.0.html
//
//	@host						localhost:8080
//	@BasePath					/api
//
//	@securityDefinitions.apikey	CookieAuth
//	@in							cookie
//	@name						auth_token
//	@description				Cookie-based JWT authentication. Login via /api/auth/login to obtain cookies.
//
//	@securityDefinitions.apikey	APIKeyAuth
//	@in							header
//	@name						Authorization
//	@description				API key authentication via `Authorization: Bearer <api_key>` header. Accepted on every authenticated endpoint as an alternative to CookieAuth.
//
//	@tag.name					auth
//	@tag.description			Authentication and session management
//
//	@tag.name					companies
//	@tag.description			Company/Account management and related data
//
//	@tag.name					contacts
//	@tag.description			Contact/End-user management
//
//	@tag.name					opportunities
//	@tag.description			Opportunity/Deal management
//
//	@tag.name					search
//	@tag.description			Global search across entities
//
//	@tag.name					ai
//	@tag.description			AI-powered search and chat features
//
//	@tag.name					tasks
//	@tag.description			Task management
//
//	@tag.name					views
//	@tag.description			Saved view management
//
//	@tag.name					admin
//	@tag.description			Admin-only endpoints for user and system management
//
//	@tag.name					system
//	@tag.description			System health and status endpoints
//
//	@tag.name					activities
//	@tag.description			Activity types and activity log management
//
//	@tag.name					entities
//	@tag.description			Generic entity queries and metadata
//
//	@tag.name					sync
//	@tag.description			Data synchronization status and management
//
//	@tag.name					assets
//	@tag.description			Asset management
//
//	@tag.name					integrations
//	@tag.description			Third-party integrations (Google Workspace)
//
//	@tag.name					users
//	@tag.description			User management and listing
//
//	@tag.name					dashboard
//	@tag.description			CSM dashboard and filter options
//
//	@tag.name					documentation
//	@tag.description			Internal documentation and knowledge base
//
//	@tag.name					slack
//	@tag.description			Slack webhook management
//
//	@tag.name					triggers
//	@tag.description			Automated trigger management
//
//	@tag.name					sentiment
//	@tag.description			Sentiment analysis and reporting
//
//	@tag.name					renewals
//	@tag.description			Renewal tracking and management
//
//	@tag.name					interactions
//	@tag.description			Interaction management (pinning, etc.)
//
//	@tag.name					tickets
//	@tag.description			Zendesk ticket management
//
//	@tag.name					github
//	@tag.description			GitHub issue tracking
//
//	@tag.name					goals
//	@tag.description			Account goal management and activity attribution
package docs
