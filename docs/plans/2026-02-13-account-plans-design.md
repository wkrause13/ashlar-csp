# Account Plans: Strategic Planning Integration

**Date:** 2026-02-13
**Status:** Design approved

## Overview

Integrate a strategic account planning tool into Customer360 so AEs and Technical Architects can build structured account plans that auto-populate from existing Customer360 data (contacts, Zendesk tickets, assets, architecture notes, sentiment). This expands Customer360's scope from a CSM-only tool to one that also serves prospects and account executives.

The source tool is a standalone HTML form that guides users through a 5-stage sales cycle with parallel TA tracks. The integration replaces manual data entry with a connected planning workspace that pulls from existing synced data.

## Design Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Primary goal | Connected planning with auto-fill | The value is eliminating manual re-entry of data C360 already has |
| Target users | Both AE and TA simultaneously | The two tracks are interleaved and both need the same data |
| Plan cardinality | Many plans per company | Supports initial deal, expansion, and renewal cycles |
| Prospect source | Salesforce (existing sync) | Prospects are SF accounts at an earlier lifecycle stage |
| Auto-fill strategy | Aggressive pre-fill, user can override | Pre-fill everything possible; users edit/augment |
| Plan output | Living page in Customer360 | Persistent, editable, evolves over time |
| Lifecycle filtering | Query parameter approach | More flexible than a view pre-filter for a codebase actively serving both prospect and customer audiences |

## Data Model

### `account_plans` table

```sql
CREATE TABLE account_plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id),
    title TEXT NOT NULL,                           -- e.g., "Initial Deal - Q1 2026"
    plan_type TEXT NOT NULL DEFAULT 'new_business', -- 'new_business', 'expansion', 'renewal'
    owner_email TEXT,                               -- AE / primary owner
    ta_owner_email TEXT,                            -- assigned TA
    sales_stage INT NOT NULL DEFAULT 1,             -- 1-5: discovery → negotiation
    ta_phase INT NOT NULL DEFAULT 1,                -- 1-5: architecture → support_review
    status TEXT NOT NULL DEFAULT 'draft',            -- 'draft', 'active', 'won', 'lost', 'archived'
    stage_data JSONB NOT NULL DEFAULT '{}',          -- structured per-stage form data
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_account_plans_company ON account_plans(company_id);
CREATE INDEX idx_account_plans_owner ON account_plans(owner_email);
CREATE INDEX idx_account_plans_status ON account_plans(status);
```

### `account_plan_stakeholders` table

```sql
CREATE TABLE account_plan_stakeholders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_plan_id UUID NOT NULL REFERENCES account_plans(id) ON DELETE CASCADE,
    end_user_id UUID NOT NULL REFERENCES end_users(id),
    role TEXT NOT NULL DEFAULT 'influencer',        -- 'economic_buyer', 'technical_buyer', 'champion', 'influencer', 'blocker', 'end_user'
    relationship_strength TEXT DEFAULT 'none',       -- 'strong', 'moderate', 'weak', 'none'
    motivations TEXT,                                -- notes on personal goals, concerns
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(account_plan_id, end_user_id)
);
```

### `stage_data` JSONB structure

