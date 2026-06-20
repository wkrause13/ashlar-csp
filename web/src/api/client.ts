import type {
  ObjectSummary,
  FieldMapping,
  SyncStatus,
  Stats,
  SyncDirection,
  Company,
  CompanyListResponse,
  UpdateCompanyRequest,
  EntityType,
  View,
  CreateViewRequest,
  UpdateViewRequest,
  QueryParams,
  QueryResult,
  FieldMetadata,
  GoogleIntegration,
  GoogleAuthUrlResponse,
  GoogleConnectResponse,
  ZendeskTicket,
  ZendeskComment,
  Task,
  TaskDetail,
  Goal,
  CreateGoalRequest,
  UpdateGoalRequest,
  AuditLogListResponse,
  AuditLogFilters,
  ContactDetail,
  ContactActivitiesResponse,
  CompanyRenewalsResponse,
  Activity,
  ActivitiesResponse,
  SortBy,
  ActivityTypeConfig,
  CreateActivityTypeRequest,
  UpdateActivityTypeRequest,
  ActivityLogListResponse,
  CreateActivityLogRequest,
  AttendeeUser,
  OpportunityLineItem,
  PortfolioSentimentResponse,
  AccountsSentimentResponse,
  NegativeInteractionsResponse,
  ChurnRiskInteractionsResponse,
  ArchitectureDoc,
  BulkEmailCampaign,
  BulkEmailCampaignDetail,
  BulkEmailSettings,
  BulkEmailQuota,
  BulkEmailBounce,
  CreateBulkEmailCampaignRequest,
  EmailServiceAccount,
  EmailServiceAccountDetail,
  ServiceAccountUser,
  Investigation,
  InvestigationLog,
  AccountEnvironment,
  CreateEnvironmentRequest,
  UpdateEnvironmentRequest,
  EnvironmentProduct,
  CreateProductRequest,
  UpdateProductRequest,
  EnvironmentCluster,
  CreateClusterRequest,
  AccountTeam,
  CreateTeamRequest,
  UpdateTeamRequest,
  EnvironmentSuggestion,
  VersionSummary,
  ArchitectureDocVersionDetail,
  EnvironmentVersionDetail,
  DigestResponse,
  DigestSignalType,
} from "./types";

/** Account-level Hivemind Signals (Phase 3) from hivemind_web */
export interface Account360Signals {
  accountId: string;
  webPagePaths: string | null;
  contentEngagement: string | null;
  campaignActivity: string | null;
  productInterest: string | null;
  browsingContext: string | null;
  engagementTimeline: Array<{
    day: string | null;
    type: string | null;
    context: string | null;
    fitLabel: string | null;
    intentLabel: string | null;
    engagementSentimentLabel: string | null;
    fireLabel: string | null;
    recency: number | null;
  }>;
  fireScores: { pipeFire: number | null; landFire: number | null } | null;
}

const API_BASE = "/api";

// Server-down detection state
// Require multiple consecutive failures before redirecting
const SERVER_DOWN_THRESHOLD = 3; // Number of consecutive failures required
const FAILURE_WINDOW_MS = 30000; // Time window to count failures (30 seconds)

interface FailureState {
  count: number;
  firstFailureTime: number;
}

interface ApiErrorPayload {
  error?: string;
  message?: string;
  code?: string;
}

