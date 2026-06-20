import { useCallback, useMemo } from "react";
import { useSyncExternalStore } from "react";
import { useSearchParams } from "react-router-dom";

/**
 * Result interface for the useDashboardFilters hook.
 * Designed for extensibility - supports view filtering, time windows, and collapse state.
 */
export interface UseDashboardFiltersResult {
  /** Current viewId from URL, or null if not set */
  viewId: string | null;
  /** Update or clear the viewId URL parameter */
  setViewId: (viewId: string | null) => void;

  /** Current days preset from URL (e.g., 7, 30, 60, 90, 120), or null if not set */
  days: number | null;
  /** Custom date range start (YYYY-MM-DD format), or null if not set */
  start: string | null;
  /** Custom date range end (YYYY-MM-DD format), or null if not set */
  end: string | null;

  /** Set days preset and remove any custom date range (mutual exclusivity) */
  setDays: (days: number | null) => void;
  /** Set custom date range and remove days preset (mutual exclusivity) */
  setDateRange: (start: string, end: string) => void;
  /** Clear all time filter params (days, start, end) */
  clearTimeFilter: () => void;

  /** Number of active filters (cohort + time, max 2) */
  activeFilterCount: number;
  /** Whether filter bar is collapsed */
  isCollapsed: boolean;
  /** Toggle filter bar collapse state */
  toggleCollapse: () => void;

  /** Generate human-readable filter description for display */
  getFilterDescription: () => string;
  /** Clear all filters (viewId, days, start, end) and update URL */
  clearAllFilters: () => void;
}

/** LocalStorage key for filter collapse state */
const COLLAPSE_STORAGE_KEY = "dashboard-filter-collapsed";
const DATE_FORMAT_RE = /^\d{4}-\d{2}-\d{2}$/;

function parseDaysParam(daysParam: string | null): number | null {
  if (!daysParam) return null;
  if (!/^\d+$/.test(daysParam)) return null;
  const parsed = Number(daysParam);
  return Number.isInteger(parsed) ? parsed : null;
}

function parseDateParam(dateParam: string | null): string | null {
  if (!dateParam) return null;
  return DATE_FORMAT_RE.test(dateParam) ? dateParam : null;
}

/**
 * Subscribe to localStorage changes for collapse state
 * Enables cross-tab synchronization via useSyncExternalStore
 */
function subscribeToCollapse(callback: () => void) {
  window.addEventListener("storage", callback);
  window.addEventListener("filter-collapse-change", callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener("filter-collapse-change", callback);
  };
}

/**
 * Get stored collapse state from localStorage
 * Defaults to collapsed (true) when no value is stored
 */
function getStoredCollapseState(): boolean {
  if (typeof window === "undefined") return true;
  const stored = localStorage.getItem(COLLAPSE_STORAGE_KEY);
  // Default to collapsed if no preference is stored
  if (stored === null) return true;
  return stored === "true";
}

/**
 * Set collapse state in localStorage and notify listeners
 */
function setStoredCollapseState(collapsed: boolean): void {
  localStorage.setItem(COLLAPSE_STORAGE_KEY, String(collapsed));
  window.dispatchEvent(new CustomEvent("filter-collapse-change"));
}

/**
 * Hook for managing dashboard filter state via URL parameters.
 *
 * Uses URL as single source of truth (no useState) to enable:
 * - URL shareability (FR15)
 * - Page refresh persistence (FR14)
 * - Browser back/forward navigation
 *
 * Collapse state is persisted in localStorage with useSyncExternalStore
 * for efficient cross-tab synchronization.
 *
 * @returns UseDashboardFiltersResult with current filter state and setters
 *
 * @example
 * ```tsx
 * const { viewId, setViewId, days, setDays, activeFilterCount, isCollapsed, toggleCollapse } = useDashboardFilters();
 *
 * // Use viewId in query
 * const { data } = useQuery({
 *   queryKey: ["dashboard", { viewId }],
 *   queryFn: () => api.getCsmDashboard({ viewId }),
 * });
 *
 * // Update filters
 * setViewId("new-view-id");
 * setDays(30); // Set 30-day time window
 *
 * // Toggle collapse
 * toggleCollapse();
 * ```
 */
