import { useState, useMemo, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { api } from "@/api/client";
import { useAuth } from "@/context/AuthContext";
import { LayoutDashboard, Loader2, ChevronRight, Search, TrendingUp, Sparkles, FileSearch, ArrowUpRight, Flame, Tag, User, CircleDot } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Checkbox } from "@/components/ui/checkbox";
import { Textarea } from "@/components/ui/textarea";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";
import { Account360PageSidebar, Account360SidebarFilterSelect } from "@/components/account360/Account360PageSidebar";
import { Account360Shell } from "@/components/account360/Account360Shell";

type AccountRecord = {
  id: string;
  name?: string;
  account_id?: string;
  fire_score?: number | null;
  qualified_condition?: string;
  qualified_trend?: string;
  engagement_status?: string;
  [key: string]: unknown;
};

type ShelfLifeRow = {
  id: string;
  name: string;
  accountName: string;
  stage: string;
  amount: number;
  closeDate: string | null;
  daysInStage: number;
  limitDays: number;
  status: "Healthy" | "At Risk" | "Stale";
  ratio: number;
};
type PipelineAccountRow = {
  id: string;
  name: string;
  pipeline: number;
  oppCount?: number;
  timeAdjustedCloseProbability?: number | null;
  topStage?: string;
  lastOpportunityCloseDate?: string | null;
  source: "endpoint" | "opportunities" | "accounts";
};

type ActivityGapRow = {
  id: string;
  name: string;
  days: number;
  fireScore: number | null;
  pipeline: number;
  stale?: boolean;
};
type FireGroup = "Hot" | "Warm" | "Cool" | "Cold";
type DetailPanel = "pipeline" | "signals" | "engagement" | "needs-activity" | "actions";
type PipelineViewFilter = "all" | "stale" | "at-risk" | "high-value" | "low-prob";

function formatCurrency(value: number): string {
  if (value >= 1_000_000) return `$${(value / 1_000_000).toFixed(1)}M`;
  if (value >= 1_000) return `$${(value / 1_000).toFixed(1)}K`;
  return new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", maximumFractionDigits: 0 }).format(value);
}

function formatProbabilityPct(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return "—";
  const pct = value <= 1 ? value * 100 : value;
  return `${Math.max(0, Math.min(100, pct)).toFixed(0)}%`;
}

function isAccountInScope(
  accountId: string | null | undefined,
  accountName: string | null | undefined,
  idSet: Set<string>,
  normalizedNameSet: Set<string>
): boolean {
  const idKey = accountId ? normalizeSalesforceId(String(accountId)) : "";
  if (idKey && idSet.has(idKey)) return true;
  const nameKey = accountName ? normalizeName(String(accountName)) : "";
  return !!nameKey && normalizedNameSet.has(nameKey);
}

function parseNumericValue(value: unknown): number | null {
  if (typeof value === "number" && Number.isFinite(value)) return value;
  if (typeof value !== "string") return null;
  const raw = value.trim();
  if (!raw) return null;
  const upper = raw.toUpperCase().replace(/,/g, "");
  const mult = upper.endsWith("M") ? 1_000_000 : upper.endsWith("K") ? 1_000 : upper.endsWith("B") ? 1_000_000_000 : 1;
  const cleaned = upper.replace(/[$\s]/g, "").replace(/[KMB]$/, "");
  const n = Number(cleaned);
  return Number.isFinite(n) ? n * mult : null;
}

function normalizeName(value: string): string {
  return value.toLowerCase().replace(/[^a-z0-9]/g, "");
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

function normalizeSalesforceId(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) return "";
  // SF IDs are commonly 15 or 18 chars; compare case-insensitive and by first 15.
  return trimmed.length >= 15 ? trimmed.slice(0, 15).toLowerCase() : trimmed.toLowerCase();
}