```json
{
  "discovery": {
    "company_overview": "...",
    "financial_health": "...",
    "strategic_initiatives": "...",
    "technology_stack": "...",
    "pain_points_business": "...",
    "pain_points_operational": "...",
    "pain_points_technical": "...",
    "flagged_timelines": "..."
  },
  "technical": {
    "functional_requirements": "...",
    "technical_requirements": "...",
    "security_compliance": "...",
    "implementation_timeline": "...",
    "proposed_solution": "...",
    "integration_architecture": "...",
    "implementation_approach": "...",
    "business_kpis": "...",
    "technical_kpis": "...",
    "target_improvements": "..."
  },
  "prove": {
    "demo_scenarios": "...",
    "poc_objectives": "...",
    "poc_timeline": "...",
    "current_costs": "...",
    "projected_benefits": "...",
    "investment_required": "...",
    "roi_calculation": "...",
    "champion_identification": "...",
    "internal_obstacles": "...",
    "support_strategy": "..."
  },
  "proposal": {
    "executive_summary": "...",
    "business_case": "...",
    "solution_description": "...",
    "pricing_details": "...",
    "competitors_in_play": "...",
    "differentiation": "..."
  },
  "negotiation": {
    "budget_parameters": "...",
    "negotiation_points": "...",
    "remaining_objections": "...",
    "mitigation_strategies": "...",
    "remaining_steps": "...",
    "target_close_date": "...",
    "implementation_handoff_plan": "..."
  },
  "ta_architecture": {
    "architecture_summary": "...",
    "infrastructure_details": "...",
    "network_topology": "...",
    "architecture_diagram_notes": "...",
    "ingress_traffic": "...",
    "service_to_service_traffic": "...",
    "routing_mechanisms": "...",
    "failover_ha": "...",
    "certificate_management": "...",
    "identity_authentication": "...",
    "zero_trust_policies": "...",
    "compliance_requirements": "...",
    "current_solo_products": "...",
    "current_deployment_details": "...",
    "pain_points_current_setup": "...",
    "performance_scale_requirements": "...",
    "integration_requirements": "...",
    "migration_requirements": "...",
    "observability_requirements": "...",
    "day2_operations_requirements": "...",
    "engineering_discussions": []
  },
  "ta_poc": {
    "business_drivers": "...",
    "technical_challenges": "...",
    "poc_environment_setup": "...",
    "poc_phases": [],
    "success_criteria": [],
    "initial_discovery_meeting": "...",
    "poc_kickoff": "...",
    "poc_conclusion_target": "...",
    "meeting_cadence": "...",
    "solo_only_features": "...",
    "oss_vs_enterprise_justification": "...",
    "competitive_differentiation": "...",
    "implementation_tasks": []
  },
  "ta_support": {
    "zendesk_org_name": "...",
    "total_tickets": "...",
    "review_period": "...",
    "open_tickets": "...",
    "avg_resolution_time": "...",
    "avg_first_response_time": "...",
    "severity_1_count": "...",
    "severity_2_count": "...",
    "severity_3_count": "...",
    "severity_4_count": "...",
    "notable_tickets": [],
    "recurring_issue_themes": "...",
    "product_areas_affected": "...",
    "root_cause_patterns": "...",
    "overall_support_rating": "...",
    "customer_sentiment_notes": "...",
    "risks_from_support": "...",
    "recommendations": "..."
  }
}
```

## Auto-Fill Mapping

When a plan is created, the server queries existing Customer360 data and pre-populates `stage_data`. Fields with no data source remain empty for manual entry.

### Discovery Stage

| Field | Data Source |
|-------|------------|
| Company Overview / Financial Health | `companies.description`, `companies.raw` (SF data), `companies.closed_won_arr` |
| Technology Stack | `assets` table: products in use, family names, utilization |
| Stakeholders | `end_users` for company: name, title, email. Role and relationship default empty. |
| Pain Points | Negative-sentiment `interaction_chunks`: top themes from Zendesk, Gong, emails |

### Technical Alignment Stage

| Field | Data Source |
|-------|------------|
| Architecture | `companies.architecture_notes_profile_link` + Architecture tab content |
| Current Products & Deployment | `environments` (clusters, CNI, runtime) + `assets` (licenses, utilization) |

### TA Support Review

| Field | Data Source |
|-------|------------|
| Ticket Summary | Computed from `zendesk_tickets`: total count, open count, severity breakdown, avg resolution time |
| Notable Tickets | Top severity or longest-open tickets: ID, severity, status, subject |

### TA Architecture Discovery

| Field | Data Source |
|-------|------------|
| Current Architecture | `environments` data: cluster details, cloud providers, node counts |
| Products in Use | `assets` with production status and utilization |
| Cloud Providers | `companies.cloud_providers` |

### Fields with no auto-fill (manual entry)

- Negotiation Points, Budget Parameters
- Champion Strategy, Internal Obstacles
- ROI Calculation, Projected Benefits
- Executive Summary, Business Case
- Competitive Positioning, Differentiation
- POC Phases, Success Criteria (structure auto-created, content manual)
- Solo Features vs OSS justification

## API Design

### Endpoints

