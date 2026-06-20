import { useMemo, useState } from "react";
import { useParams, useSearchParams, Link } from "react-router-dom";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import { useAuth } from "@/context/AuthContext";
import { Building2, Loader2, ArrowLeft, Activity, BarChart3, Users, ExternalLink, FileText, Layers, Map as MapIcon, Sparkles, Tag, Target, ClipboardList, BookOpen, LayoutDashboard, FileSearch, ArrowUpRight, ChevronRight, Search, SlidersHorizontal, Calendar, Clock, AlertTriangle } from "lucide-react";
import { TabsContent } from "@/components/ui/tabs";
import { Button } from "@/components/ui/button";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Account360PageSidebar, Account360SidebarFilterSelect } from "@/components/account360/Account360PageSidebar";
import { Account360Shell } from "@/components/account360/Account360Shell";
import { Account360Tabs } from "@/components/account360/Account360Tabs";
import { IntelligenceFeed, type SignalRow } from "@/components/account360/IntelligenceFeed";
import { sendMessageStream } from "@/services/aiChatService";
import type { Company } from "@/api/types";

/**
 * Account360 Account dashboard — Meridian UX (Phase 3 + Phase 4).
 * Route: /account360/accounts/:id/:tab?
 * - Overview: Hivemind (profile, signals) + Customer360 (activity, contacts).
 * - Phase 4: Company & Tech, Influence Map, Plan on a Page, Opportunity & Sentiment.
 */
const PLAN_PROMPT_GTM =
  "Generate a one-page account plan using full GTM context (content engagement, browsing, competitive). Include: current status, key contacts, opportunities, risks, and recommended next steps. Use clear section headers and concise bullets.";
const PLAN_PROMPT_OPS =
  "Generate a one-page account plan for this company. Include: current status, key contacts, opportunities, risks, and recommended next steps. Use clear section headers and concise bullets.";

/** Build message for full GTM ask: prepend @accountname (lowercased) so hivemind resolveAccountsFromFilterSpec can match. */
function buildFullGtmMessage(accountName: string): string {
  const raw = accountName?.trim() || "this account";
  const safeName = raw.toLowerCase().replace(/\s+/g, "-");
  return `@${safeName} — ${PLAN_PROMPT_GTM}`;
}

function toAtFilterSlug(value: string): string {
  return value
    .trim()
    .toLowerCase()
    .replace(/^@+/, "")
    .replace(/\s+/g, "-")
    .replace(/[^a-z0-9-_]/g, "");
}

function parseAtFilters(value: string): string[] {
  const tokens = value
    .split(/[\s,]+/g)
    .map((t) => t.trim())
    .filter(Boolean);
  const normalized = tokens
    .map((t) => toAtFilterSlug(t))
    .filter(Boolean)
    .map((t) => `@${t}`);
  return Array.from(new Set(normalized));
}

function toRecord(value: unknown): Record<string, unknown> {
  return typeof value === "object" && value != null ? (value as Record<string, unknown>) : {};
}

function getStringValue(source: Record<string, unknown>, keys: string[]): string {
  for (const key of keys) {
    const raw = source[key];
    if (typeof raw === "string" && raw.trim()) return raw.trim();
  }
  return "";
}

function getNumberValue(source: Record<string, unknown>, keys: string[]): number | null {
  for (const key of keys) {
    const raw = source[key];
    const num = typeof raw === "number" ? raw : typeof raw === "string" ? Number(raw.replace(/[$,%\s,]/g, "")) : Number.NaN;
    if (Number.isFinite(num)) return num;
  }
  return null;
}

function getArrayValue(source: Record<string, unknown>, keys: string[]): unknown[] {
  for (const key of keys) {
    const raw = source[key];
    if (Array.isArray(raw)) return raw;
  }
  return [];
}

type TerritoryAccountRecord = {
  id: string;
  name?: string;
  account_id?: string;
  fire_score?: number | null;
  [key: string]: unknown;
};

type FireGroup = "Hot" | "Warm" | "Cool" | "Cold";

function getFireScore(rec: TerritoryAccountRecord): number | null {
  const raw =
    rec.fire_score ??
    (rec as { fire_score__c?: number }).fire_score__c ??
    (rec as { fire?: number }).fire ??
    (rec as { FIRE?: number }).FIRE ??
    (rec as { AccountFIREScore?: number }).AccountFIREScore ??
    (rec as { account_fire_score?: number }).account_fire_score ??
    null;
  const num = Number(raw);
  if (!Number.isFinite(num)) return null;
  if (num >= 0 && num <= 1) return Math.round(num * 100);
  if (num > 1 && num <= 100) return Math.round(num);
  return Math.round(num);
}

function getFireGroup(rec: TerritoryAccountRecord): FireGroup {
  const labelRaw = (rec as { icp_fire_label?: string }).icp_fire_label ?? "";
  const label = labelRaw.toLowerCase();
  if (label.includes("hot")) return "Hot";
  if (label.includes("warm")) return "Warm";
  if (label.includes("cool")) return "Cool";
  if (label.includes("cold")) return "Cold";
  const score = getFireScore(rec) ?? 0;
  if (score >= 75) return "Hot";
  if (score >= 60) return "Warm";
  if (score >= 40) return "Cool";
  return "Cold";
}

function fireGroupColor(group: FireGroup): string {
  if (group === "Hot") return "text-red-600 dark:text-red-400";
  if (group === "Warm") return "text-amber-600 dark:text-amber-400";
  if (group === "Cool") return "text-blue-600 dark:text-blue-400";
  return "text-slate-500 dark:text-slate-400";
}

/** Normalize engagement_summary from account or API result (Firestore may store string or object with engagement_summary/engagementSummary). Never render raw — React cannot render objects. */
function engagementSummaryString(value: unknown): string {
  if (value == null) return "";
  if (typeof value === "string") return value.trim();
  if (typeof value === "object" && value !== null) {
    const o = value as { engagement_summary?: string; engagementSummary?: string };
    const s = o.engagement_summary ?? o.engagementSummary ?? "";
    return typeof s === "string" ? s.trim() : "";
  }
  return "";
}

/** Get displayable engagement summary from account (snake or camel). */
function accountEngagementSummary(account: { engagement_summary?: unknown; engagementSummary?: unknown } | null | undefined): string {
  if (!account) return "";
  return engagementSummaryString(account.engagement_summary ?? account.engagementSummary);
}

function buildChatContext(company: Company) {
  return {
    accountId: company.id,
    accountName: company.name ?? "",
    currentPage: "plan" as const,
    companyContext: {
      id: company.id,
      name: company.name,
      closedWonArr: company.closedWonArr,
      productionStatus: company.productionStatus,
      lifecyclePhase: company.lifecyclePhase,
      csmOwner: company.csmOwner,
      ownerName: company.ownerName,
      ownerEmail: company.ownerEmail,
      cseOwner: company.cseOwner,
      csaOwner: company.csaOwner,
      region: company.region,
      territoryRegion: company.territoryRegion,
      productsInProduction: company.productsInProduction,
      featuresUtilized: company.featuresUtilized,
      cloudProviders: company.cloudProviders,
      businessUseCases: company.businessUseCases,
      syncCadence: company.syncCadence,
      csTop30: company.csTop30,
      accountRating: company.accountRating,
      icpFireLabel: company.icpFireLabel,
      propensityType: company.propensityType,
      churn: company.churn,
    },
  };
}