function getStringField(rec: Record<string, unknown>, keys: string[]): string {
  for (const key of keys) {
    const value = rec[key];
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return "";
}

function getNumberField(rec: Record<string, unknown>, keys: string[]): number | null {
  for (const key of keys) {
    const parsed = parseNumericValue(rec[key]);
    if (parsed != null) return parsed;
  }
  return null;
}

function getDateField(rec: Record<string, unknown>, keys: string[]): string | null {
  for (const key of keys) {
    const value = rec[key];
    if (typeof value === "string" && value) {
      const ts = Date.parse(value);
      if (!Number.isNaN(ts)) return value;
    }
  }
  return null;
}

function normalizeStage(stageRaw: string): string {
  const s = stageRaw.toLowerCase();
  if (s.includes("meeting")) return "Meeting Booked";
  if (s.includes("discovery")) return "Discovery";
  if (s.includes("tech")) return "Tech Alignment";
  if (s.includes("prove")) return "Prove Solution";
  return stageRaw || "Unknown";
}

function getStageLimitDays(stage: string): number {
  const s = stage.toLowerCase();
  if (s.includes("meeting")) return 30;
  if (s.includes("discovery")) return 90;
  if (s.includes("tech")) return 180;
  if (s.includes("prove")) return 90;
  return 90;
}

function median(values: number[]): number {
  if (values.length === 0) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  return sorted.length % 2 === 1 ? sorted[mid]! : (sorted[mid - 1]! + sorted[mid]!) / 2;
}

/** Ratio-only shelf life: Stale when ratio >= 1 (at or over stage limit), At Risk at 0.7. Stage limit is median days-in-stage per stage (API) or fixed fallback. */
function statusFromRatio(ratio: number): "Healthy" | "At Risk" | "Stale" {
  if (ratio >= 1) return "Stale";
  if (ratio >= 0.7) return "At Risk";
  return "Healthy";
}

function getAccountPipeline(rec: AccountRecord): number | null {
  const raw =
    (rec as { open_pipe?: unknown }).open_pipe ??
    (rec as { pipeline_amount?: unknown }).pipeline_amount ??
    (rec as { pipeline?: unknown }).pipeline ??
    (rec as { open_pipeline?: unknown }).open_pipeline ??
    null;
  const num = parseNumericValue(raw);
  return num != null && num >= 0 ? num : null;
}

function getFireScore(rec: AccountRecord): number | null {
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

function getFireGroup(rec: AccountRecord): FireGroup {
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

function parsePercentLike(value: unknown): number | null {
  const n = parseNumericValue(value);
  if (n == null || !Number.isFinite(n)) return null;
  if (n >= 0 && n <= 1) return n * 100;
  if (n < 0) return null;
  return n;
}

function parseSentimentWeight(value: unknown): number | null {
  if (typeof value === "number" && Number.isFinite(value)) {
    if (value >= 0 && value <= 1) return value;
    if (value > 1 && value <= 100) return value / 100;
  }
  if (typeof value === "string") {
    const raw = value.trim().toLowerCase();
    if (!raw) return null;
    if (["very positive", "highly positive"].includes(raw)) return 0.95;
    if (["positive", "good"].includes(raw)) return 0.8;
    if (["neutral", "mixed"].includes(raw)) return 0.5;
    if (["negative", "bad"].includes(raw)) return 0.25;
    if (["very negative", "highly negative"].includes(raw)) return 0.1;
    const parsed = parsePercentLike(raw);
    if (parsed != null) return Math.max(0, Math.min(1, parsed / 100));
  }
  return null;
}

function isLikelyPersonName(value: string): boolean {
  const v = value.trim();
  if (!v) return false;
  if (v.length > 60) return false;
  if (/https?:\/\//i.test(v)) return false;
  if (/[|/]/.test(v)) return false;
  if (/\d{3,}/.test(v)) return false;
  const words = v.split(/\s+/).filter(Boolean);
  if (words.length < 2 || words.length > 4) return false;
  return words.every((w) => /^[A-Za-z'.-]+$/.test(w));
}

function signalTokens(value: string): string[] {
  const stop = new Set([
    "the", "and", "for", "with", "that", "this", "from", "into", "your", "their", "have", "has", "was", "were",
    "will", "about", "after", "before", "next", "step", "signal", "actions", "action", "score", "demo", "mql",
  ]);
  return Array.from(
    new Set(
      value
        .toLowerCase()
        .replace(/https?:\/\/\S+/g, " ")
        .replace(/[^a-z0-9\s]/g, " ")
        .split(/\s+/)
        .map((w) => w.trim())
        .filter((w) => w.length >= 3 && !stop.has(w))
    )
  );
}

function extractFirstUrl(value: string): string | null {
  const match = value.match(/https?:\/\/[^\s)]+/i);
  return match ? match[0] : null;
}

function renderLinkedText(value: string) {
  const parts = value.split(/(https?:\/\/[^\s)]+)/gi).filter(Boolean);
  return (
    <>
      {parts.map((part, idx) => {
        if (/^https?:\/\//i.test(part)) {
          return (
            <a
              key={`link-${idx}-${part}`}
              href={part}
              target="_blank"
              rel="noreferrer"
              className="text-primary hover:underline break-all"
            >
              {part}
            </a>
          );
        }
        return <span key={`text-${idx}`}>{part}</span>;
      })}
    </>
  );
}

/** Territory dashboard. Behavior contract (layout, exclude-customers, pipeline list): see docs/ACCOUNT360_TERRITORY_IMPLEMENTATION_STATE.md. */
export function Account360TerritoryPage() {
  const { user } = useAuth();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const asUser = searchParams.get("as_user")?.trim() || searchParams.get("account_for")?.trim() || undefined;
  /** When owner-scoped, fetch all territory accounts (no artificial limit) so Needs Activity and left panel stay consistent. */
  const pageSize = asUser ?? user?.email ? 2000 : 200;

  const [query, setQuery] = useState("");
  const [excludeCustomers, setExcludeCustomers] = useState(true);
  const [qualifiedTrendFilter, setQualifiedTrendFilter] = useState<string>("all");
  const [qualifiedConditionFilter, setQualifiedConditionFilter] = useState<string>("all");
  const [engagementFilter, setEngagementFilter] = useState<string>("all");
  const [panelVisible, setPanelVisible] = useState(false);
  const [activeDetail, setActiveDetail] = useState<DetailPanel | null>(null);
  const [signalsAccountFocusKey, setSignalsAccountFocusKey] = useState<string | null>(null);
  const [signalsCardFocusKey, setSignalsCardFocusKey] = useState<string | null>(null);
  const [expandedFireGroups, setExpandedFireGroups] = useState<Record<FireGroup, boolean>>({
    Hot: false,
    Warm: false,
    Cool: false,
    Cold: false,
  });
  const [mqlSignalsWindowFilter, setMqlSignalsWindowFilter] = useState<30 | 90 | 180 | 365 | "all">("all");
  const [pipelineViewFilter, setPipelineViewFilter] = useState<PipelineViewFilter>("all");
  const [showLowSignalEvents, setShowLowSignalEvents] = useState(false);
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

  useEffect(() => {
    const id = requestAnimationFrame(() => setPanelVisible(true));
    return () => cancelAnimationFrame(id);
  }, []);
  useEffect(() => {
    setActiveDetail(null);
  }, []);
  useEffect(() => {
    if (activeDetail !== "signals" || !signalsCardFocusKey) return;
    const node = document.getElementById(`signal-card-${signalsCardFocusKey}`);
    if (!node) return;
    node.scrollIntoView({ behavior: "smooth", block: "center" });
  }, [activeDetail, signalsCardFocusKey]);
  const { data: kpisData, isLoading: kpisLoading } = useQuery({
    queryKey: ["account360-territory-kpis", asUser ?? ""],
    queryFn: () => api.getAccount360TerritoryKpis(asUser),
    retry: false,
  });
  const { data: pipelineAccountsData, isLoading: pipelineAccountsLoading } = useQuery({
    queryKey: ["account360-territory-accounts-pipeline", asUser ?? ""],
    queryFn: () => api.getAccount360TerritoryAccountsPipeline(asUser),
    retry: false,
  });
  const { data: shelfLifeData } = useQuery({
    queryKey: ["account360-territory-opportunity-shelf-life", asUser ?? ""],
    queryFn: () => api.getAccount360TerritoryOpportunityShelfLife(asUser),
    retry: false,
  });
  const { data: mqlsSignalsData } = useQuery({
    queryKey: ["account360-territory-mqls-signals", asUser ?? user?.email ?? "", 90],
    queryFn: () => api.getAccount360TerritoryMqlsSignals(asUser ?? user?.email ?? undefined, 90),
    enabled: !!(asUser ?? user?.email),
    retry: false,
  });
  const { data: ownerData, error: ownerError } = useQuery({
    queryKey: ["account360-owner", asUser ?? user?.email ?? ""],
    queryFn: () => api.getAccount360Owner(asUser ?? user!.email),
    enabled: !!(asUser ?? user?.email),
    retry: false,
  });

  const { data: accountData, isLoading: accountsLoading } = useQuery({
    queryKey: ["account360-territory-accounts", pageSize, asUser ?? "", query, excludeCustomers],
    queryFn: async () => {
      const opts = asUser ? { ownerEmail: asUser } : { unscoped: true };
      const primary = await api.getAccount360Accounts(1, pageSize, {
        ...opts,
        ...(query.trim() ? { query: query.trim() } : {}),
        excludeCustomers,
      });
      // Defensive fallback: if include-customers fetch returns empty unexpectedly, keep a non-empty scoped list.
      if (!excludeCustomers && (primary.records?.length ?? 0) === 0) {
        return api.getAccount360Accounts(1, pageSize, {
          ...opts,
          ...(query.trim() ? { query: query.trim() } : {}),
          excludeCustomers: true,
        });
      }
      return primary;
    },
    retry: false,
  });

  // Opportunities and tasks are Salesforce-backed via Customer360 generic entity/task APIs.
  const { data: oppEntity } = useQuery({
    queryKey: ["account360-territory-opps-entity"],
    queryFn: () => api.listEntities<Record<string, unknown>>("opportunities", 500, 0),
    retry: false,
  });

  const { data: taskData, isLoading: tasksLoading } = useQuery({
    queryKey: ["account360-territory-tasks"],
    queryFn: () => api.getTasks({ limit: 300, offset: 0 }),
    retry: false,
  });
  const { data: upcomingMeetingsData, isLoading: upcomingMeetingsLoading } = useQuery({
    queryKey: ["account360-territory-upcoming-meetings", asUser ?? user?.email ?? "", 7],
    queryFn: () => api.getAccount360TerritoryUpcomingMeetings(asUser ?? user?.email ?? undefined, 7),
    enabled: !!(asUser ?? user?.email),
    retry: false,
  });
  const { data: activityGapsData } = useQuery({
    queryKey: ["account360-territory-activity-gaps", asUser ?? user?.email ?? ""],
    queryFn: () => api.getAccount360TerritoryActivityGaps(asUser ?? user?.email ?? undefined),
    enabled: !!(asUser ?? user?.email),
    retry: false,
  });
  const isLoadingMeetings = (asUser ?? user?.email) ? upcomingMeetingsLoading : tasksLoading;

  const records = useMemo(() => {
    const rows = (accountData?.records ?? []) as AccountRecord[];
    rows.sort((a, b) => {
      const fa = getFireScore(a);
      const fb = getFireScore(b);
      if (fa != null && fb != null && fb !== fa) return fb - fa;
      if (fa != null && fb == null) return -1;
      if (fa == null && fb != null) return 1;
      return (a.name ?? "").localeCompare(b.name ?? "");
    });
    return rows;
  }, [accountData?.records]);
  const accountFilterOptions = useMemo(
    () =>
      records
        .map((r) => ({ name: r.name ?? "", slug: toAtFilterSlug(r.name ?? "") }))
        .filter((r) => r.name && r.slug)
        .filter((r, idx, arr) => arr.findIndex((x) => x.slug === r.slug) === idx)
        .slice(0, 300),
    [records]
  );
  const territorySourceIds = useMemo(() => {
    const ids = new Set<string>();
    records.forEach((r) => {
      const candidates = [r.id, r.account_id, (r as { source_id?: string }).source_id];
      candidates.forEach((id) => {
        if (typeof id === "string" && id.trim()) ids.add(id.trim());
      });
    });
    return Array.from(ids);
  }, [records]);
  const { data: territoryCustomer360ActivityData, isLoading: territoryCustomer360ActivityLoading } = useQuery({
    queryKey: ["account360-territory-customer360-activity", territorySourceIds.slice(0, 120).join("|")],
    queryFn: () =>
      api.getAccount360TerritoryCustomer360Activity({
        source: "salesforce",
        accountIds: territorySourceIds.slice(0, 120),
        maxAccounts: 120,
        perAccountLimit: 2,
      }),
    enabled: activeDetail === "signals" && territorySourceIds.length > 0,
    retry: false,
  });

  const filteredRecords = useMemo(() => {
    const q = query.trim().toLowerCase();
    return records.filter((r) => {
      const matchesQuery = !q || (r.name ?? "").toLowerCase().includes(q);
      if (!matchesQuery) return false;

      const qualifiedCondition = typeof r.qualified_condition === "string" ? r.qualified_condition.trim() : "";
      const qualifiedTrend = typeof r.qualified_trend === "string" ? r.qualified_trend.trim() : "";
      if (qualifiedTrendFilter !== "all" && qualifiedTrend.toLowerCase() !== qualifiedTrendFilter) return false;
      if (qualifiedConditionFilter !== "all" && qualifiedCondition.toLowerCase() !== qualifiedConditionFilter) return false;

      const engagementStatus = typeof r.engagement_status === "string" ? r.engagement_status.trim().toLowerCase() : "";
      if (engagementFilter !== "all" && engagementStatus !== engagementFilter) return false;

      return true;
    });
  }, [records, query, qualifiedTrendFilter, qualifiedConditionFilter, engagementFilter]);

  const qualifiedTrendOptions = useMemo(() => {
    const map = new Map<string, string>();
    records.forEach((r) => {
      const raw = typeof r.qualified_trend === "string" ? r.qualified_trend.trim() : "";
      if (!raw) return;
      const key = raw.toLowerCase();
      if (!map.has(key)) map.set(key, raw);
    });
    return Array.from(map.entries()).map(([value, label]) => ({ value, label }));
  }, [records]);

  const qualifiedConditionOptions = useMemo(() => {
    const map = new Map<string, string>();
    records.forEach((r) => {
      const raw = typeof r.qualified_condition === "string" ? r.qualified_condition.trim() : "";
      if (!raw) return;
      const key = raw.toLowerCase();
      if (!map.has(key)) map.set(key, raw);
    });
    return Array.from(map.entries()).map(([value, label]) => ({ value, label }));
  }, [records]);

  const engagementOptions = useMemo(() => {
    const map = new Map<string, string>();
    records.forEach((r) => {
      const raw = typeof r.engagement_status === "string" ? r.engagement_status.trim() : "";
      if (!raw) return;
      const key = raw.toLowerCase();
      if (!map.has(key)) map.set(key, raw);
    });
    return Array.from(map.entries()).map(([value, label]) => ({ value, label }));
  }, [records]);

  const groupedRecords = useMemo(() => {
    const groups: Record<FireGroup, AccountRecord[]> = {
      Hot: [],
      Warm: [],
      Cool: [],
      Cold: [],
    };
    filteredRecords.forEach((r) => {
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
  }, [filteredRecords]);

  const territoryIdSet = useMemo(() => {
    const set = new Set<string>();
    records.forEach((r) => {
      if (r.id) set.add(normalizeSalesforceId(String(r.id)));
      if (r.account_id) set.add(normalizeSalesforceId(String(r.account_id)));
      const source = (r as { source_id?: string }).source_id;
      if (source) set.add(normalizeSalesforceId(String(source)));
    });
    return set;
  }, [records]);

  const territoryNameSet = useMemo(() => {
    const set = new Set<string>();
    records.forEach((r) => {
      if (r.name) set.add(r.name.toLowerCase());
    });
    return set;
  }, [records]);
  const territoryNameNormalizedSet = useMemo(() => {
    const set = new Set<string>();
    records.forEach((r) => {
      if (r.name) set.add(normalizeName(r.name));
    });
    return set;
  }, [records]);

  const territoryAccountsIndex = useMemo(() => {
    type Indexed = { id: string; name: string; normalizedName: string; idKeys: string[] };
    const list: Indexed[] = records.map((r) => {
      const idKeys = [
        r.id ? normalizeSalesforceId(String(r.id)) : "",
        r.account_id ? normalizeSalesforceId(String(r.account_id)) : "",
        (r as { source_id?: string }).source_id ? normalizeSalesforceId(String((r as { source_id?: string }).source_id)) : "",
      ].filter(Boolean);
      return {
        id: r.id ?? r.account_id ?? "",
        name: r.name ?? "Unknown account",
        normalizedName: normalizeName(r.name ?? ""),
        idKeys,
      };
    });
    return list;
  }, [records]);

  const shelfLifeRows = useMemo<ShelfLifeRow[]>(() => {
    // Prefer Contract 3 endpoint (owner-scoped BQ shelf life): stage limit = median days per stage, status = ratio-only (Stale if ratio >= 1).
    const apiRows = shelfLifeData?.rows;
    if (apiRows && apiRows.length > 0) {
      return apiRows
        .filter((row) => {
          if (!excludeCustomers) return true;
          return isAccountInScope(row.accountId, row.accountName, territoryIdSet, territoryNameNormalizedSet);
        })
        .map((row) => {
          const limitDays = row.stageLimitDays;
          const ratio = limitDays > 0 ? row.daysInCurrentStage / limitDays : 0;
          return {
            id: row.opportunityId,
            name: row.opportunityName,
            accountName: row.accountName,
            stage: row.stage,
            amount: row.amount,
            closeDate: row.lastOpportunityCloseDate ?? null,
            daysInStage: row.daysInCurrentStage,
            limitDays,
            ratio,
            status: row.status as ShelfLifeRow["status"],
          };
        });
    }
    // Fallback: entities-based shelf life (filter by territory)
    const rawOpps = oppEntity?.data ?? [];
    const now = Date.now();
    const rows: ShelfLifeRow[] = [];
    rawOpps.forEach((opp) => {
      const accountId = getStringField(opp, ["account_id", "accountid", "company_id", "companyid", "source_id"]);
      const accountName = getStringField(opp, ["account_name", "company_name", "company"]);
      const normalizedAccountName = accountName ? normalizeName(accountName) : "";
      const inTerritory =
        (accountId && territoryIdSet.has(accountId.toLowerCase())) ||
        (accountName && territoryNameSet.has(accountName.toLowerCase())) ||
        (normalizedAccountName && territoryNameNormalizedSet.has(normalizedAccountName));
      if (!inTerritory) return;

      const name = getStringField(opp, ["name", "opportunity_name", "subject"]) || "Unnamed opportunity";
      const stage = normalizeStage(getStringField(opp, ["stage", "stage_name", "opportunity_stage"]) || "Unknown");
      const amount = getNumberField(opp, ["amount", "pipeline_amount", "prorated_arr", "arr"]) ?? 0;
      const closeDate = getDateField(opp, ["close_date", "closeDate", "expected_close_date"]);
      const stageEnteredAt = getDateField(opp, ["stage_entered_at", "stageEnteredAt"]);
      const createdAt = getDateField(opp, ["created_at", "createdAt", "sf_created_at", "sf_last_modified"]);
      const explicitDays = getNumberField(opp, ["days_in_stage", "daysInStage"]);
      const daysInStage =
        explicitDays != null
          ? Math.max(0, Math.round(explicitDays))
          : stageEnteredAt
            ? Math.max(0, Math.floor((now - Date.parse(stageEnteredAt)) / (1000 * 60 * 60 * 24)))
            : createdAt
              ? Math.max(0, Math.floor((now - Date.parse(createdAt)) / (1000 * 60 * 60 * 24)))
              : 0;
      const limitDays = getStageLimitDays(stage);
      const ratio = limitDays > 0 ? daysInStage / limitDays : 0;
      rows.push({
        id: getStringField(opp, ["id"]) || `${name}-${accountName}`,
        name,
        accountName: accountName || "Unknown account",
        stage,
        amount,
        closeDate,
        daysInStage,
        limitDays,
        ratio,
        status: statusFromRatio(ratio),
      });
    });
    rows.sort((a, b) => b.ratio - a.ratio || b.daysInStage - a.daysInStage);
    const trimmed = rows.slice(0, 14);
    // Per-stage median as limit (ratio-only status)
    const daysByStage: Record<string, number[]> = {};
    trimmed.forEach((r) => {
      if (!daysByStage[r.stage]) daysByStage[r.stage] = [];
      daysByStage[r.stage].push(r.daysInStage);
    });
    const medianLimitByStage: Record<string, number> = {};
    Object.keys(daysByStage).forEach((stage) => {
      const m = median(daysByStage[stage]);
      medianLimitByStage[stage] = m > 0 ? m : getStageLimitDays(stage);
    });
    return trimmed.map((r) => {
      const limitDays = medianLimitByStage[r.stage] ?? r.limitDays;
      const ratio = limitDays > 0 ? r.daysInStage / limitDays : 0;
      return { ...r, limitDays, ratio, status: statusFromRatio(ratio) };
    });
  }, [shelfLifeData?.rows, oppEntity?.data, territoryIdSet, territoryNameSet, territoryNameNormalizedSet, excludeCustomers]);

  const upcomingMeetings = useMemo(() => {
    const fromEndpoint = upcomingMeetingsData?.rows;
    if (fromEndpoint && fromEndpoint.length > 0) {
      return fromEndpoint.map((m) => ({
        id: m.meetingId,
        title: m.subject,
        dueDate: m.activityDate,
        accountName: m.accountName,
        meetingType: m.meetingType,
        prepNotes: m.prepNotes,
      }));
    }
    const tasks = taskData?.tasks ?? [];
    const now = Date.now();
    const week = now + 7 * 24 * 60 * 60 * 1000;
    return tasks
      .filter((t) => {
        if (!t.dueDate) return false;
        const ts = Date.parse(t.dueDate);
        if (Number.isNaN(ts) || ts < now || ts > week) return false;
        const title = (t.title ?? "").toLowerCase();
        return (
          title.includes("meeting") ||
          title.includes("call") ||
          title.includes("review") ||
          title.includes("kickoff") ||
          title.includes("sync") ||
          title.includes("poc")
        );
      })
      .sort((a, b) => Date.parse(a.dueDate ?? "") - Date.parse(b.dueDate ?? ""))
      .slice(0, 8)
      .map((t) => ({ id: t.id, title: t.title ?? "", dueDate: t.dueDate ?? null, accountName: null, meetingType: null, prepNotes: null }));
  }, [upcomingMeetingsData?.rows, taskData?.tasks]);

  const activityGaps = useMemo<ActivityGapRow[]>(() => {
    const fromEndpoint = activityGapsData?.rows;
    if (fromEndpoint && fromEndpoint.length > 0) {
      return fromEndpoint.map((g) => ({
        id: g.accountId || g.accountName,
        name: g.accountName,
        days: g.daysSinceLastActivity,
        fireScore: g.fireScore ?? null,
        pipeline: g.pipelineValue ?? 0,
        stale: g.stale,
      }));
    }
    const now = Date.now();
    const rows = records
      .map((r) => {
        const rawDays =
          getNumberField(r as Record<string, unknown>, [
            "days_since_last_activity",
            "inactivity_days",
            "days_since_activity",
            "activity_gap_days",
          ]) ?? null;
        const lastActivity = getDateField(r as Record<string, unknown>, ["last_activity_at", "lastActivityAt"]);
        const days =
          rawDays != null
            ? Math.max(0, Math.round(rawDays))
            : lastActivity
              ? Math.max(0, Math.floor((now - Date.parse(lastActivity)) / (1000 * 60 * 60 * 24)))
              : null;
        return {
          id: r.id,
          name: r.name ?? "Unnamed",
          days,
          fireScore: getFireScore(r),
          pipeline: getAccountPipeline(r),
          stale: false,
        };
      })
      .filter((r) => r.days != null)
      .sort((a, b) => (b.days ?? 0) - (a.days ?? 0) || (b.pipeline ?? 0) - (a.pipeline ?? 0));
    return rows.slice(0, 10).map((r) => ({
      id: r.id,
      name: r.name,
      days: r.days ?? 0,
      fireScore: r.fireScore ?? null,
      pipeline: r.pipeline ?? 0,
      stale: false,
    }));
  }, [activityGapsData?.rows, records]);

  // BEHAVIOR CONTRACT: See docs/ACCOUNT360_TERRITORY_IMPLEMENTATION_STATE.md "Behavior contract (do not regress)".
  // Exclude customers CHECKED => pipeline list = only accounts in left panel (prospects). UNCHECKED => all endpoint-2 rows (prospects + customers).
  const activePipelineAccounts = useMemo<PipelineAccountRow[]>(() => {
    const endpointRows = pipelineAccountsData?.rows ?? [];
    if (endpointRows.length > 0) {
      const rows = excludeCustomers
        ? endpointRows.filter((row) => {
            const idMatch = row.accountId ? territoryIdSet.has(normalizeSalesforceId(String(row.accountId))) : false;
            const nameMatch = row.accountName ? territoryNameNormalizedSet.has(normalizeName(row.accountName)) : false;
            return idMatch || nameMatch;
          })
        : endpointRows;
      return rows.map((row) => ({
        id: row.accountId,
        name: row.accountName,
        pipeline: row.totalPipelineValue,
        oppCount: row.openOpportunityCount,
        timeAdjustedCloseProbability: row.timeAdjustedCloseProbability ?? null,
        topStage: row.topStage,
        lastOpportunityCloseDate: row.lastOpportunityCloseDate,
        source: "endpoint",
      }));
    }
    const rawOpps = oppEntity?.data ?? [];
    const grouped = new Map<string, PipelineAccountRow>();

    // Preferred source: opportunities (Salesforce-backed via Customer360 sync).
    rawOpps.forEach((opp) => {
      const accountId = getStringField(opp, [
        "account_id",
        "accountid",
        "company_id",
        "companyid",
        "source_id",
        "accountid__c",
        "account_source_id",
      ]);
      const accountName = getStringField(opp, ["account_name", "company_name", "company"]);
      const normalizedAccountName = accountName ? normalizeName(accountName) : "";
      const normalizedAccountId = accountId ? normalizeSalesforceId(accountId) : "";

      let resolvedAccount: { id: string; name: string } | null = null;

      // 1) Exact ID match against known territory account ids.
      if (normalizedAccountId && territoryIdSet.has(normalizedAccountId)) {
        const exact = territoryAccountsIndex.find((a) => a.idKeys.includes(normalizedAccountId));
        if (exact) resolvedAccount = { id: exact.id || normalizedAccountId, name: exact.name };
      }
      // 2) Exact normalized name match.
      if (!resolvedAccount && normalizedAccountName && territoryNameNormalizedSet.has(normalizedAccountName)) {
        const exactName = territoryAccountsIndex.find((a) => a.normalizedName === normalizedAccountName);
        if (exactName) resolvedAccount = { id: exactName.id || normalizedAccountName, name: exactName.name };
      }
      // 3) Fuzzy name containment match (handles legal suffix/name shape drift).
      if (!resolvedAccount && normalizedAccountName) {
        const fuzzy = territoryAccountsIndex.find(
          (a) =>
            a.normalizedName &&
            (a.normalizedName.includes(normalizedAccountName) || normalizedAccountName.includes(a.normalizedName))
        );
        if (fuzzy) resolvedAccount = { id: fuzzy.id || normalizedAccountName, name: fuzzy.name };
      }

      if (!resolvedAccount) return;
      const amount = getNumberField(opp, ["amount", "pipeline_amount", "prorated_arr", "arr"]) ?? 0;
      if (amount <= 0) return;
      const key = resolvedAccount.id || accountId || accountName || getStringField(opp, ["id"]);
      if (!key) return;
      const name = resolvedAccount.name || accountName || "Unknown account";
      const current = grouped.get(key);
      if (!current) {
        grouped.set(key, { id: key, name, pipeline: amount, oppCount: 1, source: "opportunities" });
      } else {
        current.pipeline += amount;
        current.oppCount = (current.oppCount ?? 0) + 1;
      }
    });

    const fromOpps = Array.from(grouped.values()).sort((a, b) => b.pipeline - a.pipeline);
    if (fromOpps.length > 0) return fromOpps;

    // Fallback: account-level pipeline fields when opp rows are unavailable.
    return records
      .map((r) => ({ id: r.id, name: r.name ?? "Unnamed", pipeline: getAccountPipeline(r) ?? 0, source: "accounts" as const }))
      .filter((r) => r.pipeline > 0)
      .sort((a, b) => b.pipeline - a.pipeline);
  }, [pipelineAccountsData?.rows, excludeCustomers, territoryIdSet, territoryNameNormalizedSet, oppEntity?.data, territoryAccountsIndex, records]);
  const accountIdByNormalizedName = useMemo(() => {
    const map = new Map<string, string>();
    records.forEach((r) => {
      const id = r.id ?? r.account_id ?? "";
      const name = r.name ?? "";
      const key = normalizeName(name);
      if (id && key && !map.has(key)) map.set(key, id);
    });
    activePipelineAccounts.forEach((a) => {
      const key = normalizeName(a.name ?? "");
      if (a.id && key && !map.has(key)) map.set(key, a.id);
    });
    return map;
  }, [records, activePipelineAccounts]);
  const getAccountHrefByName = (name: string | null | undefined): string | null => {
    if (!name) return null;
    const id = accountIdByNormalizedName.get(normalizeName(name));
    return id ? `/account360/accounts/${id}` : null;
  };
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
  const shelfLifeByAccount = useMemo(() => {
    const map = new Map<string, { worst: ShelfLifeRow; staleCount: number; atRiskCount: number; topRows: ShelfLifeRow[] }>();
    shelfLifeRows.forEach((row) => {
      const key = normalizeName(row.accountName || "");
      const current = map.get(key);
      const severity = row.status === "Stale" ? 2 : row.status === "At Risk" ? 1 : 0;
      if (!current) {
        map.set(key, {
          worst: row,
          staleCount: row.status === "Stale" ? 1 : 0,
          atRiskCount: row.status === "At Risk" ? 1 : 0,
          topRows: [row],
        });
        return;
      }
      const currentSeverity = current.worst.status === "Stale" ? 2 : current.worst.status === "At Risk" ? 1 : 0;
      if (severity > currentSeverity || (severity === currentSeverity && row.ratio > current.worst.ratio)) {
        current.worst = row;
      }
      if (row.status === "Stale") current.staleCount += 1;
      if (row.status === "At Risk") current.atRiskCount += 1;
      current.topRows.push(row);
      current.topRows.sort((a, b) => {
        const sa = a.status === "Stale" ? 2 : a.status === "At Risk" ? 1 : 0;
        const sb = b.status === "Stale" ? 2 : b.status === "At Risk" ? 1 : 0;
        if (sb !== sa) return sb - sa;
        return b.ratio - a.ratio;
      });
      current.topRows = current.topRows.slice(0, 3);
    });
    return map;
  }, [shelfLifeRows]);
  const displayedStageForecast = useMemo(() => {
    const pipelineByStage = kpisData?.pipelineByStage ?? [];
    if (!excludeCustomers) return pipelineByStage;
    const stageOrder = ["Meeting Booked", "Discovery", "Technical Alignment", "Prove Solution", "Proposal", "Negotiation", "Closing", "Closed"];
    const byStage = new Map(stageOrder.map((s) => [s, { stage: s, opportunityCount: 0, pipelineAmount: 0, expectedClosedAmount: 0 }]));
    activePipelineAccounts.forEach((a) => {
      const stage = a.topStage && byStage.has(a.topStage) ? a.topStage : "Discovery";
      const current = byStage.get(stage)!;
      const oppCount = a.oppCount ?? 0;
      const pipeline = a.pipeline ?? 0;
      const p = a.timeAdjustedCloseProbability != null ? (a.timeAdjustedCloseProbability > 1 ? a.timeAdjustedCloseProbability / 100 : a.timeAdjustedCloseProbability) : null;
      current.opportunityCount += oppCount;
      current.pipelineAmount += pipeline;
      if (p != null && Number.isFinite(p)) current.expectedClosedAmount += pipeline * p;
    });
    return stageOrder.map((stage) => {
      const v = byStage.get(stage)!;
      return {
        stage,
        opportunityCount: v.opportunityCount,
        pipelineAmount: v.pipelineAmount,
        weightedAdjustedProbability: v.pipelineAmount > 0 ? v.expectedClosedAmount / v.pipelineAmount : null,
        expectedClosedAmount: v.expectedClosedAmount || 0,
      };
    });
  }, [excludeCustomers, kpisData?.pipelineByStage, activePipelineAccounts]);
  const stageTotal = displayedStageForecast.reduce((sum, s) => sum + (s.pipelineAmount ?? 0), 0);
  /** Format API date to a display string. BQ/JSON can return date as object; never render [object Object]. */
  const formatSignalDate = (d: unknown): string => {
    if (d == null) return "—";
    if (typeof d === "string") return d.slice(0, 10);
    if (typeof d === "object" && d !== null && "value" in d) return String((d as { value: unknown }).value).slice(0, 10);
    if (d instanceof Date) return d.toISOString().slice(0, 10);
    const s = String(d);
    return s.length > 10 || s.includes("object") ? "—" : s;
  };
  /** MQL/Signals panel: only show person-level rows from the prospect API. Normalize productTags and signalDate; flag rows whose account has active pipeline. */
  const mqlsSignalsRows = useMemo(() => {
    const apiRows = mqlsSignalsData?.rows;
    if (!apiRows || apiRows.length === 0) return [];
    const pipelineIdSet = new Set(activePipelineAccounts.map((a) => normalizeSalesforceId(a.id)));
    const pipelineNameSet = new Set(activePipelineAccounts.map((a) => normalizeName(a.name ?? "")));
    const toTag = (t: unknown): string => (typeof t === "string" ? t : (t && typeof t === "object" && "name" in t ? String((t as { name: string }).name) : String(t ?? "")));
    return apiRows
      .filter((row) => {
        if (!excludeCustomers) return true;
        return isAccountInScope((row as { accountId?: string | null }).accountId ?? null, row.accountName ?? null, territoryIdSet, territoryNameNormalizedSet);
      })
      .map((row, i) => {
      const accountId = (row as { accountId?: string }).accountId ?? null;
      const company = row.accountName ?? null;
      const synthesisOriginRaw =
        (row as { signalOrigin?: string | null; signalSource?: string | null }).signalOrigin ??
        (row as { signalOrigin?: string | null; signalSource?: string | null }).signalSource ??
        null;
      const hasActivePipeline =
        (accountId && pipelineIdSet.has(normalizeSalesforceId(accountId))) ||
        (company && pipelineNameSet.has(normalizeName(company)));
      const rowTopContent = Array.isArray(
        (row as {
          topContentRecommendations?: Array<{
            title?: string | null;
            url?: string | null;
            snippet?: string | null;
            similarity?: number | null;
          }> | null;
        }).topContentRecommendations
      )
        ? (
            (row as {
              topContentRecommendations: Array<{
                title?: string | null;
                url?: string | null;
                snippet?: string | null;
                similarity?: number | null;
              }>;
            }).topContentRecommendations ?? []
          )
            .map((item) => ({
              title: typeof item?.title === "string" && item.title.trim() ? item.title.trim() : null,
              url: typeof item?.url === "string" ? item.url.trim() : "",
              snippet: typeof item?.snippet === "string" && item.snippet.trim() ? item.snippet.trim() : null,
              similarity: Number.isFinite(Number(item?.similarity)) ? Number(item?.similarity) : null,
            }))
            .filter((item) => Boolean(item.url))
            .slice(0, 3)
        : [];
      return {
        id: (row as { prospectId?: string }).prospectId ? `${(row as { prospectId?: string }).prospectId}-${i}` : `${row.accountId}-${formatSignalDate(row.signalDate)}-${i}`,
        fromApi: true as const,
        displayName: row.contactOrLeadName ?? row.accountName ?? "Unknown",
        company,
        role: (row as { role?: string | null }).role ?? null,
        detail: row.signalSummary ?? row.signalType ?? "",
        productTags: Array.isArray((row as { productTags?: unknown }).productTags)
          ? ((row as { productTags?: unknown }).productTags as unknown[]).map(toTag).filter(Boolean)
          : null,
        signalDate: formatSignalDate(row.signalDate),
        score: row.score,
        source: row.source,
        synthesisOrigin: synthesisOriginRaw ? String(synthesisOriginRaw) : null,
        synthesisPeople:
          Array.isArray((row as { synthesisPeople?: unknown }).synthesisPeople) &&
          (row as { synthesisPeople?: unknown[] }).synthesisPeople
            ? ((row as { synthesisPeople?: unknown[] }).synthesisPeople ?? [])
                .map((name) => String(name ?? "").trim())
                .filter((name) => Boolean(name) && isLikelyPersonName(name))
                .slice(0, 12)
            : [],
        synthesisCallTitle:
          (row as { synthesisCallTitle?: string | null }).synthesisCallTitle != null
            ? String((row as { synthesisCallTitle?: string | null }).synthesisCallTitle).trim()
            : "",
        synthesisCallUrl:
          (row as { synthesisCallUrl?: string | null }).synthesisCallUrl != null
            ? String((row as { synthesisCallUrl?: string | null }).synthesisCallUrl).trim()
            : "",
        topContentRecommendations: rowTopContent,
        recencyWindow: (row as { recencyWindow?: number | null }).recencyWindow ?? null,
        actionTypeLabel: (row as { actionTypeLabel?: string | null }).actionTypeLabel ?? row.signalType ?? null,
        hasActivePipeline,
        prospectStatus: (row as { prospectStatus?: string | null }).prospectStatus ?? null,
        daysPastNeedsActivity: (row as { daysPastNeedsActivity?: number | null }).daysPastNeedsActivity ?? null,
        accountId: accountId ?? undefined,
      };
    });
  }, [mqlsSignalsData?.rows, activePipelineAccounts, excludeCustomers, territoryIdSet, territoryNameNormalizedSet]);
  /** Prospects in "Needs Activity" status (from MQL/signals API); used to build account-level view. */
  const needsActivityRows = useMemo(() => {
    return mqlsSignalsRows
      .filter((s) => {
        const status = "prospectStatus" in s ? String(s.prospectStatus ?? "").trim().toLowerCase() : "";
        return status.includes("needs activity");
      })
      .sort((a, b) => {
        const da = "daysPastNeedsActivity" in a && a.daysPastNeedsActivity != null ? a.daysPastNeedsActivity : -1;
        const db = "daysPastNeedsActivity" in b && b.daysPastNeedsActivity != null ? b.daysPastNeedsActivity : -1;
        return db - da;
      });
  }, [mqlsSignalsRows]);
  /** Total prospects per account (from full MQL/signals feed) for compliance rate. */
  const totalProspectsByAccountKey = useMemo(() => {
    const map = new Map<string, number>();
    mqlsSignalsRows.forEach((s) => {
      const id = "accountId" in s && s.accountId ? normalizeSalesforceId(s.accountId) : null;
      const name = s.company ?? "";
      const key = id ?? normalizeName(name);
      map.set(key, (map.get(key) ?? 0) + 1);
    });
    return map;
  }, [mqlsSignalsRows]);

  /** Account-level Needs Activity (Meridian-style): one row per account with ≥1 prospect in Needs Activity. */
  const needsActivityByAccount = useMemo(() => {
    type AccRow = {
      accountId: string | null;
      accountName: string;
      recencyDays: number | null;
      prospectCount: number;
      totalProspects: number;
      complianceRate: number | null;
      statusLine: string;
      hasActivePipeline: boolean;
      mqlCount: number;
      fireScore: number | null;
      pipeline: number | null;
      addressableTAM: null;
      trend: string | null;
      qualifiedCondition: string | null;
      implicitCount: number;
    };
    const activityGapFallbackByAccountKey = new Map<string, number>();
    const now = Date.now();
    const msInDay = 1000 * 60 * 60 * 24;
    const latestTsByAccountKey = new Map<string, number>();
    const trackLatest = (key: string, ts: number | null) => {
      if (!key || ts == null || Number.isNaN(ts)) return;
      const prev = latestTsByAccountKey.get(key);
      if (prev == null || ts > prev) latestTsByAccountKey.set(key, ts);
    };
    records.forEach((r) => {
      const idKey = normalizeSalesforceId(String(r.id ?? r.account_id ?? ""));
      const nameKey = normalizeName(String(r.name ?? ""));
      [
        "last_activity_at",
        "lastActivityAt",
        "last_meeting_at",
        "lastMeetingAt",
        "last_touch_at",
        "lastTouchAt",
        "sf_last_modified",
        "lastmodifieddate",
        "updated_at",
        "updatedAt",
      ].forEach((k) => {
        const raw = (r as Record<string, unknown>)[k];
        if (typeof raw !== "string" || !raw) return;
        const ts = Date.parse(raw);
        if (!Number.isNaN(ts)) {
          if (idKey) trackLatest(idKey, ts);
          if (nameKey) trackLatest(nameKey, ts);
        }
      });
    });
    (oppEntity?.data ?? []).forEach((opp) => {
      const accountId = normalizeSalesforceId(getStringField(opp, ["account_id", "accountid", "company_id", "companyid", "source_id"]));
      const accountName = normalizeName(getStringField(opp, ["account_name", "company_name", "company"]));
      [
        "last_activity_at",
        "lastActivityAt",
        "stage_entered_at",
        "sf_last_modified",
        "lastmodifieddate",
        "updated_at",
        "updatedAt",
      ].forEach((k) => {
        const raw = opp[k];
        if (typeof raw !== "string" || !raw) return;
        const ts = Date.parse(raw);
        if (!Number.isNaN(ts)) {
          if (accountId) trackLatest(accountId, ts);
          if (accountName) trackLatest(accountName, ts);
        }
      });
    });
    (activityGapsData?.rows ?? []).forEach((g) => {
      const idKey = normalizeSalesforceId(String(g.accountId ?? ""));
      const nameKey = normalizeName(String(g.accountName ?? ""));
      if (Number.isFinite(g.daysSinceLastActivity)) {
        if (idKey) activityGapFallbackByAccountKey.set(idKey, g.daysSinceLastActivity);
        if (nameKey) activityGapFallbackByAccountKey.set(nameKey, g.daysSinceLastActivity);
      }
    });
    latestTsByAccountKey.forEach((ts, key) => {
      if (!activityGapFallbackByAccountKey.has(key)) {
        activityGapFallbackByAccountKey.set(key, Math.max(0, Math.floor((now - ts) / msInDay)));
      }
    });
    const byKey = new Map<string, { prospects: typeof needsActivityRows; accountName: string; accountId: string | null }>();
    needsActivityRows.forEach((s) => {
      const id = "accountId" in s && s.accountId ? normalizeSalesforceId(s.accountId) : null;
      const name = s.company ?? "Unknown account";
      const key = id ?? normalizeName(name);
      if (!byKey.has(key)) {
        byKey.set(key, { prospects: [], accountName: name, accountId: id });
      }
      const entry = byKey.get(key)!;
      entry.prospects.push(s);
      if (s.company) entry.accountName = s.company;
    });
    const recordById = new Map(records.map((r) => [normalizeSalesforceId(String(r.id ?? r.account_id ?? "")), r]));
    const recordByName = new Map(records.map((r) => [normalizeName(r.name ?? ""), r]));
    const pipelineByAccountId = new Map(activePipelineAccounts.map((a) => [normalizeSalesforceId(a.id), a]));
    const pipelineByName = new Map(activePipelineAccounts.map((a) => [normalizeName(a.name ?? ""), a]));

    const rows: AccRow[] = [];
    byKey.forEach(({ prospects, accountName, accountId }) => {
      const recencyDays = prospects.reduce<number | null>((max, p) => {
        const d = "daysPastNeedsActivity" in p && p.daysPastNeedsActivity != null ? p.daysPastNeedsActivity : null;
        if (d == null) return max;
        if (max == null) return d;
        return Math.max(max, d);
      }, null);
      const statusLine =
        prospects.length > 1
          ? `${prospects.length} contacts in Needs Activity`
          : (prospects[0]?.detail && prospects[0].detail.slice(0, 60)) || "Needs touch";
      const hasActivePipeline = prospects.some((p) => p.hasActivePipeline);
      const mqlCount = prospects.filter((p) => (p.actionTypeLabel ?? "").toLowerCase().includes("mql")).length;
      const normId = accountId ? normalizeSalesforceId(accountId) : null;
      const normName = normalizeName(accountName);
      const rec = normId ? recordById.get(normId) : recordByName.get(normName);
      const fireScore = rec != null ? getFireScore(rec) : null;
      const qualifiedTrend = rec != null && typeof (rec as { qualified_trend?: string }).qualified_trend === "string" ? (rec as { qualified_trend: string }).qualified_trend.trim() : null;
      const qualifiedCondition = rec != null && typeof (rec as { qualified_condition?: string }).qualified_condition === "string" ? (rec as { qualified_condition: string }).qualified_condition.trim() : null;
      const pipeRow = normId ? pipelineByAccountId.get(normId) : pipelineByName.get(normName);
      const pipeline = pipeRow ? pipeRow.pipeline : (rec ? getAccountPipeline(rec) : null);
      const key = normId ?? normName;
      const totalProspects = totalProspectsByAccountKey.get(key) ?? prospects.length;
      const complianceRate = totalProspects > 0 ? Math.round((1 - prospects.length / totalProspects) * 100) : null;
      const fallbackActivityGap = (normId ? activityGapFallbackByAccountKey.get(normId) : undefined) ?? activityGapFallbackByAccountKey.get(normName);
      const implicitCount = Math.max(0, prospects.length - mqlCount);
      rows.push({
        accountId,
        accountName,
        recencyDays: recencyDays ?? fallbackActivityGap ?? null,
        prospectCount: prospects.length,
        totalProspects,
        complianceRate,
        statusLine,
        hasActivePipeline,
        mqlCount,
        fireScore,
        pipeline,
        addressableTAM: null,
        trend: qualifiedTrend || null,
        qualifiedCondition: qualifiedCondition || null,
        implicitCount,
      });
    });
    rows.sort((a, b) => (b.recencyDays ?? 0) - (a.recencyDays ?? 0));
    return rows;
  }, [needsActivityRows, records, activePipelineAccounts, totalProspectsByAccountKey, activityGapsData?.rows, oppEntity?.data]);
  const mqlsSignalsMissingFields = mqlsSignalsData?.missingFields ?? [];
  const hasMqlsSignalsFromApi = (mqlsSignalsData?.rows?.length ?? 0) > 0;
  const totalProspectsForOwner = mqlsSignalsData && "totalProspectsForOwner" in mqlsSignalsData ? (mqlsSignalsData as { totalProspectsForOwner?: number }).totalProspectsForOwner : undefined;
  const mqlsSignalsRowsFiltered = useMemo(() => {
    if (mqlSignalsWindowFilter === "all") return mqlsSignalsRows;
    // Window chips are cumulative ranges (e.g., 365d includes 30/90/180 buckets).
    return mqlsSignalsRows.filter((s) => {
      const bucket = "recencyWindow" in s ? s.recencyWindow : null;
      return bucket != null && bucket <= mqlSignalsWindowFilter;
    });
  }, [mqlsSignalsRows, mqlSignalsWindowFilter]);
  const hiddenSynthesisByCustomerGateCount = useMemo(() => {
    if (!excludeCustomers) return 0;
    const apiRows = mqlsSignalsData?.rows ?? [];
    return apiRows.filter((row) => {
      if (row.source !== "hivemind_signal_synthesis") return false;
      return !isAccountInScope(
        (row as { accountId?: string | null }).accountId ?? null,
        row.accountName ?? null,
        territoryIdSet,
        territoryNameNormalizedSet
      );
    }).length;
  }, [excludeCustomers, mqlsSignalsData?.rows, territoryIdSet, territoryNameNormalizedSet]);
  const engagementRows = useMemo(() => {
    const now = Date.now();
    const msInDay = 1000 * 60 * 60 * 24;
    const daysFromTs = (ts: number | null): number | null =>
      ts != null && Number.isFinite(ts) ? Math.max(0, Math.floor((now - ts) / msInDay)) : null;
    const toTs = (value: unknown): number | null => {
      if (!value) return null;
      if (value instanceof Date) return Number.isNaN(value.getTime()) ? null : value.getTime();
      if (typeof value === "string") {
        const ts = Date.parse(value);
        return Number.isNaN(ts) ? null : ts;
      }
      if (typeof value === "object" && value !== null && "value" in value) {
        const raw = String((value as { value: unknown }).value);
        const ts = Date.parse(raw);
        return Number.isNaN(ts) ? null : ts;
      }
      return null;
    };
    const activityDaysMap = new Map<string, number>();
    (activityGapsData?.rows ?? []).forEach((row) => {
      const byId = normalizeSalesforceId(String(row.accountId ?? ""));
      const byName = normalizeName(String(row.accountName ?? ""));
      if (Number.isFinite(row.daysSinceLastActivity)) {
        if (byId) activityDaysMap.set(byId, row.daysSinceLastActivity);
        if (byName) activityDaysMap.set(byName, row.daysSinceLastActivity);
      }
    });
    const latestTsByAccount = new Map<string, number>();
    const trackLatestTs = (key: string, ts: number) => {
      if (!key || Number.isNaN(ts)) return;
      const prev = latestTsByAccount.get(key);
      if (prev == null || ts > prev) latestTsByAccount.set(key, ts);
    };
    const accountDateKeys = [
      "last_activity_at",
      "lastActivityAt",
      "last_meeting_at",
      "lastMeetingAt",
      "last_touch_at",
      "lastTouchAt",
      "last_engagement_at",
      "lastEngagementAt",
      "last_event_at",
      "lastEventAt",
      "sf_last_modified",
      "lastmodifieddate",
      "updated_at",
      "updatedAt",
      "created_at",
      "createdAt",
    ];
    records.forEach((r) => {
      const rec = r as Record<string, unknown>;
      const idKey = normalizeSalesforceId(String(r.id ?? r.account_id ?? ""));
      const nameKey = normalizeName(String(r.name ?? ""));
      accountDateKeys.forEach((k) => {
        const raw = rec[k];
        if (typeof raw === "string" && raw) {
          const ts = Date.parse(raw);
          if (!Number.isNaN(ts)) {
            if (idKey) trackLatestTs(idKey, ts);
            if (nameKey) trackLatestTs(nameKey, ts);
          }
        }
      });
    });
    const oppDateKeys = [
      "last_activity_at",
      "lastActivityAt",
      "last_activity_date",
      "lastActivityDate",
      "last_touch_at",
      "lastTouchAt",
      "sf_last_modified",
      "lastmodifieddate",
      "updated_at",
      "updatedAt",
      "created_at",
      "createdAt",
      "stage_entered_at",
    ];
    (oppEntity?.data ?? []).forEach((opp) => {
      const accountId = getStringField(opp, ["account_id", "accountid", "company_id", "companyid", "source_id"]);
      const accountName = getStringField(opp, ["account_name", "company_name", "company"]);
      const idKey = normalizeSalesforceId(accountId);
      const nameKey = normalizeName(accountName);
      oppDateKeys.forEach((k) => {
        const raw = opp[k];
        if (typeof raw === "string" && raw) {
          const ts = Date.parse(raw);
          if (!Number.isNaN(ts)) {
            if (idKey) trackLatestTs(idKey, ts);
            if (nameKey) trackLatestTs(nameKey, ts);
          }
        }
      });
    });
    mqlsSignalsRows.forEach((row) => {
      const ts = toTs(row.signalDate);
      if (ts == null) return;
      const idKey = row.accountId ? normalizeSalesforceId(String(row.accountId)) : "";
      const nameKey = normalizeName(String(row.company ?? ""));
      if (idKey) trackLatestTs(idKey, ts);
      if (nameKey) trackLatestTs(nameKey, ts);
    });
    activePipelineAccounts.forEach((row) => {
      const ts = toTs(row.lastOpportunityCloseDate ?? null);
      if (ts == null) return;
      const idKey = normalizeSalesforceId(String(row.id ?? ""));
      const nameKey = normalizeName(String(row.name ?? ""));
      if (idKey) trackLatestTs(idKey, ts);
      if (nameKey) trackLatestTs(nameKey, ts);
    });

    return records
      .map((r) => {
        const rec = r as Record<string, unknown>;
        const magnitudeRaw =
          rec.engagement_magnitude ??
          rec.engagementMagnitude ??
          rec.hivemind_engagement_magnitude ??
          rec.icp_recency ??
          null;
        const sentimentRaw =
          rec.engagement_sentiment ??
          rec.engagementSentiment ??
          rec.engagement_sentiment_score ??
          rec.engagementSentimentScore ??
          rec.sentiment ??
          rec.sentiment_score ??
          null;
        const magnitudePct = parsePercentLike(magnitudeRaw) ?? getFireScore(r) ?? 0;
        const sentimentWeight = parseSentimentWeight(sentimentRaw) ?? 0.5;
        const engagementScore = Math.round(Math.max(0, Math.min(100, magnitudePct * sentimentWeight)));
        const idKey = normalizeSalesforceId(String(r.id ?? r.account_id ?? ""));
        const nameKey = normalizeName(String(r.name ?? ""));
        const fromCustomer360 = (idKey && activityDaysMap.get(idKey) != null ? activityDaysMap.get(idKey) : null) ??
          (nameKey && activityDaysMap.get(nameKey) != null ? activityDaysMap.get(nameKey) : null);
        const fromSfAndGong = daysFromTs((idKey && latestTsByAccount.get(idKey) != null ? latestTsByAccount.get(idKey)! : null) ??
          (nameKey && latestTsByAccount.get(nameKey) != null ? latestTsByAccount.get(nameKey)! : null));
        const daysSinceLastActivity =
          fromCustomer360 != null && fromSfAndGong != null
            ? Math.min(fromCustomer360, fromSfAndGong)
            : fromCustomer360 ?? fromSfAndGong;
        const marketingRatio = r.icp_recency != null ? Number(r.icp_recency) : null;
        return {
          id: r.id,
          name: r.name ?? "Unnamed",
          engagementScore,
          engagementStatus: (r.engagement_status as string | undefined) ?? null,
          daysSinceLastActivity,
          marketingActivityRatio: marketingRatio != null && Number.isFinite(marketingRatio) ? marketingRatio : null,
          sentimentWeight,
          magnitudePct,
        };
      })
      .sort((a, b) => b.engagementScore - a.engagementScore);
  }, [records, oppEntity?.data, activityGapsData?.rows, mqlsSignalsRows, activePipelineAccounts]);
  const avgEngagement = useMemo(() => {
    const vals = engagementRows.map((v) => v.engagementScore).filter((v): v is number => Number.isFinite(v));
    if (vals.length === 0) return null;
    return Math.round(vals.reduce((a, b) => a + b, 0) / vals.length);
  }, [engagementRows]);
  const engagementRelativeStats = useMemo(() => {
    const vals = engagementRows
      .map((v) => v.engagementScore)
      .filter((v): v is number => Number.isFinite(v))
      .sort((a, b) => a - b);
    if (vals.length === 0) return { median: null as number | null, upperQuartile: null as number | null, topQuartileCount: 0 };
    const at = (p: number): number => {
      if (vals.length === 1) return vals[0]!;
      const idx = (vals.length - 1) * p;
      const lo = Math.floor(idx);
      const hi = Math.ceil(idx);
      if (lo === hi) return vals[lo]!;
      const frac = idx - lo;
      return vals[lo]! + (vals[hi]! - vals[lo]!) * frac;
    };
    const median = Math.round(at(0.5));
    const upperQuartile = Math.round(at(0.75));
    const topQuartileCount = vals.filter((v) => v >= upperQuartile).length;
    return { median, upperQuartile, topQuartileCount };
  }, [engagementRows]);
  const visibleMqlProspectCount = mqlsSignalsRowsFiltered.filter((s) => {
    const label = String(s.actionTypeLabel ?? "").toLowerCase();
    return label.includes("mql");
  }).length;
  const needsActivityCount = needsActivityByAccount.length;
  const needsActivityHighPotential = needsActivityByAccount.filter((a) => a.hasActivePipeline).length;
  const territoryCustomer360SignalSnapshot = useMemo(() => {
    const rows = territoryCustomer360ActivityData?.rows ?? [];
    const linked = rows.filter((r) => r.found);
    const withActivity = linked.filter((r) => (r.activities?.length ?? 0) > 0);
    const flattened = withActivity
      .flatMap((r) =>
        (r.activities ?? []).map((a) => ({
          key: `${r.companyId ?? r.sourceId}-${a.id}`,
          companyName: r.companyName ?? "Unnamed account",
          sourceId: r.sourceId,
          sourceType: a.sourceType,
          title: a.title || a.preview || "Untitled activity",
          preview: a.preview ?? "",
          occurredAt: a.occurredAt,
        }))
      )
      .sort((a, b) => Date.parse(b.occurredAt || "") - Date.parse(a.occurredAt || ""));
    return {
      linkedCount: linked.length,
      accountsWithActivityCount: withActivity.length,
      totalActivities: flattened.length,
      recent: flattened.slice(0, 20),
    };
  }, [territoryCustomer360ActivityData]);
  const blendedSignalsComposed = useMemo(() => {
    const normalizeText = (v: string | null | undefined): string => (v ?? "").trim();
    const toTitleWords = (v: string): string =>
      v
        .split(/[\s_]+/)
        .filter(Boolean)
        .map((part) => part.charAt(0).toUpperCase() + part.slice(1).toLowerCase())
        .join(" ");
    const hasStructuredHivemindSignal = (detail: string | null | undefined, sourceType?: string | null): boolean => {
      const text = normalizeText(detail);
      if (!text) return false;
      const normalizedSource = normalizeText(sourceType).toLowerCase();
      const hasNavigationPath = /https?:\/\/[^\s]+/i.test(text);
      const hasCampaignId = /(?:^|\s)Campaign:\s*([^·•]+)/i.test(text);
      const hasCampaignResponse = /(?:^|\s)Campaign response(?:\s*\([^)]+\))?:\s*([^·•]+)/i.test(text);
      const hasInferredNav = /(?:^|\s)Inferred nav:\s*([^·•]+)/i.test(text);
      const hasInferredInterest = /(?:^|\s)(?:Inferred\s+)?Interest:\s*([^·•]+)/i.test(text);
      const hasSynthHeadline = /(?:^|\s)Headline:\s*([^·•]+)/i.test(text);
      const hasSynthAction = /(?:^|\s)Next step:\s*([^·•]+)/i.test(text);
      const hasSynthEvidence = /(?:^|\s)Evidence:\s*([^·•]+)/i.test(text);
      if (normalizedSource === "hivemind_signal_synthesis") {
        // Only include synthesis rows with real structured payload.
        return hasSynthHeadline || hasSynthAction || hasSynthEvidence;
      }
      return hasNavigationPath || hasCampaignId || hasCampaignResponse || hasInferredNav || hasInferredInterest || hasSynthHeadline || hasSynthAction || hasSynthEvidence;
    };
    const isUsefulText = (v: string | null | undefined): boolean => {
      const text = normalizeText(v);
      if (!text) return false;
      const lower = text.toLowerCase();
      if (lower === "activity" || lower === "signal present" || lower === "untitled activity" || lower === "n/a" || lower === "none") return false;
      // URL-only lines are usually low-context noise unless there is additional descriptive text.
      if (/^https?:\/\//i.test(lower) && !/\s/.test(lower)) return false;
      return text.length >= 8 || /\d/.test(text);
    };
    const prospectCandidatesByCompanyKey = new Map<
      string,
      Array<{ name: string; isMql: boolean; tokens: string[]; occurredAtTs: number | null }>
    >();
    mqlsSignalsRowsFiltered.forEach((s) => {
      const companyKey = normalizeName(s.company ?? "");
      const candidate = (s.displayName ?? "").trim();
      if (!companyKey || !candidate) return;
      if (!isLikelyPersonName(candidate)) return;
      if (normalizeName(candidate) === companyKey) return;
      if (!prospectCandidatesByCompanyKey.has(companyKey)) prospectCandidatesByCompanyKey.set(companyKey, []);
      const list = prospectCandidatesByCompanyKey.get(companyKey)!;
      const isMql = (s.actionTypeLabel ?? "").toLowerCase().includes("mql");
      const tokens = signalTokens(`${s.detail ?? ""} ${s.actionTypeLabel ?? ""} ${s.source ?? ""} ${s.displayName ?? ""}`);
      const occurredAtTs = s.signalDate && s.signalDate !== "—" ? Date.parse(s.signalDate) : Number.NaN;
      const existing = list.find((entry) => entry.name === candidate && entry.tokens.join("|") === tokens.join("|"));
      if (existing) {
        existing.isMql = existing.isMql || isMql;
      } else {
        list.push({ name: candidate, isMql, tokens, occurredAtTs: Number.isFinite(occurredAtTs) ? occurredAtTs : null });
      }
    });
    const hivemindRows = mqlsSignalsRowsFiltered
      .filter((s) => s.source === "hivemind_signal_synthesis")
      .map((s) => {
      const occurredAt = s.signalDate && s.signalDate !== "—" ? s.signalDate : "";
      const occurredAtTs = occurredAt ? Date.parse(occurredAt) : Number.NaN;
      const normalizedDetail = normalizeText(s.detail);
      const synthesisOrigin = "synthesisOrigin" in s && s.synthesisOrigin ? String(s.synthesisOrigin).trim() : "";
      const companyKey = normalizeName(s.company ?? "");
      const synthHeadlinePreview = (
        normalizedDetail.match(/(?:^|\s)Headline:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
        s.displayName ??
        ""
      ).trim();
      const referenceTokens = signalTokens(`${synthHeadlinePreview} ${normalizedDetail}`);
      const candidates = companyKey ? prospectCandidatesByCompanyKey.get(companyKey) ?? [] : [];
      const scoredCandidates = candidates
        .map((candidate) => {
          const overlap = candidate.tokens.reduce((count, token) => (referenceTokens.includes(token) ? count + 1 : count), 0);
          const ratio = referenceTokens.length > 0 ? overlap / referenceTokens.length : 0;
          const recencyDelta =
            candidate.occurredAtTs != null && Number.isFinite(occurredAtTs)
              ? Math.abs(candidate.occurredAtTs - occurredAtTs)
              : Number.POSITIVE_INFINITY;
          return { ...candidate, overlap, ratio, recencyDelta };
        })
        .filter((candidate) => candidate.overlap >= 2 || candidate.ratio >= 0.35)
        .sort((a, b) => b.overlap - a.overlap || a.recencyDelta - b.recencyDelta);
      const prospectEntries = Array.from(
        new Map(
          scoredCandidates.map((candidate) => [
            candidate.name,
            { name: candidate.name, isMql: candidate.isMql },
          ])
        ).values()
      ).slice(0, 12);
      return {
        key: `hm-${s.id}`,
        sourceSystem: "hivemind" as const,
        sourceType: s.source || "signal",
        occurredAt,
        occurredAtTs,
        companyName: s.company ?? "",
        headline: s.displayName,
        detail: normalizedDetail,
        tags: [
          s.recencyWindow != null ? `${s.recencyWindow}d` : "",
          synthesisOrigin ? `Source: ${toTitleWords(synthesisOrigin)}` : "",
          s.actionTypeLabel ? String(s.actionTypeLabel) : "",
        ].filter(Boolean),
        hasActivePipeline: s.hasActivePipeline,
        prospectEntries,
        synthesisPeople: "synthesisPeople" in s && Array.isArray(s.synthesisPeople) ? s.synthesisPeople : [],
        synthesisCallTitle: "synthesisCallTitle" in s && s.synthesisCallTitle ? String(s.synthesisCallTitle) : "",
        synthesisCallUrl: "synthesisCallUrl" in s && s.synthesisCallUrl ? String(s.synthesisCallUrl) : "",
        topContentRecommendations:
          "topContentRecommendations" in s && Array.isArray(s.topContentRecommendations) ? s.topContentRecommendations : [],
        hasStructuredSignalFields: hasStructuredHivemindSignal(normalizedDetail, s.source),
      };
    }).filter((row) => row.hasStructuredSignalFields);
    const customer360Rows = territoryCustomer360SignalSnapshot.recent.map((a) => {
      const occurredAt = a.occurredAt || "";
      const occurredAtTs = occurredAt ? Date.parse(occurredAt) : Number.NaN;
      const detail = isUsefulText(a.preview) ? a.preview : "";
      const headline = isUsefulText(a.title) ? a.title : (detail ? "Customer activity" : a.sourceType || "Customer activity");
      return {
        key: `c360-${a.key}`,
        sourceSystem: "customer360" as const,
        sourceType: a.sourceType || "activity",
        occurredAt,
        occurredAtTs,
        companyName: a.companyName || "",
        headline,
        detail,
        tags: [] as string[],
        hasActivePipeline: false,
      };
    });
    const combined = [...hivemindRows, ...customer360Rows];
    const filtered = combined
      .filter((row) => {
        if (row.sourceSystem === "hivemind") return isUsefulText(row.detail);
        return isUsefulText(row.headline) || isUsefulText(row.detail);
      })
      .sort((a, b) => {
        const aValid = Number.isFinite(a.occurredAtTs);
        const bValid = Number.isFinite(b.occurredAtTs);
        if (aValid && bValid) return b.occurredAtTs - a.occurredAtTs;
        if (aValid) return -1;
        if (bValid) return 1;
        return 0;
      })
      .slice(0, 30);
    const unfiltered = combined
      .sort((a, b) => {
        const aValid = Number.isFinite(a.occurredAtTs);
        const bValid = Number.isFinite(b.occurredAtTs);
        if (aValid && bValid) return b.occurredAtTs - a.occurredAtTs;
        if (aValid) return -1;
        if (bValid) return 1;
        return 0;
      })
      .slice(0, 30);
    return { filtered, unfiltered };
  }, [mqlsSignalsRowsFiltered, territoryCustomer360SignalSnapshot.recent]);
  const blendedSignalsRows = showLowSignalEvents ? blendedSignalsComposed.unfiltered : blendedSignalsComposed.filtered;
  const visibleSignalEventCount = blendedSignalsRows.length;
  const blendedSignalsRowsScoped = useMemo(() => {
    if (!signalsAccountFocusKey) return blendedSignalsRows;
    return blendedSignalsRows.filter((row) => {
      const companyKey = normalizeName(row.companyName ?? "");
      const headlineKey = normalizeName(row.headline ?? "");
      return companyKey === signalsAccountFocusKey || headlineKey.includes(signalsAccountFocusKey);
    });
  }, [blendedSignalsRows, signalsAccountFocusKey]);
  const signalsByAccountKey = useMemo(() => {
    const map = new Map<string, Array<{ key: string; headline: string }>>();
    blendedSignalsRows.forEach((row) => {
      const companyKey = normalizeName(row.companyName ?? "");
      if (!companyKey) return;
      if (!map.has(companyKey)) map.set(companyKey, []);
      map.get(companyKey)!.push({ key: row.key, headline: row.headline });
    });
    map.forEach((arr, key) => {
      const deduped = Array.from(new Map(arr.map((v) => [v.key, v])).values()).slice(0, 6);
      map.set(key, deduped);
    });
    return map;
  }, [blendedSignalsRows]);
  const customer360SignalDiagnostics = useMemo(() => {
    const rows = territoryCustomer360ActivityData?.rows ?? [];
    const linked = rows.filter((r) => r.found).length;
    const withActivity = rows.filter((r) => r.found && (r.activities?.length ?? 0) > 0).length;
    const rawEvents = territoryCustomer360SignalSnapshot.recent.length;
    const shownEvents = blendedSignalsComposed.filtered.filter((r) => r.sourceSystem === "customer360").length;
    return { linked, withActivity, rawEvents, shownEvents };
  }, [territoryCustomer360ActivityData?.rows, territoryCustomer360SignalSnapshot.recent, blendedSignalsComposed.filtered]);

  const suggestedActions = useMemo(() => {
    const actions: Array<{ priority: "high" | "med" | "low"; text: string }> = [];
    shelfLifeRows.slice(0, 6).forEach((o) => {
      if (o.status === "Stale") actions.push({ priority: "high", text: `${o.accountName}: unstick ${o.name} (${o.daysInStage}d in ${o.stage})` });
      else if (o.status === "At Risk") actions.push({ priority: "med", text: `${o.accountName}: progress ${o.name} (${o.daysInStage}d in ${o.stage})` });
    });
    upcomingMeetings.slice(0, 3).forEach((m) => {
      actions.push({ priority: "low", text: `Prep for ${m.title} (${m.dueDate ? new Date(m.dueDate).toLocaleDateString() : "upcoming"})` });
    });
    return actions.slice(0, 10);
  }, [shelfLifeRows, upcomingMeetings]);
  const pipelinePanelRows = useMemo(() => {
    const rows = activePipelineAccounts.map((a) => {
      const risk = shelfLifeByAccount.get(normalizeName(a.name));
      const worst = risk?.worst ?? null;
      const probNorm =
        a.timeAdjustedCloseProbability == null
          ? null
          : a.timeAdjustedCloseProbability > 1
            ? a.timeAdjustedCloseProbability / 100
            : a.timeAdjustedCloseProbability;
      const expectedAmount = probNorm != null ? a.pipeline * probNorm : null;
      const riskStatus = worst?.status ?? "Healthy";
      const riskRatio = worst ? (worst.limitDays > 0 ? worst.daysInStage / worst.limitDays : 0) : 0;
      const urgency: "Act now" | "Watch" | "Healthy" =
        riskStatus === "Stale" && (expectedAmount ?? 0) >= 50_000
          ? "Act now"
          : riskStatus === "Stale" || riskStatus === "At Risk"
            ? "Watch"
            : "Healthy";
      return {
        ...a,
        riskStatus,
        riskRatio,
        expectedAmount,
        urgency,
        risk,
      };
    });
    rows.sort((a, b) => {
      const rank = (r: string) => (r === "Stale" ? 2 : r === "At Risk" ? 1 : 0);
      const dr = rank(b.riskStatus) - rank(a.riskStatus);
      if (dr !== 0) return dr;
      const da = (a.expectedAmount ?? 0);
      const db = (b.expectedAmount ?? 0);
      if (db !== da) return db - da;
      return b.pipeline - a.pipeline;
    });
    return rows;
  }, [activePipelineAccounts, shelfLifeByAccount]);
  const pipelinePanelRowsFiltered = useMemo(() => {
    if (pipelineViewFilter === "all") return pipelinePanelRows;
    if (pipelineViewFilter === "stale") return pipelinePanelRows.filter((r) => r.riskStatus === "Stale");
    if (pipelineViewFilter === "at-risk") return pipelinePanelRows.filter((r) => r.riskStatus === "At Risk");
    if (pipelineViewFilter === "high-value") return pipelinePanelRows.filter((r) => (r.expectedAmount ?? 0) >= 100_000);
    if (pipelineViewFilter === "low-prob")
      return pipelinePanelRows.filter((r) => (r.timeAdjustedCloseProbability != null ? (r.timeAdjustedCloseProbability > 1 ? r.timeAdjustedCloseProbability / 100 : r.timeAdjustedCloseProbability) : 1) < 0.35);
    return pipelinePanelRows;
  }, [pipelinePanelRows, pipelineViewFilter]);

  // Prototype alignment: intentionally hide non-prototype Territory panels.
  // Kept for later if needed:
  // - account360/target-set-paths panel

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
        <div className="flex flex-wrap items-center gap-2">
          <label className="flex items-center gap-1.5 text-xs cursor-pointer">
            <Checkbox checked={excludeCustomers} onCheckedChange={(c) => setExcludeCustomers(c === true)} className="h-3.5 w-3.5" />
            Exclude customers
          </label>
          <div className="w-full grid grid-cols-2 gap-1.5">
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
        accountsLoading ? (
          <div className="flex items-center gap-2 text-muted-foreground text-sm py-4">
            <Loader2 className="h-4 w-4 animate-spin shrink-0" />
            <span>Loading accounts...</span>
          </div>
        ) : (
          <div className="flex h-full min-h-0 flex-col">
            <div className="flex-1 min-h-0 space-y-3 overflow-y-auto pr-1">
              {(["Hot", "Warm", "Cool", "Cold"] as FireGroup[]).map((group) => (
                <div key={group}>
                  <button
                    type="button"
                    onClick={() =>
                      setExpandedFireGroups((prev) => ({ ...prev, [group]: !prev[group] }))
                    }
                    className="w-full px-2 py-1 text-xs font-semibold uppercase tracking-wide flex items-center justify-between hover:bg-muted/40 rounded-md"
                  >
                    <span className={fireGroupColor(group)}>{group}</span>
                    <span className="flex items-center gap-2 text-muted-foreground">
                      {groupedRecords[group].length}
                      <ChevronRight
                        className={`h-3.5 w-3.5 transition-transform ${
                          expandedFireGroups[group] ? "rotate-90" : ""
                        }`}
                      />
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
                              const id = rec.id ?? rec.account_id ?? "";
                              const pipeline = getAccountPipeline(rec);
                              const fire = getFireScore(rec);
                              const qualifiedCondition = typeof rec.qualified_condition === "string" ? rec.qualified_condition.trim() : "";
                              const qualifiedTrend = typeof rec.qualified_trend === "string" ? rec.qualified_trend.trim() : "";
                              const engagementStatus = typeof rec.engagement_status === "string" ? rec.engagement_status.trim() : "";
                              return (
                                <li key={`${group}-${id}`}>
                                  <Link
                                    to={`/account360/accounts/${id}`}
                                    className="flex items-start gap-2 rounded-md px-2 py-2 text-sm text-foreground hover:bg-accent hover:text-accent-foreground group"
                                  >
                                    <div className="flex-1 min-w-0">
                                      <div className="font-medium truncate">{rec.name ?? "Unnamed"}</div>
                                      {(qualifiedCondition || qualifiedTrend || engagementStatus) && (
                                        <div className="mt-1 flex flex-wrap items-center gap-1">
                                          {qualifiedCondition && (
                                            <span className="inline-flex max-w-[150px] truncate rounded-full border border-emerald-500/30 bg-emerald-500/10 px-1.5 py-0.5 text-[10px] text-emerald-600 dark:text-emerald-400">
                                              Q Condition: {qualifiedCondition}
                                            </span>
                                          )}
                                          {qualifiedTrend && (
                                            <span className="inline-flex max-w-[150px] truncate rounded-full border border-teal-500/30 bg-teal-500/10 px-1.5 py-0.5 text-[10px] text-teal-600 dark:text-teal-400">
                                              Q Trend: {qualifiedTrend}
                                            </span>
                                          )}
                                          {engagementStatus && (
                                            <span className="inline-flex max-w-[150px] truncate rounded-full border border-blue-500/30 bg-blue-500/10 px-1.5 py-0.5 text-[10px] text-blue-600 dark:text-blue-400">
                                              Engagement: {engagementStatus}
                                            </span>
                                          )}
                                        </div>
                                      )}
                                    </div>
                                    <div className="flex flex-col items-end gap-0.5 shrink-0">
                                      {fire != null && (
                                        <span className={`text-[11px] font-semibold ${fireGroupColor(group)}`}>FIRE {fire}</span>
                                      )}
                                      {pipeline != null && pipeline > 0 && (
                                        <span className="text-[11px] text-muted-foreground">{formatCurrency(pipeline)}</span>
                                      )}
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
            <div className="mt-3 rounded-lg border bg-muted/10 p-2.5 space-y-2">
              <div className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
                Upcoming Activity & Gaps
              </div>
              <div className="h-72 overflow-y-auto pr-1 space-y-2">
                {isLoadingMeetings && (
                  <div className="flex items-center gap-2 text-xs text-muted-foreground">
                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    Loading meetings...
                  </div>
                )}
                {!isLoadingMeetings && upcomingMeetings.length === 0 && (
                  <p className="text-xs text-muted-foreground">
                    No meeting-like tasks found in next 7 days.
                  </p>
                )}
                {!isLoadingMeetings && upcomingMeetings.length > 0 && (
                  <ul className="space-y-1.5 text-xs">
                    {upcomingMeetings.slice(0, 6).map((m) => (
                      <li key={`sidebar-meeting-${m.id}`} className="rounded border bg-background/70 p-2">
                        <div className="font-medium truncate">{m.title}</div>
                        {(m.accountName ?? m.meetingType) && (
                          <div className="text-[11px] text-muted-foreground truncate">
                            {[m.accountName, m.meetingType].filter(Boolean).join(" · ")}
                          </div>
                        )}
                        <div className="text-[11px] text-muted-foreground">
                          {m.dueDate ? new Date(m.dueDate).toLocaleString() : "Upcoming"}
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
                <div className="pt-2 border-t border-border/60">
                  {activityGaps.length === 0 ? (
                    <p className="text-[11px] text-muted-foreground">
                      Activity gaps need account inactivity fields.
                    </p>
                  ) : (
                    <ul className="space-y-1.5 text-[11px]">
                      {activityGaps.slice(0, 6).map((g) => (
                        <li key={`sidebar-gap-${g.id}`} className="flex items-center justify-between gap-2">
                          <span className="truncate">{g.name}</span>
                          <span className={g.stale ? "text-red-600 dark:text-red-400 font-medium" : "text-muted-foreground"}>
                            {g.days}d{g.stale ? " · Stale" : ""}
                          </span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              </div>
            </div>
          </div>
        )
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

  return (
    <Account360Shell
      sidebar={sidebar}
      sidebarClassName={`transition-all duration-300 ease-out ${
        panelVisible ? "translate-x-0 opacity-100" : "-translate-x-4 opacity-0"
      }`}
    >
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10">
              <LayoutDashboard className="h-5 w-5 text-primary" />
            </div>
            <div>
              <h1 className="text-2xl font-semibold tracking-tight">Territory</h1>
              <p className="text-sm text-muted-foreground">Territory dashboard with Salesforce + Account360 live data where available.</p>
              {ownerData?.ownerName && <p className="text-xs text-muted-foreground mt-0.5">Your territory: {ownerData.ownerName}</p>}
              {asUser && <p className="text-xs text-muted-foreground mt-0.5">Testing as: {asUser}</p>}
              {asUser && ownerError && (
                <p className="text-xs text-amber-600 dark:text-amber-400 mt-0.5">
                  Impersonation lookup failed for this email. Confirm exact spelling in `as_user` and that the user exists in SFDC user mappings.
                </p>
              )}
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-5 gap-4">
            {[
              {
                id: "pipeline" as const,
                title: "Active Pipeline",
                value: formatCurrency(kpisData?.totalPipeline ?? 0),
                sub:
                  kpisData?.totalExpectedClosedAmount != null
                    ? `Expected close ${formatCurrency(kpisData.totalExpectedClosedAmount)}`
                    : `${activePipelineAccounts.length} accounts`,
              },
              {
                id: "signals" as const,
                title: "Signals",
                value: String(visibleSignalEventCount),
                sub: (
                  <>
                    <span className="font-medium text-emerald-400">{visibleMqlProspectCount} MQL-tagged</span>
                    {" "}
                    signal prospects (subcontext)
                  </>
                ),
              },
              {
                id: "engagement" as const,
                title: "Avg Engagement",
                value: avgEngagement != null ? String(avgEngagement) : "—",
                sub: engagementRelativeStats.upperQuartile != null
                  ? `${engagementRelativeStats.topQuartileCount} top-quartile accounts (>= ${engagementRelativeStats.upperQuartile})`
                  : "No engagement data",
              },
              { id: "needs-activity" as const, title: "Needs Activity", value: String(needsActivityCount), sub: `${needsActivityHighPotential} high potential` },
              { id: "actions" as const, title: "Actions Due", value: "Coming soon", sub: "Temporarily disabled", comingSoon: true },
            ].map((card) => (
              <button
                key={card.id}
                type="button"
                onClick={() => !("comingSoon" in card && card.comingSoon) && setActiveDetail((prev) => (prev === card.id ? null : card.id))}
                className={`rounded-lg border bg-card p-4 text-left transition-all duration-200 ${
                  "comingSoon" in card && card.comingSoon
                    ? "opacity-60 grayscale cursor-not-allowed"
                    : activeDetail === card.id
                      ? "ring-2 ring-primary/40 border-primary/40"
                      : "hover:border-primary/30"
                }`}
              >
                <div className="text-xs text-muted-foreground">{card.title}</div>
                <div className="text-2xl font-semibold mt-1">{card.value}</div>
                <div className="text-xs text-muted-foreground mt-1">{card.sub}</div>
              </button>
            ))}
          </div>

          {/* Detail panels (expand below KPI cards when a card is clicked) */}
          <div
            className={`space-y-3 overflow-hidden transition-[max-height,opacity,margin] duration-300 ease-out ${
              activeDetail ? "max-h-[520px] opacity-100 mt-1" : "max-h-0 opacity-0 pointer-events-none mt-0"
            }`}
          >
            <div className={`overflow-hidden transition-all duration-300 ${activeDetail === "pipeline" ? "max-h-[460px] opacity-100" : "max-h-0 opacity-0 pointer-events-none"}`}>
              <div className="rounded-lg border bg-card p-4 space-y-3 h-[460px] overflow-y-auto">
                <div className="flex items-center justify-between gap-2">
                  <div className="text-base font-semibold">Pipeline & Stale Risk by Account</div>
                  <div className="flex items-center gap-1 flex-wrap">
                    {(
                      [
                        { id: "all", label: "All", count: pipelinePanelRows.length },
                        { id: "stale", label: "Stale", count: pipelinePanelRows.filter((r) => r.riskStatus === "Stale").length },
                        { id: "at-risk", label: "At Risk", count: pipelinePanelRows.filter((r) => r.riskStatus === "At Risk").length },
                        { id: "high-value", label: "High $", count: pipelinePanelRows.filter((r) => (r.expectedAmount ?? 0) >= 100_000).length },
                        { id: "low-prob", label: "Low Prob", count: pipelinePanelRows.filter((r) => (r.timeAdjustedCloseProbability != null ? (r.timeAdjustedCloseProbability > 1 ? r.timeAdjustedCloseProbability / 100 : r.timeAdjustedCloseProbability) : 1) < 0.35).length },
                      ] as const
                    ).map((f) => (
                      <button
                        key={f.id}
                        type="button"
                        onClick={() => setPipelineViewFilter(f.id)}
                        className={`rounded-full px-2 py-0.5 text-[11px] border ${
                          pipelineViewFilter === f.id
                            ? "border-primary/40 bg-primary/10 text-primary"
                            : "border-border bg-muted/40 text-muted-foreground hover:bg-muted/70"
                        }`}
                      >
                        {f.label} {f.count}
                      </button>
                    ))}
                  </div>
                </div>
                {pipelinePanelRows.length === 0 ? (
                  <p className="text-sm text-muted-foreground">
                    No per-account pipeline values found in currently accessible live sources. Territory KPI totals are stage-level only.
                  </p>
                ) : (
                  <>
                    {pipelineAccountsLoading && (
                      <p className="text-xs text-muted-foreground">
                        Loading owner-scoped account pipeline endpoint...
                      </p>
                    )}
                    {activePipelineAccounts[0]?.source === "accounts" && (
                      <p className="text-xs text-amber-600 dark:text-amber-400">
                        Endpoint 2 unavailable right now; showing account rollup fallback.
                      </p>
                    )}
                    {activePipelineAccounts[0]?.source === "opportunities" && (
                      <p className="text-xs text-amber-600 dark:text-amber-400">
                        Endpoint 2 unavailable right now; showing scoped opportunities fallback.
                      </p>
                    )}
                    <ul className="space-y-2 text-sm">
                    {pipelinePanelRowsFiltered.slice(0, 14).map((a) => {
                      const pipelineAccountHref = a.id ? `/account360/accounts/${a.id}` : null;
                      return (
                      <li
                        key={a.id}
                        className={`rounded-lg border bg-muted/10 p-2.5 hover:bg-muted/20 transition-colors ${
                          pipelineAccountHref ? "cursor-pointer hover:border-primary/30 focus-within:border-primary/40" : ""
                        }`}
                        role={pipelineAccountHref ? "button" : undefined}
                        tabIndex={pipelineAccountHref ? 0 : undefined}
                        onClick={pipelineAccountHref ? () => navigate(pipelineAccountHref) : undefined}
                        onKeyDown={pipelineAccountHref ? (e) => {
                          if (e.key === "Enter" || e.key === " ") {
                            e.preventDefault();
                            navigate(pipelineAccountHref);
                          }
                        } : undefined}
                      >
                        <div className="grid grid-cols-[1fr_auto] gap-3 items-start">
                          <div className="min-w-0">
                            <div className="flex items-center gap-2">
                              <span className="font-medium truncate">{a.name}</span>
                              <span className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[10px] ${
                                a.urgency === "Act now"
                                  ? "border-red-500/30 bg-red-500/10 text-red-700 dark:text-red-300"
                                  : a.urgency === "Watch"
                                    ? "border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300"
                                    : "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                              }`}>
                                {a.urgency}
                              </span>
                            </div>
                            <div className="mt-1 flex items-center gap-1.5 flex-wrap text-[10px]">
                              <span className="inline-flex items-center rounded-full border border-slate-400/30 bg-slate-500/10 px-2 py-0.5 text-slate-700 dark:text-slate-300">{a.oppCount ?? 0} opps</span>
                              <span className="inline-flex items-center rounded-full border border-indigo-500/30 bg-indigo-500/10 px-2 py-0.5 text-indigo-700 dark:text-indigo-300">{a.topStage ?? "Stage —"}</span>
                              <span className="inline-flex items-center rounded-full border border-slate-400/30 bg-slate-500/10 px-2 py-0.5 text-slate-700 dark:text-slate-300">Prob {formatProbabilityPct(a.timeAdjustedCloseProbability)}</span>
                              {a.lastOpportunityCloseDate && (
                                <span className="text-muted-foreground">latest close {new Date(a.lastOpportunityCloseDate).toLocaleDateString()}</span>
                              )}
                            </div>
                            {a.risk?.worst && (
                              <div className="mt-1.5">
                                <div className="flex items-center gap-2 text-[11px]">
                                  <span className={`inline-flex items-center rounded-full border px-2 py-0.5 ${
                                    a.risk.worst.status === "Stale"
                                      ? "border-red-500/30 bg-red-500/10 text-red-700 dark:text-red-300"
                                      : a.risk.worst.status === "At Risk"
                                        ? "border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300"
                                        : "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                                  }`}>
                                    {a.risk.worst.status}
                                  </span>
                                <span className="text-muted-foreground">
                                  Worst {a.risk.worst.daysInStage}d / {a.risk.worst.limitDays}d ({a.risk.worst.stage})
                                </span>
                                </div>
                              </div>
                            )}
                          </div>
                          <div className="text-right shrink-0 min-w-[9rem]">
                            <div className="inline-flex items-center rounded-full border border-violet-500/30 bg-violet-500/10 px-2 py-0.5 text-violet-700 dark:text-violet-300 font-semibold tabular-nums">
                              {formatCurrency(a.pipeline)}
                            </div>
                            <div className="mt-1 inline-flex items-center rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 text-emerald-700 dark:text-emerald-300 tabular-nums">
                              Exp {formatCurrency(a.expectedAmount ?? 0)}
                            </div>
                          </div>
                        </div>
                      </li>
                    );
                    })}
                    </ul>
                  </>
                )}
              </div>
            </div>

            <div className={`overflow-hidden transition-all duration-300 ${activeDetail === "signals" ? "max-h-[460px] opacity-100" : "max-h-0 opacity-0 pointer-events-none"}`}>
              <div className="rounded-lg border bg-card p-4 space-y-3 h-[460px] overflow-y-auto">
                <div className="text-base font-semibold">Inbound MQLs & Signals Across Territory</div>
                {hasMqlsSignalsFromApi && mqlsSignalsMissingFields.length > 0 && (
                  <p className="text-xs text-muted-foreground">Not available today: {mqlsSignalsMissingFields.join(", ")}.</p>
                )}
                {mqlsSignalsRows.length > 0 && (
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-xs text-muted-foreground">Window:</span>
                    {([30, 90, 180, 365, "all"] as const).map((w) => (
                      <button
                        key={w}
                        type="button"
                        onClick={() => setMqlSignalsWindowFilter(w)}
                        className={`rounded-full px-2.5 py-1 text-[11px] font-medium ${mqlSignalsWindowFilter === w ? "bg-primary text-primary-foreground" : "bg-muted text-muted-foreground hover:bg-muted/80"}`}
                      >
                        {w === "all" ? "All" : `${w}d`}
                      </button>
                    ))}
                  </div>
                )}
                <div className="flex items-center justify-between gap-2 text-[11px] text-muted-foreground">
                  <span>
                    Linked {territoryCustomer360SignalSnapshot.linkedCount}/{territoryCustomer360ActivityData?.requestedCount ?? 0} Customer360 accounts
                  </span>
                  {territoryCustomer360ActivityLoading && <span>Loading Customer360 activity...</span>}
                </div>
                {!territoryCustomer360ActivityLoading && (
                  <p className="text-[11px] text-muted-foreground">
                    Customer360: {customer360SignalDiagnostics.withActivity} linked accounts with activity, {customer360SignalDiagnostics.shownEvents}/{customer360SignalDiagnostics.rawEvents} events shown after noise filtering.
                  </p>
                )}
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => setShowLowSignalEvents((prev) => !prev)}
                    className={`rounded-full px-2 py-0.5 text-[11px] border ${
                      showLowSignalEvents
                        ? "border-primary/40 bg-primary/10 text-primary"
                        : "border-border bg-muted/40 text-muted-foreground hover:bg-muted/70"
                    }`}
                  >
                    {showLowSignalEvents ? "Hide low-signal events" : "Show low-signal events"}
                  </button>
                  {!showLowSignalEvents && (
                    <span className="text-[11px] text-muted-foreground">Default view hides low-information events.</span>
                  )}
                </div>
                {signalsAccountFocusKey && (
                  <div className="flex items-center justify-between gap-2 rounded-md border border-primary/20 bg-primary/5 px-2 py-1 text-[11px] text-muted-foreground">
                    <span>Filtered to signals for selected account.</span>
                    <button
                      type="button"
                      onClick={() => {
                        setSignalsAccountFocusKey(null);
                        setSignalsCardFocusKey(null);
                      }}
                      className="rounded-full border border-border px-2 py-0.5 hover:bg-muted/40"
                    >
                      Clear
                    </button>
                  </div>
                )}
                {blendedSignalsRowsScoped.length === 0 ? (
                  <div className="text-sm text-muted-foreground space-y-1">
                    <p className="font-medium text-foreground">No person-level MQL/signal rows for this territory.</p>
                    {mqlsSignalsData != null && (mqlsSignalsData.rows?.length ?? 0) > 0 && (
                      <p>
                        API returned rows, but current view filters removed them (customer gate / territory scope / source + noise filter).
                      </p>
                    )}
                    {hiddenSynthesisByCustomerGateCount > 0 && (
                      <p>
                        <strong>{hiddenSynthesisByCustomerGateCount}</strong> synthesized signals are hidden because <strong>Exclude customers</strong> is enabled.
                      </p>
                    )}
                    {mqlsSignalsRows.length > 0 && mqlsSignalsRowsFiltered.length === 0 && mqlSignalsWindowFilter !== "all" && (
                      <p>
                        Current window filter ({mqlSignalsWindowFilter}d) excludes all rows in this view. Try a wider window or <strong>All</strong>.
                      </p>
                    )}
                    {totalProspectsForOwner === 0 && (
                      <p>No prospects found for this owner in BQ. Check that the signed-in user (or as_user) matches a user in the SFDC user table and that the prospect table has rows for that owner.</p>
                    )}
                    {totalProspectsForOwner != null && totalProspectsForOwner > 0 && (
                      <p>This owner has {totalProspectsForOwner} prospects in BQ but none with MQL or activity in the last 365 days. Confirm ProspectMQLDate / ProspectLastActivityDate or campaign response in the data.</p>
                    )}
                    {totalProspectsForOwner == null && mqlsSignalsData != null && (
                      <p>Prospect feed returned no rows. Possible causes: owner resolution (session vs BQ user), BQ dataset (HIVEMIND_BQ_DATASET). Confirm owner and dataset in hivemind_web.</p>
                    )}
                    {!territoryCustomer360ActivityLoading && (
                      <p>
                        Customer360 not visible here yet: either no accounts are linked by Salesforce ID, no recent interactions exist on linked accounts, or only low-information events were filtered out.
                      </p>
                    )}
                  </div>
                ) : (
                  <ul className="space-y-2 text-sm">
                    {blendedSignalsRowsScoped.map((s) => {
                      const rawDetail = (s.detail || "").replace(/\s+/g, " ").trim();
                      const detailSegments = rawDetail
                        .split(/\s[·•]\s/g)
                        .map((part) => part.trim())
                        .filter(Boolean);
                      const summaryText = detailSegments[0] ?? rawDetail;
                      const summaryPreview = summaryText.length > 180 ? `${summaryText.slice(0, 177)}...` : summaryText;
                      const navigationPath = Array.from(new Set((rawDetail.match(/https?:\/\/[^\s]+/gi) ?? []).map((u) => u.trim())));
                      const campaignId = (
                        rawDetail.match(/(?:^|\s)Campaign:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const campaignResponseRaw = (
                        rawDetail.match(/(?:^|\s)Campaign response(?:\s*\([^)]+\))?:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const campaignResponses = campaignResponseRaw
                        ? campaignResponseRaw.split(/(?<=\))\s*,\s*/).map((r) => r.trim()).filter(Boolean)
                        : [];
                      const inferredNav = (
                        rawDetail.match(/(?:^|\s)Inferred nav:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const inferredInterest = (
                        rawDetail.match(/(?:^|\s)(?:Inferred\s+)?Interest:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const synthHeadline = (
                        rawDetail.match(/(?:^|\s)Headline:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const synthNextStep = (
                        rawDetail.match(/(?:^|\s)Next step:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const synthEvidence = (
                        rawDetail.match(/(?:^|\s)Evidence:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const synthPeopleRaw = (
                        rawDetail.match(/(?:^|\s)(?:People|Prospects?|Prospect names?|Contacts?):\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const synthPeopleFromDetail = synthPeopleRaw
                        ? synthPeopleRaw
                            .split(/\s*(?:,|;|\band\b)\s*/i)
                            .map((v) => v.trim())
                            .filter((v) => Boolean(v) && isLikelyPersonName(v))
                            .map((name) => ({ name, isMql: false }))
                            .slice(0, 12)
                        : [];
                      const synthPeopleFromRow =
                        "prospectEntries" in s && Array.isArray((s as { prospectEntries?: unknown }).prospectEntries)
                          ? ((s as { prospectEntries: Array<{ name: string; isMql: boolean }> }).prospectEntries ?? [])
                          : [];
                      const synthPeopleStructured =
                        "synthesisPeople" in s && Array.isArray((s as { synthesisPeople?: unknown }).synthesisPeople)
                          ? ((s as { synthesisPeople: string[] }).synthesisPeople ?? []).map((name) => ({ name, isMql: false }))
                          : [];
                      const synthPeople = Array.from(
                        new Map(
                          [...synthPeopleStructured, ...synthPeopleFromDetail, ...synthPeopleFromRow].map((entry) => [entry.name, entry])
                        ).values()
                      ).slice(0, 12);
                      const synthCallTitleStructured =
                        "synthesisCallTitle" in s && (s as { synthesisCallTitle?: string | null }).synthesisCallTitle
                          ? String((s as { synthesisCallTitle?: string | null }).synthesisCallTitle).trim()
                          : "";
                      const synthCallUrlStructured =
                        "synthesisCallUrl" in s && (s as { synthesisCallUrl?: string | null }).synthesisCallUrl
                          ? String((s as { synthesisCallUrl?: string | null }).synthesisCallUrl).trim()
                          : "";
                      const synthCallTitle =
                        synthCallTitleStructured ||
                        (
                          rawDetail.match(/(?:^|\s)Call title:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                          ""
                        ).trim();
                      const synthCallUrl =
                        synthCallUrlStructured ||
                        (
                          rawDetail.match(/(?:^|\s)Call URL:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                          ""
                        ).trim();
                      const synthTopContentStructured =
                        "topContentRecommendations" in s && Array.isArray((s as { topContentRecommendations?: unknown }).topContentRecommendations)
                          ? (
                              (s as {
                                topContentRecommendations?: Array<{
                                  title?: string | null;
                                  url?: string | null;
                                  snippet?: string | null;
                                  similarity?: number | null;
                                }>;
                              }).topContentRecommendations ?? []
                            )
                              .map((item) => {
                                const title = typeof item?.title === "string" && item.title.trim() ? item.title.trim() : "";
                                const url = typeof item?.url === "string" ? item.url.trim() : "";
                                if (!url) return null;
                                return title ? `${title} — ${url}` : url;
                              })
                              .filter((item): item is string => Boolean(item))
                              .slice(0, 3)
                          : [];
                      const synthTopContentRaw = (
                        rawDetail.match(/(?:^|\s)Top content:\s*([^·•]+?)(?=\s(?:·|•)|$)/i)?.[1] ??
                        ""
                      ).trim();
                      const synthTopContentFallback = synthTopContentRaw
                        ? synthTopContentRaw.split(/\s*\|\s*/).map((v) => v.trim()).filter(Boolean).slice(0, 3)
                        : [];
                      const synthTopContent = synthTopContentStructured.length > 0 ? synthTopContentStructured : synthTopContentFallback;
                      const isSynthesisRow = s.sourceSystem === "hivemind" && s.sourceType === "hivemind_signal_synthesis";
                      const hasSynthesisFields = Boolean(
                        synthHeadline || synthNextStep || synthEvidence || synthPeople.length > 0 || synthTopContent.length > 0
                      );
                      const hasStructuredSignalFields =
                        s.sourceSystem === "hivemind" &&
                        (navigationPath.length > 0 || campaignId || campaignResponses.length > 0 || inferredNav || inferredInterest);
                      const primaryAccountHref = getAccountHrefByName(s.headline);
                      const subcontextAccountHref = primaryAccountHref ? null : getAccountHrefByName(s.companyName);
                      const fallbackTrail = detailSegments.slice(1, 7);
                      const hiddenTrailCount = Math.max(0, detailSegments.length - 1 - fallbackTrail.length);
                      const visibleTags = s.tags.slice(0, 2);
                      const hiddenTagCount = Math.max(0, s.tags.length - visibleTags.length);
                      return (
                        <li
                          key={s.key}
                          id={`signal-card-${s.key}`}
                          className={`rounded-lg border border-border/80 bg-card/90 p-3 transition-all duration-300 ease-out hover:-translate-y-0.5 hover:shadow-[0_8px_24px_rgba(15,23,42,0.18)] dark:bg-card/60 ${s.hasActivePipeline ? "border-l-4 border-l-emerald-500/80" : ""} ${
                            primaryAccountHref ? "cursor-pointer hover:border-primary/30 focus-within:border-primary/40" : ""
                          } ${signalsCardFocusKey === s.key ? "ring-2 ring-primary/50 border-primary/40" : ""}`}
                          role={primaryAccountHref ? "button" : undefined}
                          tabIndex={primaryAccountHref ? 0 : undefined}
                          onClick={primaryAccountHref ? () => navigate(primaryAccountHref) : undefined}
                          onKeyDown={primaryAccountHref ? (e) => {
                            if (e.key === "Enter" || e.key === " ") {
                              e.preventDefault();
                              navigate(primaryAccountHref);
                            }
                          } : undefined}
                        >
                          <div className="flex items-start justify-between gap-3">
                            <div className="min-w-0 flex-1">
                              <div className={`text-foreground truncate ${s.sourceType === "sfdc_key_prospect_append_fields" ? "font-semibold" : "font-medium"}`} title={s.headline}>
                                {s.headline}
                              </div>
                              {subcontextAccountHref && s.companyName ? (
                                <Link
                                  to={subcontextAccountHref}
                                  onClick={(e) => e.stopPropagation()}
                                  className="mt-0.5 inline-block text-[11px] text-muted-foreground hover:text-foreground hover:underline truncate max-w-full"
                                  title={s.companyName}
                                >
                                  {s.companyName}
                                </Link>
                              ) : (
                                <div className="mt-0.5 text-[11px] text-muted-foreground truncate" title={s.companyName || ""}>
                                  {s.companyName || "Unknown account"}
                                </div>
                              )}
                            </div>
                            <div className="flex items-center gap-1.5 shrink-0 text-[11px] text-muted-foreground">
                              {s.hasActivePipeline && (
                                <TrendingUp className="h-3.5 w-3.5 text-emerald-600 dark:text-emerald-400" aria-hidden />
                              )}
                              <span>{s.occurredAt ? new Date(s.occurredAt).toLocaleDateString() : "—"}</span>
                            </div>
                          </div>
                          <div className="mt-2 flex flex-wrap items-center gap-1">
                            <span className={`inline-flex rounded-full px-2 py-0.5 text-[10px] font-medium ${
                              s.sourceSystem === "hivemind" ? "bg-primary/15 text-primary" : "bg-muted text-muted-foreground"
                            }`}>
                              {s.sourceSystem === "hivemind" ? "Hivemind" : "Customer360"}
                            </span>
                            <span className="inline-flex rounded-full bg-muted px-2 py-0.5 text-[10px] text-muted-foreground">
                              {s.sourceType}
                            </span>
                            {visibleTags.map((tag) => {
                              const isSourceTag = /^source:\s*/i.test(tag);
                              return (
                                <span
                                  key={`${s.key}-${tag}`}
                                  className={`inline-flex rounded-full px-2 py-0.5 text-[10px] ${
                                    isSourceTag
                                      ? "border border-primary/40 bg-primary/10 text-primary"
                                      : "bg-muted text-muted-foreground"
                                  }`}
                                >
                                  {tag}
                                </span>
                              );
                            })}
                            {hiddenTagCount > 0 && (
                              <span className="inline-flex rounded-full bg-muted px-2 py-0.5 text-[10px] text-muted-foreground">
                                +{hiddenTagCount}
                              </span>
                            )}
                          </div>
                          {!hasStructuredSignalFields && (
                            <div className="mt-2 text-xs leading-5 text-muted-foreground max-h-10 overflow-hidden" title={summaryText || ""}>
                              {summaryPreview || ""}
                            </div>
                          )}
                          {isSynthesisRow && hasSynthesisFields && (
                            <div className="mt-2 rounded-md border border-violet-500/35 bg-violet-500/12 p-2.5 dark:border-violet-500/20 dark:bg-violet-500/5">
                              <div className="space-y-2">
                                {synthHeadline && (
                                  <div>
                                    <div className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">Signal</div>
                                    <div className="mt-1 text-[12px] font-semibold text-foreground">{synthHeadline}</div>
                                  </div>
                                )}
                                {synthPeople.length > 0 && (
                                  <div>
                                    <div className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">Prospects</div>
                                    <div className="mt-1 flex flex-wrap gap-1">
                                      {synthPeople.map((person, idx) => (
                                        <span
                                          key={`${s.key}-person-${idx}`}
                                          className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold ${
                                            person.isMql
                                              ? "border-emerald-500/40 bg-emerald-500/12 text-emerald-700 dark:border-emerald-500/30 dark:bg-emerald-500/10 dark:text-emerald-200"
                                              : "border-violet-500/40 bg-violet-500/12 text-violet-700 dark:border-violet-500/30 dark:bg-violet-500/10 dark:text-violet-200"
                                          }`}
                                        >
                                          {person.isMql ? <CircleDot className="h-3 w-3" /> : <User className="h-3 w-3" />}
                                          {person.name}
                                        </span>
                                      ))}
                                    </div>
                                  </div>
                                )}
                                {synthNextStep && (
                                  <div className="grid grid-cols-[6rem_1fr] gap-2 text-[11px] text-muted-foreground">
                                    <span className="text-muted-foreground/80">Next Step</span>
                                    <span className="text-foreground">{synthNextStep}</span>
                                  </div>
                                )}
                                {synthEvidence && (
                                  <div className="grid grid-cols-[6rem_1fr] gap-2 text-[11px] text-muted-foreground">
                                    <span className="text-muted-foreground/80">Why this</span>
                                    <span>{renderLinkedText(synthEvidence)}</span>
                                  </div>
                                )}
                                {(synthCallTitle || synthCallUrl) && (
                                  <div className="grid grid-cols-[6rem_1fr] gap-2 text-[11px] text-muted-foreground">
                                    <span className="text-muted-foreground/80">Call</span>
                                    <span className="break-all">{renderLinkedText(synthCallTitle || synthCallUrl)}</span>
                                  </div>
                                )}
                                {synthTopContent.length > 0 && (
                                  <div>
                                    <div className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">Suggested Content</div>
                                    <ol className="mt-1 space-y-1 max-h-24 overflow-y-auto pr-1">
                                      {synthTopContent.map((item, idx) => (
                                        <li key={`${s.key}-tc-${idx}`} className="grid grid-cols-[1rem_1fr] gap-1.5 text-[11px] text-muted-foreground">
                                          <span className="text-[10px] text-muted-foreground/80">{idx + 1}.</span>
                                          {(() => {
                                            const url = extractFirstUrl(item);
                                            if (url) {
                                              return (
                                                <a
                                                  href={url}
                                                  target="_blank"
                                                  rel="noreferrer"
                                                  className="text-primary hover:underline break-all"
                                                  title={url}
                                                >
                                                  {url}
                                                </a>
                                              );
                                            }
                                            return <span className="break-all">{renderLinkedText(item)}</span>;
                                          })()}
                                        </li>
                                      ))}
                                    </ol>
                                  </div>
                                )}
                              </div>
                            </div>
                          )}
                          {hasStructuredSignalFields && !(isSynthesisRow && hasSynthesisFields) && (
                            <div className="mt-2 rounded-md border border-border/80 bg-muted/40 p-2 dark:border-border/60 dark:bg-muted/20">
                              <div className="space-y-2">
                                <div>
                                  <div className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">Navigation Path</div>
                                  {navigationPath.length > 0 ? (
                                    <ol className="mt-1 space-y-1 max-h-24 overflow-y-auto pr-1">
                                      {navigationPath.slice(0, 5).map((url, idx) => (
                                        <li key={`${s.key}-url-${idx}`} className="grid grid-cols-[1rem_1fr] gap-1.5 text-[11px] text-muted-foreground">
                                          <span className="text-[10px] text-muted-foreground/80">{idx + 1}.</span>
                                          <a
                                            href={url}
                                            target="_blank"
                                            rel="noreferrer"
                                            className="text-primary hover:underline break-all"
                                            title={url}
                                          >
                                            {url}
                                          </a>
                                        </li>
                                      ))}
                                    </ol>
                                  ) : (
                                    <div className="mt-1 text-[11px] text-muted-foreground">—</div>
                                  )}
                                </div>
                                <div className="grid grid-cols-1 gap-1 text-[11px] text-muted-foreground">
                                  <div className="grid grid-cols-[7rem_1fr] gap-2">
                                    <span className="text-muted-foreground/80">Campaign ID</span>
                                    <span className="truncate" title={campaignId || "—"}>{campaignId || "—"}</span>
                                  </div>
                                  <div className="grid grid-cols-[7rem_1fr] gap-2">
                                    <span className="text-muted-foreground/80">Inferred Nav</span>
                                    <span className="truncate" title={inferredNav || "—"}>{inferredNav || "—"}</span>
                                  </div>
                                  <div className="grid grid-cols-[7rem_1fr] gap-2">
                                    <span className="text-muted-foreground/80">Inferred Interest</span>
                                    <span className="truncate" title={inferredInterest || "—"}>{inferredInterest || "—"}</span>
                                  </div>
                                </div>
                                <details className="group">
                                  <summary className="cursor-pointer list-none text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                                    Campaign Response {campaignResponses.length > 0 ? `(${campaignResponses.length})` : ""}
                                  </summary>
                                  {campaignResponses.length > 0 ? (
                                    <ul className="mt-1 space-y-1 max-h-24 overflow-y-auto pr-1">
                                      {campaignResponses.slice(0, 8).map((resp, idx) => (
                                        <li key={`${s.key}-resp-${idx}`} className="text-[11px] text-muted-foreground break-words">
                                          {renderLinkedText(resp)}
                                        </li>
                                      ))}
                                    </ul>
                                  ) : (
                                    <div className="mt-1 text-[11px] text-muted-foreground">—</div>
                                  )}
                                </details>
                              </div>
                            </div>
                          )}
                          {!hasStructuredSignalFields && fallbackTrail.length > 0 && (
                            <div className="mt-2 rounded-md border border-border/60 bg-muted/20 p-2">
                              <div className="text-[10px] font-medium uppercase tracking-wide text-muted-foreground">
                                Nav History
                              </div>
                              <ol className="mt-1 space-y-1">
                                {fallbackTrail.map((item, idx) => (
                                  <li key={`${s.key}-trail-${idx}`} className="grid grid-cols-[1rem_1fr] items-start gap-1.5 text-[11px] text-muted-foreground">
                                    <span className="text-[10px] text-muted-foreground/80">{idx + 1}.</span>
                                    <span className="break-words" title={item}>{renderLinkedText(item)}</span>
                                  </li>
                                ))}
                              </ol>
                              {hiddenTrailCount > 0 && (
                                <div className="mt-1 text-[10px] text-muted-foreground">+{hiddenTrailCount} more steps</div>
                              )}
                            </div>
                          )}
                        </li>
                      );
                    })}
                  </ul>
                )}
                <p className="text-[11px] text-muted-foreground">
                  Blended stream combines Hivemind MQL/signal events and Customer360 activity (Gmail/calendar/meetings), ordered by newest event.
                </p>
              </div>
            </div>

            <div className={`overflow-hidden transition-all duration-300 ${activeDetail === "engagement" ? "max-h-[460px] opacity-100" : "max-h-0 opacity-0 pointer-events-none"}`}>
              <div className="rounded-lg border bg-card p-4 space-y-3 h-[460px] overflow-y-auto">
                <div className="text-base font-semibold">Engagement</div>
                <p className="text-xs text-muted-foreground">
                  The bar is <strong>engagement magnitude × sentiment weight</strong> (0–100), sourced from Hivemind fields when available. Days since last activity combines Salesforce/Gong-style timestamps from account + opportunities, then layers Customer360 activity in when present.
                </p>
                <ul className="space-y-2 text-sm">
                  {engagementRows.slice(0, 12).map((e) => (
                    <li
                      key={e.id}
                      className="rounded border bg-muted/10 p-2 cursor-pointer hover:bg-muted/20 hover:border-primary/30 transition-colors"
                      role="button"
                      tabIndex={0}
                      onClick={() => navigate(`/account360/accounts/${e.id}`)}
                      onKeyDown={(evt) => {
                        if (evt.key === "Enter" || evt.key === " ") {
                          evt.preventDefault();
                          navigate(`/account360/accounts/${e.id}`);
                        }
                      }}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-medium truncate">{e.name}</span>
                        <span className="text-xs font-semibold">ENG {e.engagementScore}</span>
                      </div>
                      <div className="mt-1 flex items-center gap-2">
                        <div className="flex-1 h-1.5 bg-muted rounded overflow-hidden" title="Engagement score">
                          <div className={`${e.engagementScore >= 75 ? "bg-emerald-500" : e.engagementScore >= 60 ? "bg-amber-500" : "bg-yellow-500"} h-full`} style={{ width: `${Math.max(3, Math.min(100, e.engagementScore))}%` }} />
                        </div>
                        <span className="text-[10px] text-muted-foreground shrink-0">ENG</span>
                      </div>
                      <div className="text-[11px] text-muted-foreground mt-1">
                        {e.daysSinceLastActivity != null ? `Days since last activity: ${e.daysSinceLastActivity}d` : "Days since last activity: —"}
                        {" · "}
                        {e.magnitudePct != null ? `Magnitude: ${Math.round(e.magnitudePct)}` : "Magnitude: —"}
                        {" · "}
                        {e.sentimentWeight != null ? `Sentiment weight: ${e.sentimentWeight.toFixed(2)}` : "Sentiment weight: —"}
                        {e.engagementStatus ? ` · Status: ${e.engagementStatus}` : ""}
                      </div>
                    </li>
                  ))}
                </ul>
              </div>
            </div>

            <div className={`overflow-hidden transition-all duration-300 ${activeDetail === "needs-activity" ? "max-h-[460px] opacity-100" : "max-h-0 opacity-0 pointer-events-none"}`}>
              <div className="rounded-lg border bg-card p-4 space-y-3 h-[460px] overflow-y-auto">
                <div className="text-base font-semibold">Needs Activity — Accounts needing touch</div>
                <p className="text-xs text-muted-foreground">Accounts with ≥1 contact/lead in &quot;Needs Activity&quot; status (Meridian-style). Sorted by recency (longest since last touch first).</p>
                {needsActivityByAccount.length === 0 ? (
                  <p className="text-sm text-muted-foreground">
                    No accounts with prospects in Needs Activity for this territory. Data from MQLs &amp; Signals feed (ProspectStatus). Confirm signed-in user (or as_user) matches prospect owner in BQ.
                  </p>
                ) : (
                  <>
                    <div className="overflow-x-auto">
                      <table className="w-full text-sm border-collapse">
                        <thead>
                          <tr className="border-b border-border text-left text-xs font-medium text-muted-foreground uppercase tracking-wide">
                            <th className="pb-2 pr-3">Account</th>
                            <th className="pb-2 pr-3 w-24">Activity Gap</th>
                            <th className="pb-2 pr-3 w-20">Prospects</th>
                            <th className="pb-2 pr-3 w-20">Compliance</th>
                            <th className="pb-2 pr-3 w-28">Addressable</th>
                            <th className="pb-2 pr-3 w-24">Type Mix</th>
                          </tr>
                        </thead>
                        <tbody>
                          {needsActivityByAccount.slice(0, 15).map((a) => (
                            <tr
                              key={a.accountId ?? a.accountName}
                              className={`border-b border-border/60 ${a.hasActivePipeline ? "bg-emerald-500/5" : ""}`}
                            >
                              <td className="py-2.5 pr-3">
                                <div className="space-y-1">
                                  <div>
                                  {a.accountId ? (
                                    <Link to={`/account360/accounts/${a.accountId}`} className="font-medium text-foreground hover:underline truncate block max-w-[200px]">
                                      {a.accountName}
                                    </Link>
                                  ) : (
                                    <span className="font-medium truncate block max-w-[200px]">{a.accountName}</span>
                                  )}
                                  </div>
                                  <div className="mt-1 flex flex-wrap items-center gap-1">
                                    {a.fireScore != null && (
                                      <span className={`inline-flex items-center gap-1 rounded-full border px-1.5 py-0.5 text-[9px] font-medium leading-none ${
                                        a.fireScore >= 75
                                          ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                                          : a.fireScore >= 60
                                            ? "border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-300"
                                            : "border-slate-500/30 bg-slate-500/10 text-slate-700 dark:text-slate-300"
                                      }`} title={`FIRE ${a.fireScore}`}>
                                        <Flame className="h-2.5 w-2.5" />
                                        FIRE {a.fireScore}
                                      </span>
                                    )}
                                    {a.trend && (
                                      <span className="inline-flex items-center gap-1 rounded-full border border-teal-500/30 bg-teal-500/10 px-1.5 py-0.5 text-[9px] leading-none text-teal-700 dark:text-teal-300" title={`Qualified trend: ${a.trend}`}>
                                        <TrendingUp className="h-2.5 w-2.5" />
                                        {a.trend}
                                      </span>
                                    )}
                                    {a.qualifiedCondition && (
                                      <span className="inline-flex items-center gap-1 rounded-full border border-indigo-500/30 bg-indigo-500/10 px-1.5 py-0.5 text-[9px] leading-none text-indigo-700 dark:text-indigo-300" title={`Qualified condition: ${a.qualifiedCondition}`}>
                                        <Tag className="h-2.5 w-2.5" />
                                        {a.qualifiedCondition}
                                      </span>
                                    )}
                                  </div>
                                  {(() => {
                                    const accountKey = normalizeName(a.accountName);
                                    const related = signalsByAccountKey.get(accountKey) ?? [];
                                    if (related.length === 0) return null;
                                    return (
                                      <div className="flex flex-wrap items-center gap-1.5 pt-0.5">
                                        {related.map((sig) => (
                                          <button
                                            key={`na-sig-${a.accountName}-${sig.key}`}
                                            type="button"
                                            onClick={() => {
                                              setSignalsAccountFocusKey(accountKey);
                                              setSignalsCardFocusKey(sig.key);
                                              setActiveDetail("signals");
                                            }}
                                            className="inline-flex max-w-[220px] overflow-hidden whitespace-nowrap text-ellipsis rounded-full border border-primary/30 bg-primary/10 px-2 py-0.5 text-[10px] text-primary hover:bg-primary/20"
                                            title={sig.headline}
                                          >
                                            {sig.headline}
                                          </button>
                                        ))}
                                      </div>
                                    );
                                  })()}
                                </div>
                              </td>
                              <td className="py-2.5 pr-3 text-muted-foreground">
                                {a.recencyDays != null ? `${a.recencyDays}d` : "—"}
                              </td>
                              <td className="py-2.5 pr-3 text-muted-foreground">
                                {a.prospectCount}
                              </td>
                              <td className="py-2.5 pr-3 text-muted-foreground">
                                {a.complianceRate != null ? `${a.complianceRate}%` : "—"}
                              </td>
                              <td className="py-2.5 pr-3 text-muted-foreground">
                                <span title="To be calculated (e.g. addressable TAM / whitespace)">TBD</span>
                              </td>
                              <td className="py-2.5 pr-3 text-muted-foreground">
                                <span className="inline-flex items-center gap-1 rounded-full border border-border/60 bg-muted/20 px-2 py-0.5 text-[10px]">
                                  E {a.mqlCount}
                                </span>
                                <span className="ml-1 inline-flex items-center gap-1 rounded-full border border-border/60 bg-muted/20 px-2 py-0.5 text-[10px]">
                                  I {a.implicitCount}
                                </span>
                              </td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                    <p className="text-[11px] text-muted-foreground pt-1">
                      <strong>Activity Gap</strong> = days since the first prospect at that account entered Needs Activity (fallbacks to latest known SFDC/Gong/Customer360 timestamp when needed). <strong>Prospects</strong> = count currently in Needs Activity. <strong>Type Mix</strong> = Explicit (E/MQL) vs Implicit (I/non-MQL). <strong>Addressable</strong> remains TBD.
                    </p>
                  </>
                )}
              </div>
            </div>

            <div className={`overflow-hidden transition-all duration-300 ${activeDetail === "actions" ? "max-h-[460px] opacity-100" : "max-h-0 opacity-0 pointer-events-none"}`}>
              <div className="rounded-lg border bg-card p-4 space-y-3 h-[460px] overflow-y-auto">
                <div className="text-base font-semibold">AI Suggested Actions — Sorted by Urgency</div>
                {suggestedActions.length === 0 ? (
                  <p className="text-sm text-muted-foreground">No derived actions yet. Required live sources for fuller parity: meetings feed, stage aging, inactivity rollups.</p>
                ) : (
                  <ul className="space-y-2 text-sm">
                    {suggestedActions.map((a, i) => {
                      const actionPrimaryName = a.text.split(":")[0]?.trim();
                      const actionAccountHref = getAccountHrefByName(actionPrimaryName);
                      return (
                      <li
                        key={i}
                        className={`rounded border bg-muted/10 p-2 flex items-center justify-between gap-2 ${
                          actionAccountHref ? "cursor-pointer hover:bg-muted/20 hover:border-primary/30 transition-colors" : ""
                        }`}
                        role={actionAccountHref ? "button" : undefined}
                        tabIndex={actionAccountHref ? 0 : undefined}
                        onClick={actionAccountHref ? () => navigate(actionAccountHref) : undefined}
                        onKeyDown={actionAccountHref ? (evt) => {
                          if (evt.key === "Enter" || evt.key === " ") {
                            evt.preventDefault();
                            navigate(actionAccountHref);
                          }
                        } : undefined}
                      >
                        <span className="truncate">{a.text}</span>
                        <span className={`text-xs font-semibold ${
                          a.priority === "high" ? "text-red-600 dark:text-red-400" :
                          a.priority === "med" ? "text-amber-600 dark:text-amber-400" :
                          "text-muted-foreground"
                        }`}>{a.priority.toUpperCase()}</span>
                      </li>
                    );
                    })}
                  </ul>
                )}
              </div>
            </div>
          </div>

          {/* Pipeline Forecast by Stage — full width, larger */}
          <div className="rounded-lg border bg-card p-4 space-y-3 w-full">
            <div className="text-base font-semibold">Pipeline Forecast by Stage</div>
            {kpisLoading ? (
              <div className="flex items-center gap-2 text-xs text-muted-foreground"><Loader2 className="h-3.5 w-3.5 animate-spin" /> Loading stage forecast...</div>
            ) : displayedStageForecast.length === 0 ? (
              <p className="text-xs text-muted-foreground">Missing stage forecast rows (`pipelineByStage`) for stacked forecast view.</p>
            ) : (
              <div className="space-y-2">
                {displayedStageForecast.map((s, i) => {
                  const amount = s.pipelineAmount ?? 0;
                  const widthPct = stageTotal > 0 ? (amount / stageTotal) * 100 : 0;
                  const colors = ["bg-blue-600", "bg-cyan-500", "bg-indigo-500", "bg-violet-500", "bg-slate-500"];
                  const oppCount = (s as { opportunityCount?: number }).opportunityCount ?? 0;
                  return (
                    <div key={`${s.stage}-${i}`} className="flex items-center gap-3 rounded-md px-2 py-1.5 text-sm hover:bg-muted/20 transition-colors">
                      <div className="w-36 shrink-0" title={s.stage ?? "Unknown"}>
                        <div className="text-muted-foreground truncate">{s.stage ?? "Unknown"}</div>
                        <div className="mt-0.5 text-[11px] text-muted-foreground flex items-center gap-2">
                          <span className="tabular-nums">{oppCount} {oppCount === 1 ? "opp" : "opps"}</span>
                          <span className="tabular-nums">Prob {formatProbabilityPct(s.weightedAdjustedProbability ?? null)}</span>
                        </div>
                      </div>
                      <div className="min-w-0 flex-1 h-5 rounded-md overflow-hidden border grid grid-cols-[1fr_4rem] bg-muted/30">
                        <div className="h-full min-w-0 overflow-hidden">
                          <div
                            className={`h-full ${colors[i % colors.length]} transition-[width] duration-300`}
                            style={{ width: `${Math.max(0, Math.min(100, widthPct))}%` }}
                          />
                        </div>
                        <div className="h-full bg-muted/50 rounded-r-md" aria-hidden />
                      </div>
                      <div className="shrink-0 min-w-[16rem] text-right ml-auto pl-3 border-l border-border/60">
                        <div className="flex items-center justify-end gap-2 text-sm">
                          <span className="inline-flex items-center rounded-full border border-violet-500/30 bg-violet-500/10 px-2 py-0.5 font-semibold tabular-nums text-violet-700 dark:text-violet-300">
                            {formatCurrency(amount)}
                          </span>
                          <span className="inline-flex items-center rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2 py-0.5 tabular-nums whitespace-nowrap text-emerald-700 dark:text-emerald-300">
                            Exp {formatCurrency(s.expectedClosedAmount ?? 0)}
                          </span>
                        </div>
                        <div className="mt-1 text-[11px] text-muted-foreground">
                          {(s as { avgDaysInStage?: number | null }).avgDaysInStage != null &&
                          (s as { medianDaysInStage?: number | null }).medianDaysInStage != null
                            ? `Avg ${Math.round((s as { avgDaysInStage: number }).avgDaysInStage)}d · Median ${Math.round((s as { medianDaysInStage: number }).medianDaysInStage)}d`
                            : ""}
                        </div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>


          {/* Non-prototype helper panels intentionally omitted. */}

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
                  list="territory-ai-filter-options"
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
                      <span key={`ai-chip-${tag}`} className="inline-flex rounded-full border border-violet-500/40 bg-violet-500/15 px-2 py-0.5 text-[10px] text-violet-700 dark:border-violet-500/30 dark:bg-violet-500/10 dark:text-violet-300">
                        {tag}
                      </span>
                    ))}
                  </div>
                )}
                <datalist id="territory-ai-filter-options">
                  {accountFilterOptions.map((opt) => (
                    <option key={`ai-filter-${opt.slug}`} value={`@${opt.slug}`}>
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
                  placeholder="Summarize why this territory is slipping and propose next actions."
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
                  list="territory-content-filter-options"
                  value={contentFilterInput}
                  onChange={(e) => setContentFilterInput(e.target.value)}
                  placeholder="@capital-one-financial @super-tag"
                  className="transition-all duration-200 focus-visible:ring-cyan-500/50"
                />
                {contentFilterChips.length > 0 && (
                  <div className="flex flex-wrap gap-1.5">
                    {contentFilterChips.map((tag) => (
                      <span key={`content-chip-${tag}`} className="inline-flex rounded-full border border-cyan-500/40 bg-cyan-500/15 px-2 py-0.5 text-[10px] text-cyan-700 dark:border-cyan-500/30 dark:bg-cyan-500/10 dark:text-cyan-300">
                        {tag}
                      </span>
                    ))}
                  </div>
                )}
                <datalist id="territory-content-filter-options">
                  {accountFilterOptions.map((opt) => (
                    <option key={`content-filter-${opt.slug}`} value={`@${opt.slug}`}>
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
                  placeholder="Find the most relevant content for cloud connectivity objections."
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