```
POST   /api/account-plans                              -- create with auto-fill
GET    /api/account-plans                              -- list with filters
GET    /api/account-plans/:id                          -- get single plan
PUT    /api/account-plans/:id                          -- update meta (title, status, stage, owners)
PUT    /api/account-plans/:id/stages/:stageKey         -- partial JSONB merge for one stage
DELETE /api/account-plans/:id

POST   /api/account-plans/:id/stakeholders             -- add stakeholder
GET    /api/account-plans/:id/stakeholders             -- list stakeholders
PUT    /api/account-plans/:id/stakeholders/:sid        -- update role/relationship/notes
DELETE /api/account-plans/:id/stakeholders/:sid        -- remove stakeholder
```

### Create flow

`POST /api/account-plans` accepts `{ company_id, title, plan_type }`. The handler:

1. Queries contacts, assets, environments, zendesk tickets, architecture notes, sentiment data for the company
2. Assembles `stage_data` JSONB with pre-populated fields
3. Inserts the plan and returns it fully hydrated

Single request, no frontend orchestration of multiple API calls.

### Stage updates

`PUT /api/account-plans/:id/stages/:stageKey` accepts the stage's field data and merges it into `stage_data` using PostgreSQL's `jsonb_set` or `||` operator. Saving one stage does not overwrite others.

### Files

- `db/queries/account_plans.sql` -- sqlc query definitions
- `db/queries/account_plan_stakeholders.sql` -- stakeholder queries
- `internal/api/account_plan_handlers.go` -- HTTP handlers

## Frontend Architecture

### Pages

**Account Plans list (`/account-plans`):**
- Top-level nav item
- Table with columns: Account name, Plan title, Type, Sales Stage, TA Phase, AE Owner, TA Owner, Status, Last Updated
- Filterable by stage, owner, status, plan type
- "New Plan" button: pick company + plan type, creates plan with auto-fill

**Plans tab on Account Detail (`/accounts/:id`, tab 11):**
- Lists all plans for the company
- Quick-create option
- Most common entry point

**Plan Detail (`/account-plans/:planId`):**
- **Left sidebar**: Vertical stepper showing 5 sales stages + 5 TA phases. Current stage highlighted. Status indicators (empty/in-progress/complete) per stage.
- **Main content**: Selected stage's form fields. Auto-filled fields show a subtle "auto-populated from [source]" badge. Mix of `MarkdownTextarea` for rich text, inputs, selects, and dynamic lists.
- **Top bar**: Plan title, status badge, AE/TA owner assignments, last saved.
- **Auto-save** on field blur (debounced). No explicit save button.

## Lifecycle Phase: Prospect Safety

### Problem

Existing queries for renewals, sentiment portfolio, CSM dashboard, and health scores implicitly assume all companies are customers. Adding prospects to the companies table would pollute these views.

### Approach

Add a `lifecycle_phases` text array parameter to portfolio-level queries. API handlers default to `['Customer']` for existing endpoints, preserving current behavior. New plan-related endpoints pass appropriate values.

### Queries requiring customer-only filter

- `ListRenewals` / renewal filter options
- `GetSentimentPortfolio` / `GetSentimentTrend`
- `GetCSMDashboard` / dashboard data
- `FilterAccountsForInsights`
- `account_health_status` materialized view
- Trigger evaluations with portfolio-level conditions

### Queries that include all accounts

- `ListCompanies` / `SearchCompanies` (with lifecycle filter chip in UI)
- `GetCompanyByID`
- `ListAccountPlans`
- Contact/opportunity/interaction queries (account-scoped)

### UI changes

- Lifecycle phase badge on account detail header
- Lifecycle filter chip on account list page

## Rollout Phases

### Phase 1: Schema + API
- Migration: `042_create_account_plans.up.sql`
- sqlc queries for CRUD
- API handlers with auto-fill logic on create
- No frontend -- API testable independently

### Phase 2: Frontend - Plan CRUD
- Account Plans list page
- Plan detail page with stage navigator and forms
- "Plans" tab on account detail
- Create flow with auto-fill

### Phase 3: Lifecycle Phase Visibility
- Lifecycle badge on account detail header
- Lifecycle filter chip on account list
- Audit and add `lifecycle_phases` parameter to customer-only queries

### Phase 4: Auto-fill Refinement
- Tune data selection per stage based on user feedback
- Add "refresh from source" action per section to re-pull latest data
