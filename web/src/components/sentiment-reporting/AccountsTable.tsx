import { useState, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "react-router-dom";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  ChevronUp,
  ChevronDown,
  ChevronsUpDown,
  ArrowRight,
  Users,
  Info,
} from "lucide-react";
import { formatCurrency } from "@/lib/utils";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { Sparkline } from "./Sparkline";
import { api } from "@/api/client";
import { formatDistanceToNow } from "date-fns";
import {
  getSentimentBadgeColor,
  getSeverityBadgeColor,
  getSeverityLabel,
  getAffectIcon,
  getAffectBadgeColor,
} from "./sentiment-utils";
import type { RiskCategory } from "@/api/types";

interface AccountsTableProps {
  timeWindow: number;
  sourceTypes: string[];
  segment?: string;
  riskCategory?: RiskCategory | null;
  sortBy: string;
  sortDir: string;
  onSortChange: (sortBy: string, sortDir: string) => void;
}

export function AccountsTable({
  timeWindow,
  sourceTypes,
  segment,
  riskCategory,
  sortBy,
  sortDir,
  onSortChange,
}: AccountsTableProps) {
  const navigate = useNavigate();
  const [page, setPage] = useState(1);

  // Reset to page 1 when filters change
  useEffect(() => {
    setPage(1);
  }, [timeWindow, sourceTypes, segment, riskCategory]);

  const { data, isLoading, error, refetch } = useQuery({
    queryKey: [
      "sentimentAccounts",
      timeWindow,
      sourceTypes,
      segment,
      riskCategory,
      sortBy,
      sortDir,
      page,
    ],
    queryFn: () =>
      api.getSentimentAccounts({
        window: timeWindow,
        source_types: sourceTypes.length > 0 ? sourceTypes : undefined,
        segment,
        risk_category: riskCategory ?? undefined,
        sort_by: sortBy,
        sort_dir: sortDir,
        page,
        page_size: 50,
      }),
  });

  const handleSort = (column: string) => {
    if (sortBy === column) {
      onSortChange(column, sortDir === "ASC" ? "DESC" : "ASC");
    } else {
      onSortChange(column, "DESC");
    }
  };

  const getSortIcon = (column: string) => {
    if (sortBy !== column) {
      return <ChevronsUpDown className="h-3 w-3 opacity-50" />;
    }
    return sortDir === "ASC" ? (
      <ChevronUp className="h-3 w-3" />
    ) : (
      <ChevronDown className="h-3 w-3" />
    );
  };

  if (isLoading) {
    return (
      <div className="glass-card rounded-xl overflow-hidden">
        <div className="flex items-center justify-center py-20">
          <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
        </div>
      </div>
    );
  }

  if (error) {
    return (
      <div className="glass-card rounded-xl overflow-hidden">
        <div className="flex flex-col items-center justify-center py-20 gap-4">
          <div className="text-center">
            <p className="text-rose-600 font-medium">Failed to load accounts</p>
            <p className="text-sm text-rose-500 mt-1">{(error as Error).message}</p>
          </div>
          <Button variant="outline" size="sm" onClick={() => refetch()}>
            Retry
          </Button>
        </div>
      </div>
    );
  }

  return (
    <div className="glass-card rounded-xl overflow-hidden">
      {/* Header */}
      <div className="flex items-center gap-3 border-b border-border/50 px-5 py-4">
        <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500/25 to-violet-600/10 ring-1 ring-violet-500/30">
          <Users className="h-4 w-4 text-violet-400" />
        </div>
        <div>
          <h3 className="font-display font-semibold text-lg tracking-tight">All Accounts</h3>
          <p className="text-xs text-muted-foreground">
            {data?.total_count || 0} accounts with sentiment data
          </p>
        </div>
      </div>

      {/* Table */}
      <div className="overflow-x-auto">
        <table className="w-full">
          <thead>
            <tr className="border-b border-border/30">
              <th
                className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground cursor-pointer hover:text-foreground transition-colors min-w-[180px] max-w-[280px]"
                onClick={() => handleSort("name")}
              >
                <div className="flex items-center gap-1">
                  Account
                  {getSortIcon("name")}
                </div>
              </th>
              <th
                className="px-3 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground cursor-pointer hover:text-foreground transition-colors"
                onClick={() => handleSort("sentiment")}
              >
                <div className="flex items-center gap-1">
                  Sentiment
                  {getSortIcon("sentiment")}
                  <TooltipProvider>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3 w-3 cursor-help hover:text-foreground transition-colors" />
                      </TooltipTrigger>
                      <TooltipContent className="max-w-xs p-3 bg-popover/95 backdrop-blur-sm border-border/50 shadow-xl z-[100]">
                        <div className="space-y-2 text-xs">
                          <p className="font-medium text-foreground">Account Sentiment</p>
                          <p className="text-muted-foreground">
                            Weighted average sentiment from calls, emails, and activity logs.
                            Excludes support tickets. Range: -1 (negative) to +1 (positive).
                          </p>
                          <p className="text-muted-foreground">
                            Recent interactions and calls are weighted more heavily.
                          </p>
                        </div>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                </div>
              </th>
              <th className="px-3 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden md:table-cell">
                <div className="flex items-center gap-1">
                  Support
                  <TooltipProvider>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3 w-3 cursor-help hover:text-foreground transition-colors" />
                      </TooltipTrigger>
                      <TooltipContent className="max-w-xs p-3 bg-popover/95 backdrop-blur-sm border-border/50 shadow-xl z-[100]">
                        <div className="space-y-2 text-xs">
                          <p className="font-medium text-foreground">Support Sentiment</p>
                          <p className="text-muted-foreground">
                            Average sentiment from Zendesk support tickets only.
                            Tracked separately as a lagging indicator of customer satisfaction.
                          </p>
                        </div>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                </div>
              </th>
              <th className="px-3 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground">
                Trend
              </th>
              <th
                className="px-3 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground cursor-pointer hover:text-foreground transition-colors hidden md:table-cell"
                onClick={() => handleSort("neg_interactions")}
              >
                <div className="flex items-center gap-1">
                  Neg
                  {getSortIcon("neg_interactions")}
                </div>
              </th>
              <th className="px-3 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground">
                <div className="flex items-center gap-1">
                  Severity
                  <TooltipProvider>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3 w-3 cursor-help hover:text-foreground transition-colors" />
                      </TooltipTrigger>
                      <TooltipContent className="max-w-xs p-3 bg-popover/95 backdrop-blur-sm border-border/50 shadow-xl z-[100]">
                        <div className="space-y-2 text-xs">
                          <p className="font-medium text-foreground">Issue Severity</p>
                          <p className="text-muted-foreground">
                            Maximum severity of issues raised in interactions.
                            Measures business impact: blocking issues, escalations, churn risk mentions.
                          </p>
                          <p className="text-muted-foreground">
                            Excludes Zendesk tickets. High severity (&gt; 0.5) indicates urgent attention needed.
                          </p>
                        </div>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                </div>
              </th>
              <th className="px-3 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden lg:table-cell">
                <div className="flex items-center gap-1">
                  Affect
                  <TooltipProvider>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3 w-3 cursor-help hover:text-foreground transition-colors" />
                      </TooltipTrigger>
                      <TooltipContent className="max-w-xs p-3 bg-popover/95 backdrop-blur-sm border-border/50 shadow-xl z-[100]">
                        <div className="space-y-2 text-xs">
                          <p className="font-medium text-foreground">Emotional Affect</p>
                          <p className="text-muted-foreground">
                            Intensity of emotional expression in interactions.
                            High affect indicates strong feelings (frustration, enthusiasm, urgency).
                          </p>
                          <p className="text-muted-foreground">
                            Combined with severity to identify high-impact situations needing immediate attention.
                          </p>
                        </div>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                </div>
              </th>
              <th className="px-3 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden md:table-cell">
                <div className="flex items-center gap-1">
                  Flags
                  <TooltipProvider>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Info className="h-3 w-3 cursor-help hover:text-foreground transition-colors" />
                      </TooltipTrigger>
                      <TooltipContent className="max-w-xs p-3 bg-popover/95 backdrop-blur-sm border-border/50 shadow-xl z-[100]">
                        <div className="space-y-2 text-xs">
                          <p className="font-medium text-foreground">Account Flags</p>
                          <ul className="space-y-1.5 text-muted-foreground">
                            <li>
                              <span className="text-rose-500 font-medium">High Impact</span>
                              <span className="mx-1">—</span>
                              Severity score ≥ 0.5 combined with affect strength ≥ 0.5
                            </li>
                            <li>
                              <span className="text-orange-500 font-medium">Declining</span>
                              <span className="mx-1">—</span>
                              Sentiment trending down more than 0.05 points per week
                            </li>
                          </ul>
                        </div>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                </div>
              </th>
              <th className="px-3 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden sm:table-cell">
                Last Active
              </th>
              <th className="px-2 py-3 w-8"></th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border/20">
            {data?.accounts.map((account, index) => (
              <tr
                key={account.company_id}
                className="table-row-hover cursor-pointer group opacity-0 animate-fade-up"
                style={{ animationDelay: `${100 + index * 30}ms`, animationFillMode: 'forwards' }}
                onClick={() => navigate(`/accounts/${account.company_id}/sentiment`)}
              >
                <td className="px-4 py-3 min-w-[180px] max-w-[280px]">
                  <div className="flex items-center gap-2">
                    <span
                      className={`h-2.5 w-2.5 rounded-full shrink-0 ${
                        account.avg_account_sentiment < -0.3
                          ? 'bg-red-500'
                          : account.avg_account_sentiment < -0.1
                          ? 'bg-orange-500'
                          : account.avg_account_sentiment < 0.1
                          ? 'bg-amber-500'
                          : 'bg-emerald-500'
                      }`}
                    />
                    <div className="min-w-0 flex-1">
                      <span className="font-medium text-foreground/90 group-hover:text-foreground transition-colors truncate block">
                        {account.name}
                      </span>
                      <p className="text-xs text-muted-foreground mt-0.5 truncate">
                        {account.total_arr > 0
                          ? `${formatCurrency(account.total_arr)} ARR`
                          : "No ARR"}
                        {account.csm_owner && ` · ${account.csm_owner}`}
                      </p>
                    </div>
                  </div>
                </td>
                <td className="px-3 py-3">
                  <Badge
                    variant="outline"
                    className={getSentimentBadgeColor(account.avg_account_sentiment)}
                  >
                    {account.avg_account_sentiment > 0 ? "+" : ""}
                    {account.avg_account_sentiment.toFixed(2)}
                  </Badge>
                </td>
                <td className="px-3 py-3 hidden md:table-cell">
                  <Badge
                    variant="outline"
                    className={getSentimentBadgeColor(account.avg_support_sentiment)}
                  >
                    {account.avg_support_sentiment > 0 ? "+" : ""}
                    {account.avg_support_sentiment.toFixed(2)}
                  </Badge>
                </td>
                <td className="px-3 py-3">
                  <Sparkline data={account.sparkline_data} slope={account.account_slope_per_week} />
                </td>
                <td className="px-3 py-3 hidden md:table-cell">
                  <span className={`font-mono text-sm ${
                    account.neg_interactions > 10
                      ? 'text-rose-500 font-medium'
                      : account.neg_interactions > 5
                      ? 'text-orange-500'
                      : 'text-muted-foreground'
                  }`}>
                    {account.neg_interactions}
                  </span>
                </td>
                <td className="px-3 py-3">
                  <Badge
                    variant="outline"
                    className={getSeverityBadgeColor(account.max_severity_score)}
                  >
                    {getSeverityLabel(account.max_severity_score)}
                  </Badge>
                </td>
                <td className="px-3 py-3 hidden lg:table-cell">
                  <span
                    className={`inline-flex items-center px-2 py-0.5 rounded text-xs whitespace-nowrap ${getAffectBadgeColor(account.max_affect_strength)}`}
                    title={`Affect: ${account.max_affect_label}`}
                  >
                    {getAffectIcon(account.max_affect_strength)} {account.max_affect_label}
                  </span>
                </td>
                <td className="px-3 py-3 hidden md:table-cell">
                  <div className="flex items-center gap-1 flex-nowrap">
                    {account.is_high_impact && (
                      <Badge variant="outline" className="text-rose-600 bg-rose-500/10 border-rose-500/30 text-xs whitespace-nowrap">
                        High Impact
                      </Badge>
                    )}
                    {account.account_slope_per_week < -0.05 && (
                      <Badge variant="outline" className="text-orange-600 bg-orange-500/10 border-orange-500/30 text-xs whitespace-nowrap">
                        Declining
                      </Badge>
                    )}
                  </div>
                </td>
                <td className="px-3 py-3 hidden sm:table-cell">
                  <span className="text-sm text-muted-foreground whitespace-nowrap">
                    {formatDistanceToNow(new Date(account.last_activity), {
                      addSuffix: true,
                    })}
                  </span>
                </td>
                <td className="px-2 py-3">
                  <ArrowRight className="h-4 w-4 text-muted-foreground opacity-0 -translate-x-1 transition-all group-hover:opacity-100 group-hover:translate-x-0" />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {/* Footer with pagination */}
      {data && data.accounts.length > 0 && (
        <div className="flex items-center justify-between border-t border-border/30 px-5 py-3">
          <p className="text-xs text-muted-foreground">
            Showing {(page - 1) * 50 + 1} - {Math.min(page * 50, data.total_count)} of {data.total_count} accounts
          </p>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={page === 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              Previous
            </Button>
            <span className="text-sm text-muted-foreground">Page {page}</span>
            <Button
              variant="outline"
              size="sm"
              disabled={!data || page * 50 >= data.total_count}
              onClick={() => setPage((p) => p + 1)}
            >
              Next
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}
