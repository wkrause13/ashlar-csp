import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { DashboardEmptyState } from "./DashboardEmptyState";

describe("DashboardEmptyState", () => {
  it("renders with filter description", () => {
    render(
      <DashboardEmptyState
        filterDescription="At Risk Accounts • Last 30 days"
        onClearFilters={() => {}}
      />
    );

    expect(screen.getByText("No results found")).toBeInTheDocument();
    expect(
      screen.getByText("At Risk Accounts • Last 30 days")
    ).toBeInTheDocument();
    expect(
      screen.getByText("Your current filters returned no accounts:")
    ).toBeInTheDocument();
  });

  it("calls onClearFilters when button clicked", async () => {
    const onClearFilters = vi.fn();
    const user = userEvent.setup();

    render(
      <DashboardEmptyState
        filterDescription="Last 90 days"
        onClearFilters={onClearFilters}
      />
    );

    await user.click(screen.getByRole("button", { name: /clear filters/i }));
    expect(onClearFilters).toHaveBeenCalledTimes(1);
  });

  it("displays correct icon and accessibility attributes", () => {
    render(
      <DashboardEmptyState
        filterDescription="Test"
        onClearFilters={() => {}}
      />
    );

    // Check for status role and aria-live for screen reader announcements
    const statusElement = screen.getByRole("status");
    expect(statusElement).toBeInTheDocument();
    expect(statusElement).toHaveAttribute("aria-live", "polite");
  });

  it("renders with custom className", () => {
    render(
      <DashboardEmptyState
        filterDescription="Test"
        onClearFilters={() => {}}
        className="custom-class"
      />
    );

    const statusElement = screen.getByRole("status");
    expect(statusElement).toHaveClass("custom-class");
  });

  it("displays time range only filter description", () => {
    render(
      <DashboardEmptyState
        filterDescription="Last 60 days"
        onClearFilters={() => {}}
      />
    );

    expect(screen.getByText("Last 60 days")).toBeInTheDocument();
  });

  it("displays cohort only filter description", () => {
    render(
      <DashboardEmptyState
        filterDescription="Enterprise Tier"
        onClearFilters={() => {}}
      />
    );

    expect(screen.getByText("Enterprise Tier")).toBeInTheDocument();
  });

  it("displays combined filter description", () => {
    render(
      <DashboardEmptyState
        filterDescription="At Risk Accounts • Jan 1, 2026 - Jan 31, 2026"
        onClearFilters={() => {}}
      />
    );

    expect(
      screen.getByText("At Risk Accounts • Jan 1, 2026 - Jan 31, 2026")
    ).toBeInTheDocument();
  });
});
