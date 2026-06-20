import { useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import type { ActivityFilters, SortBy, DatePreset, ActivityType, SearchMode } from "@/api/types";
import { ACTIVITY_WIDGET_KEYS } from "@/api/types";

const DEFAULT_SORT: SortBy = "updated";
const DEFAULT_DATE_PRESET: DatePreset = "all";

const DEFAULT_SEARCH_MODE: SearchMode = "hybrid";

interface UseActivityTimelineStateResult {
  filters: ActivityFilters;
  sortBy: SortBy;
  setFilters: (filters: Partial<ActivityFilters>) => void;
  setSortBy: (sortBy: SortBy) => void;
  reset: () => void;
  apiParams: {
    types: string;
    contactIds: string;
    userIds: string;
    dateFrom: string;
    dateTo: string;
    sortBy: SortBy;
    search: string;
    searchMode: SearchMode;
  };
}

// Load from LocalStorage
function loadSavedSort(): SortBy {
  try {
    const saved = localStorage.getItem(ACTIVITY_WIDGET_KEYS.DEFAULT_SORT);
    if (saved && typeof saved === "string") {
      const parsed = JSON.parse(saved);
      // Migration for old sort values
      if (parsed === "newest") return "updated";
      if (parsed === "oldest") return "updated"; // Default to updated if they had oldest
      
      if (["updated", "created", "relevant", "contact"].includes(parsed)) {
        return parsed as SortBy;
      }
    }
  } catch {
    // Ignore storage errors
  }
  return DEFAULT_SORT;
}

// Save to LocalStorage
function saveSort(sortBy: SortBy): void {
  try {
    localStorage.setItem(ACTIVITY_WIDGET_KEYS.DEFAULT_SORT, JSON.stringify(sortBy));
  } catch {
    // Ignore storage errors
  }
}

// Normalize arrays to CSV (sorted for stability)
function toCSV(items: string[]): string {
  return [...items].sort().join(",");
}

// Parse CSV to array
function fromCSV(csv: string | null): string[] {
  if (!csv) return [];
  return csv.split(",").filter(Boolean).map(s => s.trim());
}

// Parse date preset from URL to actual range
function getDateRange(preset: DatePreset, from?: string, to?: string): { from?: string; to?: string } {
  if (preset === "custom" && from && to) {
    return { from, to };
  }

  const now = new Date();
  const toISO = (date: Date) => date.toISOString();

  switch (preset) {
    case "today": {
      const start = new Date(now);
      start.setHours(0, 0, 0, 0);
      return { from: start.toISOString(), to: toISO(now) };
    }
    case "this-week": {
      const start = new Date(now);
      const day = start.getDay();
      const diff = start.getDate() - day + (day === 0 ? -6 : 1); // Monday
      start.setDate(diff);
      start.setHours(0, 0, 0, 0);
      return { from: start.toISOString(), to: toISO(now) };
    }
    case "this-month": {
      const start = new Date(now.getFullYear(), now.getMonth(), 1);
      return { from: start.toISOString(), to: toISO(now) };
    }
    case "last-30-days": {
      const start = new Date(now);
      start.setDate(start.getDate() - 30);
      start.setHours(0, 0, 0, 0);
      return { from: start.toISOString(), to: toISO(now) };
    }
    case "last-90-days": {
      const start = new Date(now);
      start.setDate(start.getDate() - 90);
      start.setHours(0, 0, 0, 0);
      return { from: start.toISOString(), to: toISO(now) };
    }
    default:
      return {};
  }
}

export function useActivityTimelineState(): UseActivityTimelineStateResult {
  const [searchParams, setSearchParams] = useSearchParams();

  // Read from URL params, fallback to LocalStorage, then defaults
  const sortBy = (searchParams.get("sort") as SortBy) || loadSavedSort();
  const types = fromCSV(searchParams.get("type") ?? "");
  const contactIds = fromCSV(searchParams.get("contactId") ?? "");
  const userIds = fromCSV(searchParams.get("userId") ?? "");
  const datePreset = (searchParams.get("date") as DatePreset) || DEFAULT_DATE_PRESET;
  const customDateFrom = searchParams.get("from") ?? undefined;
  const customDateTo = searchParams.get("to") ?? undefined;
  const search = searchParams.get("q") ?? undefined;
  const searchMode = (searchParams.get("mode") as SearchMode) || DEFAULT_SEARCH_MODE;

  const filters: ActivityFilters = useMemo(
    () => ({
      types: types as ActivityType[],
      contactIds,
      userIds,
      datePreset,
      dateFrom: customDateFrom,
      dateTo: customDateTo,
      search,
      searchMode,
    }),
    [types, contactIds, userIds, datePreset, customDateFrom, customDateTo, search, searchMode]
  );

  const setFilters = (newFilters: Partial<ActivityFilters>) => {
    const updated = { ...filters, ...newFilters };

    const params = new URLSearchParams();

    if (updated.types.length > 0) params.set("type", toCSV(updated.types));
    if (updated.contactIds.length > 0) params.set("contactId", toCSV(updated.contactIds));
    if (updated.userIds.length > 0) params.set("userId", toCSV(updated.userIds));
    if (updated.datePreset !== DEFAULT_DATE_PRESET) params.set("date", updated.datePreset);
    if (updated.datePreset === "custom") {
      if (updated.dateFrom) params.set("from", updated.dateFrom);
      if (updated.dateTo) params.set("to", updated.dateTo);
    }
    if (updated.search) params.set("q", updated.search);
    if (updated.searchMode && updated.searchMode !== DEFAULT_SEARCH_MODE) {
      params.set("mode", updated.searchMode);
    }
    if (sortBy !== DEFAULT_SORT) params.set("sort", sortBy);

    setSearchParams(params);
  };

  const setSortBy = (newSortBy: SortBy) => {
    saveSort(newSortBy);
    const params = new URLSearchParams(searchParams);
    if (newSortBy !== DEFAULT_SORT) {
      params.set("sort", newSortBy);
    } else {
      params.delete("sort");
    }
    setSearchParams(params);
  };

  const reset = () => {
    setSearchParams({});
  };

  // Memoize the date range to prevent infinite re-fetching.
  // getDateRange() uses new Date() internally, so we must memoize based on
  // the inputs, not the output. Only recompute when preset or custom dates change.
  const dateRange = useMemo(
    () => getDateRange(datePreset, customDateFrom, customDateTo),
    [datePreset, customDateFrom, customDateTo]
  );

  const apiParams = useMemo(
    () => ({
      types: toCSV(filters.types),
      contactIds: toCSV(filters.contactIds),
      userIds: toCSV(filters.userIds),
      dateFrom: dateRange.from ?? "",
      dateTo: dateRange.to ?? "",
      sortBy,
      search: filters.search ?? "",
      searchMode: filters.searchMode ?? DEFAULT_SEARCH_MODE,
    }),
    [filters, dateRange, sortBy]
  );

  return {
    filters,
    sortBy,
    setFilters,
    setSortBy,
    reset,
    apiParams,
  };
}
