import { describe, it, expect } from "vitest";
import { groupActivities } from "./groupActivities";
import type { ExtendedActivity } from "@/api/types";

describe("groupActivities", () => {
  const now = new Date("2025-12-27T12:00:00Z");

  const createActivity = (timestamp: string, override?: Partial<ExtendedActivity>): ExtendedActivity => ({
    id: "1",
    type: "email",
    timestamp,
    occurredAt: timestamp,
    lastActivityAt: timestamp,
    title: "Test Activity",
    description: null,
    contactId: null,
    contactName: null,
    userId: null,
    userName: null,
    pinned: false,
    metadata: {},
    ...override,
  });

  it("groups activities by Today", () => {
    const activities = [
      createActivity("2025-12-27T10:00:00Z"),
      createActivity("2025-12-27T08:00:00Z"),
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(1);
    expect(groups[0].key).toBe("today");
    expect(groups[0].label).toBe("Today");
    expect(groups[0].items).toHaveLength(2);
  });

  it("groups activities by This Week", () => {
    const activities = [
      createActivity("2025-12-23T10:00:00Z"), // Monday of same week
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(1);
    expect(groups[0].key).toBe("this-week");
    expect(groups[0].label).toBe("This Week");
  });

  it("groups activities by month for older items", () => {
    const activities = [
      createActivity("2025-11-15T10:00:00Z"),
      createActivity("2025-10-20T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(2);
    // Month groups are sorted by date descending (newest first)
    expect(groups[0].label).toBe("November 2025");
    expect(groups[1].label).toBe("October 2025");
  });

  it("sorts groups correctly for created sort", () => {
    const activities = [
      createActivity("2025-11-15T10:00:00Z"),
      createActivity("2025-12-27T10:00:00Z"),
      createActivity("2025-12-23T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(3);
    expect(groups[0].key).toBe("today");
    expect(groups[1].key).toBe("this-week");
    expect(groups[2].label).toBe("November 2025");
  });

  it("sorts groups correctly for updated sort", () => {
    const activities = [
      createActivity("2025-11-15T10:00:00Z"),
      createActivity("2025-12-27T10:00:00Z"),
      createActivity("2025-12-23T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "updated", { now });

    expect(groups).toHaveLength(3);
    expect(groups[0].key).toBe("today");
    expect(groups[1].key).toBe("this-week");
    expect(groups[2].label).toBe("November 2025");
  });

  it("returns empty array for no activities", () => {
    const groups = groupActivities([], "created", { now });
    expect(groups).toHaveLength(0);
  });

  it("handles activities from same month but different days", () => {
    const activities = [
      createActivity("2025-11-01T10:00:00Z"),
      createActivity("2025-11-15T10:00:00Z"),
      createActivity("2025-11-30T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(1);
    expect(groups[0].key).toBe("November 2025");
    expect(groups[0].items).toHaveLength(3);
  });

  it("sorts month groups descending for created sort", () => {
    const activities = [
      createActivity("2025-09-15T10:00:00Z"),
      createActivity("2025-11-15T10:00:00Z"),
      createActivity("2025-10-20T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(3);
    // Month groups are sorted by date descending (newest first)
    expect(groups[0].label).toBe("November 2025");
    expect(groups[1].label).toBe("October 2025");
    expect(groups[2].label).toBe("September 2025");
  });

  it("sorts month groups descending for updated sort", () => {
    const activities = [
      createActivity("2025-09-15T10:00:00Z"),
      createActivity("2025-11-15T10:00:00Z"),
      createActivity("2025-10-20T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "updated", { now });

    expect(groups).toHaveLength(3);
    // Month groups are sorted by date descending (newest first)
    expect(groups[0].label).toBe("November 2025");
    expect(groups[1].label).toBe("October 2025");
    expect(groups[2].label).toBe("September 2025");
  });

  it("handles multiple activities across all time periods", () => {
    const activities = [
      createActivity("2025-12-27T09:00:00Z"), // Today
      createActivity("2025-12-27T11:00:00Z"), // Today
      createActivity("2025-12-24T10:00:00Z"), // This week
      createActivity("2025-12-23T14:00:00Z"), // This week
      createActivity("2025-11-10T10:00:00Z"), // November
      createActivity("2025-10-05T10:00:00Z"), // October
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(4);
    expect(groups[0].key).toBe("today");
    expect(groups[0].items).toHaveLength(2);
    expect(groups[1].key).toBe("this-week");
    expect(groups[1].items).toHaveLength(2);
    // Month groups sorted by date descending (newest first)
    expect(groups[2].label).toBe("November 2025");
    expect(groups[2].items).toHaveLength(1);
    expect(groups[3].label).toBe("October 2025");
    expect(groups[3].items).toHaveLength(1);
  });

  it("handles 'relevant' sort by treating it as descending", () => {
    const activities = [
      createActivity("2025-12-27T10:00:00Z"),
      createActivity("2025-12-23T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "relevant", { now });

    expect(groups).toHaveLength(2);
    expect(groups[0].key).toBe("today");
    expect(groups[1].key).toBe("this-week");
  });

  it("handles 'contact' sort by treating it as descending", () => {
    const activities = [
      createActivity("2025-12-27T10:00:00Z"),
      createActivity("2025-12-23T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "contact", { now });

    expect(groups).toHaveLength(2);
    expect(groups[0].key).toBe("today");
    expect(groups[1].key).toBe("this-week");
  });

  it("preserves all activity properties in groups", () => {
    const activity = createActivity("2025-12-27T10:00:00Z", {
      id: "test-123",
      type: "call",
      title: "Test Call",
      description: "Test description",
      userId: "user-1",
      userName: "John Doe",
      pinned: true,
      metadata: { key: "value" },
    });

    const groups = groupActivities([activity], "created", now);

    expect(groups).toHaveLength(1);
    expect(groups[0].items).toHaveLength(1);
    expect(groups[0].items[0]).toEqual(activity);
  });

  it("handles activities from previous year", () => {
    const activities = [
      createActivity("2024-12-27T10:00:00Z"),
      createActivity("2024-11-15T10:00:00Z"),
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(2);
    // Month groups sorted by date descending (newest first)
    expect(groups[0].label).toBe("December 2024");
    expect(groups[1].label).toBe("November 2024");
  });

  it("correctly identifies ISO week boundaries", () => {
    // Dec 27, 2025 (Saturday) is in ISO week 52 and is "today"
    // Dec 28, 2025 (Sunday) is also in ISO week 52 but is not "today"
    const activities = [
      createActivity("2025-12-27T12:00:00Z"), // Saturday, same day as now
      createActivity("2025-12-28T23:59:00Z"), // Sunday, same ISO week but different day
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(2);
    // First group is "today" (Dec 27)
    expect(groups[0].key).toBe("today");
    expect(groups[0].items).toHaveLength(1);
    // Second group is "this-week" (Dec 28, same ISO week but different day)
    expect(groups[1].key).toBe("this-week");
    expect(groups[1].items).toHaveLength(1);
  });

  it("does not include activities from previous week in 'this-week'", () => {
    // Dec 21, 2025 (Sunday) is in ISO week 51
    // Dec 27, 2025 (Saturday, now) is in ISO week 52 and is "today"
    const activities = [
      createActivity("2025-12-21T10:00:00Z"), // Previous ISO week (51)
      createActivity("2025-12-27T12:00:00Z"), // Current day and ISO week (52)
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(2);
    // Dec 27 is "today" (same day as now)
    expect(groups[0].key).toBe("today");
    expect(groups[0].items).toHaveLength(1);
    // Dec 21 is in previous ISO week, so it should be in month group
    expect(groups[1].label).toBe("December 2025");
    expect(groups[1].items).toHaveLength(1);
  });

  it("uses lastActivityAt for grouping when sortBy is 'updated'", () => {
    // Activity was created in November but updated today
    const activities = [
      createActivity("2025-11-15T10:00:00Z", {
        id: "1",
        lastActivityAt: "2025-12-27T10:00:00Z", // Updated today
      }),
      // Activity was created in October but updated this week
      createActivity("2025-10-20T10:00:00Z", {
        id: "2",
        lastActivityAt: "2025-12-23T10:00:00Z", // Updated this week
      }),
      // Activity was created and updated in September (no recent update)
      createActivity("2025-09-15T10:00:00Z", {
        id: "3",
        lastActivityAt: "2025-09-15T10:00:00Z", // Not updated since creation
      }),
    ];

    const groups = groupActivities(activities, "updated", { now });

    expect(groups).toHaveLength(3);
    // First item should be in "today" group because lastActivityAt is today
    expect(groups[0].key).toBe("today");
    expect(groups[0].items).toHaveLength(1);
    expect(groups[0].items[0].id).toBe("1");
    // Second item should be in "this-week" group because lastActivityAt is this week
    expect(groups[1].key).toBe("this-week");
    expect(groups[1].items).toHaveLength(1);
    expect(groups[1].items[0].id).toBe("2");
    // Third item should be in September group because lastActivityAt is September
    expect(groups[2].label).toBe("September 2025");
    expect(groups[2].items).toHaveLength(1);
    expect(groups[2].items[0].id).toBe("3");
  });

  it("uses timestamp for grouping when sortBy is 'created'", () => {
    // Activity was created in November but updated today
    const activities = [
      createActivity("2025-11-15T10:00:00Z", {
        id: "1",
        lastActivityAt: "2025-12-27T10:00:00Z", // Updated today
      }),
    ];

    const groups = groupActivities(activities, "created", { now });

    expect(groups).toHaveLength(1);
    // Should be grouped by creation date (November), not update date (today)
    expect(groups[0].label).toBe("November 2025");
    expect(groups[0].items).toHaveLength(1);
  });

  it("falls back to timestamp when lastActivityAt is missing for 'updated' sort", () => {
    // Activity with no lastActivityAt
    const activities = [
      createActivity("2025-12-27T10:00:00Z", {
        id: "1",
        lastActivityAt: undefined as any, // Missing lastActivityAt
      }),
    ];

    const groups = groupActivities(activities, "updated", { now });

    expect(groups).toHaveLength(1);
    // Should fall back to timestamp for grouping
    expect(groups[0].key).toBe("today");
    expect(groups[0].items).toHaveLength(1);
  });

  it("skips time grouping when hasActiveSearch is true", () => {
    // Activities from different time periods
    const activities = [
      createActivity("2025-12-27T10:00:00Z", { id: "1" }), // Today
      createActivity("2025-11-15T10:00:00Z", { id: "2" }), // November
      createActivity("2025-10-20T10:00:00Z", { id: "3" }), // October
    ];

    const groups = groupActivities(activities, "relevant", { now, hasActiveSearch: true });

    // Should return a single "Search Results" group with all activities in order
    expect(groups).toHaveLength(1);
    expect(groups[0].key).toBe("search-results");
    expect(groups[0].label).toBe("Search Results");
    expect(groups[0].items).toHaveLength(3);
    // Activities should be in their original order (relevance order from backend)
    expect(groups[0].items[0].id).toBe("1");
    expect(groups[0].items[1].id).toBe("2");
    expect(groups[0].items[2].id).toBe("3");
  });
});