export function Account360AccountPage() {
  const { id } = useParams<{ id: string }>();
  const [searchParams] = useSearchParams();
  const { user } = useAuth();
  const asUser = searchParams.get("as_user")?.trim() || searchParams.get("account_for")?.trim() || undefined;
  const [planContent, setPlanContent] = useState("");
  const [planLoading, setPlanLoading] = useState(false);
  const [planError, setPlanError] = useState<string | null>(null);
  const [engagementSummary, setEngagementSummary] = useState<string | null>(null);
  const [engagementSummaryUpdatedAt, setEngagementSummaryUpdatedAt] = useState<string | null>(null);
  const [engagementSummaryLoading, setEngagementSummaryLoading] = useState(false);
  const [engagementSummaryError, setEngagementSummaryError] = useState<string | null>(null);
  const [suggestedThemes, setSuggestedThemes] = useState<Array<{ themeName: string; description: string }>>([]);
  const [contentStrategyLoading, setContentStrategyLoading] = useState(false);
  const [contentStrategyError, setContentStrategyError] = useState<string | null>(null);
  const [aiModalOpen, setAiModalOpen] = useState(false);
  const [contentModalOpen, setContentModalOpen] = useState(false);
  const [aiFilterInput, setAiFilterInput] = useState("");
  const [contentFilterInput, setContentFilterInput] = useState("");
  const [aiPromptInput, setAiPromptInput] = useState("");
  const [contentPromptInput, setContentPromptInput] = useState("");
  const [aiRequestLoading, setAiRequestLoading] = useState(false);
  const [contentRequestLoading, setContentRequestLoading] = useState(false);
  const [aiResult, setAiResult] = useState<string | null>(null);
  const [contentResult, setContentResult] = useState<unknown>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [excludeCustomers, setExcludeCustomers] = useState(true);
  const [qualifiedTrendFilter, setQualifiedTrendFilter] = useState<string>("all");
  const [qualifiedConditionFilter, setQualifiedConditionFilter] = useState<string>("all");
  const [engagementFilter, setEngagementFilter] = useState<string>("all");
  const [expandedFireGroups, setExpandedFireGroups] = useState<Record<FireGroup, boolean>>({
    Hot: false,
    Warm: false,
    Cool: false,
    Cold: false,
  });

  const queryClient = useQueryClient();
  const { data: account, isLoading, error } = useQuery({
    queryKey: ["account360-account", id],
    queryFn: () => api.getAccount360Account(id!),
    enabled: !!id,
  });
  const { data: signals, isLoading: signalsLoading, error: signalsError } = useQuery({
    queryKey: ["account360-signals", id],
    queryFn: () => api.getAccount360Signals(id!),
    enabled: !!id,
  });
  const { data: territoryAccountsData } = useQuery({
    queryKey: ["account360-territory-accounts-sidebar", asUser ?? user?.email ?? "", excludeCustomers],
    queryFn: () =>
      api.getAccount360Accounts(1, 1000, {
        ...(asUser ? { ownerEmail: asUser } : { unscoped: true }),
        excludeCustomers,
      }),
    retry: false,
  });
  const { data: upcomingMeetingsData, isLoading: upcomingMeetingsLoading } = useQuery({
    queryKey: ["account360-territory-upcoming-meetings-sidebar", asUser ?? user?.email ?? "", 7],
    queryFn: () => api.getAccount360TerritoryUpcomingMeetings(asUser ?? user?.email ?? undefined, 7),
    enabled: !!(asUser ?? user?.email),
    retry: false,
  });
  const { data: activityGapsData } = useQuery({
    queryKey: ["account360-territory-activity-gaps-sidebar", asUser ?? user?.email ?? ""],
    queryFn: () => api.getAccount360TerritoryActivityGaps(asUser ?? user?.email ?? undefined),
    enabled: !!(asUser ?? user?.email),
    retry: false,
  });

  // Resolve Account360 account id (SFDC) to Customer360 company for operational data (Meridian: use 360 where appropriate)
  const { data: company } = useQuery({
    queryKey: ["company-by-source", "salesforce", id],
    queryFn: async () => {
      try {
        return await api.getCompanyBySourceId("salesforce", id!);
      } catch (e: unknown) {
        if (e && typeof e === "object" && "status" in e && (e as { status: number }).status === 404) return null;
        throw e;
      }
    },
    enabled: !!id,
    retry: false,
  });
  const { data: activitiesData, isLoading: activitiesLoading } = useQuery({
    queryKey: ["company-activities", company?.id],
    queryFn: () => api.getCompanyActivities(company!.id, { limit: 20, sortBy: "updated" }),
    enabled: !!company?.id,
  });
  const { data: contactsData } = useQuery({
    queryKey: ["company-contacts", company?.id],
    queryFn: () => api.getCompanyContacts(company!.id),
    enabled: !!company?.id,
  });
  const { data: companyRenewals } = useQuery({
    queryKey: ["company-renewals", company?.id],
    queryFn: () => api.getCompanyRenewals(company!.id),
    enabled: !!company?.id,
  });
  const { data: companySentiment } = useQuery({
    queryKey: ["company-sentiment-trends", company?.id],
    queryFn: () => api.getSentimentTrends(company!.id, { window: 90 }),
    enabled: !!company?.id,
  });
  const accountMeta = useMemo(() => {
    const a = toRecord(account);
    const city = getStringValue(a, ["hq_city", "city", "account_city", "billing_city"]);
    const state = getStringValue(a, ["hq_state", "state", "account_state", "billing_state"]);
    const location = [city, state].filter(Boolean).join(", ");
    const annualRevenue = getNumberValue(a, ["annual_revenue", "revenue", "company_revenue", "fy_revenue", "revenue_usd"]);
    const employees = getNumberValue(a, ["employee_count", "employees", "num_employees", "employee_total"]);
    const fiscalYear = getStringValue(a, ["fiscal_year", "fy", "fiscalYear"]);
    return { location, annualRevenue, employees, fiscalYear };
  }, [account]);
  const opportunityOverview = useMemo(() => {
    const a = toRecord(account);
    const rawOpps = getArrayValue(a, ["opportunities", "open_opportunities", "opportunity_list", "opp_list", "pipeline_opportunities"]);
    const opps = rawOpps
      .map((entry) => toRecord(entry))
      .map((opp) => {
        const name = getStringValue(opp, ["name", "opportunity_name", "title", "subject"]) || "Opportunity";
        const stage = getStringValue(opp, ["stage", "stage_name", "opportunity_stage"]) || "Unknown";
        const nextStep = getStringValue(opp, ["next_step", "nextStep", "next_action"]);
        const closeDate = getStringValue(opp, ["close_date", "closeDate", "expected_close_date"]);
        const amount = getNumberValue(opp, ["amount", "pipeline_amount", "arr", "value", "expected_amount"]) ?? 0;
        return { name, stage, nextStep, closeDate, amount };
      })
      .filter((opp) => opp.amount > 0 || opp.name !== "Opportunity");
    const totalPipeline = opps.reduce((sum, opp) => sum + (Number.isFinite(opp.amount) ? opp.amount : 0), 0);
    const stageCounts = new Map<string, number>();
    opps.forEach((opp) => stageCounts.set(opp.stage, (stageCounts.get(opp.stage) ?? 0) + 1));
    const topStage = Array.from(stageCounts.entries()).sort((a, b) => b[1] - a[1])[0]?.[0] ?? "";
    return {
      opps,
      openCount: opps.length,
      totalPipeline,
      topStage,
      topOpp: opps.slice().sort((a, b) => b.amount - a.amount)[0] ?? null,
    };
  }, [account]);
  const overviewSnapshot = useMemo(() => {
    const renewals = companyRenewals?.renewals ?? [];
    const renewalArr = renewals.reduce((sum, r) => sum + (Number.isFinite(r.arr) ? r.arr : 0), 0);
    const signalTimeline = signals?.engagementTimeline ?? [];
    const mqlSignals = signalTimeline.filter((item) => {
      const fit = (item.fitLabel ?? "").toLowerCase();
      const intent = (item.intentLabel ?? "").toLowerCase();
      const context = (item.context ?? "").toLowerCase();
      return fit.includes("mql") || intent.includes("mql") || context.includes("mql");
    }).length;
    const needsActivitySignals = signalTimeline.filter((item) => {
      const fit = (item.fitLabel ?? "").toLowerCase();
      const intent = (item.intentLabel ?? "").toLowerCase();
      const context = (item.context ?? "").toLowerCase();
      return fit.includes("needs activity") || intent.includes("needs activity") || context.includes("needs activity");
    }).length;
    const activityCount = activitiesData?.activities?.length ?? 0;
    return {
      renewalArr,
      renewalCount: renewals.length,
      mqlSignals,
      needsActivitySignals,
      activityCount,
      dealAmount: opportunityOverview.totalPipeline > 0 ? opportunityOverview.totalPipeline : renewalArr,
      dealSourceLabel: opportunityOverview.totalPipeline > 0 ? "open pipeline" : "renewal ARR",
      openOppCount: opportunityOverview.openCount,
      topStage: opportunityOverview.topStage,
    };
  }, [companyRenewals?.renewals, signals?.engagementTimeline, activitiesData?.activities, opportunityOverview]);
  const overviewSignalRows: SignalRow[] = useMemo(() => {
    const timeline = [...(signals?.engagementTimeline ?? [])];
    const toTs = (day: string | null) => {
      if (!day) return 0;
      const ts = Date.parse(day);
      return Number.isFinite(ts) ? ts : 0;
    };
    return timeline
      .filter((item) => item.context || item.type || item.fitLabel || item.intentLabel)
      .sort((a, b) => toTs(b.day) - toTs(a.day))
      .map((item, idx) => {
        const rawContext = (item.context ?? "").trim();
        const compact = rawContext.replace(/\s+/g, " ").trim();
        const title = compact
          ? compact.split(/[.;\n]/)[0]?.trim() || compact
          : item.type || item.fitLabel || item.intentLabel || "Signal";
        const lower = `${item.fitLabel ?? ""} ${item.intentLabel ?? ""} ${compact}`.toLowerCase();
        const kind: SignalRow["kind"] = lower.includes("mql")
          ? "mql"
          : lower.includes("needs activity")
            ? "needs-activity"
            : "signal";
        return {
          id: `${item.day ?? "no-day"}-${idx}`,
          day: item.day,
          title: title.length > 140 ? `${title.slice(0, 137)}...` : title,
          context: compact,
          fitLabel: item.fitLabel ?? "",
          intentLabel: item.intentLabel ?? "",
          kind,
        };
      });
  }, [signals?.engagementTimeline]);
  const territoryRecords = useMemo(() => (territoryAccountsData?.records ?? []) as TerritoryAccountRecord[], [territoryAccountsData?.records]);
  const filteredTerritoryRecords = useMemo(() => {
    const q = query.trim().toLowerCase();
    return territoryRecords.filter((r) => {
      const name = (r.name ?? "").toLowerCase();
      if (q && !name.includes(q)) return false;
      const qualifiedCondition = typeof r.qualified_condition === "string" ? r.qualified_condition.trim().toLowerCase() : "";
      const qualifiedTrend = typeof r.qualified_trend === "string" ? r.qualified_trend.trim().toLowerCase() : "";
      const engagementStatus = typeof r.engagement_status === "string" ? r.engagement_status.trim().toLowerCase() : "";
      if (qualifiedTrendFilter !== "all" && qualifiedTrend !== qualifiedTrendFilter) return false;
      if (qualifiedConditionFilter !== "all" && qualifiedCondition !== qualifiedConditionFilter) return false;
      if (engagementFilter !== "all" && engagementStatus !== engagementFilter) return false;
      return true;
    });
  }, [territoryRecords, query, qualifiedTrendFilter, qualifiedConditionFilter, engagementFilter]);
  const groupedRecords = useMemo(() => {
    const groups: Record<FireGroup, TerritoryAccountRecord[]> = { Hot: [], Warm: [], Cool: [], Cold: [] };
    filteredTerritoryRecords.forEach((r) => {
      groups[getFireGroup(r)].push(r);
    });
    (Object.keys(groups) as FireGroup[]).forEach((g) => {
      groups[g].sort((a, b) => {
        const fa = getFireScore(a) ?? -1;
        const fb = getFireScore(b) ?? -1;
        if (fb !== fa) return fb - fa;
        return (a.name ?? "").localeCompare(b.name ?? "");
      });
    });
    return groups;
  }, [filteredTerritoryRecords]);
  const groupedFireCounts = useMemo(
    () => ({
      Hot: groupedRecords.Hot.length,
      Warm: groupedRecords.Warm.length,
      Cool: groupedRecords.Cool.length,
      Cold: groupedRecords.Cold.length,
    }),
    [groupedRecords]
  );
  const qualifiedTrendOptions = useMemo(() => {
    const map = new Map<string, string>();
    territoryRecords.forEach((r) => {
      const raw = typeof r.qualified_trend === "string" ? r.qualified_trend.trim() : "";
      if (!raw) return;
      const key = raw.toLowerCase();
      if (!map.has(key)) map.set(key, raw);
    });
    return Array.from(map.entries()).map(([value, label]) => ({ value, label }));
  }, [territoryRecords]);
  const qualifiedConditionOptions = useMemo(() => {
    const map = new Map<string, string>();
    territoryRecords.forEach((r) => {
      const raw = typeof r.qualified_condition === "string" ? r.qualified_condition.trim() : "";
      if (!raw) return;
      const key = raw.toLowerCase();
      if (!map.has(key)) map.set(key, raw);
    });
    return Array.from(map.entries()).map(([value, label]) => ({ value, label }));
  }, [territoryRecords]);
  const engagementOptions = useMemo(() => {
    const map = new Map<string, string>();
    territoryRecords.forEach((r) => {
      const raw = typeof r.engagement_status === "string" ? r.engagement_status.trim() : "";
      if (!raw) return;
      const key = raw.toLowerCase();
      if (!map.has(key)) map.set(key, raw);
    });
    return Array.from(map.entries()).map(([value, label]) => ({ value, label }));
  }, [territoryRecords]);
  const accountFilterOptions = useMemo(
    () =>
      territoryRecords
        .map((r) => ({ name: r.name ?? "", slug: toAtFilterSlug(r.name ?? "") }))
        .filter((r) => r.name && r.slug)
        .filter((r, idx, arr) => arr.findIndex((x) => x.slug === r.slug) === idx)
        .slice(0, 300),
    [territoryRecords]
  );
  const upcomingMeetings = useMemo(() => {
    return (upcomingMeetingsData?.rows ?? []).slice(0, 6);
  }, [upcomingMeetingsData?.rows]);
  const activityGaps = useMemo(() => {
    return (activityGapsData?.rows ?? []).slice(0, 6);
  }, [activityGapsData?.rows]);
  const buildScopedMessage = (rawMessage: string, rawFilter: string): string => {
    const message = rawMessage.trim();
    const tagFilters = parseAtFilters(rawFilter);
    if (!message) return "";
    if (message.startsWith("@")) return message;
    if (tagFilters.length === 0) return message;
    return `${tagFilters.join(" ")} — ${message}`;
  };
  const aiFilterChips = useMemo(() => parseAtFilters(aiFilterInput), [aiFilterInput]);
  const contentFilterChips = useMemo(() => parseAtFilters(contentFilterInput), [contentFilterInput]);
  const handleSubmitAiAction = async () => {
    const scopedMessage = buildScopedMessage(aiPromptInput, aiFilterInput);
    if (!scopedMessage) {
      setActionError("Enter an AI request before sending.");
      return;
    }
    setAiRequestLoading(true);
    setActionError(null);
    try {
      const additionalContext = asUser ? `acting as ${asUser}` : user?.email ? `acting as ${user.email}` : undefined;
      const res = await api.postAccount360AssistantAsk({ message: scopedMessage, additionalContext });
      setAiResult(res.answer || "");
    } catch (e) {
      setActionError(e instanceof Error ? e.message : "Failed to run AI request.");
    } finally {
      setAiRequestLoading(false);
    }
  };
  const handleSubmitContentAction = async () => {
    const scopedQuery = buildScopedMessage(contentPromptInput, contentFilterInput);
    if (!scopedQuery) {
      setActionError("Enter a content request query before sending.");
      return;
    }
    setContentRequestLoading(true);
    setActionError(null);
    try {
      const res = await api.postAccount360TopContent({ query: scopedQuery, topK: 5, sinceDays: 180 });
      setContentResult(res.results ?? res);
    } catch (e) {
      setActionError(e instanceof Error ? e.message : "Failed to request content.");
    } finally {
      setContentRequestLoading(false);
    }
  };
  const sidebar = (
    <Account360PageSidebar
      subtitle="Territory"
      searchSlot={
        <div className="relative group">
          <Search className="absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground transition-colors duration-200 group-focus-within:text-primary" />
          <Input
            placeholder="Search accounts..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            className="pl-8 h-9 bg-muted/30 border-border/60 text-sm placeholder:text-muted-foreground/60 transition-all duration-200 focus-visible:bg-muted/50 focus-visible:border-primary/40 focus-visible:ring-primary/20 focus-visible:shadow-[0_0_0_3px_hsla(263,70%,50%,0.08)]"
          />
        </div>
      }
      filtersSlot={
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">
              <SlidersHorizontal className="h-3 w-3" />
              Filters
            </div>
            <label className="flex items-center gap-1.5 text-[11px] text-muted-foreground cursor-pointer hover:text-foreground transition-colors duration-150">
              <Checkbox checked={excludeCustomers} onCheckedChange={(c) => setExcludeCustomers(c === true)} className="h-3.5 w-3.5" />
              Exclude customers
            </label>
          </div>
          <div className="grid w-full grid-cols-2 gap-1.5">
            <Account360SidebarFilterSelect
              ariaLabel="Qualified trend"
              value={qualifiedTrendFilter}
              onValueChange={setQualifiedTrendFilter}
              options={[
                { value: "all", label: "Q Trend: All" },
                ...qualifiedTrendOptions,
              ]}
            />
            <Account360SidebarFilterSelect
              ariaLabel="Qualified condition"
              value={qualifiedConditionFilter}
              onValueChange={setQualifiedConditionFilter}
              options={[
                { value: "all", label: "Q Condition: All" },
                ...qualifiedConditionOptions,
              ]}
            />
            <Account360SidebarFilterSelect
              ariaLabel="Engagement"
              value={engagementFilter}
              onValueChange={setEngagementFilter}
              options={[
                { value: "all", label: "Engagement: All" },
                ...engagementOptions,
              ]}
              className="col-span-2"
            />
          </div>
        </div>
      }
      bodySlot={
        <div className="flex h-full min-h-0 flex-col">
          <div className="flex-1 min-h-0 space-y-3 overflow-y-auto pr-1">
            {(["Hot", "Warm", "Cool", "Cold"] as FireGroup[]).map((group) => (
              <div key={`account-rail-${group}`}>
                <button
                  type="button"
                  onClick={() => setExpandedFireGroups((prev) => ({ ...prev, [group]: !prev[group] }))}
                  className="w-full px-2 py-1 text-xs font-semibold uppercase tracking-wide flex items-center justify-between hover:bg-muted/40 rounded-md"
                >
                  <span className={fireGroupColor(group)}>{group}</span>
                  <span className="flex items-center gap-2 text-muted-foreground">
                    {groupedFireCounts[group]}
                    <ChevronRight className={`h-3.5 w-3.5 transition-transform ${expandedFireGroups[group] ? "rotate-90" : ""}`} />
                  </span>
                </button>
                <div className={`grid transition-all duration-200 ${expandedFireGroups[group] ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0"}`}>
                  <div className="overflow-hidden">
                    {groupedRecords[group].length === 0 ? (
                      <p className="px-2 py-1 text-xs text-muted-foreground">No accounts</p>
                    ) : (
                      <div className="pt-1 h-56 overflow-y-auto pr-1">
                        <ul className="space-y-0.5">
                          {groupedRecords[group].map((rec) => {
                            const accountId = rec.id ?? rec.account_id ?? "";
                            return (
                              <li key={`${group}-${accountId}`}>
                                <Link to={`/account360/accounts/${accountId}`} className="flex items-start gap-2 rounded-md px-2 py-2 text-sm text-foreground hover:bg-accent hover:text-accent-foreground group">
                                  <div className="flex-1 min-w-0">
                                    <div className="font-medium truncate">{rec.name ?? "Unnamed"}</div>
                                  </div>
                                  <ChevronRight className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground group-hover:translate-x-0.5 transition-transform" />
                                </Link>
                              </li>
                            );
                          })}
                        </ul>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            ))}
          </div>
          <div className="mt-3 rounded-lg border border-border/60 bg-gradient-to-b from-muted/20 to-muted/5 p-2.5 space-y-3">
            <div>
              <div className="flex items-center gap-1.5 mb-2">
                <Calendar className="h-3 w-3 text-primary/70" />
                <span className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">Upcoming</span>
                {!upcomingMeetingsLoading && upcomingMeetings.length > 0 && (
                  <span className="ml-auto rounded-full bg-primary/10 px-1.5 py-0.5 text-[9px] font-medium text-primary tabular-nums">
                    {upcomingMeetings.length}
                  </span>
                )}
              </div>
              <div className="max-h-40 overflow-y-auto pr-0.5 space-y-1.5">
                {upcomingMeetingsLoading && (
                  <div className="flex items-center justify-center gap-2 py-3 text-xs text-muted-foreground">
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    <span>Loading...</span>
                  </div>
                )}
                {!upcomingMeetingsLoading && upcomingMeetings.length === 0 && (
                  <div className="flex flex-col items-center gap-1 py-3 text-center">
                    <Calendar className="h-4 w-4 text-muted-foreground/40" />
                    <p className="text-[11px] text-muted-foreground/60">No meetings in next 7 days</p>
                  </div>
                )}
                {!upcomingMeetingsLoading && upcomingMeetings.map((m) => (
                  <div
                    key={`account-rail-meeting-${m.meetingId}`}
                    className="group rounded-md border border-border/40 bg-background/50 p-2 transition-all duration-150 hover:border-border/70 hover:bg-background/80"
                  >
                    <div className="flex items-start gap-2">
                      <div className="mt-0.5 h-1.5 w-1.5 shrink-0 rounded-full bg-primary/60" />
                      <div className="min-w-0 flex-1">
                        <div className="text-xs font-medium truncate leading-tight">{m.subject}</div>
                        {(m.accountName ?? m.meetingType) && (
                          <div className="mt-0.5 text-[11px] text-muted-foreground truncate">
                            {[m.accountName, m.meetingType].filter(Boolean).join(" · ")}
                          </div>
                        )}
                        <div className="mt-0.5 flex items-center gap-1 text-[10px] text-muted-foreground/70">
                          <Clock className="h-2.5 w-2.5" />
                          {m.activityDate ? new Date(m.activityDate).toLocaleString(undefined, { weekday: "short", month: "short", day: "numeric", hour: "numeric", minute: "2-digit" }) : "Upcoming"}
                        </div>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </div>

            <div className="border-t border-border/40" />

            <div>
              <div className="flex items-center gap-1.5 mb-2">
                <AlertTriangle className="h-3 w-3 text-risk-warning/70" />
                <span className="text-[10px] font-semibold uppercase tracking-wider text-muted-foreground">Activity Gaps</span>
                {activityGaps.filter((g) => g.stale).length > 0 && (
                  <span className="ml-auto rounded-full bg-red-500/10 px-1.5 py-0.5 text-[9px] font-medium text-red-600 dark:text-red-400 tabular-nums">
                    {activityGaps.filter((g) => g.stale).length} stale
                  </span>
                )}
              </div>
              <div className="max-h-36 overflow-y-auto pr-0.5">
                {activityGaps.length === 0 ? (
                  <div className="flex flex-col items-center gap-1 py-3 text-center">
                    <Activity className="h-4 w-4 text-muted-foreground/40" />
                    <p className="text-[11px] text-muted-foreground/60">No activity gaps detected</p>
                  </div>
                ) : (
                  <ul className="space-y-1">
                    {activityGaps.map((g) => (
                      <li
                        key={`account-rail-gap-${g.accountId}`}
                        className={`flex items-center justify-between gap-2 rounded-md px-2 py-1.5 text-[11px] transition-colors duration-150 ${
                          g.stale
                            ? "bg-red-500/5 hover:bg-red-500/10"
                            : "hover:bg-muted/30"
                        }`}
                      >
                        <span className="truncate font-medium">{g.accountName}</span>
                        <span className={`shrink-0 tabular-nums ${
                          g.stale
                            ? "rounded-full bg-red-500/10 px-1.5 py-0.5 text-[10px] font-semibold text-red-600 dark:text-red-400"
                            : "text-muted-foreground"
                        }`}>
                          {g.daysSinceLastActivity}d{g.stale ? " stale" : ""}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </div>
          </div>
        </div>
      }
      footerSlot={
        <div className="mt-2 flex justify-end">
          <div className="inline-flex items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setActionError(null);
                setAiModalOpen(true);
              }}
              className="group relative h-10 w-10 rounded-full border border-violet-500/50 bg-violet-500/20 text-violet-700 transition-all duration-300 ease-out hover:-translate-y-0.5 hover:scale-105 hover:bg-violet-500/30 hover:shadow-[0_0_18px_rgba(139,92,246,0.45)] active:scale-95 dark:border-violet-500/40 dark:bg-violet-500/15 dark:text-violet-300 dark:hover:bg-violet-500/25"
              aria-label="Open AI action modal"
              title="Ask AI"
            >
              <Sparkles className="mx-auto h-4.5 w-4.5 transition-transform duration-300 group-hover:rotate-6 group-hover:scale-110" />
            </button>
            <button
              type="button"
              onClick={() => {
                setActionError(null);
                setContentModalOpen(true);
              }}
              className="group relative h-10 w-10 rounded-full border border-cyan-500/50 bg-cyan-500/20 text-cyan-700 transition-all duration-300 ease-out hover:-translate-y-0.5 hover:scale-105 hover:bg-cyan-500/30 hover:shadow-[0_0_18px_rgba(6,182,212,0.45)] active:scale-95 dark:border-cyan-500/40 dark:bg-cyan-500/15 dark:text-cyan-300 dark:hover:bg-cyan-500/25"
              aria-label="Open content request modal"
              title="Request content"
            >
              <FileSearch className="mx-auto h-4.5 w-4.5 transition-transform duration-300 group-hover:scale-110" />
            </button>
          </div>
        </div>
      }
    />
  );

  if (!id) {
    return (
      <div className="space-y-6 p-6">
        <p className="text-muted-foreground">Missing account ID.</p>
        <Link to="/account360" className="text-primary hover:underline inline-flex items-center gap-1">
          Back to Account360
        </Link>
      </div>
    );
  }

  return (
    <Account360Shell sidebar={sidebar}>
      <div className="flex items-center gap-4">
        <Link
          to="/account360"
          className="rounded-lg p-2 text-muted-foreground hover:bg-accent hover:text-accent-foreground"
          aria-label="Back to territory"
        >
          <ArrowLeft className="h-5 w-5" />
        </Link>
        <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10">
          <LayoutDashboard className="h-5 w-5 text-primary" />
        </div>
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {account?.name ?? (isLoading ? "Loading…" : "Account")}
          </h1>
          <p className="text-sm text-muted-foreground">
            Profile, signals, and deep-dive views — Meridian-style tabs.
          </p>
        </div>
      </div>

      <Account360Tabs hasCompany={!!company} className="space-y-4">

        <TabsContent value="overview" className="space-y-6 mt-0">
      {isLoading && (
        <div className="flex items-center gap-2 text-muted-foreground">
          <Loader2 className="h-4 w-4 animate-spin" />
          <span>Loading account…</span>
        </div>
      )}

      {error && (
        <div className="rounded-lg border border-destructive/30 bg-destructive/5 p-4 text-sm text-destructive">
          Failed to load account: {error instanceof Error ? error.message : "Unknown error"}
        </div>
      )}

      {account && (
        <div className="flex items-center gap-3 rounded-lg border bg-card p-4">
          <Building2 className="h-8 w-8 shrink-0 text-muted-foreground" />
          <div>
            <div className="font-medium">{account.name}</div>
            {(accountMeta.location || accountMeta.annualRevenue != null || accountMeta.employees != null) && (
              <div className="mt-0.5 text-xs text-muted-foreground">
                {[
                  accountMeta.location || "",
                  accountMeta.annualRevenue != null
                    ? `${new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", maximumFractionDigits: 0 }).format(accountMeta.annualRevenue)}${accountMeta.fiscalYear ? ` (FY${accountMeta.fiscalYear})` : ""}`
                    : "",
                  accountMeta.employees != null ? `~${Math.round(accountMeta.employees).toLocaleString()} employees` : "",
                ].filter(Boolean).join("  ·  ")}
              </div>
            )}
            {(account.domain ?? account.website) && (
              <div className="text-sm text-muted-foreground">{account.domain ?? account.website}</div>
            )}
            {(account as { owner_name?: string }).owner_name && (
              <div className="text-xs text-muted-foreground">Owner: {(account as { owner_name?: string }).owner_name}</div>
            )}
            <div className="mt-1 text-xs text-muted-foreground">ID: {account.id}</div>
          </div>
        </div>
      )}

      {account && (
        <div className="grid grid-cols-1 gap-3 xl:grid-cols-3">
          <div className="rounded-lg border bg-card/90 p-4">
            <div className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Deal health</div>
            <div className="mt-2 text-2xl font-semibold">
              {overviewSnapshot.dealAmount > 0 ? `$${Math.round(overviewSnapshot.dealAmount).toLocaleString()}` : "—"}
            </div>
            <div className="mt-1 text-xs text-muted-foreground">
              {overviewSnapshot.openOppCount > 0
                ? `${overviewSnapshot.openOppCount} open opportunit${overviewSnapshot.openOppCount === 1 ? "y" : "ies"}${overviewSnapshot.topStage ? ` · ${overviewSnapshot.topStage}` : ""}`
                : overviewSnapshot.renewalCount > 0
                  ? `${overviewSnapshot.renewalCount} renewal${overviewSnapshot.renewalCount === 1 ? "" : "s"} open`
                  : "No opportunity data yet"}
            </div>
            <div className="mt-1 text-[11px] text-muted-foreground">
              Source: {overviewSnapshot.dealSourceLabel}
            </div>
          </div>
          <div className="rounded-lg border bg-card/90 p-4">
            <div className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">MQLs & Needs Activity</div>
            <div className="mt-2 flex items-end gap-4">
              <div>
                <div className="text-xl font-semibold text-rose-500">{overviewSnapshot.mqlSignals}</div>
                <div className="text-[11px] text-muted-foreground">MQL signals</div>
              </div>
              <div>
                <div className="text-xl font-semibold text-amber-500">{overviewSnapshot.needsActivitySignals}</div>
                <div className="text-[11px] text-muted-foreground">Needs activity</div>
              </div>
            </div>
          </div>
          <div className="rounded-lg border bg-card/90 p-4">
            <div className="text-xs font-semibold uppercase tracking-wide text-muted-foreground">Suggested actions</div>
            <ul className="mt-2 space-y-1.5 text-sm">
              <li className="text-muted-foreground">• Review newest signal in Signals tab</li>
              <li className="text-muted-foreground">• Prioritize prospects marked MQL</li>
              <li className="text-muted-foreground">• Activity feed: {overviewSnapshot.activityCount} recent events</li>
              {opportunityOverview.topOpp && (
                <li className="text-muted-foreground">
                  • Top opp: {opportunityOverview.topOpp.name}{opportunityOverview.topOpp.nextStep ? ` — ${opportunityOverview.topOpp.nextStep}` : ""}
                </li>
              )}
            </ul>
          </div>
        </div>
      )}

      {account && (
        <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
          <IntelligenceFeed
            signals={overviewSignalRows}
            title="Intelligence feed"
            subtitle="Recent signals"
            isLoading={signalsLoading}
            maxItems={7}
          />
          <IntelligenceFeed
            signals={overviewSignalRows}
            kinds={["mql", "needs-activity"]}
            title="MQLs & needs activity"
            subtitle="Signal-derived"
            isLoading={signalsLoading}
            maxItems={7}
            emptyMessage="No MQL or Needs Activity signals yet"
          />
        </div>
      )}

      {/* Segment & bucket (FIRE, overlay bucket, engagement status, campaign buckets — same as hivemind_web accounts view) */}
      {account && (
        <div className="rounded-lg border bg-card">
          <div className="flex items-center gap-2 border-b px-4 py-3">
            <Tag className="h-5 w-5 text-muted-foreground" />
            <h2 className="text-lg font-semibold">Segment & bucket</h2>
          </div>
          <div className="p-4 space-y-3 text-sm">
            <div className="flex flex-wrap gap-3">
              {(account as { icp_fire_label?: string }).icp_fire_label && (
                <div>
                  <span className="text-muted-foreground">FIRE:</span>{" "}
                  <span className="inline-flex items-center rounded-md bg-amber-100 dark:bg-amber-900/30 px-1.5 py-0.5 text-xs font-medium text-amber-800 dark:text-amber-200">
                    {(account as { icp_fire_label?: string }).icp_fire_label}
                  </span>
                </div>
              )}
              {(account as { engagement_status?: string }).engagement_status && (
                <div>
                  <span className="text-muted-foreground">Engagement status:</span>{" "}
                  <span className="text-foreground">{(account as { engagement_status?: string }).engagement_status}</span>
                </div>
              )}
            </div>
            {((account as { bucket_label?: string }).bucket_label || (account as { bucket_explanation?: string }).bucket_explanation || (account as { bucket_notes?: string }).bucket_notes) && (
              <div className="space-y-1">
                <div className="text-muted-foreground">Bucket</div>
                <div className="flex flex-wrap items-center gap-2">
                  {(account as { bucket_label?: string }).bucket_label && (
                    <span className="font-medium">{(account as { bucket_label?: string }).bucket_label}</span>
                  )}
                  {(account as { bucket_override?: boolean }).bucket_override && (
                    <span className="inline-flex items-center rounded-md bg-muted px-1.5 py-0.5 text-xs">Manual</span>
                  )}
                </div>
                {(account as { bucket_explanation?: string }).bucket_explanation && (
                  <p className="text-muted-foreground whitespace-pre-wrap">{(account as { bucket_explanation?: string }).bucket_explanation}</p>
                )}
                {(account as { bucket_notes?: string }).bucket_notes && (
                  <p className="text-muted-foreground text-xs">{(account as { bucket_notes?: string }).bucket_notes}</p>
                )}
              </div>
            )}
            {(() => {
              const campaignBuckets = (account as { campaign_buckets?: Array<{ id?: string; label?: string }> }).campaign_buckets;
              return Array.isArray(campaignBuckets) && campaignBuckets.length > 0;
            })() && (
              <div>
                <div className="text-muted-foreground mb-1">Campaign buckets</div>
                <div className="flex flex-wrap gap-1.5">
                  {((account as { campaign_buckets?: Array<{ id?: string; label?: string }> }).campaign_buckets ?? []).map((c, i) => (
                    <span key={i} className="inline-flex items-center rounded-md bg-muted px-1.5 py-0.5 text-xs">
                      {c.label ?? c.id ?? "—"}
                    </span>
                  ))}
                </div>
              </div>
            )}
            {!(account as { icp_fire_label?: string }).icp_fire_label && !(account as { engagement_status?: string }).engagement_status && !(account as { bucket_label?: string }).bucket_label && !((account as { campaign_buckets?: unknown[] }).campaign_buckets?.length) && (
              <p className="text-muted-foreground">No segment or bucket data for this account. Data is synced from hivemind (FIRE from BQ, bucket from overlay/Accounts UI).</p>
            )}
          </div>
        </div>
      )}

      {/* Engagement summary: prefer stored (GET account); run pipeline on demand and persist to hivemind (see HIVEMIND_ACCOUNT360_CAPABILITIES.md). Async: wait for response in-place, no redirect. */}
      {account && (
        <div className="rounded-lg border bg-card">
          <div className="flex items-center justify-between border-b px-4 py-3">
            <div>
              <h2 className="text-lg font-semibold">Engagement summary</h2>
              {((account as { engagement_summary_updated_at?: string }).engagement_summary_updated_at || engagementSummaryUpdatedAt) && (
                <p className="text-xs text-muted-foreground mt-0.5">
                  Last updated: {new Date(engagementSummaryUpdatedAt || (account as { engagement_summary_updated_at?: string }).engagement_summary_updated_at!).toLocaleString()}
                </p>
              )}
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={async (e) => {
                e.preventDefault();
                e.stopPropagation();
                setEngagementSummaryError(null);
                setEngagementSummaryLoading(true);
                try {
                  const res = await api.postAccount360EngagementSummary({
                    accountId: account.id,
                    ownerEmail: asUser ?? user?.email ?? undefined,
                  });
                  const results = res?.results;
                  // Accept string, array of { engagement_summary } (or engagementSummary), or single object
                  const text = results != null
                    ? (typeof results === "string"
                        ? results
                        : Array.isArray(results)
                          ? (results as { engagement_summary?: unknown; engagementSummary?: unknown }[]).map((r) => engagementSummaryString(r?.engagement_summary ?? (r as { engagementSummary?: unknown }).engagementSummary ?? r)).filter(Boolean).join("\n\n")
                          : engagementSummaryString((results as { engagement_summary?: unknown; engagementSummary?: unknown }).engagement_summary ?? (results as { engagementSummary?: unknown }).engagementSummary ?? results) || JSON.stringify(results, null, 2))
                    : "";
                  if (text) {
                    setEngagementSummary(text);
                    setEngagementSummaryUpdatedAt(new Date().toISOString());
                  }
                  else if (res?.success && results != null) setEngagementSummaryError("Generation completed but no summary text was returned. The account may need to exist in hivemind with matching id.");
                  // Refresh account so stored summary (if persisted) appears on next load
                  queryClient.invalidateQueries({ queryKey: ["account360-account", id] });
                } catch (e) {
                  setEngagementSummaryError(e instanceof Error ? e.message : "Failed to generate summary");
                } finally {
                  setEngagementSummaryLoading(false);
                }
              }}
              disabled={engagementSummaryLoading}
            >
              {engagementSummaryLoading ? <Loader2 className="h-4 w-4 animate-spin mr-2" /> : null}
              {accountEngagementSummary(account as { engagement_summary?: unknown; engagementSummary?: unknown }) ? "Refresh summary" : "Generate summary"}
            </Button>
          </div>
          <div className="p-4">
            {engagementSummaryError && <p className="text-sm text-destructive mb-2">{engagementSummaryError}</p>}
            {engagementSummaryLoading && (
              <div className="flex items-center gap-2 text-sm text-muted-foreground py-4">
                <Loader2 className="h-5 w-5 animate-spin shrink-0" />
                <span>Generating summary… Running hivemind pipeline (Pinecone, web, opportunities). This may take a minute — please stay on this page.</span>
              </div>
            )}
            {!engagementSummaryLoading && (engagementSummary || accountEngagementSummary(account as { engagement_summary?: unknown; engagementSummary?: unknown })) ? (
              <div className="rounded border bg-muted/20 p-4 prose prose-sm max-w-none dark:prose-invert prose-headings:font-semibold prose-h2:text-base prose-h2:mt-4 prose-h2:mb-2 first:prose-h2:mt-0 prose-p:my-2 prose-ul:my-2 prose-li:my-0.5">
                <MarkdownRenderer>
                  {engagementSummary || accountEngagementSummary(account as { engagement_summary?: unknown; engagementSummary?: unknown }) || ""}
                </MarkdownRenderer>
              </div>
            ) : !engagementSummaryLoading ? (
              <p className="text-sm text-muted-foreground">
                Stored summary (Pinecone + web + opportunities → recommendations) will appear here after you run it in hivemind_web or click &quot;Generate summary&quot;. Backend persists to hivemind so the next load uses stored data.
              </p>
            ) : null}
          </div>
        </div>
      )}

      {/* Customer360 operational data (Meridian: account activity, contacts) when this account is linked by SFDC id */}
      {company && (
        <>
          <div className="rounded-lg border bg-card">
            <div className="flex items-center justify-between border-b px-4 py-3">
              <div className="flex items-center gap-2">
                <Activity className="h-5 w-5 text-muted-foreground" />
                <h2 className="text-lg font-semibold">Account activity (Customer360)</h2>
              </div>
              <Link
                to={`/accounts/${company.id}`}
                className="text-sm text-primary hover:underline inline-flex items-center gap-1"
              >
                View full account <ExternalLink className="h-3.5 w-3.5" />
              </Link>
            </div>
            <div className="p-4">
              {activitiesLoading && (
                <div className="flex items-center gap-2 text-muted-foreground text-sm">
                  <Loader2 className="h-4 w-4 animate-spin" />
                  <span>Loading activity…</span>
                </div>
              )}
              {!activitiesLoading && (activitiesData?.activities?.length ?? 0) > 0 && (
                <ul className="space-y-2 max-h-64 overflow-auto">
                  {activitiesData!.activities.slice(0, 20).map((a) => (
                    <li key={a.id} className="rounded border bg-muted/20 p-2 text-xs">
                      <span className="text-muted-foreground">
                        {a.timestamp ? new Date(a.timestamp).toISOString().slice(0, 10) : ""}
                        {a.type ? ` (${a.type})` : ""}
                      </span>
                      {a.title && <p className="mt-1 font-medium line-clamp-2">{a.title}</p>}
                      {(a.contactName || a.userName) && (
                        <p className="mt-1 text-muted-foreground">
                          {[a.contactName, a.userName].filter(Boolean).join(" · ")}
                        </p>
                      )}
                    </li>
                  ))}
                </ul>
              )}
              {!activitiesLoading && (activitiesData?.activities?.length ?? 0) === 0 && (
                <p className="text-sm text-muted-foreground">No recent activity in Customer360 for this account.</p>
              )}
            </div>
          </div>

          {(contactsData?.data?.length ?? 0) > 0 && (
            <div className="rounded-lg border bg-card">
              <div className="flex items-center justify-between border-b px-4 py-3">
                <div className="flex items-center gap-2">
                  <Users className="h-5 w-5 text-muted-foreground" />
                  <h2 className="text-lg font-semibold">Contacts snapshot</h2>
                </div>
                <Link
                  to={`/accounts/${company.id}`}
                  className="text-sm text-primary hover:underline inline-flex items-center gap-1"
                >
                  View all <ExternalLink className="h-3.5 w-3.5" />
                </Link>
              </div>
              <div className="p-4">
                <ul className="space-y-1 text-sm">
                  {contactsData!.data.slice(0, 5).map((c) => (
                    <li key={c.id} className="flex items-center gap-2">
                      <span className="font-medium">
                        {([c.firstName, c.lastName].filter(Boolean).join(" ") || c.email) ?? "—"}
                      </span>
                      {c.title && <span className="text-muted-foreground">· {c.title}</span>}
                    </li>
                  ))}
                </ul>
              </div>
            </div>
          )}
        </>
      )}
        </TabsContent>

        <TabsContent value="company" className="mt-0 space-y-6">
          {company && (
            <>
              <div className="rounded-lg border bg-card">
                <div className="flex items-center gap-2 border-b px-4 py-3">
                  <FileText className="h-5 w-5 text-muted-foreground" />
                  <h2 className="text-lg font-semibold">Company Overview</h2>
                  <Link to={`/accounts/${company.id}/details`} className="ml-auto text-sm text-primary hover:underline inline-flex items-center gap-1">
                    Edit in Customer360 <ExternalLink className="h-3.5 w-3.5" />
                  </Link>
                </div>
                <div className="p-4 space-y-3 text-sm">
                  {company.description && (
                    <div>
                      <div className="text-xs font-medium text-muted-foreground mb-1">Description</div>
                      <p className="whitespace-pre-wrap">{company.description}</p>
                    </div>
                  )}
                  <div className="grid gap-3 sm:grid-cols-2">
                    {company.productionStatus && <div><span className="text-muted-foreground">Production:</span> {company.productionStatus}</div>}
                    {company.lifecyclePhase && <div><span className="text-muted-foreground">Lifecycle:</span> {company.lifecyclePhase}</div>}
                    {company.territoryName && <div><span className="text-muted-foreground">Territory:</span> {company.territoryName}</div>}
                    {company.csmOwner && <div><span className="text-muted-foreground">CSM:</span> {company.csmOwner}</div>}
                    {company.website && <div><span className="text-muted-foreground">Website:</span> <a href={company.website} target="_blank" rel="noreferrer" className="text-primary hover:underline">{company.website}</a></div>}
                  </div>
                </div>
              </div>
              {company.customFields && Object.keys(company.customFields).length > 0 && (
                <div className="rounded-lg border bg-card">
                  <div className="flex items-center gap-2 border-b px-4 py-3">
                    <Layers className="h-5 w-5 text-muted-foreground" />
                    <h2 className="text-lg font-semibold">Tech Stack / Custom fields</h2>
                  </div>
                  <div className="p-4">
                    <ul className="space-y-2 text-sm">
                      {Object.entries(company.customFields).map(([key, val]) => (
                        <li key={key} className="flex gap-2">
                          <span className="text-muted-foreground shrink-0">{key}:</span>
                          <span>{typeof val === "object" ? JSON.stringify(val) : String(val ?? "")}</span>
                        </li>
                      ))}
                    </ul>
                  </div>
                </div>
              )}
              {(!company.customFields || Object.keys(company.customFields).length === 0) && (
                <p className="text-sm text-muted-foreground">No custom fields. Map tech stack in Customer360 Details.</p>
              )}
            </>
          )}
        </TabsContent>

        <TabsContent value="techstack" className="mt-0 space-y-6">
          {company && (
            <div className="rounded-lg border bg-card">
              <div className="flex items-center gap-2 border-b px-4 py-3">
                <Layers className="h-5 w-5 text-muted-foreground" />
                <h2 className="text-lg font-semibold">Tech Stack</h2>
                <Link to={`/accounts/${company.id}/details`} className="ml-auto text-sm text-primary hover:underline inline-flex items-center gap-1">
                  Edit in Customer360 <ExternalLink className="h-3.5 w-3.5" />
                </Link>
              </div>
              <div className="p-4">
                {company.customFields && Object.keys(company.customFields).length > 0 ? (
                  <ul className="space-y-2 text-sm">
                    {Object.entries(company.customFields).map(([key, val]) => (
                      <li key={key} className="flex gap-2">
                        <span className="text-muted-foreground shrink-0">{key}:</span>
                        <span>{typeof val === "object" ? JSON.stringify(val) : String(val ?? "")}</span>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="text-sm text-muted-foreground">No tech stack data. Map in Customer360 Details.</p>
                )}
              </div>
            </div>
          )}
        </TabsContent>

        <TabsContent value="ppov" className="mt-0 space-y-6">
            <div className="rounded-lg border bg-card">
              <div className="flex items-center gap-2 border-b px-4 py-3">
                <Target className="h-5 w-5 text-muted-foreground" />
                <h2 className="text-lg font-semibold">Solo PPoV</h2>
                <span className="ml-auto rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[10px] font-medium text-amber-700 dark:text-amber-300">
                  Coming soon
                </span>
              </div>
              <div className="p-4">
                <p className="text-sm text-muted-foreground">Competitive positioning, displacement angles, and hypotheses with evidence. Data from hivemind and Customer360 will surface here.</p>
                <p className="text-xs text-muted-foreground mt-2">Coming soon: hypotheses linked to value pyramid and product fit.</p>
              </div>
            </div>
        </TabsContent>

        <TabsContent value="account-plan" className="mt-0 space-y-6">
            <div className="rounded-lg border bg-card">
              <div className="flex items-center gap-2 border-b px-4 py-3">
                <ClipboardList className="h-5 w-5 text-muted-foreground" />
                <h2 className="text-lg font-semibold">Account Plan</h2>
                <span className="ml-auto rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[10px] font-medium text-amber-700 dark:text-amber-300">
                  Coming soon
                </span>
              </div>
              <div className="p-4">
                <p className="text-sm text-muted-foreground">Deal stages, opportunity management, SFDC sync, and pricing calculator. Use Opportunity & Sentiment for renewals and pipeline.</p>
                {company && (
                  <Link to={`/accounts/${company.id}/opportunities`} className="text-sm text-primary hover:underline inline-flex items-center gap-1 mt-2">
                    View opportunities in Customer360 <ExternalLink className="h-3.5 w-3.5" />
                  </Link>
                )}
              </div>
            </div>
        </TabsContent>

        <TabsContent value="contacts" className="mt-0 space-y-6">
          {company && (
            <>
              <div className="rounded-lg border bg-card">
                <div className="border-b px-4 py-3">
                  <h2 className="text-lg font-semibold flex items-center gap-2">
                    <MapIcon className="h-5 w-5 text-muted-foreground" />
                    Influence Map
                  </h2>
                  <p className="text-sm text-muted-foreground mt-1">
                    Map relationships and notes. Persist to Customer360 (coming soon). For now, view contacts below.
                  </p>
                </div>
                <div className="p-4">
                  {(contactsData?.data?.length ?? 0) > 0 ? (
                    <ul className="space-y-3">
                      {contactsData!.data.map((c) => (
                        <li key={c.id} className="rounded border p-3 text-sm">
                          <div className="font-medium">{[c.firstName, c.lastName].filter(Boolean).join(" ") || c.email || "—"}</div>
                          {c.title && <div className="text-muted-foreground">{c.title}</div>}
                          <div className="text-xs text-muted-foreground mt-1">Activity: {c.totalActivityCount ?? 0} total</div>
                        </li>
                      ))}
                    </ul>
                  ) : (
                    <p className="text-sm text-muted-foreground">No contacts. Add contacts in Customer360.</p>
                  )}
                </div>
              </div>
            </>
          )}
        </TabsContent>

        <TabsContent value="plan" className="mt-0 space-y-6">
          {(account || company) && (
            <div className="rounded-lg border bg-card">
              <div className="border-b px-4 py-3">
                <h2 className="text-lg font-semibold flex items-center gap-2">
                  <Sparkles className="h-5 w-5 text-muted-foreground" />
                  Plan on a Page
                </h2>
                <p className="text-sm text-muted-foreground mt-1">
                  Full GTM uses hivemind (account-content, browsing, competitive). Our status uses Customer360 (tasks, renewals, sentiment). We send the account name as @name (lowercased) so hivemind can scope; when this account is linked to Customer360 we also send renewals and sentiment. For docs, see{" "}
                  <Link to="/docs" className="text-primary hover:underline">Docs</Link>.
                </p>
                {account?.name && (
                  <p className="text-xs text-muted-foreground mt-1">
                    This run will use @{(account.name as string).trim().toLowerCase().replace(/\s+/g, "-")}
                    {company ? " and Customer360 context (renewals, sentiment)." : "."}
                  </p>
                )}
              </div>
              <div className="p-4 space-y-4">
                <div className="flex flex-wrap gap-2">
                  <Button
                    type="button"
                    variant="default"
                    onClick={async () => {
                      setPlanError(null);
                      setPlanLoading(true);
                      setPlanContent("");
                      try {
                        const message = buildFullGtmMessage(account?.name ?? "");
                        let additionalContext: string | undefined;
                        if (company) {
                          const parts: string[] = [];
                          if (company.name) parts.push(`Company: ${company.name}`);
                          const renewalCount = companyRenewals?.renewals?.length ?? 0;
                          if (renewalCount > 0) {
                            const total = (companyRenewals!.renewals ?? []).reduce((s, r) => s + (r.arr ?? 0), 0);
                            parts.push(`Renewals: ${renewalCount} ($${total.toLocaleString()} total)`);
                          }
                          if ((companySentiment?.timeseries?.length ?? 0) > 0) {
                            const series = companySentiment!.timeseries;
                            const avgSent = series.reduce((sum, b) => sum + (b.avg_account_sentiment ?? 0), 0) / Math.max(1, series.length);
                            parts.push(`90d avg sentiment: ${(avgSent * 100).toFixed(0)}%`);
                          }
                          if (parts.length > 0) additionalContext = parts.join("\n");
                        }
                        const res = await api.postAccount360AssistantAsk({ message, additionalContext });
                        const answer = typeof res?.answer === "string" ? res.answer.trim() : "";
                        if (answer) {
                          setPlanContent(answer);
                          setContentStrategyError(null);
                          setContentStrategyLoading(true);
                          try {
                            const themesRes = await api.postAccount360SuggestThemes([id!]);
                            setSuggestedThemes(themesRes?.themes ?? []);
                          } catch (e) {
                            setContentStrategyError(e instanceof Error ? e.message : "Failed to generate content strategy");
                          } finally {
                            setContentStrategyLoading(false);
                          }
                        } else {
                          const scopeName = (account?.name ?? "").trim().toLowerCase().replace(/\s+/g, "-") || "account";
                          setPlanError(
                            "Plan came back empty. Hivemind may not have resolved the account — we sent @" + scopeName +
                            (additionalContext ? " with Customer360 context." : ".") +
                            " Check that the account exists in hivemind for your owner, or try Generate (our status) if linked to Customer360."
                          );
                        }
                      } catch (e) {
                        setPlanError(e instanceof Error ? e.message : "Failed to generate plan");
                      } finally {
                        setPlanLoading(false);
                      }
                    }}
                    disabled={planLoading}
                  >
                    {planLoading ? <Loader2 className="h-4 w-4 animate-spin mr-2" /> : <Sparkles className="h-4 w-4 mr-2" />}
                    Generate (full GTM)
                  </Button>
                  {company && (
                    <Button
                      type="button"
                      variant="secondary"
                      onClick={async () => {
                        setPlanError(null);
                        setPlanLoading(true);
                        setPlanContent("");
                        try {
                          let full = "";
                          await sendMessageStream(
                            PLAN_PROMPT_OPS,
                            buildChatContext(company),
                            [],
                            {
                              onResponse: (chunk) => { full += chunk; setPlanContent(full); },
                              onError: (err) => setPlanError(err),
                            }
                          );
                        } catch (e) {
                          setPlanError(e instanceof Error ? e.message : "Failed to generate plan");
                        } finally {
                          setPlanLoading(false);
                        }
                      }}
                      disabled={planLoading}
                    >
                      {planLoading ? <Loader2 className="h-4 w-4 animate-spin mr-2" /> : null}
                      Generate (our status)
                    </Button>
                  )}
                </div>
                {planError && <p className="text-sm text-destructive">{planError}</p>}
                {planContent && (
                  <>
                    <div className="rounded border bg-muted/20 p-4 prose prose-sm max-w-none dark:prose-invert">
                      <MarkdownRenderer>{planContent}</MarkdownRenderer>
                    </div>
                    <div className="rounded-lg border bg-card p-4 space-y-3">
                      <h3 className="text-base font-semibold flex items-center gap-2">
                        <Tag className="h-4 w-4 text-muted-foreground" />
                        Content strategy
                      </h3>
                      <p className="text-xs text-muted-foreground">
                        Theme suggestions for this account (generated after the plan).
                      </p>
                      {contentStrategyLoading && (
                        <div className="flex items-center gap-2 text-sm text-muted-foreground py-3">
                          <Loader2 className="h-4 w-4 animate-spin shrink-0" />
                          <span>Generating content strategy…</span>
                        </div>
                      )}
                      {contentStrategyError && <p className="text-sm text-destructive">{contentStrategyError}</p>}
                      {!contentStrategyLoading && suggestedThemes.length > 0 && (
                        <ul className="space-y-2">
                          {suggestedThemes.map((t, i) => (
                            <li key={i} className="text-sm rounded border bg-muted/20 p-3">
                              <span className="font-medium">{t.themeName}</span>
                              {t.description && <p className="text-muted-foreground mt-1">{t.description}</p>}
                            </li>
                          ))}
                        </ul>
                      )}
                      {!contentStrategyLoading && !contentStrategyError && suggestedThemes.length === 0 && planContent && (
                        <p className="text-sm text-muted-foreground">No themes returned. You can run &quot;Suggest themes&quot; above to try again.</p>
                      )}
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={async () => {
                          setContentStrategyError(null);
                          setContentStrategyLoading(true);
                          try {
                            const themesRes = await api.postAccount360SuggestThemes([id!]);
                            setSuggestedThemes(themesRes?.themes ?? []);
                          } catch (e) {
                            setContentStrategyError(e instanceof Error ? e.message : "Failed to suggest themes");
                          } finally {
                            setContentStrategyLoading(false);
                          }
                        }}
                        disabled={contentStrategyLoading}
                      >
                        {contentStrategyLoading ? <Loader2 className="h-4 w-4 animate-spin mr-2" /> : null}
                        Suggest themes again
                      </Button>
                    </div>
                  </>
                )}
              </div>
            </div>
          )}
        </TabsContent>

        <TabsContent value="sources" className="mt-0 space-y-6">
            <div className="rounded-lg border bg-card">
              <div className="flex items-center gap-2 border-b px-4 py-3">
                <BookOpen className="h-5 w-5 text-muted-foreground" />
                <h2 className="text-lg font-semibold">Sources</h2>
                <span className="ml-auto rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[10px] font-medium text-amber-700 dark:text-amber-300">
                  Coming soon
                </span>
              </div>
              <div className="p-4">
                <p className="text-sm text-muted-foreground">Research document library — SEC filings, earnings, job postings, LinkedIn, tech signals. Data from hivemind and Customer360 will be categorized here.</p>
                <p className="text-xs text-muted-foreground mt-2">Coming soon: source list and relevance filters.</p>
              </div>
            </div>
        </TabsContent>

        <TabsContent value="hivemind" className="mt-0 space-y-6">
            <div className="space-y-6">
              <div className="rounded-lg border bg-card">
                <div className="flex items-center gap-2 border-b px-4 py-3">
                  <BarChart3 className="h-5 w-5 text-muted-foreground" />
                  <h2 className="text-lg font-semibold">Hivemind Signals</h2>
                </div>
                <div className="p-4 space-y-4">
                  <p className="text-xs text-muted-foreground">
                    FIRE, campaign, and engagement timeline from <strong>Hivemind (BigQuery)</strong>. Activity from <strong>Customer360</strong> (Gmail, calendar, meetings) appears below when this account is linked to a company.
                  </p>
                  {signalsLoading && (
                    <div className="flex items-center gap-2 text-muted-foreground">
                      <Loader2 className="h-4 w-4 animate-spin" />
                      <span>Loading signals…</span>
                    </div>
                  )}
                  {signalsError && (
                    <p className="text-sm text-muted-foreground">Signals unavailable. Data is sourced from BigQuery (engagement, browsing, campaign).</p>
                  )}
                  {signals && !signalsLoading && (
                    <>
                      {(signals.fireScores?.pipeFire != null || signals.fireScores?.landFire != null) && (
                        <div className="grid grid-cols-2 gap-3">
                          {signals.fireScores.pipeFire != null && (
                            <div className="rounded border bg-muted/30 p-3">
                              <div className="text-xs font-medium text-muted-foreground">Pipe FIRE</div>
                              <div className="text-lg font-semibold">{Number(signals.fireScores.pipeFire).toFixed(1)}</div>
                            </div>
                          )}
                          {signals.fireScores.landFire != null && (
                            <div className="rounded border bg-muted/30 p-3">
                              <div className="text-xs font-medium text-muted-foreground">Land FIRE</div>
                              <div className="text-lg font-semibold">{Number(signals.fireScores.landFire).toFixed(1)}</div>
                            </div>
                          )}
                        </div>
                      )}
                      {(signals.webPagePaths || signals.contentEngagement || signals.campaignActivity || signals.productInterest) && (
                        <div className="space-y-3">
                          {signals.webPagePaths && (
                            <div>
                              <div className="text-xs font-medium text-muted-foreground mb-1">Web / page paths (30d)</div>
                              <pre className="text-xs rounded bg-muted/50 p-3 whitespace-pre-wrap break-words max-h-32 overflow-auto">{signals.webPagePaths}</pre>
                            </div>
                          )}
                          {signals.contentEngagement && (
                            <div>
                              <div className="text-xs font-medium text-muted-foreground mb-1">Content / navigation</div>
                              <pre className="text-xs rounded bg-muted/50 p-3 whitespace-pre-wrap break-words max-h-32 overflow-auto">{signals.contentEngagement}</pre>
                            </div>
                          )}
                          {signals.campaignActivity && (
                            <div>
                              <div className="text-xs font-medium text-muted-foreground mb-1">Campaign activity</div>
                              <pre className="text-xs rounded bg-muted/50 p-3 whitespace-pre-wrap break-words max-h-24 overflow-auto">{signals.campaignActivity}</pre>
                            </div>
                          )}
                          {signals.productInterest && (
                            <div>
                              <div className="text-xs font-medium text-muted-foreground mb-1">Product interest</div>
                              <pre className="text-xs rounded bg-muted/50 p-3 whitespace-pre-wrap break-words max-h-24 overflow-auto">{signals.productInterest}</pre>
                            </div>
                          )}
                        </div>
                      )}
                      {signals.engagementTimeline.length > 0 && (
                        <div>
                          <div className="flex items-center gap-1 text-xs font-medium text-muted-foreground mb-2">
                            <Activity className="h-3.5 w-3.5" />
                            Engagement timeline (recent)
                          </div>
                          <ul className="space-y-2 max-h-64 overflow-auto">
                            {signals.engagementTimeline.slice(0, 20).map((item, i) => (
                              <li key={i} className="rounded border bg-muted/20 p-2 text-xs">
                                {item.day && <span className="text-muted-foreground">{item.day}</span>}
                                {item.type && <span className="ml-2 text-muted-foreground">({item.type})</span>}
                                {item.context && <p className="mt-1 whitespace-pre-wrap break-words line-clamp-2">{item.context}</p>}
                                {(item.fitLabel || item.fireLabel) && (
                                  <p className="mt-1 text-muted-foreground">{[item.fitLabel, item.intentLabel, item.fireLabel].filter(Boolean).join(" · ")}</p>
                                )}
                              </li>
                            ))}
                          </ul>
                        </div>
                      )}
                      {!signals.webPagePaths && !signals.contentEngagement && !signals.campaignActivity && !signals.productInterest && signals.engagementTimeline.length === 0 && (signals.fireScores?.pipeFire == null && signals.fireScores?.landFire == null) && (
                        <p className="text-sm text-muted-foreground">No signals data for this account yet.</p>
                      )}
                    </>
                  )}

                  {/* Customer360 activity: always show in Signals tab (when linked = data; when not = how to get it) */}
                  <div className="border-t pt-4 mt-4">
                    <div className="flex items-center gap-2 text-xs font-medium text-muted-foreground mb-2">
                      <Activity className="h-3.5 w-3.5" />
                      From Customer360 (Gmail, calendar, meetings)
                    </div>
                    {company ? (
                      <>
                        {activitiesLoading && (
                          <div className="flex items-center gap-2 text-muted-foreground text-sm py-2">
                            <Loader2 className="h-4 w-4 animate-spin" />
                            <span>Loading…</span>
                          </div>
                        )}
                        {!activitiesLoading && (activitiesData?.activities?.length ?? 0) > 0 && (
                          <ul className="space-y-2 max-h-48 overflow-auto">
                            {activitiesData!.activities.slice(0, 15).map((a) => (
                              <li key={a.id} className="rounded border bg-muted/20 p-2 text-xs">
                                <span className="text-muted-foreground">
                                  {a.timestamp ? new Date(a.timestamp).toISOString().slice(0, 10) : ""}
                                  {a.type ? ` · ${a.type}` : ""}
                                </span>
                                {a.title && <p className="mt-1 font-medium line-clamp-2">{a.title}</p>}
                                {(a.contactName || a.userName) && (
                                  <p className="mt-1 text-muted-foreground">
                                    {[a.contactName, a.userName].filter(Boolean).join(" · ")}
                                  </p>
                                )}
                              </li>
                            ))}
                          </ul>
                        )}
                        {!activitiesLoading && (activitiesData?.activities?.length ?? 0) === 0 && (
                          <p className="text-sm text-muted-foreground">No recent activity in Customer360 for this account.</p>
                        )}
                      </>
                    ) : (
                      <p className="text-sm text-muted-foreground">
                        To see Customer360 activity (Gmail, calendar, meetings) here, link this Salesforce account to a company in Customer360 (match by source ID). Overview tab shows the same when linked.
                      </p>
                    )}
                  </div>
                </div>
              </div>
            </div>
        </TabsContent>

        <TabsContent value="opportunity-sentiment" className="mt-0 space-y-6">
          {company && <OpportunitySentimentTab companyId={company.id} />}
        </TabsContent>
      </Account360Tabs>

        <Dialog open={aiModalOpen} onOpenChange={setAiModalOpen}>
          <DialogContent className="sm:max-w-2xl border-border/60 bg-card/95 backdrop-blur-md">
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <span className="inline-flex h-8 w-8 items-center justify-center rounded-full border border-violet-500/50 bg-violet-500/20 text-violet-700 dark:border-violet-500/40 dark:bg-violet-500/15 dark:text-violet-300">
                  <Sparkles className="h-4 w-4" />
                </span>
                Ask AI
              </DialogTitle>
              <DialogDescription>
                Uses the Account360 assistant proxy. Add an optional `@account-filter` for scoped responses.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-3">
              <div className="space-y-1">
                <label className="text-xs font-medium text-muted-foreground">Account filter (optional)</label>
                <Input
                  list="account-page-ai-filter-options"
                  value={aiFilterInput}
                  onChange={(e) => setAiFilterInput(e.target.value)}
                  placeholder="@capital-one-financial @super-tag"
                  className="transition-all duration-200 focus-visible:ring-violet-500/50"
                />
                <p className="text-[11px] text-muted-foreground">
                  Supports multiple `@` tags. Account suggestions are shown, but any super-user tags are accepted.
                </p>
                {aiFilterChips.length > 0 && (
                  <div className="flex flex-wrap gap-1.5">
                    {aiFilterChips.map((tag) => (
                      <span key={`account-ai-chip-${tag}`} className="inline-flex rounded-full border border-violet-500/40 bg-violet-500/15 px-2 py-0.5 text-[10px] text-violet-700 dark:border-violet-500/30 dark:bg-violet-500/10 dark:text-violet-300">
                        {tag}
                      </span>
                    ))}
                  </div>
                )}
                <datalist id="account-page-ai-filter-options">
                  {accountFilterOptions.map((opt) => (
                    <option key={`account-ai-filter-${opt.slug}`} value={`@${opt.slug}`}>
                      {opt.name}
                    </option>
                  ))}
                </datalist>
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium text-muted-foreground">Prompt</label>
                <Textarea
                  value={aiPromptInput}
                  onChange={(e) => setAiPromptInput(e.target.value)}
                  placeholder="Summarize this account and suggest next actions."
                  className="min-h-28 transition-all duration-200 focus-visible:ring-violet-500/50"
                />
              </div>
              {actionError && <p className="text-xs text-red-500">{actionError}</p>}
              {aiResult && (
                <div className="max-h-64 overflow-y-auto rounded-md border border-border/80 bg-muted/40 p-3 text-sm dark:border-border/60 dark:bg-muted/20">
                  <MarkdownRenderer>{aiResult}</MarkdownRenderer>
                </div>
              )}
            </div>
            <DialogFooter>
              <Button
                type="button"
                onClick={handleSubmitAiAction}
                disabled={aiRequestLoading}
                className="gap-2 transition-all duration-200 hover:translate-x-0.5"
              >
                {aiRequestLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <ArrowUpRight className="h-4 w-4" />}
                Send to AI
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>

        <Dialog open={contentModalOpen} onOpenChange={setContentModalOpen}>
          <DialogContent className="sm:max-w-2xl border-border/60 bg-card/95 backdrop-blur-md">
            <DialogHeader>
              <DialogTitle className="flex items-center gap-2">
                <span className="inline-flex h-8 w-8 items-center justify-center rounded-full border border-cyan-500/50 bg-cyan-500/20 text-cyan-700 dark:border-cyan-500/40 dark:bg-cyan-500/15 dark:text-cyan-300">
                  <FileSearch className="h-4 w-4" />
                </span>
                Request Content
              </DialogTitle>
              <DialogDescription>
                Queries top content through the Account360 proxy. Supports optional `@account-filter` scope.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-3">
              <div className="space-y-1">
                <label className="text-xs font-medium text-muted-foreground">Account filter (optional)</label>
                <Input
                  list="account-page-content-filter-options"
                  value={contentFilterInput}
                  onChange={(e) => setContentFilterInput(e.target.value)}
                  placeholder="@capital-one-financial @super-tag"
                  className="transition-all duration-200 focus-visible:ring-cyan-500/50"
                />
                {contentFilterChips.length > 0 && (
                  <div className="flex flex-wrap gap-1.5">
                    {contentFilterChips.map((tag) => (
                      <span key={`account-content-chip-${tag}`} className="inline-flex rounded-full border border-cyan-500/40 bg-cyan-500/15 px-2 py-0.5 text-[10px] text-cyan-700 dark:border-cyan-500/30 dark:bg-cyan-500/10 dark:text-cyan-300">
                        {tag}
                      </span>
                    ))}
                  </div>
                )}
                <datalist id="account-page-content-filter-options">
                  {accountFilterOptions.map((opt) => (
                    <option key={`account-content-filter-${opt.slug}`} value={`@${opt.slug}`}>
                      {opt.name}
                    </option>
                  ))}
                </datalist>
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium text-muted-foreground">Content query</label>
                <Textarea
                  value={contentPromptInput}
                  onChange={(e) => setContentPromptInput(e.target.value)}
                  placeholder="Find the best content for this account's next touch."
                  className="min-h-24 transition-all duration-200 focus-visible:ring-cyan-500/50"
                />
              </div>
              {actionError && <p className="text-xs text-red-500">{actionError}</p>}
              {Boolean(contentResult) && (
                <div className="max-h-64 overflow-y-auto rounded-md border border-border/60 bg-muted/20 p-3 text-xs whitespace-pre-wrap break-words">
                  {JSON.stringify(contentResult, null, 2)}
                </div>
              )}
            </div>
            <DialogFooter>
              <Button
                type="button"
                onClick={handleSubmitContentAction}
                disabled={contentRequestLoading}
                className="gap-2 transition-all duration-200 hover:translate-x-0.5"
              >
                {contentRequestLoading ? <Loader2 className="h-4 w-4 animate-spin" /> : <ArrowUpRight className="h-4 w-4" />}
                Request Content
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
    </Account360Shell>
  );
}

function OpportunitySentimentTab({ companyId }: { companyId: string }) {
  const { data: renewals } = useQuery({
    queryKey: ["company-renewals", companyId],
    queryFn: () => api.getCompanyRenewals(companyId),
    enabled: !!companyId,
  });
  const { data: sentiment } = useQuery({
    queryKey: ["company-sentiment-trends", companyId],
    queryFn: () => api.getSentimentTrends(companyId, { window: 90 }),
    enabled: !!companyId,
  });
  return (
    <>
      <div className="rounded-lg border bg-card">
        <div className="flex items-center justify-between border-b px-4 py-3">
          <h2 className="text-lg font-semibold">Renewals</h2>
          <Link to={`/accounts/${companyId}/opportunities`} className="text-sm text-primary hover:underline inline-flex items-center gap-1">
            View all <ExternalLink className="h-3.5 w-3.5" />
          </Link>
        </div>
        <div className="p-4">
          {(renewals?.renewals?.length ?? 0) > 0 ? (
            <ul className="space-y-2 text-sm">
              {renewals!.renewals.slice(0, 5).map((r) => (
                <li key={r.id} className="flex justify-between gap-2">
                  <span>{r.name}</span>
                  <span className="text-muted-foreground">
                    {(() => {
                      const termTs = Date.parse(r.termEndDate || "");
                      const daysUntil = Number.isFinite(termTs)
                        ? Math.max(0, Math.ceil((termTs - Date.now()) / (1000 * 60 * 60 * 24)))
                        : "—";
                      return `${daysUntil}d · $${(r.arr ?? 0).toLocaleString()}`;
                    })()}
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">No renewals.</p>
          )}
        </div>
      </div>
      <div className="rounded-lg border bg-card">
        <div className="flex items-center justify-between border-b px-4 py-3">
          <h2 className="text-lg font-semibold">Sentiment</h2>
          <Link to={`/accounts/${companyId}/sentiment`} className="text-sm text-primary hover:underline inline-flex items-center gap-1">
            View trends <ExternalLink className="h-3.5 w-3.5" />
          </Link>
        </div>
        <div className="p-4">
          {(sentiment?.timeseries?.length ?? 0) > 0 ? (
            <p className="text-sm">
              90-day avg sentiment: <strong>{(() => {
                const series = sentiment!.timeseries;
                const avgSent = series.reduce((sum, b) => sum + (b.avg_account_sentiment ?? 0), 0) / Math.max(1, series.length);
                return `${(avgSent * 100).toFixed(0)}%`;
              })()}</strong>
            </p>
          ) : (
            <p className="text-sm text-muted-foreground">No sentiment data yet.</p>
          )}
        </div>
      </div>
    </>
  );
}
