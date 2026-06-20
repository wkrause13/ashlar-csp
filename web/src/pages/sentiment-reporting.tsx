import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { SummaryDashboard } from "@/components/sentiment-reporting/SummaryDashboard";
import { TopNegativeInteractionsWidget } from "@/components/sentiment-reporting/TopNegativeInteractionsWidget";
import { ChurnRiskInteractionsWidget } from "@/components/sentiment-reporting/ChurnRiskInteractionsWidget";
import { AccountsTable } from "@/components/sentiment-reporting/AccountsTable";
import { FilterBar } from "@/components/sentiment-reporting/FilterBar";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { X } from "lucide-react";
import { BarChart3, RefreshCw } from "lucide-react";
import type { RiskCategory } from "@/api/types";
import { RISK_CATEGORY_LABELS, RISK_CATEGORY_COLORS } from "@/api/types";

export function SentimentReportingPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const [isRefreshing, setIsRefreshing] = useState(false);

  // Initialize state from URL params
  const [timeWindow, setTimeWindow] = useState(
    parseInt(searchParams.get("window") || "90")
  );
  const [sourceTypes, setSourceTypes] = useState<string[]>(
    searchParams.get("sources")?.split(",").filter(Boolean) || []
  );
  const [segmentType, setSegmentType] = useState("account_size");
  const [sortBy, setSortBy] = useState("sentiment");
  const [sortDir, setSortDir] = useState("ASC");
  const [riskCategory, setRiskCategory] = useState<RiskCategory | null>(
    (searchParams.get("risk_category") as RiskCategory) || null
  );
  const [segment, setSegment] = useState<string | null>(
    searchParams.get("segment") || null
  );

  // Update URL when filters change
  const updateFilters = (updates: Record<string, string | undefined>) => {
    const newParams = new URLSearchParams(searchParams);
    Object.entries(updates).forEach(([key, value]) => {
      if (value) {
        newParams.set(key, value);
      } else {
        newParams.delete(key);
      }
    });
    setSearchParams(newParams);
  };

  const handleTimeWindowChange = (window: number) => {
    setTimeWindow(window);
    updateFilters({ window: window.toString() });
  };

  const handleSourceTypesChange = (types: string[]) => {
    setSourceTypes(types);
    updateFilters({ sources: types.length > 0 ? types.join(",") : undefined });
  };

  const handleReset = () => {
    setTimeWindow(90);
    setSourceTypes([]);
    setRiskCategory(null);
    setSegment(null);
    setSearchParams({});
  };

  const handleSegmentTypeChange = (newSegmentType: string) => {
    setSegmentType(newSegmentType);
    // Reset segment filter when segment type changes
    setSegment(null);
    updateFilters({ segment: undefined });
  };

  const handleSortChange = (newSortBy: string, newSortDir: string) => {
    setSortBy(newSortBy);
    setSortDir(newSortDir);
  };

  const handleRiskCategoryClick = (category: string) => {
    // Toggle off if clicking the same category
    if (riskCategory === category) {
      setRiskCategory(null);
      updateFilters({ risk_category: undefined });
    } else {
      setRiskCategory(category as RiskCategory);
      updateFilters({ risk_category: category });
    }
  };

  const handleSegmentClick = (segmentValue: string) => {
    // Toggle off if clicking the same segment
    if (segment === segmentValue) {
      setSegment(null);
      updateFilters({ segment: undefined });
    } else {
      setSegment(segmentValue);
      updateFilters({ segment: segmentValue });
    }
  };

  const handleClearRiskCategory = () => {
    setRiskCategory(null);
    updateFilters({ risk_category: undefined });
  };

  const handleClearSegment = () => {
    setSegment(null);
    updateFilters({ segment: undefined });
  };

  const handleRefresh = async () => {
    setIsRefreshing(true);
    try {
      // Invalidate all sentiment-related queries
      await queryClient.invalidateQueries({ queryKey: ["portfolioSentiment"] });
      await queryClient.invalidateQueries({ queryKey: ["sentimentAccounts"] });
      await queryClient.invalidateQueries({ queryKey: ["portfolioNegativeInteractions"] });
      await queryClient.invalidateQueries({ queryKey: ["portfolioChurnRiskInteractions"] });
    } finally {
      setIsRefreshing(false);
    }
  };

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <div className="p-2 bg-indigo-500/10 rounded-lg">
            <BarChart3 className="h-5 w-5 text-indigo-500" />
          </div>
          <div>
            <h1 className="text-2xl font-bold">Sentiment Reporting</h1>
            <p className="text-sm text-muted-foreground">
              Monitor customer sentiment trends and identify at-risk accounts
            </p>
          </div>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={handleRefresh}
          disabled={isRefreshing}
        >
          <RefreshCw
            className={`h-4 w-4 mr-2 ${isRefreshing ? "animate-spin" : ""}`}
          />
          Refresh
        </Button>
      </div>

      {/* Filters */}
      <div className="flex items-center justify-between gap-4">
        <FilterBar
          timeWindow={timeWindow}
          onTimeWindowChange={handleTimeWindowChange}
          sourceTypes={sourceTypes}
          onSourceTypesChange={handleSourceTypesChange}
          onReset={handleReset}
        />
        {/* Active Filters Badges */}
        <div className="flex items-center gap-2">
          {riskCategory && (
            <Badge
              variant="outline"
              className="gap-1.5 pr-1.5"
              style={{
                borderColor: RISK_CATEGORY_COLORS[riskCategory],
                color: RISK_CATEGORY_COLORS[riskCategory],
                backgroundColor: `${RISK_CATEGORY_COLORS[riskCategory]}10`,
              }}
            >
              {RISK_CATEGORY_LABELS[riskCategory]} Filter
              <button
                onClick={handleClearRiskCategory}
                className="rounded-full p-0.5 hover:bg-black/10 dark:hover:bg-white/10"
              >
                <X className="h-3 w-3" />
              </button>
            </Badge>
          )}
          {segment && (
            <Badge
              variant="outline"
              className="gap-1.5 pr-1.5 border-primary/50 bg-primary/5 text-primary"
            >
              Segment: {segment}
              <button
                onClick={handleClearSegment}
                className="rounded-full p-0.5 hover:bg-black/10 dark:hover:bg-white/10"
              >
                <X className="h-3 w-3" />
              </button>
            </Badge>
          )}
        </div>
      </div>

      {/* Summary Dashboard */}
      <SummaryDashboard
        timeWindow={timeWindow}
        sourceTypes={sourceTypes}
        segmentType={segmentType}
        onSegmentTypeChange={handleSegmentTypeChange}
        onRiskCategoryClick={handleRiskCategoryClick}
        selectedRiskCategory={riskCategory}
        onSegmentClick={handleSegmentClick}
        selectedSegment={segment}
      />

      {/* Interaction Widgets - Side by Side */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <TopNegativeInteractionsWidget sourceTypes={sourceTypes} />
        <ChurnRiskInteractionsWidget sourceTypes={sourceTypes} />
      </div>

      {/* Accounts Table */}
      <AccountsTable
        timeWindow={timeWindow}
        sourceTypes={sourceTypes}
        segment={segment || undefined}
        riskCategory={riskCategory}
        sortBy={sortBy}
        sortDir={sortDir}
        onSortChange={handleSortChange}
      />
    </div>
  );
}