export function useDashboardFilters(): UseDashboardFiltersResult {
  const [searchParams, setSearchParams] = useSearchParams();

  // Read viewId from URL
  const viewId = useMemo(() => {
    return searchParams.get("viewId");
  }, [searchParams]);

  // Read days from URL (parsed as integer)
  const days = useMemo(() => {
    return parseDaysParam(searchParams.get("days"));
  }, [searchParams]);

  // Read start date from URL
  const start = useMemo(() => {
    if (days !== null) return null;
    return parseDateParam(searchParams.get("start"));
  }, [searchParams, days]);

  // Read end date from URL
  const end = useMemo(() => {
    if (days !== null) return null;
    return parseDateParam(searchParams.get("end"));
  }, [searchParams, days]);

  // Count active filters: cohort (viewId) + time (days/start/end)
  const activeFilterCount = useMemo(() => {
    let count = 0;
    if (viewId) count++; // Cohort filter active
    if (days !== null || start || end) count++; // Time filter active
    return count;
  }, [viewId, days, start, end]);

  // Collapse state with localStorage persistence and cross-tab sync
  const isCollapsed = useSyncExternalStore(
    subscribeToCollapse,
    getStoredCollapseState,
    () => true // Server snapshot for SSR - default to collapsed
  );

  // Toggle collapse state
  const toggleCollapse = useCallback(() => {
    setStoredCollapseState(!getStoredCollapseState());
  }, []);

  // Update or clear viewId URL parameter
  const setViewId = useCallback(
    (newViewId: string | null) => {
      const newParams = new URLSearchParams(searchParams);
      if (newViewId && newViewId.trim() !== "") {
        newParams.set("viewId", newViewId);
      } else {
        newParams.delete("viewId");
      }
      setSearchParams(newParams, { replace: true });
    },
    [searchParams, setSearchParams]
  );

  // Set days preset (removes start/end for mutual exclusivity)
  const setDays = useCallback(
    (newDays: number | null) => {
      const newParams = new URLSearchParams(searchParams);
      if (newDays != null) {
        newParams.set("days", String(newDays));
        // Mutual exclusivity: remove custom date range when setting days
        newParams.delete("start");
        newParams.delete("end");
      } else {
        newParams.delete("days");
      }
      setSearchParams(newParams, { replace: true });
    },
    [searchParams, setSearchParams]
  );

  // Set custom date range (removes days for mutual exclusivity)
  const setDateRange = useCallback(
    (newStart: string, newEnd: string) => {
      const newParams = new URLSearchParams(searchParams);
      newParams.set("start", newStart);
      newParams.set("end", newEnd);
      // Mutual exclusivity: remove days preset when setting custom range
      newParams.delete("days");
      setSearchParams(newParams, { replace: true });
    },
    [searchParams, setSearchParams]
  );

  // Clear all time filter params
  const clearTimeFilter = useCallback(() => {
    const newParams = new URLSearchParams(searchParams);
    newParams.delete("days");
    newParams.delete("start");
    newParams.delete("end");
    setSearchParams(newParams, { replace: true });
  }, [searchParams, setSearchParams]);

  // Generate human-readable filter description
  const getFilterDescription = useCallback((): string => {
    const parts: string[] = [];

    // Add cohort name if viewId is set
    // Note: Without fetching views data, we use a generic placeholder
    // In actual usage with React Query, the view name would be resolved
    if (viewId) {
      parts.push("Saved View");
    }

    // Add time range description
    if (days !== null) {
      parts.push(`Last ${days} days`);
    } else if (start || end) {
      const formatDate = (d: string) => new Date(d).toLocaleDateString();
      if (start && end) {
        parts.push(`${formatDate(start)} - ${formatDate(end)}`);
      } else if (start) {
        parts.push(`Since ${formatDate(start)}`);
      } else if (end) {
        parts.push(`Until ${formatDate(end)}`);
      }
    }

    return parts.length > 0 ? parts.join(" • ") : "No filters";
  }, [viewId, days, start, end]);

  // Clear all filters (viewId, days, start, end)
  const clearAllFilters = useCallback(() => {
    const newParams = new URLSearchParams(searchParams);
    newParams.delete("viewId");
    newParams.delete("days");
    newParams.delete("start");
    newParams.delete("end");
    setSearchParams(newParams, { replace: true });
  }, [searchParams, setSearchParams]);

  return {
    viewId,
    setViewId,
    days,
    start,
    end,
    setDays,
    setDateRange,
    clearTimeFilter,
    activeFilterCount,
    isCollapsed,
    toggleCollapse,
    getFilterDescription,
    clearAllFilters,
  };
}
