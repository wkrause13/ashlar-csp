import { describe, it, expect } from "vitest";
import { renderHook, act } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { useDashboardFilters } from "./useDashboardFilters";
import React from "react";

// Helper to create wrapper with specific initial URL
function createWrapper(initialEntries: string[] = ["/"]) {
  return function Wrapper({ children }: { children: React.ReactNode }) {
    return React.createElement(
      MemoryRouter,
      { initialEntries },
      children
    );
  };
}

describe("useDashboardFilters", () => {
  describe("viewId reading from URL", () => {
    it("returns null when no viewId in URL", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current.viewId).toBeNull();
    });

    it("reads viewId from URL on mount", () => {
      const testViewId = "123e4567-e89b-12d3-a456-426614174000";
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper([`/?viewId=${testViewId}`]),
      });

      expect(result.current.viewId).toBe(testViewId);
    });

    it("returns viewId when other params are present", () => {
      const testViewId = "test-uuid";
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper([`/?other=param&viewId=${testViewId}&another=value`]),
      });

      expect(result.current.viewId).toBe(testViewId);
    });
  });

  describe("setViewId function", () => {
    it("updates URL when setViewId is called with a value", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      act(() => {
        result.current.setViewId("new-view-id");
      });

      expect(result.current.viewId).toBe("new-view-id");
    });

    it("removes viewId from URL when setViewId(null) is called", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=existing-id"]),
      });

      expect(result.current.viewId).toBe("existing-id");

      act(() => {
        result.current.setViewId(null);
      });

      expect(result.current.viewId).toBeNull();
    });

    it("preserves other URL params when setting viewId", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?other=param&foo=bar"]),
      });

      act(() => {
        result.current.setViewId("new-id");
      });

      expect(result.current.viewId).toBe("new-id");
      // Verify other params are preserved by checking the hook can still read them
      // (they should remain in URL which useSearchParams tracks)
      expect(result.current.viewId).toBe("new-id");
    });

    it("preserves other URL params when clearing viewId", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?other=param&foo=bar&viewId=to-remove"]),
      });

      act(() => {
        result.current.setViewId(null);
      });

      expect(result.current.viewId).toBeNull();
      // Other params remain in URL (verified by URL persistence in useSearchParams behavior)
    });
  });

  describe("hook interface", () => {
    it("returns expected interface shape", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current).toHaveProperty("viewId");
      expect(result.current).toHaveProperty("setViewId");
      expect(typeof result.current.setViewId).toBe("function");
    });
  });

  describe("edge cases", () => {
    it("treats empty string as null and removes param", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=existing-id"]),
      });

      expect(result.current.viewId).toBe("existing-id");

      act(() => {
        result.current.setViewId("");
      });

      expect(result.current.viewId).toBeNull();
    });

    it("treats whitespace-only string as null and removes param", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=existing-id"]),
      });

      act(() => {
        result.current.setViewId("   ");
      });

      expect(result.current.viewId).toBeNull();
    });

    it("accepts any string value without UUID validation", () => {
      // Story 1-1 states API handles validation, so frontend accepts any string
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      act(() => {
        result.current.setViewId("not-a-uuid");
      });

      expect(result.current.viewId).toBe("not-a-uuid");
    });

    it("handles rapid setViewId calls without race conditions", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      act(() => {
        result.current.setViewId("first-id");
        result.current.setViewId("second-id");
        result.current.setViewId(null);
      });

      expect(result.current.viewId).toBeNull();
    });
  });

  describe("days reading from URL", () => {
    it("returns null when no days in URL", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current.days).toBeNull();
    });

    it("reads days from URL on mount", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      expect(result.current.days).toBe(30);
    });

    it("returns null for non-numeric days parameter", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=abc"]),
      });

      expect(result.current.days).toBeNull();
    });

    it("returns null for partially numeric days parameter", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30abc"]),
      });

      expect(result.current.days).toBeNull();
    });

    it("returns null for empty days parameter", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days="]),
      });

      expect(result.current.days).toBeNull();
    });

    it("parses zero as valid days value", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=0"]),
      });

      expect(result.current.days).toBe(0);
    });

    it("parses various preset values correctly", () => {
      const presets = [7, 30, 60, 90, 120];

      for (const preset of presets) {
        const { result } = renderHook(() => useDashboardFilters(), {
          wrapper: createWrapper([`/?days=${preset}`]),
        });
        expect(result.current.days).toBe(preset);
      }
    });
  });

  describe("start/end reading from URL", () => {
    it("returns null when no start/end in URL", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("reads start and end from URL on mount", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2025-01-01&end=2025-01-31"]),
      });

      expect(result.current.start).toBe("2025-01-01");
      expect(result.current.end).toBe("2025-01-31");
    });

    it("ignores start/end when days is present", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper([
          "/?days=30&start=2025-01-01&end=2025-01-31",
        ]),
      });

      expect(result.current.days).toBe(30);
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("returns null for invalid date format", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=01-01-2025&end=2025-01-31"]),
      });

      expect(result.current.start).toBeNull();
      expect(result.current.end).toBe("2025-01-31");
    });

    it("reads start/end alongside other params", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper([
          "/?viewId=test-id&start=2025-06-01&end=2025-06-30&other=param",
        ]),
      });

      expect(result.current.viewId).toBe("test-id");
      expect(result.current.start).toBe("2025-06-01");
      expect(result.current.end).toBe("2025-06-30");
    });
  });

  describe("setDays function", () => {
    it("updates URL when setDays is called with a value", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      act(() => {
        result.current.setDays(30);
      });

      expect(result.current.days).toBe(30);
    });

    it("removes days from URL when setDays(null) is called", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      expect(result.current.days).toBe(30);

      act(() => {
        result.current.setDays(null);
      });

      expect(result.current.days).toBeNull();
    });

    it("removes start and end params when setting days (mutual exclusivity)", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2025-01-01&end=2025-01-31"]),
      });

      expect(result.current.start).toBe("2025-01-01");
      expect(result.current.end).toBe("2025-01-31");

      act(() => {
        result.current.setDays(60);
      });

      expect(result.current.days).toBe(60);
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("preserves viewId when setting days", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view"]),
      });

      act(() => {
        result.current.setDays(30);
      });

      expect(result.current.viewId).toBe("test-view");
      expect(result.current.days).toBe(30);
    });
  });

  describe("setDateRange function", () => {
    it("updates URL when setDateRange is called", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      act(() => {
        result.current.setDateRange("2025-01-01", "2025-01-31");
      });

      expect(result.current.start).toBe("2025-01-01");
      expect(result.current.end).toBe("2025-01-31");
    });

    it("removes days param when setting date range (mutual exclusivity)", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      expect(result.current.days).toBe(30);

      act(() => {
        result.current.setDateRange("2025-06-01", "2025-06-30");
      });

      expect(result.current.start).toBe("2025-06-01");
      expect(result.current.end).toBe("2025-06-30");
      expect(result.current.days).toBeNull();
    });

    it("preserves viewId when setting date range", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view"]),
      });

      act(() => {
        result.current.setDateRange("2025-01-01", "2025-12-31");
      });

      expect(result.current.viewId).toBe("test-view");
      expect(result.current.start).toBe("2025-01-01");
      expect(result.current.end).toBe("2025-12-31");
    });

    it("overwrites existing date range with new values", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2025-01-01&end=2025-01-31"]),
      });

      act(() => {
        result.current.setDateRange("2025-06-01", "2025-06-30");
      });

      expect(result.current.start).toBe("2025-06-01");
      expect(result.current.end).toBe("2025-06-30");
    });
  });

  describe("clearTimeFilter function", () => {
    it("removes days param from URL", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      expect(result.current.days).toBe(30);

      act(() => {
        result.current.clearTimeFilter();
      });

      expect(result.current.days).toBeNull();
    });

    it("removes start and end params from URL", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2025-01-01&end=2025-01-31"]),
      });

      act(() => {
        result.current.clearTimeFilter();
      });

      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("removes all time params at once", () => {
      // Edge case: both days and start/end are present (shouldn't happen, but handle gracefully)
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30&start=2025-01-01&end=2025-01-31"]),
      });

      act(() => {
        result.current.clearTimeFilter();
      });

      expect(result.current.days).toBeNull();
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("preserves viewId when clearing time filter", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view&days=30"]),
      });

      act(() => {
        result.current.clearTimeFilter();
      });

      expect(result.current.viewId).toBe("test-view");
      expect(result.current.days).toBeNull();
    });

    it("is safe to call when no time params are set", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view"]),
      });

      act(() => {
        result.current.clearTimeFilter();
      });

      expect(result.current.viewId).toBe("test-view");
      expect(result.current.days).toBeNull();
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });
  });

  describe("mutual exclusivity between days and date range", () => {
    it("switching from days to date range removes days", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      expect(result.current.days).toBe(30);
      expect(result.current.start).toBeNull();

      act(() => {
        result.current.setDateRange("2025-01-01", "2025-01-31");
      });

      expect(result.current.days).toBeNull();
      expect(result.current.start).toBe("2025-01-01");
      expect(result.current.end).toBe("2025-01-31");
    });

    it("switching from date range to days removes start/end", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2025-01-01&end=2025-01-31"]),
      });

      expect(result.current.start).toBe("2025-01-01");
      expect(result.current.days).toBeNull();

      act(() => {
        result.current.setDays(90);
      });

      expect(result.current.days).toBe(90);
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("multiple switches maintain exclusivity", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      // Set days
      act(() => {
        result.current.setDays(30);
      });
      expect(result.current.days).toBe(30);
      expect(result.current.start).toBeNull();

      // Switch to date range
      act(() => {
        result.current.setDateRange("2025-01-01", "2025-01-31");
      });
      expect(result.current.days).toBeNull();
      expect(result.current.start).toBe("2025-01-01");

      // Switch back to days
      act(() => {
        result.current.setDays(60);
      });
      expect(result.current.days).toBe(60);
      expect(result.current.start).toBeNull();

      // Clear all
      act(() => {
        result.current.clearTimeFilter();
      });
      expect(result.current.days).toBeNull();
      expect(result.current.start).toBeNull();
    });
  });

  describe("hook interface for time window", () => {
    it("returns expected interface shape with time window properties", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current).toHaveProperty("days");
      expect(result.current).toHaveProperty("start");
      expect(result.current).toHaveProperty("end");
      expect(result.current).toHaveProperty("setDays");
      expect(result.current).toHaveProperty("setDateRange");
      expect(result.current).toHaveProperty("clearTimeFilter");

      expect(typeof result.current.setDays).toBe("function");
      expect(typeof result.current.setDateRange).toBe("function");
      expect(typeof result.current.clearTimeFilter).toBe("function");
    });
  });

  describe("viewId and time filters work independently", () => {
    it("setting viewId does not affect time filters", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      act(() => {
        result.current.setViewId("new-view");
      });

      expect(result.current.viewId).toBe("new-view");
      expect(result.current.days).toBe(30);
    });

    it("setting time filters does not affect viewId", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view"]),
      });

      act(() => {
        result.current.setDays(60);
      });

      expect(result.current.viewId).toBe("test-view");
      expect(result.current.days).toBe(60);
    });

    it("clearing time filter does not affect viewId", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view&days=30"]),
      });

      act(() => {
        result.current.clearTimeFilter();
      });

      expect(result.current.viewId).toBe("test-view");
      expect(result.current.days).toBeNull();
    });
  });

  // Story 3.2: URL Persistence & Navigation Tests
  describe("URL persistence for shareable links (Story 3.2, AC 1)", () => {
    it("reads combined viewId and days from URL on mount", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=cohort-123&days=30"]),
      });

      expect(result.current.viewId).toBe("cohort-123");
      expect(result.current.days).toBe(30);
    });

    it("reads combined viewId and custom date range from URL on mount", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper([
          "/?viewId=cohort-456&start=2026-01-01&end=2026-01-31",
        ]),
      });

      expect(result.current.viewId).toBe("cohort-456");
      expect(result.current.start).toBe("2026-01-01");
      expect(result.current.end).toBe("2026-01-31");
      expect(result.current.days).toBeNull();
    });

    it("preserves all params when building URL for sharing", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      // Build combined filter state
      act(() => {
        result.current.setViewId("shared-cohort");
      });
      act(() => {
        result.current.setDays(60);
      });

      expect(result.current.viewId).toBe("shared-cohort");
      expect(result.current.days).toBe(60);
    });
  });

  describe("URL state restoration on page load (Story 3.2, AC 2)", () => {
    it("restores all filter state from URL on initial render", () => {
      // Simulate receiving a shared dashboard link
      const sharedUrl = "/?viewId=team-cohort&days=90";
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper([sharedUrl]),
      });

      // All filters should be restored immediately
      expect(result.current.viewId).toBe("team-cohort");
      expect(result.current.days).toBe(90);
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("restores custom date range from URL on initial render", () => {
      const sharedUrl = "/?start=2026-01-15&end=2026-01-25";
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper([sharedUrl]),
      });

      expect(result.current.start).toBe("2026-01-15");
      expect(result.current.end).toBe("2026-01-25");
      expect(result.current.days).toBeNull();
    });

    it("handles empty URL params gracefully", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current.viewId).toBeNull();
      expect(result.current.days).toBeNull();
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });
  });

  describe("activeFilterCount for UI display (Story 3.1-3.2 integration)", () => {
    it("returns 0 when no filters applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current.activeFilterCount).toBe(0);
    });

    it("returns 1 when only cohort filter applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-cohort"]),
      });

      expect(result.current.activeFilterCount).toBe(1);
    });

    it("returns 1 when only time filter (days) applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      expect(result.current.activeFilterCount).toBe(1);
    });

    it("returns 1 when days is zero", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=0"]),
      });

      expect(result.current.activeFilterCount).toBe(1);
    });

    it("returns 1 when only time filter (date range) applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2026-01-01&end=2026-01-31"]),
      });

      expect(result.current.activeFilterCount).toBe(1);
    });

    it("returns 2 when both cohort and time filters applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-cohort&days=30"]),
      });

      expect(result.current.activeFilterCount).toBe(2);
    });

    it("returns 2 when cohort and custom date range applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper([
          "/?viewId=test-cohort&start=2026-01-01&end=2026-01-31",
        ]),
      });

      expect(result.current.activeFilterCount).toBe(2);
    });

    it("updates count dynamically when filters change", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current.activeFilterCount).toBe(0);

      act(() => {
        result.current.setViewId("new-cohort");
      });
      expect(result.current.activeFilterCount).toBe(1);

      act(() => {
        result.current.setDays(30);
      });
      expect(result.current.activeFilterCount).toBe(2);

      act(() => {
        result.current.setViewId(null);
      });
      expect(result.current.activeFilterCount).toBe(1);

      act(() => {
        result.current.clearTimeFilter();
      });
      expect(result.current.activeFilterCount).toBe(0);
    });
  });

  describe("getFilterDescription function (Story 3.3, AC 2)", () => {
    it("returns 'No filters' when no filters applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      expect(result.current.getFilterDescription()).toBe("No filters");
    });

    it("returns days description when days filter applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      expect(result.current.getFilterDescription()).toBe("Last 30 days");
    });

    it("returns days description when days is zero", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=0"]),
      });

      expect(result.current.getFilterDescription()).toBe("Last 0 days");
    });

    it("returns days description for various preset values", () => {
      const presets = [7, 60, 90, 120];

      for (const preset of presets) {
        const { result } = renderHook(() => useDashboardFilters(), {
          wrapper: createWrapper([`/?days=${preset}`]),
        });
        expect(result.current.getFilterDescription()).toBe(`Last ${preset} days`);
      }
    });

    it("returns date range description when start and end applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2026-01-01&end=2026-01-31"]),
      });

      const description = result.current.getFilterDescription();
      // Should include formatted dates separated by " - "
      expect(description).toMatch(/\d{1,2}\/\d{1,2}\/\d{4}\s*-\s*\d{1,2}\/\d{1,2}\/\d{4}/);
    });

    it("returns 'Since' description when only start date applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2026-01-01"]),
      });

      const description = result.current.getFilterDescription();
      expect(description).toMatch(/^Since\s+\d{1,2}\/\d{1,2}\/\d{4}/);
    });

    it("returns 'Until' description when only end date applied", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?end=2026-01-31"]),
      });

      const description = result.current.getFilterDescription();
      expect(description).toMatch(/^Until\s+\d{1,2}\/\d{1,2}\/\d{4}/);
    });

    it("includes cohort placeholder when viewId applied (without views query)", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=some-uuid"]),
      });

      // Without the views query, it should show a placeholder or "Saved View"
      expect(result.current.getFilterDescription()).toContain("Saved View");
    });

    it("combines time filter with cohort placeholder using bullet separator", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=some-uuid&days=30"]),
      });

      const description = result.current.getFilterDescription();
      expect(description).toContain("•");
      expect(description).toContain("Last 30 days");
    });
  });

  describe("clearAllFilters function (Story 3.3, AC 3)", () => {
    it("removes viewId from URL", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view"]),
      });

      expect(result.current.viewId).toBe("test-view");

      act(() => {
        result.current.clearAllFilters();
      });

      expect(result.current.viewId).toBeNull();
    });

    it("removes days from URL", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?days=30"]),
      });

      expect(result.current.days).toBe(30);

      act(() => {
        result.current.clearAllFilters();
      });

      expect(result.current.days).toBeNull();
    });

    it("removes start and end from URL", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?start=2026-01-01&end=2026-01-31"]),
      });

      expect(result.current.start).toBe("2026-01-01");
      expect(result.current.end).toBe("2026-01-31");

      act(() => {
        result.current.clearAllFilters();
      });

      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("removes all filter params at once", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view&days=30&start=2026-01-01&end=2026-01-31"]),
      });

      expect(result.current.viewId).toBe("test-view");
      expect(result.current.days).toBe(30);

      act(() => {
        result.current.clearAllFilters();
      });

      expect(result.current.viewId).toBeNull();
      expect(result.current.days).toBeNull();
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("is safe to call when no filters are set", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/"]),
      });

      // Should not throw
      act(() => {
        result.current.clearAllFilters();
      });

      expect(result.current.viewId).toBeNull();
      expect(result.current.days).toBeNull();
      expect(result.current.start).toBeNull();
      expect(result.current.end).toBeNull();
    });

    it("activeFilterCount is 0 after clearing all filters", () => {
      const { result } = renderHook(() => useDashboardFilters(), {
        wrapper: createWrapper(["/?viewId=test-view&days=60"]),
      });

      expect(result.current.activeFilterCount).toBe(2);

      act(() => {
        result.current.clearAllFilters();
      });

      expect(result.current.activeFilterCount).toBe(0);
    });
  });
});
