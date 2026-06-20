import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/api/client";
import { useDashboardFilters } from "@/hooks/useDashboardFilters";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
} from "@/components/ui/popover";
import { Button } from "@/components/ui/button";
import { Users, Calendar, X, SlidersHorizontal, Loader2 } from "lucide-react";
import { useState } from "react";
import type { View, ViewCategory } from "@/api/types";

const ALL_COMPANIES_VALUE = "__all__";

/**
 * Format a Date as YYYY-MM-DD for URL compatibility.
 */
function formatDate(date: Date): string {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, "0");
  const day = String(date.getDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

function getThisMonthRange(): { start: string; end: string } {
  const now = new Date();
  const firstDay = new Date(now.getFullYear(), now.getMonth(), 1);
  return { start: formatDate(firstDay), end: formatDate(now) };
}

function getThisQuarterRange(): { start: string; end: string } {
  const now = new Date();
  const quarter = Math.floor(now.getMonth() / 3);
  const firstDayOfQuarter = new Date(now.getFullYear(), quarter * 3, 1);
  return { start: formatDate(firstDayOfQuarter), end: formatDate(now) };
}

interface InlineFilterBarProps {
  /** Whether dashboard data is currently being fetched */
  isFetching?: boolean;
}

/**
 * InlineFilterBar - A clean, single-line filter toolbar for the dashboard.
 *
 * Features:
 * - Inline layout with cohort and time window selectors side by side
 * - Active filters show with individual clear buttons
 * - "Clear all" link appears when any filter is active
 * - No collapsible panel - filters are always visible
 * - Loading indicator when data is being fetched
 * - Refined aesthetic matching the dashboard's glass-card style
 */
export function InlineFilterBar({ isFetching = false }: InlineFilterBarProps) {
  const {
    viewId,
    setViewId,
    days,
    start,
    end,
    setDays,
    setDateRange,
    clearTimeFilter,
    activeFilterCount,
    clearAllFilters,
  } = useDashboardFilters();

  const [showCustomPicker, setShowCustomPicker] = useState(false);
  const [customStart, setCustomStart] = useState("");
  const [customEnd, setCustomEnd] = useState("");

  // Fetch views for cohort selector
  const { data: allViews = [], isLoading: isLoadingViews } = useQuery({
    queryKey: ["views", "companies"],
    queryFn: () => api.listViews("companies"),
  });

  const { data: categories = [], isLoading: isLoadingCategories } = useQuery({
    queryKey: ["viewCategories", "companies"],
    queryFn: () => api.listViewCategories("companies"),
  });

  const isLoading = isLoadingViews || isLoadingCategories;

  // Group views by category
  const groupedViews = useMemo(() => {
    const groups: Map<string | null, View[]> = new Map();
    categories.forEach((cat: ViewCategory) => groups.set(cat.id, []));
    groups.set(null, []);
    allViews.forEach((view: View) => {
      const categoryId = view.categoryId ?? null;
      if (!groups.has(categoryId)) groups.set(categoryId, []);
      groups.get(categoryId)!.push(view);
    });
    return groups;
  }, [allViews, categories]);

  const sortedCategories = useMemo(
    () => [...categories].sort((a, b) => a.order - b.order),
    [categories]
  );

  // Cohort display
  const currentView = allViews.find((v: View) => v.id === viewId);
  const cohortLabel = viewId
    ? isLoading
      ? "Loading..."
      : currentView?.name ?? "Unknown View"
    : "All Companies";

  // Time display
  const getTimeLabel = (): string => {
    if (start && end) return `${start} → ${end}`;
    if (days) return `Last ${days} days`;
    return "Default (120 days)";
  };

  const getCurrentTimeValue = (): string => {
    if (start && end) return "custom";
    if (days) return `days-${days}`;
    return "default";
  };

  const handleCohortChange = (value: string) => {
    setViewId(value === ALL_COMPANIES_VALUE ? null : value);
  };

  const handleTimeChange = (value: string) => {
    if (value === "default") {
      clearTimeFilter();
    } else if (value === "custom") {
      setCustomStart(start || "");
      setCustomEnd(end || "");
      setShowCustomPicker(true);
    } else if (value === "this-month") {
      const range = getThisMonthRange();
      setDateRange(range.start, range.end);
    } else if (value === "this-quarter") {
      const range = getThisQuarterRange();
      setDateRange(range.start, range.end);
    } else if (value.startsWith("days-")) {
      const daysValue = parseInt(value.replace("days-", ""), 10);
      if (!isNaN(daysValue)) setDays(daysValue);
    }
  };

  const handleApplyCustomRange = () => {
    if (customStart && customEnd) {
      setDateRange(customStart, customEnd);
      setShowCustomPicker(false);
    }
  };

  const uncategorizedViews = groupedViews.get(null) ?? [];
  const hasCohortFilter = !!viewId;
  const hasTimeFilter = !!days || !!start || !!end;

  return (
    <div className="flex items-center justify-between gap-4">
      {/* Left side: Filter controls */}
      <div className="flex items-center gap-3">
        {/* Filter icon indicator with loading state */}
        <div className="flex items-center gap-2 text-muted-foreground">
          {isFetching ? (
            <Loader2 className="h-4 w-4 animate-spin text-violet-400" />
          ) : (
            <SlidersHorizontal className="h-4 w-4" />
          )}
          <span className="text-sm font-medium hidden sm:inline">Filters</span>
        </div>

        {/* Cohort Selector */}
        <div className="relative group">
          <Select
            value={viewId ?? ALL_COMPANIES_VALUE}
            onValueChange={handleCohortChange}
          >
            <SelectTrigger
              className={`
                w-[180px] h-9 text-sm transition-all
                ${hasCohortFilter
                  ? "border-violet-500/40 bg-violet-500/5 ring-1 ring-violet-500/20"
                  : "border-border/60 hover:border-border"}
              `}
              aria-busy={isLoading}
            >
              <div className="flex items-center gap-2">
                <Users className={`h-3.5 w-3.5 ${hasCohortFilter ? "text-violet-400" : "text-muted-foreground"}`} />
                <SelectValue placeholder="All Companies">
                  <span className={hasCohortFilter ? "text-violet-300" : ""}>
                    {cohortLabel}
                  </span>
                </SelectValue>
              </div>
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ALL_COMPANIES_VALUE}>All Companies</SelectItem>
              {isLoading && (
                <SelectItem value="__loading__" disabled>
                  Loading views...
                </SelectItem>
              )}
              {sortedCategories.map((category) => {
                const categoryViews = groupedViews.get(category.id) ?? [];
                if (categoryViews.length === 0) return null;
                return (
                  <SelectGroup key={category.id}>
                    <SelectLabel className="text-xs font-semibold text-muted-foreground px-2 py-1.5">
                      {category.name}
                    </SelectLabel>
                    {categoryViews.map((view) => (
                      <SelectItem key={view.id} value={view.id} className="pl-4">
                        {view.name}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                );
              })}
              {uncategorizedViews.length > 0 && (
                <SelectGroup>
                  {sortedCategories.length > 0 && (
                    <SelectLabel className="text-xs font-semibold text-muted-foreground px-2 py-1.5">
                      Other
                    </SelectLabel>
                  )}
                  {uncategorizedViews.map((view) => (
                    <SelectItem
                      key={view.id}
                      value={view.id}
                      className={sortedCategories.length > 0 ? "pl-4" : ""}
                    >
                      {view.name}
                    </SelectItem>
                  ))}
                </SelectGroup>
              )}
            </SelectContent>
          </Select>

          {/* Clear button overlay */}
          {hasCohortFilter && (
            <button
              onClick={(e) => {
                e.stopPropagation();
                setViewId(null);
              }}
              className="absolute right-8 top-1/2 -translate-y-1/2 p-0.5 rounded-full hover:bg-violet-500/20 text-violet-400 opacity-0 group-hover:opacity-100 transition-opacity"
              aria-label="Clear cohort filter"
            >
              <X className="h-3 w-3" />
            </button>
          )}
        </div>

        {/* Divider */}
        <div className="h-5 w-px bg-border/50" />

        {/* Time Window Selector */}
        <Popover open={showCustomPicker} onOpenChange={setShowCustomPicker}>
          <PopoverAnchor asChild>
            <div className="relative group">
              <Select value={getCurrentTimeValue()} onValueChange={handleTimeChange}>
                <SelectTrigger
                  className={`
                    w-[200px] h-9 text-sm transition-all
                    ${hasTimeFilter
                      ? "border-violet-500/40 bg-violet-500/5 ring-1 ring-violet-500/20"
                      : "border-border/60 hover:border-border"}
                  `}
                  aria-label="Time window filter"
                >
                  <div className="flex items-center gap-2">
                    <Calendar className={`h-3.5 w-3.5 ${hasTimeFilter ? "text-violet-400" : "text-muted-foreground"}`} />
                    <SelectValue placeholder="Default (120 days)">
                      <span className={hasTimeFilter ? "text-violet-300" : ""}>
                        {getTimeLabel()}
                      </span>
                    </SelectValue>
                  </div>
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="default">Default (120 days)</SelectItem>
                  <SelectSeparator />
                  <SelectItem value="days-7">Last 7 days</SelectItem>
                  <SelectItem value="days-30">Last 30 days</SelectItem>
                  <SelectItem value="days-60">Last 60 days</SelectItem>
                  <SelectItem value="days-90">Last 90 days</SelectItem>
                  <SelectItem value="days-120">Last 120 days</SelectItem>
                  <SelectSeparator />
                  <SelectItem value="this-month">This Month</SelectItem>
                  <SelectItem value="this-quarter">This Quarter</SelectItem>
                  <SelectSeparator />
                  <SelectItem value="custom">Custom Range...</SelectItem>
                </SelectContent>
              </Select>

              {/* Clear button overlay */}
              {hasTimeFilter && (
                <button
                  onClick={(e) => {
                    e.stopPropagation();
                    clearTimeFilter();
                  }}
                  className="absolute right-8 top-1/2 -translate-y-1/2 p-0.5 rounded-full hover:bg-violet-500/20 text-violet-400 opacity-0 group-hover:opacity-100 transition-opacity"
                  aria-label="Clear time filter"
                >
                  <X className="h-3 w-3" />
                </button>
              )}
            </div>
          </PopoverAnchor>

          <PopoverContent
            className="w-auto p-4"
            align="start"
            onOpenAutoFocus={(e) => e.preventDefault()}
            onInteractOutside={(e) => e.preventDefault()}
          >
            <div className="space-y-4">
              <div className="text-sm font-medium">Custom Date Range</div>
              <div className="flex gap-2">
                <div className="space-y-1">
                  <label htmlFor="custom-start" className="text-xs text-muted-foreground">
                    Start Date
                  </label>
                  <input
                    id="custom-start"
                    type="date"
                    value={customStart}
                    autoFocus
                    onChange={(e) => setCustomStart(e.target.value)}
                    className="w-[140px] rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2"
                  />
                </div>
                <div className="space-y-1">
                  <label htmlFor="custom-end" className="text-xs text-muted-foreground">
                    End Date
                  </label>
                  <input
                    id="custom-end"
                    type="date"
                    value={customEnd}
                    onChange={(e) => setCustomEnd(e.target.value)}
                    className="w-[140px] rounded-md border border-input bg-background px-3 py-2 text-sm ring-offset-background focus:outline-none focus:ring-2 focus:ring-ring focus:ring-offset-2"
                  />
                </div>
              </div>
              <div className="flex justify-end gap-2">
                <Button variant="outline" size="sm" onClick={() => setShowCustomPicker(false)}>
                  Cancel
                </Button>
                <Button size="sm" onClick={handleApplyCustomRange} disabled={!customStart || !customEnd}>
                  Apply
                </Button>
              </div>
            </div>
          </PopoverContent>
        </Popover>
      </div>

      {/* Right side: Clear all action */}
      {activeFilterCount > 0 && (
        <button
          onClick={clearAllFilters}
          className="flex items-center gap-1.5 text-xs text-muted-foreground hover:text-violet-400 transition-colors group"
        >
          <X className="h-3 w-3 opacity-60 group-hover:opacity-100" />
          <span>Clear {activeFilterCount === 1 ? "filter" : "all"}</span>
        </button>
      )}
    </div>
  );
}
