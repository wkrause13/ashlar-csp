package api

import "net/http"

// This file contains documentation-only stub functions for routes that share
// the single proxy handler handleAccount360Proxy. swaggo associates one
// operation per function declaration, so each proxied path needs its own
// stub with annotations to be emitted in docs/swagger.yaml. The stub bodies
// are intentionally empty — the real request handling happens in
// handleAccount360Proxy (see server.go).

// _account360AccountsRoute is a documentation stub for GET /account360/accounts.
// The actual handler is handleAccount360Proxy, which forwards to hivemind_web /api/accounts.
//
//	@Summary		List Account360 accounts
//	@Description	Returns the owner-scoped list of accounts from hivemind_web, enriched with days_since_last_activity from Customer360. Non-admins are always scoped to their own territory.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			ownerEmail	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Param			unscoped	query		string	false	"Admin-only knob to bypass owner scoping"
//	@Param			page		query		int		false	"Page number"
//	@Param			rows		query		int		false	"Rows per page"
//	@Success		200			{object}	map[string]interface{}	"Hivemind accounts payload (records, pagination)"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		502			{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503			{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/accounts [get]
func (s *Server) _account360AccountsRoute(_ http.ResponseWriter, _ *http.Request) {}

// _account360OwnerRoute is a documentation stub for GET /account360/owner.
// The actual handler is handleAccount360Proxy, which forwards to hivemind_web /api/account360/owner.
//
//	@Summary		Get Account360 owner profile
//	@Description	Returns the hivemind_web owner profile (territory, role, etc.) for the session user, or a different owner for admins via as_user/user_email.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			user_email	query		string	false	"Owner email to look up (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Success		200			{object}	map[string]interface{}	"Hivemind owner payload"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		502			{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503			{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/owner [get]
func (s *Server) _account360OwnerRoute(_ http.ResponseWriter, _ *http.Request) {}

// _account360TerritoryAccountsPipelineRoute is a documentation stub for GET /account360/territory-accounts-pipeline.
// The actual handler is handleAccount360Proxy, which forwards to hivemind_web /api/account360/territory-accounts-pipeline.
//
//	@Summary		Get territory accounts pipeline
//	@Description	Returns per-account pipeline totals for the owner's territory, proxied from hivemind_web.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			owner_email	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Success		200			{object}	map[string]interface{}	"Pipeline payload (rows of accountId, accountName, totalPipelineValue, ...)"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		502			{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503			{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/territory-accounts-pipeline [get]
func (s *Server) _account360TerritoryAccountsPipelineRoute(_ http.ResponseWriter, _ *http.Request) {}

// _account360TerritoryKPIsRoute is a documentation stub for GET /account360/territory-kpis.
// The actual handler is handleAccount360Proxy, which forwards to hivemind_web /api/account360/territory-kpis.
//
//	@Summary		Get territory KPIs
//	@Description	Returns territory-level KPIs (pipeline, coverage, activity rollups) for the owner, proxied from hivemind_web.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			owner_email	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Success		200			{object}	map[string]interface{}	"Territory KPIs payload"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		502			{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503			{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/territory-kpis [get]
func (s *Server) _account360TerritoryKPIsRoute(_ http.ResponseWriter, _ *http.Request) {}

// _account360TerritoryMQLsSignalsRoute is a documentation stub for GET /account360/territory-mqls-signals.
// The actual handler is handleAccount360Proxy, which forwards to hivemind_web /api/account360/territory-mqls-signals.
//
//	@Summary		Get territory MQL signals
//	@Description	Returns marketing-qualified lead signals for accounts in the owner's territory, proxied from hivemind_web.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			owner_email	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Success		200			{object}	map[string]interface{}	"Territory MQL signals payload"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		502			{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503			{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/territory-mqls-signals [get]
func (s *Server) _account360TerritoryMQLsSignalsRoute(_ http.ResponseWriter, _ *http.Request) {}

// _account360TerritoryMQLsTrendsRoute is a documentation stub for GET /account360/territory-mqls-trends.
// The actual handler is handleAccount360Proxy, which forwards to hivemind_web /api/account360/territory-mqls-trends.
//
//	@Summary		Get territory MQL trends
//	@Description	Returns marketing-qualified lead trends over time for the owner's territory, proxied from hivemind_web.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			owner_email	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Success		200			{object}	map[string]interface{}	"Territory MQL trends payload"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		502			{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503			{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/territory-mqls-trends [get]
func (s *Server) _account360TerritoryMQLsTrendsRoute(_ http.ResponseWriter, _ *http.Request) {}

// _account360TerritoryOpportunityShelfLifeRoute is a documentation stub for GET /account360/territory-opportunity-shelf-life.
// The actual handler is handleAccount360Proxy, which forwards to hivemind_web /api/account360/territory-opportunity-shelf-life.
//
//	@Summary		Get opportunity shelf life
//	@Description	Returns opportunity age/shelf-life metrics for the owner's territory, proxied from hivemind_web.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			owner_email	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Success		200			{object}	map[string]interface{}	"Opportunity shelf-life payload"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		502			{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503			{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/territory-opportunity-shelf-life [get]
func (s *Server) _account360TerritoryOpportunityShelfLifeRoute(_ http.ResponseWriter, _ *http.Request) {
}

// _account360TerritoryPipelineForecastRoute is a documentation stub for GET /account360/territory-pipeline-forecast.
// The actual handler is handleAccount360Proxy, which forwards to hivemind_web /api/account360/territory-pipeline-forecast.
//
//	@Summary		Get territory pipeline forecast
//	@Description	Returns pipeline forecast (committed, best case, etc.) for the owner's territory, proxied from hivemind_web.
//	@Tags			account360
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			owner_email	query		string	false	"Owner email to scope by (admins only; defaults to session user)"
//	@Param			as_user		query		string	false	"Impersonate another owner by email (admins only)"
//	@Success		200			{object}	map[string]interface{}	"Pipeline forecast payload"
//	@Failure		401			{object}	docs.ErrorResponse		"Authentication required"
//	@Failure		403			{object}	docs.ErrorResponse		"Impersonation requires admin access"
//	@Failure		502			{object}	docs.ErrorResponse		"Upstream request failed"
//	@Failure		503			{object}	docs.ErrorResponse		"Account360 proxy not configured"
//	@Router			/account360/territory-pipeline-forecast [get]
func (s *Server) _account360TerritoryPipelineForecastRoute(_ http.ResponseWriter, _ *http.Request) {}