class ApiError extends Error {
  status: number;
  code?: string;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

let failureState: FailureState = { count: 0, firstFailureTime: 0 };

// Reset failure count on successful request
function resetFailureState() {
  failureState = { count: 0, firstFailureTime: 0 };
}

// Record a failure and check if we should redirect
function recordFailureAndShouldRedirect(): boolean {
  const now = Date.now();
  
  // Reset if outside the time window
  if (now - failureState.firstFailureTime > FAILURE_WINDOW_MS) {
    failureState = { count: 1, firstFailureTime: now };
    return false;
  }
  
  // Increment failure count
  failureState.count++;
  
  // Check if we've hit the threshold
  return failureState.count >= SERVER_DOWN_THRESHOLD;
}

// Redirect to server-down page
function redirectToServerDown() {
  if (!window.location.pathname.startsWith("/server-down")) {
    // Save the current URL to return to after server is back
    const returnUrl = window.location.pathname + window.location.search;
    sessionStorage.setItem("server-down-return-url", returnUrl);
    window.location.href = "/server-down";
  }
}

// Helper to check if an error is a network/connection error
function isNetworkError(error: unknown): boolean {
  if (error instanceof TypeError && error.message.includes('fetch')) {
    return true;
  }
  if (error instanceof Error && (
    error.message.includes('NetworkError') ||
    error.message.includes('Failed to fetch') ||
    error.message.includes('Network request failed') ||
    error.message.includes('net::ERR_')
  )) {
    return true;
  }
  return false;
}

// Verify server is actually down by checking the health endpoint
async function verifyServerDown(): Promise<boolean> {
  try {
    const response = await fetch(`${API_BASE}/health`, {
      method: 'GET',
      credentials: 'include',
    });
    // If health check succeeds, server is not down
    if (response.ok || response.status < 500) {
      resetFailureState();
      return false;
    }
    return true;
  } catch {
    // Health check failed, server is likely down
    return true;
  }
}

/** When true, 401 will throw instead of redirecting to login (for optional/supplementary requests). */
export type FetchJsonOptions = { noRedirectOn401?: boolean };

async function fetchJson<T>(url: string, options?: RequestInit, behavior?: FetchJsonOptions): Promise<T> {
  let response: Response;

  try {
    response = await fetch(url, {
      ...options,
      credentials: "include", // Include cookies for authentication
      headers: {
        "Content-Type": "application/json",
        ...options?.headers,
      },
    });
  } catch (error) {
    // Network error - potentially server is down
    if (isNetworkError(error)) {
      if (recordFailureAndShouldRedirect()) {
        // Verify with health check before redirecting
        const isDown = await verifyServerDown();
        if (isDown) {
          redirectToServerDown();
        }
      }
    }
    throw error;
  }

  // Handle server errors (5xx)
  if (response.status >= 500) {
    const errorInfo = await parseErrorResponse(response);
    if (errorInfo.code !== "AI_UNAVAILABLE" && recordFailureAndShouldRedirect()) {
      // Verify with health check before redirecting
      const isDown = await verifyServerDown();
      if (isDown) {
        redirectToServerDown();
      }
    }
    throw new ApiError(
      errorInfo.message || "Server unavailable",
      response.status,
      errorInfo.code
    );
  }

  // Success - reset failure state
  resetFailureState();

  // Handle unauthorized responses by redirecting to login (unless this request is optional)
  if (response.status === 401) {
    if (!behavior?.noRedirectOn401 && !window.location.pathname.startsWith("/login")) {
      const returnUrl = window.location.pathname + window.location.search;
      sessionStorage.setItem("login-return-url", returnUrl);
      window.location.href = "/login";
    }
    throw new Error("Authentication required");
  }

  if (!response.ok) {
    const errorInfo = await parseErrorResponse(response);
    throw new ApiError(
      errorInfo.message || `HTTP ${response.status}`,
      response.status,
      errorInfo.code
    );
  }

  return response.json();
}

async function parseErrorResponse(response: Response): Promise<{
  message: string;
  code?: string;
}> {
  try {
    const data = (await response.clone().json()) as ApiErrorPayload;
    const message =
      typeof data.error === "string"
        ? data.error
        : typeof data.message === "string"
          ? data.message
          : "";
    const code = typeof data.code === "string" ? data.code : undefined;
    return { message, code };
  } catch {
    return { message: "" };
  }
}

export const api = {
  // Health
  health: () =>
    fetchJson<{ status: string; time: string }>(`${API_BASE}/health`),

  // Objects
  listObjects: () => fetchJson<ObjectSummary[]>(`${API_BASE}/objects`),

  // Fields
  listFields: (objectName: string, direction?: SyncDirection) => {
    const params = direction ? `?direction=${direction}` : "";
    return fetchJson<FieldMapping[]>(
      `${API_BASE}/objects/${objectName}/fields${params}`
    );
  },

  getField: (objectName: string, fieldName: string) =>
    fetchJson<FieldMapping>(
      `${API_BASE}/objects/${objectName}/fields/${fieldName}`
    ),

  updateField: (
    objectName: string,
    fieldName: string,
    data: { direction?: SyncDirection; description?: string }
  ) =>
    fetchJson<FieldMapping>(
      `${API_BASE}/objects/${objectName}/fields/${fieldName}`,
      {
        method: "PUT",
        body: JSON.stringify(data),
      }
    ),

  updateFieldDirection: (
    objectName: string,
    fieldName: string,
    direction: SyncDirection
  ) =>
    fetchJson<FieldMapping>(
      `${API_BASE}/objects/${objectName}/fields/${fieldName}/direction`,
      {
        method: "PATCH",
        body: JSON.stringify({ direction }),
      }
    ),

  updateFieldDescription: (
    objectName: string,
    fieldName: string,
    description: string
  ) =>
    fetchJson<FieldMapping>(
      `${API_BASE}/objects/${objectName}/fields/${fieldName}/description`,
      {
        method: "PATCH",
        body: JSON.stringify({ description }),
      }
    ),

  // Sync
  getSyncStatus: () => fetchJson<SyncStatus>(`${API_BASE}/sync/status`),

  listCursors: () =>
    fetchJson<SyncStatus["cursors"]>(`${API_BASE}/sync/cursors`),

  resetCursor: (objectName: string) =>
    fetchJson<{ message: string }>(
      `${API_BASE}/sync/cursors/${objectName}/reset`,
      {
        method: "POST",
      }
    ),

  // Stats
  getStats: () => fetchJson<Stats>(`${API_BASE}/stats`),

  // Companies
  listCompanies: (limit = 50, offset = 0, search?: string) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    });
    if (search) params.set("search", search);
    return fetchJson<CompanyListResponse>(`${API_BASE}/companies?${params}`);
  },

  getCompany: (id: string) => fetchJson<Company>(`${API_BASE}/companies/${id}`),

  /** Resolve Salesforce account id (e.g. Account360 account id) to Customer360 company. Used to show operational data on Account360 account dashboard. */
  getCompanyBySourceId: (source: string, sourceId: string) => {
    const params = new URLSearchParams({ source, source_id: sourceId });
    return fetchJson<Company>(`${API_BASE}/companies/by-source-id?${params}`);
  },
  /** Bulk resolver for external source IDs (Salesforce 15/18-char safe). */
  getCompaniesBySourceIds: (source: string, sourceIds: string[]) =>
    fetchJson<{
      source: string;
      requestedCount: number;
      foundCount: number;
      rows: Array<{
        sourceId: string;
        found: boolean;
        companyId?: string;
        companyName?: string;
        matchedSourceId?: string;
        matchType: "exact" | "prefix" | "not_found";
      }>;
    }>(`${API_BASE}/companies/by-source-ids`, {
      method: "POST",
      body: JSON.stringify({ source, sourceIds }),
    }),

  /** Territory Customer360 blend helper: resolve accounts + fetch recent C360 activity per account in one request. */
  getAccount360TerritoryCustomer360Activity: (payload: {
    source?: string;
    accountIds: string[];
    perAccountLimit?: number;
    maxAccounts?: number;
    sourceTypes?: string[];
  }) =>
    fetchJson<{
      source: string;
      requestedCount: number;
      resolvedCount: number;
      perAccountLimit: number;
      rows: Array<{
        sourceId: string;
        found: boolean;
        companyId?: string;
        companyName?: string;
        matchedSourceId?: string;
        matchType: "exact" | "prefix" | "not_found";
        activities: Array<{
          id: string;
          sourceType: string;
          occurredAt: string;
          title?: string;
          preview?: string;
        }>;
      }>;
    }>(`${API_BASE}/account360/territory-customer360-activity`, {
      method: "POST",
      body: JSON.stringify(payload),
    }),

  // Account360 (hivemind_web bridge: Go backend proxies to hivemind_web with x-api-key and owner from session)
  // Options mirror GET /api/accounts: fireQuartile (Hot|Warm|Cool|Cold), query, excludeCustomers, qualifiedTrend, qualifiedCondition, segments (JSON string).
  getAccount360Accounts: (
    page = 1,
    rows = 50,
    options?: {
      unscoped?: boolean;
      isRoleAdmin?: boolean;
      ownerEmail?: string;
      fireQuartile?: string;
      query?: string;
      excludeCustomers?: boolean;
      qualifiedTrend?: string;
      qualifiedCondition?: string;
      segments?: string; // JSON array string for multi-segment
    }
  ) => {
    const params = new URLSearchParams({ page: String(page), rows: String(Math.min(2000, Math.max(1, rows))) });
    if (options?.unscoped || options?.isRoleAdmin) params.set('unscoped', 'true');
    if (options?.ownerEmail) params.set('ownerEmail', options.ownerEmail);
    if (options?.fireQuartile) params.set('fireQuartile', options.fireQuartile);
    if (options?.query != null && options.query !== '') params.set('query', options.query);
    if (options?.excludeCustomers === false) params.set('excludeCustomers', 'false');
    if (options?.qualifiedTrend) params.set('qualifiedTrend', options.qualifiedTrend);
    if (options?.qualifiedCondition) params.set('qualifiedCondition', options.qualifiedCondition);
    if (options?.segments) params.set('segments', options.segments);
    return fetchJson<{ records: Array<{ id: string; name?: string; account_id?: string; sfdc_id?: string; owner_name?: string; [key: string]: unknown }>; pages: number }>(
      `${API_BASE}/account360/accounts?${params}`
    );
  },
  getAccount360Account: (id: string) =>
    fetchJson<{ id: string; name?: string; account_id?: string; sfdc_id?: string; domain?: string; website?: string; owner_name?: string; [key: string]: unknown }>(
      `${API_BASE}/account360/accounts/${encodeURIComponent(id)}`
    ),
  getAccount360TerritoryKpis: (ownerEmail?: string) => {
    const url = ownerEmail
      ? `${API_BASE}/account360/territory-pipeline-forecast?owner_email=${encodeURIComponent(ownerEmail)}`
      : `${API_BASE}/account360/territory-pipeline-forecast`;
    return fetchJson<{
      ownerId: string;
      ownerEmail?: string | null;
      pipelineByStage: Array<{
        stage: string;
        opportunityCount: number;
        pipelineAmount: number;
        avgDaysInStage?: number | null;
        medianDaysInStage?: number | null;
        weightedAdjustedProbability?: number | null;
        expectedClosedAmount?: number | null;
        forecastablePipelineAmount?: number | null;
      }>;
      totalPipeline: number;
      totalOpportunities: number;
      totalExpectedClosedAmount?: number | null;
      weightedAdjustedProbability?: number | null;
      forecastablePipelineAmount?: number | null;
      cachedAt?: string;
    }>(url);
  },
  getAccount360TerritoryAccountsPipeline: (ownerEmail?: string) => {
    const url = ownerEmail
      ? `${API_BASE}/account360/territory-accounts-pipeline?owner_email=${encodeURIComponent(ownerEmail)}`
      : `${API_BASE}/account360/territory-accounts-pipeline`;
    return fetchJson<{
      ownerId: string;
      ownerEmail?: string | null;
      totalAccountsWithPipeline: number;
      rows: Array<{
        accountId: string;
        accountName: string;
        openOpportunityCount: number;
        totalPipelineValue: number;
        timeAdjustedCloseProbability?: number | null;
        topStage: string;
        lastOpportunityCloseDate: string | null;
      }>;
      cachedAt?: string;
    }>(url);
  },
  /** Contract 3 — Opportunity Shelf Life: owner-scoped open opportunities with days-in-stage, limits, status (Healthy/At Risk/Stale). */
  getAccount360TerritoryOpportunityShelfLife: (ownerEmail?: string) => {
    const url = ownerEmail
      ? `${API_BASE}/account360/territory-opportunity-shelf-life?owner_email=${encodeURIComponent(ownerEmail)}`
      : `${API_BASE}/account360/territory-opportunity-shelf-life`;
    return fetchJson<{
      thresholdDaysByStage: Record<string, number>;
      rows: Array<{
        opportunityId: string;
        opportunityName: string;
        accountId: string;
        accountName: string;
        stage: string;
        amount: number;
        daysInCurrentStage: number;
        stageLimitDays: number;
        status: "Healthy" | "At Risk" | "Stale";
        currentStageLastReached: string | null;
        lastOpportunityCloseDate?: string | null;
      }>;
      cachedAt?: string;
    }>(url);
  },
  /** Contract 4 — Inbound MQLs & Signals: owner-scoped prospect/MQL rows. Uses owner_email for lookup (as_user or session user). */
  getAccount360TerritoryMqlsSignals: (ownerEmail?: string, windowDays?: number) => {
    const params = new URLSearchParams();
    if (ownerEmail) {
      params.set("owner_email", ownerEmail);
      params.set("as_user", ownerEmail);
    }
    if (windowDays != null && windowDays > 0) params.set("window_days", String(windowDays));
    const url = `${API_BASE}/account360/territory-mqls-signals${params.toString() ? `?${params.toString()}` : ""}`;
    return fetchJson<{
      windowDays: number;
      mqlCount: number;
      signalCount: number;
      totalProspectsForOwner?: number;
      rows: Array<{
        prospectId?: string;
        accountId: string | null;
        accountName: string;
        contactOrLeadName: string | null;
        role?: string | null;
        signalDate: string | null;
        signalType: string;
        signalSummary: string | null;
        productTags?: string[] | null;
        recencyWindow?: number | null;
        actionTypeLabel?: string | null;
        source: string;
        signalOrigin?: string | null;
        score: number | null;
        synthesisPeople?: string[] | null;
        synthesisCallTitle?: string | null;
        synthesisCallUrl?: string | null;
        topContentRecommendations?: Array<{
          title?: string | null;
          url: string;
          snippet?: string | null;
          similarity?: number | null;
        }> | null;
      }>;
      missingFields?: string[];
    }>(url);
  },
  /** Territory MQL trends: aggregated counts by time bucket (week/month/quarter/year) and by type (Explicit/Implicit) and interest (Agentic/Cloud Connectivity). For stacked bar chart. */
  getAccount360TerritoryMqlsTrends: (ownerEmail?: string, opts?: { bucket?: "week" | "month" | "quarter" | "year"; windowDays?: number }) => {
    const params = new URLSearchParams();
    if (ownerEmail) {
      params.set("owner_email", ownerEmail);
      params.set("as_user", ownerEmail);
    }
    if (opts?.bucket) params.set("bucket", opts.bucket);
    if (opts?.windowDays != null && opts.windowDays > 0) params.set("window_days", String(opts.windowDays));
    const url = `${API_BASE}/account360/territory-mqls-trends${params.toString() ? `?${params.toString()}` : ""}`;
    return fetchJson<{
      bucket: string;
      windowDays: number;
      buckets: Array<{
        period: string;
        periodSort: string;
        agenticExplicit: number;
        agenticImplicit: number;
        cloudConnectivityExplicit: number;
        cloudConnectivityImplicit: number;
        otherExplicit: number;
        otherImplicit: number;
        explicitMql: number;
        implicitMql: number;
        agentic: number;
        cloudConnectivity: number;
        other: number;
        total: number;
      }>;
    }>(url);
  },
  /** Contract 6 — Upcoming Meetings: owner-scoped meeting-like tasks in the next N days. */
  getAccount360TerritoryUpcomingMeetings: (ownerEmail?: string, days = 7) => {
    const params = new URLSearchParams();
    if (ownerEmail) {
      params.set("owner_email", ownerEmail);
      params.set("as_user", ownerEmail);
    }
    params.set("days", String(days));
    return fetchJson<{
      windowDays: number;
      rows: Array<{
        meetingId: string;
        subject: string;
        activityDate: string;
        accountId?: string;
        accountName?: string;
        meetingType?: string;
        internalAttendees?: string[];
        externalAttendees?: string[];
        prepNotes?: string;
      }>;
    }>(`${API_BASE}/account360/territory-upcoming-meetings?${params.toString()}`);
  },
  /** Contract 7 — Activity Gaps & Stale Accounts: owner-scoped accounts with days since activity, pipeline, fire score, stale flag. */
  getAccount360TerritoryActivityGaps: (ownerEmail?: string) => {
    const params = new URLSearchParams();
    if (ownerEmail) {
      params.set("owner_email", ownerEmail);
      params.set("as_user", ownerEmail);
    }
    const url = `${API_BASE}/account360/territory-activity-gaps${params.toString() ? `?${params.toString()}` : ""}`;
    return fetchJson<{
      rows: Array<{
        accountId: string;
        accountName: string;
        daysSinceLastActivity: number;
        daysSinceLastMeeting?: number;
        pipelineValue: number;
        fireScore?: number;
        qualifiedRecency?: string;
        stale: boolean;
      }>;
      thresholds: { staleActivityDays: number; highRiskDays: number };
    }>(url);
  },
  getAccount360Owner: (userEmail: string) =>
    fetchJson<{ ownerId: string; ownerName: string | null; userEmail: string }>(
      `${API_BASE}/account360/owner?user_email=${encodeURIComponent(userEmail)}`
    ),
  getAccount360Signals: (accountId: string) =>
    fetchJson<Account360Signals>(
      `${API_BASE}/account360/accounts/${encodeURIComponent(accountId)}/signals`
    ),

  /** Full GTM Plan on a Page: proxy to hivemind_web assistant/ask. Uses account context, engagement summary, content strategy, and optional additionalContext (Customer360 snippet) in one go. Prepend @AccountName for scoping. 401 does not redirect. */
  postAccount360AssistantAsk: (params: { message: string; additionalContext?: string }) =>
    fetchJson<{ success: boolean; answer: string }>(`${API_BASE}/account360/assistant/ask`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ message: params.message, additionalContext: params.additionalContext }),
      credentials: "include",
    }, { noRedirectOn401: true }),

  /** Engagement summary for one account (hivemind_web account-overlay engagementSummary). ownerEmail for impersonation (e.g. ?account_for=). 401 does not redirect so user stays on Account360 page. */
  postAccount360EngagementSummary: (params: { accountId: string; ownerEmail?: string }) =>
    fetchJson<{ success: boolean; results?: unknown }>(`${API_BASE}/account360/engagement-summary`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ accountId: params.accountId, ownerEmail: params.ownerEmail }),
      credentials: "include",
    }, { noRedirectOn401: true }),

  /** Campaign theme suggestions for account set (hivemind_web account-overlay suggestThemes). 401 does not redirect. */
  postAccount360SuggestThemes: (accountIds: string[]) =>
    fetchJson<{ success: boolean; themes?: Array<{ themeName: string; description: string }>; accountCount?: number }>(`${API_BASE}/account360/suggest-themes`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ accountIds }),
      credentials: "include",
    }, { noRedirectOn401: true }),

  /** Top content by semantic query (hivemind_web assistant/top-content). */
  postAccount360TopContent: (params: { query: string; topK?: number; sinceDays?: number }) =>
    fetchJson<{ success: boolean; query: string; results?: unknown; sinceDays?: number | null }>(`${API_BASE}/account360/assistant/top-content`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(params),
      credentials: "include",
    }),

  /** Top Gong calls by query; optional accountId (hivemind_web assistant/top-gong-calls). */
  postAccount360TopGongCalls: (params: { query: string; accountId?: string; topK?: number; sinceDays?: number }) =>
    fetchJson<{ success: boolean; query: string; results?: unknown; accountId?: string | null; sinceDays?: number | null }>(`${API_BASE}/account360/assistant/top-gong-calls`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(params),
      credentials: "include",
    }),

  /** Top paths for target set (hivemind_web marketing/target-set-paths): paths, campaigns, sources for accountIds in window. ownerEmail scopes/authorizes (e.g. view-as). Optional; 401 does not redirect so Account360 page stays usable. */
  postAccount360TargetSetPaths: (params: { accountIds: string[]; windowDays?: number; ownerEmail?: string }) =>
    fetchJson<{
      success: boolean;
      paths?: Array<{ path: string; count: number }>;
      campaigns?: string[];
      sources?: string[];
      pipelineConvertedCount?: number;
      pipelineConversionRate?: number | null;
      entrantCount?: number;
      totalAccounts?: number;
      windowDays?: number | null;
    }>(`${API_BASE}/account360/target-set-paths`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(params),
      credentials: "include",
    }, { noRedirectOn401: true }),

  updateCompany: (id: string, data: UpdateCompanyRequest) =>
    fetchJson<Company>(`${API_BASE}/companies/${id}`, {
      method: "PATCH",
      body: JSON.stringify(data),
    }),

  updateAsset: (id: string, data: import("./types").UpdateAssetRequest) =>
    fetchJson<unknown>(`${API_BASE}/assets/${id}`, {
      method: "PATCH",
      body: JSON.stringify(data),
    }),

  getCompanyActivities: (
    id: string,
    params?: {
      types?: string; // CSV: "call,email"
      contactIds?: string; // CSV
      userIds?: string; // CSV
      dateFrom?: string;
      dateTo?: string;
      sortBy?: SortBy;
      cursor?: string;
      limit?: number;
      search?: string; // Search query
      searchMode?: import("./types").SearchMode; // Search mode: hybrid, exact, semantic
    }
  ) => {
    const queryParams = new URLSearchParams();
    if (params?.types) queryParams.set("type", params.types);
    if (params?.contactIds) queryParams.set("contactId", params.contactIds);
    if (params?.userIds) queryParams.set("userId", params.userIds);
    if (params?.dateFrom) queryParams.set("dateFrom", params.dateFrom);
    if (params?.dateTo) queryParams.set("dateTo", params.dateTo);
    if (params?.sortBy) queryParams.set("sortBy", params.sortBy);
    if (params?.cursor) queryParams.set("cursor", params.cursor);
    if (params?.limit) queryParams.set("limit", params.limit.toString());
    if (params?.search) queryParams.set("search", params.search);
    if (params?.searchMode) queryParams.set("searchMode", params.searchMode);

    const query = queryParams.toString();
    return fetchJson<ActivitiesResponse>(`${API_BASE}/companies/${id}/activities${query ? `?${query}` : ""}`);
  },

  getCompanyTickets: (id: string, limit = 50, offset = 0, status = "open") => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
      status,
    });
    return fetchJson<ZendeskTicket[]>(`${API_BASE}/companies/${id}/tickets?${params}`);
  },

  getTicketComments: (ticketId: string) =>
    fetchJson<ZendeskComment[]>(`${API_BASE}/tickets/${ticketId}/comments`),

  getZendeskAttachmentUrl: (attachmentId: string): string =>
    `${API_BASE}/zendesk/attachments/${attachmentId}`,

  getTicketSentiment: (ticketId: string) =>
    fetchJson<import("./types").TicketSentiment>(`${API_BASE}/tickets/${ticketId}/sentiment`),

  getGithubIssue: (issueId: string) =>
    fetchJson<import("./types").GithubIssue>(`${API_BASE}/github-issues/${issueId}`),

  getGithubIssueComments: (issueId: string) =>
    fetchJson<import("./types").GithubIssueComment[]>(`${API_BASE}/github-issues/${issueId}/comments`),

  getCompanyTasks: (id: string, limit = 100, offset = 0) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    });
    return fetchJson<Task[]>(`${API_BASE}/companies/${id}/tasks?${params}`);
  },

  listCompanyGoals: (companyId: string) =>
    fetchJson<Goal[]>(`${API_BASE}/companies/${companyId}/goals`),

  createGoal: (companyId: string, data: CreateGoalRequest) =>
    fetchJson<Goal>(`${API_BASE}/companies/${companyId}/goals`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  getGoal: (goalId: string) =>
    fetchJson<Goal>(`${API_BASE}/goals/${goalId}`),

  updateGoal: (goalId: string, data: UpdateGoalRequest) =>
    fetchJson<Goal>(`${API_BASE}/goals/${goalId}`, {
      method: "PATCH",
      body: JSON.stringify(data),
    }),

  deleteGoal: (goalId: string) =>
    fetch(`${API_BASE}/goals/${goalId}`, {
      method: "DELETE",
      credentials: "include",
    }).then((res) => {
      if (!res.ok) throw new Error("Failed to delete goal");
    }),

  getGoalActivityLinks: (companyId: string, target: import("./types").GoalActivityLinkTarget) => {
    const searchParams = new URLSearchParams({ sourceType: target.sourceType });
    if (target.sourceRecordId) searchParams.set("sourceRecordId", target.sourceRecordId);
    if (target.conversationKey) searchParams.set("conversationKey", target.conversationKey);
    return fetchJson<import("./types").GoalActivityLinksResponse>(
      `${API_BASE}/companies/${companyId}/goal-activity-links?${searchParams.toString()}`
    );
  },

  replaceGoalActivityLinks: (companyId: string, data: import("./types").ReplaceGoalActivityLinksRequest) =>
    fetchJson<import("./types").GoalActivityLinksResponse>(`${API_BASE}/companies/${companyId}/goal-activity-links`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  getCompanyGithubIssues: (id: string, limit = 100, offset = 0) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    });
    return fetchJson<import("./types").GithubIssue[]>(`${API_BASE}/companies/${id}/github-issues?${params}`);
  },

  getCompanyRenewals: (id: string) =>
    fetchJson<CompanyRenewalsResponse>(`${API_BASE}/companies/${id}/renewals`),

  async getArchitectureDoc(companyId: string): Promise<ArchitectureDoc | null> {
    try {
      const response = await fetch(`${API_BASE}/companies/${companyId}/architecture-doc`, {
        credentials: "include",
      });
      if (response.status === 404) {
        return null;
      }
      if (!response.ok) {
        throw new ApiError("Failed to fetch architecture document", response.status);
      }
      resetFailureState();
      return response.json();
    } catch (error) {
      if (error instanceof ApiError) throw error;
      throw new Error("Failed to fetch architecture document");
    }
  },

  async updateArchitectureDoc(companyId: string, content: string): Promise<ArchitectureDoc> {
    const response = await fetch(`${API_BASE}/companies/${companyId}/architecture-doc`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: JSON.stringify({ content }),
    });
    if (!response.ok) {
      const data = await response.json().catch(() => ({}));
      throw new ApiError(data.error || "Failed to save architecture document", response.status);
    }
    resetFailureState();
    return response.json();
  },

  getCompanyContacts: (id: string, limit = 25, offset = 0) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    });
    return fetchJson<import("./types").ContactWithActivityResponse>(
      `${API_BASE}/companies/${id}/contacts?${params}`
    );
  },

  createContact: (companyId: string, data: import("./types").CreateContactRequest) =>
    fetchJson<import("./types").ContactDetail>(`${API_BASE}/companies/${companyId}/contacts`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  getLeadSourceOptions: () =>
    fetchJson<import("./types").LeadSourceOptionsResponse>(
      `${API_BASE}/contacts/lead-source-options`
    ),

  archiveContact: (id: string) =>
    fetchJson<{ archived: boolean }>(`${API_BASE}/contacts/${id}/archive`, { method: "POST" }),

  updateContactSupportContacts: (
    id: string,
    data: import("./types").UpdateSupportContactsRequest
  ) =>
    fetchJson<import("./types").ContactDetail>(
      `${API_BASE}/contacts/${id}/support-contacts`,
      {
        method: "PATCH",
        body: JSON.stringify(data),
      }
    ),

  updateContact: (
    id: string,
    data: import("./types").UpdateContactRequest
  ) =>
    fetchJson<import("./types").ContactDetail>(`${API_BASE}/contacts/${id}`, {
      method: "PATCH",
      body: JSON.stringify(data),
    }),

  updateTask: (id: string, data: {
    status?: string;
    title?: string;
    description?: string;
    notes?: string;
    dueDate?: string;
    priority?: string;
    assigneeId?: string;
    externalAssignee?: string;
    goalId?: string;
  }) =>
    fetchJson<Task>(`${API_BASE}/tasks/${id}`, {
      method: "PATCH",
      body: JSON.stringify(data),
    }),

  getTask: (id: string) =>
    fetchJson<TaskDetail>(`${API_BASE}/tasks/${id}`),

  createTaskComment: (taskId: string, text: string) =>
    fetchJson<import("./types").TaskComment>(`${API_BASE}/tasks/${taskId}/comments`, {
      method: "POST",
      body: JSON.stringify({ text }),
    }),

  getTasks: (params: import("./types").TaskListParams = {}) => {
    const searchParams = new URLSearchParams();
    if (params.status) searchParams.set("status", params.status);
    if (params.priority && params.priority !== "all") searchParams.set("priority", params.priority);
    if (params.accounts?.length) searchParams.set("accounts", params.accounts.join(","));
    if (params.assignee) searchParams.set("assignee", params.assignee);
    if (params.company) searchParams.set("company", params.company);
    if (params.q) searchParams.set("q", params.q);
    if (params.limit) searchParams.set("limit", String(params.limit));
    if (params.offset) searchParams.set("offset", String(params.offset));
    return fetchJson<import("./types").TaskListResponse>(`${API_BASE}/tasks?${searchParams}`);
  },

  getTasksFilterOptions: () => {
    return fetchJson<import("./types").TasksFilterOptionsResponse>(`${API_BASE}/tasks/filter-options`);
  },

  createTask: (data: {
    accountIds?: string[];
    companyId?: string; // deprecated, use accountIds
    title: string;
    description?: string;
    dueDate?: string;
    priority?: string;
    assigneeId?: string;
    externalAssignee?: string;
    goalId?: string;
    assignee?: string; // deprecated
  }) =>
    fetchJson<Task>(`${API_BASE}/tasks`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  getActiveUsers: () =>
    fetchJson<import("./types").ActiveUser[]>(`${API_BASE}/users/active`),

  deleteTask: (id: string) =>
    fetch(`${API_BASE}/tasks/${id}`, {
      method: "DELETE",
      credentials: "include",
    }).then((res) => {
      if (!res.ok) throw new Error("Failed to delete task");
    }),

  // ============================================
  // Entity Queries (Generic Data Table)
  // ============================================

  // Get entity metadata (field definitions)
  getEntityMetadata: (entityType: EntityType) =>
    fetchJson<FieldMetadata[]>(`${API_BASE}/entities/${entityType}/metadata`),

  // Query entities with filters, columns, and sorting
  queryEntities: <T = Record<string, unknown>>(
    entityType: EntityType,
    params: QueryParams
  ) =>
    fetchJson<QueryResult<T>>(`${API_BASE}/entities/${entityType}/query`, {
      method: "POST",
      body: JSON.stringify(params),
    }),

  // Simple entity list (no filters)
  listEntities: <T = Record<string, unknown>>(
    entityType: EntityType,
    limit = 25,
    offset = 0
  ) =>
    fetchJson<QueryResult<T>>(
      `${API_BASE}/entities/${entityType}?limit=${limit}&offset=${offset}`
    ),

  // Get single entity by ID
  getEntity: <T = Record<string, unknown>>(
    entityType: EntityType,
    id: string
  ) => fetchJson<T>(`${API_BASE}/entities/${entityType}/${id}`),

  // Get default view for entity type
  getDefaultView: (entityType: EntityType) =>
    fetchJson<View>(`${API_BASE}/entities/${entityType}/default-view`),

  // ============================================
  // Filter Options
  // ============================================

  // Get distinct CSM owner names for filter options
  getCSMOwners: () => fetchJson<string[]>(`${API_BASE}/filter-options/csm-owners`),

  // Get distinct CSE owner names for filter options
  getCSEOwners: () => fetchJson<string[]>(`${API_BASE}/filter-options/cse-owners`),

  // Get distinct CSA owner names for filter options
  getCSAOwners: () => fetchJson<string[]>(`${API_BASE}/filter-options/csa-owners`),

  // Get distinct account owner names for filter options
  getAccountOwners: () => fetchJson<string[]>(`${API_BASE}/filter-options/account-owners`),

  // Get distinct product family names for filter options
  getProductOptions: () => fetchJson<string[]>(`${API_BASE}/filter-options/products`),

  // ============================================
  // Views
  // ============================================

  // List all views for an entity type
  listViews: (entityType: EntityType) =>
    fetchJson<View[]>(`${API_BASE}/views?entity_type=${entityType}`),

  // Get a view by ID
  getView: (id: string) => fetchJson<View>(`${API_BASE}/views/${id}`),

  // Create a new view
  createView: (data: CreateViewRequest) =>
    fetchJson<View>(`${API_BASE}/views`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  // Update a view
  updateView: (id: string, data: UpdateViewRequest) =>
    fetchJson<View>(`${API_BASE}/views/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  // Delete a view
  deleteView: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/views/${id}`, {
      method: "DELETE",
    }),

  // Duplicate a view
  duplicateView: (id: string, name: string) =>
    fetchJson<View>(`${API_BASE}/views/${id}/duplicate`, {
      method: "POST",
      body: JSON.stringify({ name }),
    }),

  // Set a view as default
  setDefaultView: (id: string) =>
    fetchJson<View>(`${API_BASE}/views/${id}/set-default`, {
      method: "POST",
    }),

  // ============================================
  // View Categories
  // ============================================

  // List all view categories for an entity type
  listViewCategories: (entityType: EntityType) =>
    fetchJson<import("./types").ViewCategory[]>(`${API_BASE}/view-categories?entity_type=${entityType}`),

  // Get a view category by ID
  getViewCategory: (id: string) =>
    fetchJson<import("./types").ViewCategory>(`${API_BASE}/view-categories/${id}`),

  // Create a new view category
  createViewCategory: (data: import("./types").CreateViewCategoryRequest) =>
    fetchJson<import("./types").ViewCategory>(`${API_BASE}/view-categories`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  // Update a view category
  updateViewCategory: (id: string, data: import("./types").UpdateViewCategoryRequest) =>
    fetchJson<import("./types").ViewCategory>(`${API_BASE}/view-categories/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  // Delete a view category
  deleteViewCategory: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/view-categories/${id}`, {
      method: "DELETE",
    }),

  // Reorder view categories
  reorderViewCategories: (categories: { id: string; order: number }[]) =>
    fetchJson<{ message: string }>(`${API_BASE}/view-categories/reorder`, {
      method: "POST",
      body: JSON.stringify({ categories }),
    }),

  // ============================================
  // Google Workspace Integrations
  // ============================================

  // Get Google OAuth authorization URL
  getGoogleAuthUrl: () =>
    fetchJson<GoogleAuthUrlResponse>(`${API_BASE}/integrations/google/auth-url`),

  // Connect Google account using authorization code
  connectGoogle: (code: string) =>
    fetchJson<GoogleConnectResponse>(`${API_BASE}/integrations/google/connect`, {
      method: "POST",
      body: JSON.stringify({ code }),
    }),

  // List all Google integrations
  listGoogleIntegrations: () =>
    fetchJson<GoogleIntegration[]>(`${API_BASE}/integrations/google`),

  // Get a specific Google integration
  getGoogleIntegration: (id: string) =>
    fetchJson<GoogleIntegration>(`${API_BASE}/integrations/google/${id}`),

  getGmailThread: (threadId: string) =>
    fetchJson<Activity[]>(`${API_BASE}/integrations/google/threads/${threadId}`),

  // Disconnect a Google integration
  disconnectGoogle: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/integrations/google/${id}`, {
      method: "DELETE",
    }),

  // ============================================
  // Contacts
  // ============================================

  // Get a contact by ID
  getContact: (id: string) =>
    fetchJson<ContactDetail>(`${API_BASE}/contacts/${id}`),

  // Get contact activities
  getContactActivities: (id: string, limit = 50, offset = 0, type?: string) => {
    const params = new URLSearchParams();
    params.append("limit", limit.toString());
    params.append("offset", offset.toString());
    if (type) params.append("type", type);
    return fetchJson<ContactActivitiesResponse>(
      `${API_BASE}/contacts/${id}/activities?${params.toString()}`
    );
  },

  // ============================================
  // Audit Logs
  // ============================================

  // List audit logs with optional filters
  listAuditLogs: (filters?: AuditLogFilters) => {
    const params = new URLSearchParams();
    if (filters?.user) params.append("user", filters.user);
    if (filters?.action) params.append("action", filters.action);
    if (filters?.resource_type) params.append("resource_type", filters.resource_type);
    if (filters?.start_date) params.append("start_date", filters.start_date);
    if (filters?.end_date) params.append("end_date", filters.end_date);
    if (filters?.limit) params.append("limit", filters.limit.toString());
    if (filters?.offset) params.append("offset", filters.offset.toString());
    const query = params.toString();
    return fetchJson<AuditLogListResponse>(`${API_BASE}/audit-logs${query ? `?${query}` : ""}`);
  },

  // ============================================
  // Global Search
  // ============================================

  globalSearch: (query: string) =>
    fetchJson<import("./types").GlobalSearchResponse>(
      `${API_BASE}/search?q=${encodeURIComponent(query)}`
    ),

  // ============================================
  // Activity Types
  // ============================================

  listActivityTypes: () =>
    fetchJson<ActivityTypeConfig[]>(`${API_BASE}/activity-types`),

  getActivityType: (id: string) =>
    fetchJson<ActivityTypeConfig>(`${API_BASE}/activity-types/${id}`),

  createActivityType: (data: CreateActivityTypeRequest) =>
    fetchJson<ActivityTypeConfig>(`${API_BASE}/activity-types`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  updateActivityType: (id: string, data: UpdateActivityTypeRequest) =>
    fetchJson<ActivityTypeConfig>(`${API_BASE}/activity-types/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  deleteActivityType: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/activity-types/${id}`, {
      method: "DELETE",
    }),

  // ============================================
  // Activity Logs
  // ============================================

  listActivityLogs: (companyId: string, limit = 50, offset = 0, search?: string, systemType?: string) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    });
    if (search) {
      params.set("search", search);
    }
    if (systemType) {
      params.set("systemType", systemType);
    }
    return fetchJson<ActivityLogListResponse>(
      `${API_BASE}/companies/${companyId}/activity-logs?${params}`
    );
  },

  createActivityLog: (companyId: string, data: CreateActivityLogRequest) =>
    fetchJson<import("./types").ActivityLog>(
      `${API_BASE}/companies/${companyId}/activity-logs`,
      {
        method: "POST",
        body: JSON.stringify(data),
      }
    ),

  getActivityLog: (companyId: string, logId: string) =>
    fetchJson<import("./types").ActivityLog>(
      `${API_BASE}/companies/${companyId}/activity-logs/${logId}`
    ),

  deleteActivityLog: (companyId: string, logId: string) =>
    fetchJson<{ message: string }>(
      `${API_BASE}/companies/${companyId}/activity-logs/${logId}`,
      {
        method: "DELETE",
      }
    ),

  updateActivityLog: (companyId: string, logId: string, data: import("./types").UpdateActivityLogRequest) =>
    fetchJson<import("./types").ActivityLog>(
      `${API_BASE}/companies/${companyId}/activity-logs/${logId}`,
      {
        method: "PUT",
        body: JSON.stringify(data),
      }
    ),

  // ============================================
  // Users (for attendee selection)
  // ============================================

  listUsers: (limit = 100, offset = 0) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    });
    return fetchJson<AttendeeUser[]>(`${API_BASE}/users?${params}`);
  },

  // ============================================
  // CSM Dashboard
  // ============================================

  getCsmDashboard: (params?: import("./types").GetCsmDashboardParams) => {
    const searchParams = new URLSearchParams();
    if (params?.viewId) {
      searchParams.set('viewId', params.viewId);
    }
    if (params?.days != null) {
      searchParams.set('days', String(params.days));
    }
    if (params?.start) {
      searchParams.set('start', params.start);
    }
    if (params?.end) {
      searchParams.set('end', params.end);
    }
    const query = searchParams.toString();
    return fetchJson<import("./types").CSMDashboardResponse>(
      `${API_BASE}/dashboard/csm${query ? `?${query}` : ''}`
    );
  },

  // ============================================
  // AI Chat
  // ============================================

  sendAIChatMessage: (data: import("./types").AIChatRequest) =>
    fetchJson<import("./types").AIChatResponse>(`${API_BASE}/ai/chat`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  // Send a message to the AI chat with documentation scope
  sendDocsChatMessage: (message: string, history?: Array<{ role: string; content: string }>) =>
    fetchJson<import("./types").AIChatResponse>(`${API_BASE}/ai/chat`, {
      method: "POST",
      body: JSON.stringify({
        message,
        history,
        scope: "docs" as const,
      }),
    }),

  // Get full source data for AI chat sources
  getAISource: (sourceType: string, sourceRecordId: string) =>
    fetchJson<import("./types").AISourceResponse>(
      `${API_BASE}/ai/source/${sourceType}/${sourceRecordId}`
    ),

  // ============================================
  // Admin: User Management
  // ============================================

  // List all users (admin only)
  listAdminUsers: () =>
    fetchJson<import("./types").AdminUser[]>(`${API_BASE}/admin/users`),

  // Update a user's role (admin only)
  updateUserRole: (id: string, role: 'admin' | 'user' | 'pending') =>
    fetchJson<import("./types").AdminUser>(`${API_BASE}/admin/users/${id}/role`, {
      method: "PATCH",
      body: JSON.stringify({ role }),
    }),

  // Delete a user (admin only)
  deleteUser: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/admin/users/${id}`, {
      method: "DELETE",
    }),

  // Force logout a user (admin only) - revokes all refresh tokens
  forceLogoutUser: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/admin/users/${id}/force-logout`, {
      method: "POST",
    }),

  // ============================================
  // Admin: API Key Management
  // ============================================

  // List all API keys (admin only)
  listAdminAPIKeys: (params?: { limit?: number; offset?: number }) => {
    const searchParams = new URLSearchParams();
    if (params?.limit) searchParams.set('limit', params.limit.toString());
    if (params?.offset) searchParams.set('offset', params.offset.toString());
    const query = searchParams.toString();
    return fetchJson<import("./types").APIKeyListResponse>(
      `${API_BASE}/admin/api-keys${query ? `?${query}` : ''}`
    );
  },

  // Create a new API key (admin only - can create admin or user role keys)
  createAdminAPIKey: (data: import("./types").CreateAPIKeyRequest) =>
    fetchJson<import("./types").APIKey>(`${API_BASE}/admin/api-keys`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  // Get an API key by ID (admin only)
  getAdminAPIKey: (id: string) =>
    fetchJson<import("./types").APIKey>(`${API_BASE}/admin/api-keys/${id}`),

  // Revoke an API key (admin only)
  revokeAdminAPIKey: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/admin/api-keys/${id}`, {
      method: "DELETE",
    }),

  // ============================================
  // User Self-Service: API Key Management
  // ============================================

  // List current user's API keys
  listMyAPIKeys: () =>
    fetchJson<import("./types").APIKeyListResponse>(`${API_BASE}/api-keys`),

  // Create an API key for current user (non-admins can only create 'user' role)
  createMyAPIKey: (data: import("./types").CreateAPIKeyRequest) =>
    fetchJson<import("./types").APIKey>(`${API_BASE}/api-keys`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  // Get one of current user's API keys
  getMyAPIKey: (id: string) =>
    fetchJson<import("./types").APIKey>(`${API_BASE}/api-keys/${id}`),

  // Revoke one of current user's API keys
  revokeMyAPIKey: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/api-keys/${id}`, {
      method: "DELETE",
    }),

  // ============================================
  // Admin: Field Mappings
  // ============================================

  listAdminFieldMappings: (objectName?: string) => {
    const params = objectName ? `?object=${objectName}` : "";
    return fetchJson<import("./types").AdminFieldMapping[]>(`${API_BASE}/admin/field-mappings${params}`);
  },

  createAdminFieldMapping: (data: import("./types").CreateFieldMappingRequest) =>
    fetchJson<import("./types").AdminFieldMapping>(`${API_BASE}/admin/field-mappings`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  updateAdminFieldMapping: (id: string, data: import("./types").UpdateFieldMappingRequest) =>
    fetchJson<import("./types").AdminFieldMapping>(`${API_BASE}/admin/field-mappings/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  deleteAdminFieldMapping: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/admin/field-mappings/${id}`, {
      method: "DELETE",
    }),

  discoverSalesforceFields: (objectName: string) =>
    fetchJson<import("./types").SalesforceField[]>(`${API_BASE}/admin/sf-available-fields?object=${objectName}`),

  // ============================================
  // Opportunities
  // ============================================

  // Get line items for an opportunity
  getOpportunityLineItems: (opportunityId: string) =>
    fetchJson<OpportunityLineItem[]>(`${API_BASE}/opportunities/${opportunityId}/line-items`),

  // Sentiment Analysis
  getSentimentTrends: (companyId: string, params?: {
    window?: number,
    granularity?: 'day' | 'week' | 'month',
    source_types?: string[],
    include_drivers?: boolean,
    drivers_limit?: number,
    contact_email?: string,
    severity_labels?: string[],
    affect_labels?: string[]
  }) => {
    const urlParams = new URLSearchParams();
    if (params?.window) urlParams.append("window", params.window.toString());
    if (params?.granularity) urlParams.append("granularity", params.granularity);
    if (params?.source_types) urlParams.append("source_types", params.source_types.join(","));
    if (params?.include_drivers !== undefined) urlParams.append("include_drivers", params.include_drivers.toString());
    if (params?.drivers_limit) urlParams.append("drivers_limit", params.drivers_limit.toString());
    if (params?.contact_email) urlParams.append("contact_email", params.contact_email);
    if (params?.severity_labels?.length) urlParams.append("severity_labels", params.severity_labels.join(","));
    if (params?.affect_labels?.length) urlParams.append("affect_labels", params.affect_labels.join(","));

    const query = urlParams.toString();
    return fetchJson<import("./types").SentimentTrendResponse>(
      `${API_BASE}/companies/${companyId}/sentiment-trends${query ? `?${query}` : ""}`
    );
  },
  
  // Get a single activity by ID
  getActivityById: (companyId: string, activityId: string) =>
    fetchJson<import("./types").Activity>(`${API_BASE}/companies/${companyId}/activities/${activityId}`),

  // Get a Gong call by its external Gong call ID
  getGongCallByGongId: (gongId: string) =>
    fetchJson<import("./types").GongCallLookup>(`${API_BASE}/gong-calls/by-gong-id/${gongId}`),

  // ============================================
  // Interactions
  // ============================================

  // Set or unset an interaction as pinned
  setInteractionPinned: (interactionId: string, isPinned: boolean) =>
    fetchJson<{ id: string; isPinned: boolean }>(`${API_BASE}/interactions/${interactionId}/pinned`, {
      method: "PATCH",
      body: JSON.stringify({ isPinned }),
    }),

  // ============================================
  // Sentiment Reporting APIs
  // ============================================

  getPortfolioSentiment: (params: {
    window?: number
    source_types?: string[]
    segment_type?: string
    risk_category?: string
    segment?: string
    include_zendesk?: boolean
  }) => {
    const searchParams = new URLSearchParams()
    if (params.window) searchParams.append("window", params.window.toString())
    if (params.source_types?.length)
      searchParams.append("source_types", params.source_types.join(","))
    if (params.segment_type)
      searchParams.append("segment_type", params.segment_type)
    if (params.risk_category)
      searchParams.append("risk_category", params.risk_category)
    if (params.segment)
      searchParams.append("segment", params.segment)
    if (params.include_zendesk)
      searchParams.append("include_zendesk", "true")

    return fetchJson<PortfolioSentimentResponse>(
      `${API_BASE}/sentiment/portfolio?${searchParams.toString()}`
    )
  },

  getPortfolioNegativeInteractions: (params?: {
    interval?: string
    source_types?: string[]
    limit?: number
  }) => {
    const searchParams = new URLSearchParams()
    if (params?.interval)
      searchParams.append("interval", params.interval)
    if (params?.source_types?.length)
      searchParams.append("source_types", params.source_types.join(","))
    if (params?.limit)
      searchParams.append("limit", params.limit.toString())

    return fetchJson<NegativeInteractionsResponse>(
      `${API_BASE}/sentiment/portfolio/negative-interactions?${searchParams.toString()}`
    )
  },

  getPortfolioChurnRiskInteractions: (params?: {
    interval?: string
    source_types?: string[]
    limit?: number
    min_score?: number
  }) => {
    const searchParams = new URLSearchParams()
    if (params?.interval)
      searchParams.append("interval", params.interval)
    if (params?.source_types?.length)
      searchParams.append("source_types", params.source_types.join(","))
    if (params?.limit)
      searchParams.append("limit", params.limit.toString())
    if (params?.min_score !== undefined)
      searchParams.append("min_score", params.min_score.toString())

    return fetchJson<ChurnRiskInteractionsResponse>(
      `${API_BASE}/sentiment/portfolio/churn-risk-interactions?${searchParams.toString()}`
    )
  },

  setChurnFalsePositive: (interactionId: string, isFalsePositive: boolean) => {
    return fetchJson<{ success: boolean }>(
      `${API_BASE}/interactions/${interactionId}/churn-false-positive`,
      {
        method: "PATCH",
        body: JSON.stringify({ is_false_positive: isFalsePositive }),
      }
    )
  },

  setSentimentFalsePositive: (interactionId: string, isFalsePositive: boolean) => {
    return fetchJson<{ success: boolean }>(
      `${API_BASE}/interactions/${interactionId}/sentiment-false-positive`,
      {
        method: "PATCH",
        body: JSON.stringify({ is_false_positive: isFalsePositive }),
      }
    )
  },

  // ============================================
  // Digest (homepage)
  // ============================================

  getDigest: (params?: {
    interval?: string
    minChurnScore?: number
    viewId?: string
  }) => {
    const searchParams = new URLSearchParams()
    if (params?.interval) searchParams.set("interval", params.interval)
    if (params?.minChurnScore !== undefined)
      searchParams.set("min_churn_score", params.minChurnScore.toString())
    if (params?.viewId) searchParams.set("viewId", params.viewId)
    const query = searchParams.toString()
    return fetchJson<DigestResponse>(
      `${API_BASE}/digest${query ? `?${query}` : ""}`
    )
  },

  ackSignal: (signalType: DigestSignalType, signalId: string) => {
    return fetchJson<{ success: boolean }>(`${API_BASE}/digest/ack`, {
      method: "POST",
      body: JSON.stringify({ signalType, signalId }),
    })
  },

  unackSignal: (signalType: DigestSignalType, signalId: string) => {
    return fetchJson<{ success: boolean }>(`${API_BASE}/digest/ack`, {
      method: "DELETE",
      body: JSON.stringify({ signalType, signalId }),
    })
  },

  // Mark a signal "not applicable". The backend routes by type: churn ->
  // churn false-positive, escalation -> false_positive verdict, support_ticket
  // -> permanent dismissal. Undo for a dismissed ticket uses unackSignal.
  dismissSignal: (signalType: DigestSignalType, signalId: string) => {
    return fetchJson<{ success: boolean }>(`${API_BASE}/digest/dismiss`, {
      method: "POST",
      body: JSON.stringify({ signalType, signalId }),
    })
  },

  getSentimentAccounts: (params: {
    window?: number
    source_types?: string[]
    segment?: string
    granularity?: string
    sort_by?: string
    sort_dir?: string
    page?: number
    page_size?: number
    risk_category?: string
  }) => {
    const searchParams = new URLSearchParams()
    if (params.window) searchParams.append("window", params.window.toString())
    if (params.source_types?.length)
      searchParams.append("source_types", params.source_types.join(","))
    if (params.segment) searchParams.append("segment", params.segment)
    if (params.granularity) searchParams.append("granularity", params.granularity)
    if (params.sort_by) searchParams.append("sort_by", params.sort_by)
    if (params.sort_dir) searchParams.append("sort_dir", params.sort_dir)
    if (params.page) searchParams.append("page", params.page.toString())
    if (params.page_size)
      searchParams.append("page_size", params.page_size.toString())
    if (params.risk_category)
      searchParams.append("risk_category", params.risk_category)

    return fetchJson<AccountsSentimentResponse>(
      `${API_BASE}/sentiment/accounts?${searchParams.toString()}`
    )
  },

  getAccountNegativeInteractions: (
    accountId: string,
    params: {
      window?: number
      limit?: number
    } = {}
  ) => {
    const searchParams = new URLSearchParams()
    if (params.window) searchParams.append("window", params.window.toString())
    if (params.limit) searchParams.append("limit", params.limit.toString())

    return fetchJson<NegativeInteractionsResponse>(
      `${API_BASE}/sentiment/accounts/${accountId}/negative-interactions?${searchParams.toString()}`
    )
  },

  // ============================================
  // Documentation
  // ============================================

  getDocsNav: () =>
    fetchJson<import("./types").DocsNavResponse>(`${API_BASE}/docs/nav`),

  searchDocs: (query: string) => {
    const params = new URLSearchParams({ q: query });
    return fetchJson<import("./types").DocsSearchResponse>(
      `${API_BASE}/docs/search?${params}`
    );
  },

  // ============================================
  // Renewals Tracking
  // ============================================

  listRenewals: (params?: import("./types").RenewalsFilterParams) => {
    const searchParams = new URLSearchParams();
    if (params?.limit) searchParams.append("limit", params.limit.toString());
    if (params?.offset) searchParams.append("offset", params.offset.toString());
    if (params?.csm_owner) searchParams.append("csm_owner", params.csm_owner);
    if (params?.health_score_min !== undefined)
      searchParams.append("health_score_min", params.health_score_min.toString());
    if (params?.health_score_max !== undefined)
      searchParams.append("health_score_max", params.health_score_max.toString());
    if (params?.date_from) searchParams.append("date_from", params.date_from);
    if (params?.date_to) searchParams.append("date_to", params.date_to);
    if (params?.search) searchParams.append("search", params.search);

    const query = searchParams.toString();
    return fetchJson<import("./types").RenewalListResponse>(
      `${API_BASE}/renewals${query ? `?${query}` : ""}`
    );
  },

  getRenewalsFilterOptions: () =>
    fetchJson<import("./types").RenewalsFilterOptionsResponse>(
      `${API_BASE}/renewals/filter-options`
    ),

  // ============================================
  // Slack Webhooks
  // ============================================

  listSlackWebhooks: () =>
    fetchJson<import("./types").SlackWebhook[]>(`${API_BASE}/slack-webhooks`),

  getSlackWebhook: (id: string) =>
    fetchJson<import("./types").SlackWebhook>(`${API_BASE}/slack-webhooks/${id}`),

  createSlackWebhook: (data: import("./types").CreateSlackWebhookRequest) =>
    fetchJson<import("./types").SlackWebhook>(`${API_BASE}/slack-webhooks`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  updateSlackWebhook: (id: string, data: import("./types").UpdateSlackWebhookRequest) =>
    fetchJson<import("./types").SlackWebhook>(`${API_BASE}/slack-webhooks/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  deleteSlackWebhook: async (id: string, force = false) => {
    const url = force
      ? `${API_BASE}/slack-webhooks/${id}?force=true`
      : `${API_BASE}/slack-webhooks/${id}`;
    const response = await fetch(url, {
      method: "DELETE",
      credentials: "include",
    });
    if (!response.ok) {
      const data = await response.json();
      throw new Error(data.error || `HTTP ${response.status}`);
    }
    // 204 No Content has no body, 200 OK returns affected triggers info
    if (response.status === 204) {
      return { deleted: true };
    }
    return response.json();
  },

  getSlackWebhookUsage: (id: string) =>
    fetchJson<{ triggers: { id: string; name: string }[]; count: number }>(
      `${API_BASE}/slack-webhooks/${id}/usage`
    ),

  testSlackWebhook: (id: string) =>
    fetchJson<{ success: boolean; message: string }>(`${API_BASE}/slack-webhooks/${id}/test`, {
      method: "POST",
    }),

  // ============================================
  // Event Triggers
  // ============================================

  listTriggers: async (params?: { status?: string; entityType?: string; limit?: number; offset?: number }) => {
    const searchParams = new URLSearchParams();
    if (params?.status) searchParams.append("status", params.status);
    if (params?.entityType) searchParams.append("entityType", params.entityType);
    if (params?.limit) searchParams.append("limit", params.limit.toString());
    if (params?.offset) searchParams.append("offset", params.offset.toString());
    const query = searchParams.toString();
    const response = await fetchJson<{ triggers: import("./types").Trigger[]; total: number; hasMore: boolean }>(`${API_BASE}/triggers${query ? `?${query}` : ""}`);
    return response.triggers;
  },

  getTrigger: (id: string) =>
    fetchJson<import("./types").Trigger>(`${API_BASE}/triggers/${id}`),

  createTrigger: (data: import("./types").CreateTriggerRequest) =>
    fetchJson<import("./types").Trigger>(`${API_BASE}/triggers`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  updateTrigger: (id: string, data: import("./types").UpdateTriggerRequest) =>
    fetchJson<import("./types").Trigger>(`${API_BASE}/triggers/${id}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  deleteTrigger: (id: string) =>
    fetchJson<{ message: string }>(`${API_BASE}/triggers/${id}`, {
      method: "DELETE",
    }),

  enableTrigger: (id: string) =>
    fetchJson<import("./types").Trigger>(`${API_BASE}/triggers/${id}/enable`, {
      method: "POST",
    }),

  disableTrigger: (id: string) =>
    fetchJson<import("./types").Trigger>(`${API_BASE}/triggers/${id}/disable`, {
      method: "POST",
    }),

  testTrigger: (id: string, data: import("./types").TestTriggerRequest) =>
    fetchJson<import("./types").TestTriggerResult>(`${API_BASE}/triggers/${id}/test`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  listTriggerExecutions: (triggerId: string, limit = 50, offset = 0) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    });
    return fetchJson<import("./types").TriggerExecutionListResponse>(
      `${API_BASE}/triggers/${triggerId}/executions?${params}`
    );
  },

  listAllExecutions: (limit = 50, offset = 0) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    });
    return fetchJson<import("./types").TriggerExecutionListResponse>(
      `${API_BASE}/triggers/executions?${params}`
    );
  },

  analyzeTriggerLoop: (triggerId?: string) => {
    void triggerId;
    return fetchJson<import("./types").LoopAnalysisResult>(`${API_BASE}/triggers/analyze-loop`, {
      method: "POST",
    });
  },

  // ============================================
  // Bulk Email
  // ============================================

  createBulkEmailCampaign: (data: CreateBulkEmailCampaignRequest) =>
    fetchJson<BulkEmailCampaignDetail>(`${API_BASE}/bulk-email/campaigns`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  listBulkEmailCampaigns: (limit = 25, offset = 0) =>
    fetchJson<BulkEmailCampaign[]>(`${API_BASE}/bulk-email/campaigns?limit=${limit}&offset=${offset}`),

  getBulkEmailCampaign: (id: string) =>
    fetchJson<BulkEmailCampaignDetail>(`${API_BASE}/bulk-email/campaigns/${id}`),

  retryBulkEmailCampaign: (id: string) =>
    fetchJson<BulkEmailCampaignDetail>(`${API_BASE}/bulk-email/campaigns/${id}/retry`, {
      method: "POST",
    }),

  listBulkEmailBounces: (limit = 25, offset = 0) =>
    fetchJson<BulkEmailBounce[]>(`${API_BASE}/bulk-email/bounces?limit=${limit}&offset=${offset}`),

  dismissBulkEmailBounce: (id: string) =>
    fetchJson<void>(`${API_BASE}/bulk-email/bounces/${id}/dismiss`, {
      method: "POST",
    }),

  getBulkEmailSettings: () =>
    fetchJson<BulkEmailSettings>(`${API_BASE}/bulk-email/settings`),

  getBulkEmailQuota: () =>
    fetchJson<BulkEmailQuota>(`${API_BASE}/bulk-email/quota`),

  updateBulkEmailSettings: (data: { dailySendLimit: number }) =>
    fetchJson<BulkEmailSettings>(`${API_BASE}/bulk-email/settings`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  // User service accounts (list accessible service accounts for sending)
  listMyServiceAccounts: () =>
    fetchJson<EmailServiceAccount[]>(`${API_BASE}/bulk-email/service-accounts`),

  // Admin service account management
  getServiceAccountAuthUrl: () =>
    fetchJson<{ auth_url: string }>(`${API_BASE}/admin/service-accounts/auth-url`),

  connectServiceAccount: (code: string) =>
    fetchJson<EmailServiceAccount>(`${API_BASE}/admin/service-accounts/connect`, {
      method: "POST",
      body: JSON.stringify({ code }),
    }),

  listServiceAccounts: () =>
    fetchJson<EmailServiceAccount[]>(`${API_BASE}/admin/service-accounts`),

  getServiceAccount: (id: string) =>
    fetchJson<EmailServiceAccountDetail>(`${API_BASE}/admin/service-accounts/${id}`),

  updateServiceAccount: (id: string, data: { isActive?: boolean }) =>
    fetchJson<EmailServiceAccount>(`${API_BASE}/admin/service-accounts/${id}`, {
      method: "PATCH",
      body: JSON.stringify(data),
    }),

  deleteServiceAccount: (id: string) =>
    fetchJson<void>(`${API_BASE}/admin/service-accounts/${id}`, {
      method: "DELETE",
    }),

  grantServiceAccountAccess: (serviceAccountId: string, userIds: string[]) =>
    fetchJson<void>(`${API_BASE}/admin/service-accounts/${serviceAccountId}/users`, {
      method: "POST",
      body: JSON.stringify({ userIds }),
    }),

  revokeServiceAccountAccess: (serviceAccountId: string, userId: string) =>
    fetchJson<void>(`${API_BASE}/admin/service-accounts/${serviceAccountId}/users/${userId}`, {
      method: "DELETE",
    }),

  listServiceAccountUsers: (serviceAccountId: string) =>
    fetchJson<ServiceAccountUser[]>(`${API_BASE}/admin/service-accounts/${serviceAccountId}/users`),

  // Investigations
  listInvestigations: (companyId: string, limit = 25, offset = 0) =>
    fetchJson<Investigation[]>(`${API_BASE}/companies/${companyId}/investigations?limit=${limit}&offset=${offset}`),

  getInvestigation: (id: string) =>
    fetchJson<{ investigation: Investigation; logs: InvestigationLog[] }>(`${API_BASE}/investigations/${id}`),

  // ============================================
  // Environments
  // ============================================

  getCompanyEnvironments: (companyId: string) =>
    fetchJson<AccountEnvironment[]>(`${API_BASE}/companies/${companyId}/environments`),

  createEnvironment: (companyId: string, data: CreateEnvironmentRequest) =>
    fetchJson<AccountEnvironment>(`${API_BASE}/companies/${companyId}/environments`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  updateEnvironment: (envId: string, data: UpdateEnvironmentRequest) =>
    fetchJson<AccountEnvironment>(`${API_BASE}/environments/${envId}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  deleteEnvironment: (envId: string) =>
    fetchJson<void>(`${API_BASE}/environments/${envId}`, { method: "DELETE" }),

  createProduct: (envId: string, data: CreateProductRequest) =>
    fetchJson<EnvironmentProduct>(`${API_BASE}/environments/${envId}/products`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  updateProduct: (productId: string, data: UpdateProductRequest) =>
    fetchJson<EnvironmentProduct>(`${API_BASE}/environment-products/${productId}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  deleteProduct: (productId: string) =>
    fetchJson<void>(`${API_BASE}/environment-products/${productId}`, { method: "DELETE" }),

  createCluster: (envId: string, data: CreateClusterRequest) =>
    fetchJson<EnvironmentCluster>(`${API_BASE}/environments/${envId}/clusters`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  updateCluster: (clusterId: string, data: Record<string, unknown>) =>
    fetchJson<EnvironmentCluster>(`${API_BASE}/environment-clusters/${clusterId}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  deleteCluster: (clusterId: string) =>
    fetchJson<void>(`${API_BASE}/environment-clusters/${clusterId}`, { method: "DELETE" }),

  // ============================================
  // Teams
  // ============================================

  getCompanyTeams: (companyId: string) =>
    fetchJson<AccountTeam[]>(`${API_BASE}/companies/${companyId}/teams`),

  createTeam: (companyId: string, data: CreateTeamRequest) =>
    fetchJson<AccountTeam>(`${API_BASE}/companies/${companyId}/teams`, {
      method: "POST",
      body: JSON.stringify(data),
    }),

  updateTeam: (teamId: string, data: UpdateTeamRequest) =>
    fetchJson<AccountTeam>(`${API_BASE}/teams/${teamId}`, {
      method: "PUT",
      body: JSON.stringify(data),
    }),

  deleteTeam: (teamId: string) =>
    fetchJson<void>(`${API_BASE}/teams/${teamId}`, { method: "DELETE" }),

  addTeamMember: (teamId: string, contactId: string, role?: string) =>
    fetchJson<void>(`${API_BASE}/teams/${teamId}/members`, {
      method: "POST",
      body: JSON.stringify({ contactId, role }),
    }),

  updateTeamMember: (teamId: string, contactId: string, role?: string | null) =>
    fetchJson<void>(`${API_BASE}/teams/${teamId}/members/${contactId}`, {
      method: "PATCH",
      body: JSON.stringify({ role }),
    }),

  removeTeamMember: (teamId: string, contactId: string) =>
    fetchJson<void>(`${API_BASE}/teams/${teamId}/members/${contactId}`, { method: "DELETE" }),

  linkTeamEnvironment: (teamId: string, environmentId: string, relationship: string) =>
    fetchJson<void>(`${API_BASE}/teams/${teamId}/environments`, {
      method: "POST",
      body: JSON.stringify({ environmentId, relationship }),
    }),

  unlinkTeamEnvironment: (teamId: string, envId: string) =>
    fetchJson<void>(`${API_BASE}/teams/${teamId}/environments/${envId}`, { method: "DELETE" }),

  // ============================================
  // Suggestions
  // ============================================

  getCompanySuggestions: (companyId: string, type?: string) => {
    const params = type ? `?type=${type}` : "";
    return fetchJson<EnvironmentSuggestion[]>(`${API_BASE}/companies/${companyId}/suggestions${params}`);
  },

  getCompanySuggestionCount: (companyId: string) =>
    fetchJson<{ count: number }>(`${API_BASE}/companies/${companyId}/suggestions/count`),

  approveSuggestion: (suggestionId: string) =>
    fetchJson<EnvironmentSuggestion>(`${API_BASE}/suggestions/${suggestionId}/approve`, {
      method: "PUT",
    }),

  dismissSuggestion: (suggestionId: string, reason?: string) =>
    fetchJson<EnvironmentSuggestion>(`${API_BASE}/suggestions/${suggestionId}/dismiss`, {
      method: "PUT",
      body: JSON.stringify({ reason }),
    }),

  // ============================================
  // Architecture Doc Versions
  // ============================================

  listArchitectureDocVersions: (companyId: string) =>
    fetchJson<VersionSummary[]>(`${API_BASE}/companies/${companyId}/architecture-doc/versions`),

  getArchitectureDocVersion: (companyId: string, version: number) =>
    fetchJson<ArchitectureDocVersionDetail>(
      `${API_BASE}/companies/${companyId}/architecture-doc/versions/${version}`
    ),

  revertArchitectureDocVersion: (companyId: string, version: number) =>
    fetchJson<VersionSummary>(
      `${API_BASE}/companies/${companyId}/architecture-doc/versions/${version}/revert`,
      { method: "POST" }
    ),

  // ============================================
  // Environment Versions
  // ============================================

  listEnvironmentVersions: (environmentId: string) =>
    fetchJson<VersionSummary[]>(`${API_BASE}/environments/${environmentId}/versions`),

  getEnvironmentVersion: (environmentId: string, version: number) =>
    fetchJson<EnvironmentVersionDetail>(
      `${API_BASE}/environments/${environmentId}/versions/${version}`
    ),

  revertEnvironmentVersion: (environmentId: string, version: number) =>
    fetchJson<VersionSummary>(
      `${API_BASE}/environments/${environmentId}/versions/${version}/revert`,
      { method: "POST" }
    ),
};

// ============================================
// Insights Streaming (SSE)
// ============================================

export interface StreamInsightsCallbacks {
  onStatus: (status: import("./types").InsightsStatusEvent) => void
  onAccounts: (accounts: import("./types").InsightsAccount[]) => void
  onResponse: (content: string, warning?: string) => void
  onError: (error: string, code?: string) => void
  onComplete: () => void
  onSession?: (contextId: string) => void
}

/**
 * Stream insights query results via SSE.
 *
 * @param request - The query request containing the user's question
 * @param callbacks - Callback functions for handling stream events
 * @returns A cleanup function to abort the stream
 */
export function streamInsights(
  request: import("./types").InsightsStreamRequest,
  callbacks: StreamInsightsCallbacks
): () => void {
  const controller = new AbortController()

  // Use fetch with ReadableStream for POST SSE
  const fetchStream = async () => {
    try {
      const response = await fetch(`${API_BASE}/ai/insights/stream`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "text/event-stream",
        },
        body: JSON.stringify(request),
        credentials: "include",
        signal: controller.signal,
      })

      if (!response.ok) {
        const errorText = await response.text()
        let errorMessage = `HTTP ${response.status}`
        let errorCode: import("./types").InsightsErrorCode | undefined

        // Map HTTP status codes to error codes (Story 4.3)
        if (response.status >= 500) {
          errorCode = "AI_ERROR"
          errorMessage = "AI service is temporarily unavailable. Please try again."
        } else if (response.status === 408) {
          errorCode = "TIMEOUT"
          errorMessage = "Request timed out. Please try again."
        } else if (response.status === 0 || response.status === 502 || response.status === 503 || response.status === 504) {
          errorCode = "NETWORK_ERROR"
          errorMessage = "Connection failed. Please check your network."
        }

        try {
          const errorJson = JSON.parse(errorText) as { error?: string; message?: string; code?: string }
          errorMessage = errorJson.error || errorJson.message || errorMessage
          // Prefer server-provided error code
          if (errorJson.code) {
            errorCode = errorJson.code as import("./types").InsightsErrorCode
          }
        } catch {
          // Use status text if JSON parsing fails
        }

        callbacks.onError(errorMessage, errorCode)
        return
      }

      if (!response.body) {
        callbacks.onError("No response body")
        return
      }

      const reader = response.body.getReader()
      const decoder = new TextDecoder()
      let buffer = ""
      let hasReceivedData = false  // Track if we received any meaningful data
      let receivedDoneEvent = false  // Track if we received the [DONE] marker

      while (true) {
        const { done, value } = await reader.read()

        if (done) {
          // Stream closed - check if it was expected (AC#6)
          if (receivedDoneEvent) {
            // Normal completion - [DONE] was received
            callbacks.onComplete()
          } else if (!hasReceivedData) {
            // Stream closed without any data - likely a connection issue
            callbacks.onError(
              "Connection closed unexpectedly. Please try again.",
              "NETWORK_ERROR"
            )
          } else {
            // Stream closed mid-response - treat as complete with partial data
            callbacks.onComplete()
          }
          break
        }

        buffer += decoder.decode(value, { stream: true })

        // Process complete SSE events from buffer
        const lines = buffer.split("\n")
        buffer = lines.pop() || "" // Keep incomplete line in buffer

        for (const line of lines) {
          if (line.startsWith("data: ")) {
            const data = line.slice(6)
            if (data === "[DONE]") {
              receivedDoneEvent = true
              callbacks.onComplete()
              return
            }

            hasReceivedData = true

            try {
              const event = JSON.parse(data) as import("./types").InsightsStreamEvent

              switch (event.type) {
                case "status":
                  callbacks.onStatus(event)
                  break
                case "accounts": {
                  // Backend sends accounts as JSON string in content field
                  // Parse it to get the actual accounts array
                  let accounts: import("./types").InsightsAccount[] = []
                  if (event.accounts) {
                    accounts = event.accounts
                  } else if (event.content) {
                    try {
                      const parsed = JSON.parse(event.content)
                      accounts = Array.isArray(parsed) ? parsed : (parsed.accounts || [])
                    } catch {
                      console.error("Failed to parse accounts from content")
                    }
                  }
                  callbacks.onAccounts(accounts)
                  break
                }
                case "response":
                  callbacks.onResponse(event.content, event.warning)
                  break
                case "session":
                  if (event.context_id && callbacks.onSession) {
                    callbacks.onSession(event.context_id)
                  }
                  break
                case "error": {
                  // Handle structured error payloads from SendStructuredError
                  // The backend sends JSON in the content field: {"message": "...", "code": "..."}
                  let errorMessage = event.error
                  let errorCode = event.code

                  // Try to parse content as structured error if error field is empty
                  if (!errorMessage && event.content) {
                    try {
                      const structured = JSON.parse(event.content) as { message?: string; code?: string }
                      errorMessage = structured.message || event.content
                      errorCode = (structured.code as import("./types").InsightsErrorCode) || errorCode
                    } catch {
                      // Not JSON, use content as error message
                      errorMessage = event.content
                    }
                  }

                  callbacks.onError(errorMessage || "An unexpected error occurred", errorCode)
                  break
                }
              }
            } catch (parseError) {
              console.error("Failed to parse SSE event:", parseError, data)
            }
          }
        }
      }
    } catch (error) {
      if (error instanceof Error && error.name === "AbortError") {
        // Stream was intentionally aborted, don't call error callback
        return
      }

      // Detect network errors (Story 4.3 AC#5)
      const isNetworkError =
        error instanceof TypeError ||
        (error instanceof Error &&
          (error.message.includes("network") ||
            error.message.includes("fetch") ||
            error.message.includes("Failed to fetch") ||
            error.message.includes("NetworkError") ||
            error.message.includes("Connection refused")))

      if (isNetworkError) {
        callbacks.onError(
          "Connection lost. Please check your network and try again.",
          "NETWORK_ERROR"
        )
      } else {
        callbacks.onError(
          error instanceof Error ? error.message : "Stream connection failed",
          "AI_ERROR"
        )
      }
    }
  }

  fetchStream()

  // Return cleanup function
  return () => {
    controller.abort()
  }
}
