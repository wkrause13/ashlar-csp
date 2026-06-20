import type { ExtendedActivity, SortBy } from "@/api/types";

export interface TimelineGroup {
  key: string;
  label: string;
  items: ExtendedActivity[];
  /** Used for sorting - earliest timestamp in this group */
  sortDate?: Date;
}

/**
 * Get the relevant timestamp for an activity based on the sort mode.
 * - "updated": Use lastActivityAt (when item was last modified), fall back to timestamp
 * - "created" / others: Use timestamp (when the activity occurred)
 */
function getRelevantTimestamp(activity: ExtendedActivity, sortBy: SortBy): Date {
  if (sortBy === "updated") {
    // Use lastActivityAt if available, otherwise fall back to timestamp
    const updatedAt = activity.lastActivityAt;
    if (updatedAt) {
      return new Date(updatedAt);
    }
  }
  return new Date(activity.timestamp);
}

// ISO week (Mon-Sun) - uses UTC date components
function getISOWeekFromUTC(year: number, month: number, day: number): { year: number; week: number } {
  const d = new Date(Date.UTC(year, month, day));
  const dayNum = d.getUTCDay() || 7;
  d.setUTCDate(d.getUTCDate() + 4 - dayNum);
  const yearStart = new Date(Date.UTC(d.getUTCFullYear(), 0, 1));
  const week = Math.ceil((((d.getTime() - yearStart.getTime()) / 86400000) + 1) / 7);
  return { year: d.getUTCFullYear(), week };
}

/**
 * Compare two dates to see if they represent the same calendar day.
 * Uses UTC components for the activity timestamp (a) and local components for "now" (b).
 * This matches how timestamps are stored (UTC) and how users perceive "today" (local).
 */
function isSameDay(a: Date, b: Date): boolean {
  // For the activity timestamp, use UTC date components
  const aDay = Date.UTC(a.getUTCFullYear(), a.getUTCMonth(), a.getUTCDate());
  // For "now", use local date components converted to UTC midnight
  const bDay = Date.UTC(b.getFullYear(), b.getMonth(), b.getDate());
  return aDay === bDay;
}

/**
 * Compare two dates to see if they're in the same ISO week.
 * Uses UTC components for the activity timestamp (a) and local components for "now" (b).
 */
function isSameISOWeek(a: Date, b: Date): boolean {
  // For the activity timestamp, use UTC date components
  const aWeek = getISOWeekFromUTC(a.getUTCFullYear(), a.getUTCMonth(), a.getUTCDate());
  // For "now", use local date components
  const bWeek = getISOWeekFromUTC(b.getFullYear(), b.getMonth(), b.getDate());
  return aWeek.year === bWeek.year && aWeek.week === bWeek.week;
}

function getMonthLabel(date: Date): string {
  return date.toLocaleDateString("en-US", { month: "long", year: "numeric" });
}

interface GroupActivitiesOptions {
  now?: Date;
  /** When true, skip time-based grouping and return a flat list (for search results) */
  hasActiveSearch?: boolean;
}

export function groupActivities(
  activities: ExtendedActivity[],
  sortBy: SortBy,
  options: GroupActivitiesOptions = {}
): TimelineGroup[] {
  const { now = new Date(), hasActiveSearch = false } = options;

  // Filter out any undefined/null activities
  const validActivities = activities.filter(
    (a): a is ExtendedActivity => a != null && a.timestamp != null
  );

  if (validActivities.length === 0) {
    return [];
  }

  // When searching, don't group by time - show results in relevance order
  if (hasActiveSearch) {
    return [
      {
        key: "search-results",
        label: "Search Results",
        items: validActivities,
      },
    ];
  }

  const groups: Map<string, TimelineGroup> = new Map();

  // All currently supported sorts (updated, created, relevant, contact) use descending order
  const descending = true;

  // For "relevant" sort, separate pinned items into their own group at the top
  const isPinnedMode = sortBy === "relevant";
  const pinnedActivities: ExtendedActivity[] = [];
  const unpinnedActivities: ExtendedActivity[] = [];

  if (isPinnedMode) {
    for (const activity of validActivities) {
      if (activity.pinned) {
        pinnedActivities.push(activity);
      } else {
        unpinnedActivities.push(activity);
      }
    }
  }

  // Use unpinned activities for time grouping in relevant mode, all activities otherwise
  const activitiesToGroup = isPinnedMode ? unpinnedActivities : validActivities;

  for (const activity of activitiesToGroup) {
    // Use the relevant timestamp based on sort mode for grouping
    const timestamp = getRelevantTimestamp(activity, sortBy);
    let groupKey: string;
    let groupLabel: string;

    if (isSameDay(timestamp, now)) {
      groupKey = "today";
      groupLabel = "Today";
    } else if (isSameISOWeek(timestamp, now)) {
      groupKey = "this-week";
      groupLabel = "This Week";
    } else {
      // Group by month
      groupKey = getMonthLabel(timestamp);
      groupLabel = groupKey;
    }

    if (!groups.has(groupKey)) {
      groups.set(groupKey, { key: groupKey, label: groupLabel, items: [], sortDate: timestamp });
    }
    const group = groups.get(groupKey)!;
    group.items.push(activity);
    // Track the most recent timestamp for this group (for sorting)
    if (!group.sortDate || timestamp > group.sortDate) {
      group.sortDate = timestamp;
    }
  }

  // Convert to array and sort groups
  let result = Array.from(groups.values());

  if (descending) {
    // Today → This Week → Months (newest to oldest)
    const order = { "today": 0, "this-week": 1 };
    result.sort((a, b) => {
      const aOrder = order[a.key as keyof typeof order] ?? 100;
      const bOrder = order[b.key as keyof typeof order] ?? 100;
      if (aOrder !== bOrder) return aOrder - bOrder;
      // For month groups, sort by actual date descending (not alphabetically!)
      const aTime = a.sortDate?.getTime() ?? 0;
      const bTime = b.sortDate?.getTime() ?? 0;
      return bTime - aTime;
    });
  }

  // In relevant mode, add pinned group at the very top if there are pinned items
  if (isPinnedMode && pinnedActivities.length > 0) {
    const pinnedGroup: TimelineGroup = {
      key: "pinned",
      label: "Pinned",
      items: pinnedActivities,
    };
    result = [pinnedGroup, ...result];
  }

  return result;
}
