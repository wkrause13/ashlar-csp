import { describe, it, expect, vi, beforeEach, beforeAll, type Mock } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router-dom";
import { HomePage } from "./home";
import { api } from "@/api/client";

// Mock pointer capture APIs for Radix Select compatibility
beforeAll(() => {
  Element.prototype.hasPointerCapture = vi.fn(() => false);
  Element.prototype.setPointerCapture = vi.fn();
  Element.prototype.releasePointerCapture = vi.fn();
  Element.prototype.scrollIntoView = vi.fn();
});

// Mock the API client
vi.mock("@/api/client", () => ({
  api: {
    getCsmDashboard: vi.fn(),
    listViews: vi.fn(),
    listViewCategories: vi.fn(),
  },
}));

// Mock child components to avoid rendering issues in tests
vi.mock("@/components/home/PortfolioHealthBanner", () => ({
  PortfolioHealthBanner: ({ summary: _summary }: { summary: unknown }) => (
    <div data-testid="portfolio-health-banner">Portfolio Health Banner</div>
  ),
}));

vi.mock("@/components/home/ActionRequiredSection", () => ({
  UpcomingSection: ({ actionItems: _actionItems }: { actionItems: unknown }) => (
    <div data-testid="upcoming-section">Upcoming Section</div>
  ),
}));

vi.mock("@/components/home/RenewalsPipeline", () => ({
  RenewalsPipeline: ({ pipeline: _pipeline, sentimentPipeline: _sentimentPipeline }: { pipeline: unknown; sentimentPipeline: unknown }) => (
    <div data-testid="renewals-pipeline">Renewals Pipeline</div>
  ),
}));

vi.mock("@/components/home/DigestSection", () => ({
  DigestSection: () => <div data-testid="digest-section">Digest Section</div>,
}));

vi.mock("@/components/home/AssessmentDiscrepancies", () => ({
  AssessmentDiscrepancies: ({ healthMismatches: _healthMismatches, allMismatches: _allMismatches }: { healthMismatches: unknown; allMismatches?: unknown }) => (
    <div data-testid="assessment-discrepancies">Assessment Discrepancies</div>
  ),
}));

vi.mock("@/components/home/AtRiskAccountsTable", () => ({
  AtRiskAccountsTable: ({ accounts: _accounts }: { accounts: unknown }) => (
    <div data-testid="at-risk-accounts-table">At Risk Accounts Table</div>
  ),
}));

vi.mock("@/components/dashboard/DashboardEmptyState", () => ({
  DashboardEmptyState: ({ filterDescription, onClearFilters }: { filterDescription: string; onClearFilters: () => void }) => (
    <div data-testid="dashboard-empty-state">
      <span>No results: {filterDescription}</span>
      <button onClick={onClearFilters}>Clear filters</button>
    </div>
  ),
}));

// Mock InlineFilterBar to avoid TimeWindowSelector Popover issues in tests
// The real InlineFilterBar contains time selectors which use Radix Popover
// This mock must be defined inline as a factory function returning module exports
vi.mock("@/components/dashboard/InlineFilterBar", async () => {
  const React = await import("react");
  const { useSearchParams } = await import("react-router-dom");
  const { useQuery } = await import("@tanstack/react-query");
  const apiModule = await import("@/api/client");

  return {
    InlineFilterBar: () => {
      const [searchParams, setSearchParams] = useSearchParams();
      const [open, setOpen] = React.useState(false);

      const viewId = searchParams.get("viewId");

      const setViewId = (id: string | null) => {
        const newParams = new URLSearchParams(searchParams);
        if (id) {
          newParams.set("viewId", id);
        } else {
          newParams.delete("viewId");
        }
        setSearchParams(newParams, { replace: true });
      };

      // Use the mocked api from the test
      const { data: views = [], isError } = useQuery({
        queryKey: ["views", "companies"],
        queryFn: () => apiModule.api.listViews("companies"),
      });

      return React.createElement("div", { "data-testid": "inline-filter-bar" },
        React.createElement("button", {
          type: "button",
          role: "combobox",
          "aria-expanded": open,
          onClick: () => setOpen(!open),
        }, viewId
          ? (views.find((v: { id: string; name: string }) => v.id === viewId)?.name || "Loading...")
          : "All Companies"),
        open && React.createElement("ul", { role: "listbox" },
          React.createElement("li", {
            role: "option",
            onClick: () => { setViewId(null); setOpen(false); }
          }, "All Companies"),
          isError && React.createElement("li", null, "Failed to load views"),
          ...views.map((view: { id: string; name: string }) =>
            React.createElement("li", {
              key: view.id,
              role: "option",
              onClick: () => { setViewId(view.id); setOpen(false); }
            }, view.name)
          )
        )
      );
    },
  };
});

const mockDashboardData = {
  portfolioSummary: {
    totalAccounts: 150,
    atRiskCount: 12,
    healthyCount: 98,
    neutralCount: 40,
  },
  actionItems: [],
  atRiskAccounts: [],
  renewalsPipeline: { thisQuarter: 5, nextQuarter: 8 },
  sentimentRenewalsPipeline: { thisQuarter: 3, nextQuarter: 6 },
  healthMismatches: [],
};

const mockViews = [
  {
    id: "view-1",
    name: "At Risk Accounts",
    entityType: "companies" as const,
    isDefault: false,
    config: { filters: [], columns: [], sorts: [] },
    isPinned: false,
    isPrivate: false,
    createdAt: "2024-01-01T00:00:00Z",
    updatedAt: "2024-01-01T00:00:00Z",
  },
  {
    id: "view-2",
    name: "High Value",
    entityType: "companies" as const,
    isDefault: false,
    config: { filters: [], columns: [], sorts: [] },
    isPinned: false,
    isPrivate: false,
    createdAt: "2024-01-01T00:00:00Z",
    updatedAt: "2024-01-01T00:00:00Z",
  },
];

function createQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        staleTime: 0,
      },
    },
  });
}

function renderWithProviders(
  ui: React.ReactElement,
  { initialEntries = ["/"] }: { initialEntries?: string[] } = {}
) {
  const queryClient = createQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={initialEntries}>
        <LocationDisplay />
        {ui}
      </MemoryRouter>
    </QueryClientProvider>
  );
}

function LocationDisplay() {
  const location = useLocation();
  return (
    <div data-testid="location-search">{location.search}</div>
  );
}

describe("HomePage - Filter Integration (Story 1.4)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe("InlineFilterBar is rendered (AC: 1)", () => {
    it("renders InlineFilterBar above PortfolioHealthBanner", async () => {
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      renderWithProviders(<HomePage />);

      await waitFor(() => {
        expect(screen.getByRole("combobox")).toBeInTheDocument();
      });
    });

    it("InlineFilterBar contains CohortSelector", async () => {
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      renderWithProviders(<HomePage />);

      await waitFor(() => {
        expect(screen.getByRole("combobox")).toBeInTheDocument();
      });
    });
  });

  describe("Query key includes viewId for auto-refetch (AC: 1, 2)", () => {
    it("calls getCsmDashboard with viewId when viewId in URL", async () => {
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      renderWithProviders(<HomePage />, {
        initialEntries: ["/?viewId=view-1"],
      });

      await waitFor(() => {
        expect(api.getCsmDashboard).toHaveBeenCalledWith(
          expect.objectContaining({ viewId: "view-1" })
        );
      });
    });

    it("calls getCsmDashboard without filter params when no filters in URL", async () => {
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      renderWithProviders(<HomePage />);

      await waitFor(() => {
        // All filter params should be undefined when no URL params set
        expect(api.getCsmDashboard).toHaveBeenCalledWith({
          viewId: undefined,
          days: undefined,
          start: undefined,
          end: undefined,
        });
      });
    });
  });

  describe("Coordinated widget updates (AC: 1)", () => {
    it("all widgets receive filtered data when viewId changes", async () => {
      const user = userEvent.setup();
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      // Start with no filter
      renderWithProviders(<HomePage />);

      // Wait for dashboard to load
      await waitFor(() => {
        expect(api.getCsmDashboard).toHaveBeenCalledWith({
          viewId: undefined,
          days: undefined,
          start: undefined,
          end: undefined,
        });
      });

      // Wait for combobox to be available after views load
      await waitFor(() => {
        expect(screen.getByRole("combobox")).toBeInTheDocument();
      });

      vi.clearAllMocks();

      // Select a view
      await user.click(screen.getByRole("combobox"));
      await waitFor(() => {
        expect(screen.getByRole("listbox")).toBeInTheDocument();
      });

      const listbox = screen.getByRole("listbox");
      const atRiskOption = within(listbox).getByText("At Risk Accounts");
      await user.click(atRiskOption);

      // Verify query refetches with new viewId
      await waitFor(() => {
        expect(api.getCsmDashboard).toHaveBeenCalledWith(
          expect.objectContaining({ viewId: "view-1" })
        );
      });
    });

    it("all widgets return to unfiltered state when filter is cleared", async () => {
      const user = userEvent.setup();
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      // Start with a filter
      renderWithProviders(<HomePage />, {
        initialEntries: ["/?viewId=view-1"],
      });

      // Wait for dashboard to load
      await waitFor(() => {
        expect(api.getCsmDashboard).toHaveBeenCalledWith(
          expect.objectContaining({ viewId: "view-1" })
        );
      });

      // Wait for combobox to be available
      await waitFor(() => {
        expect(screen.getByRole("combobox")).toBeInTheDocument();
      });

      vi.clearAllMocks();

      // Clear filter by selecting "All Companies"
      await user.click(screen.getByRole("combobox"));
      await waitFor(() => {
        expect(screen.getByRole("listbox")).toBeInTheDocument();
      });

      const listbox = screen.getByRole("listbox");
      const allCompaniesOption = within(listbox).getByText("All Companies");
      await user.click(allCompaniesOption);

      // Verify query refetches without viewId (cleared)
      await waitFor(() => {
        expect(api.getCsmDashboard).toHaveBeenCalledWith({
          viewId: undefined,
          days: undefined,
          start: undefined,
          end: undefined,
        });
      });
    });
  });

  describe("URL persistence (AC: 1, Task 6.3)", () => {
    it("loads with filter applied from URL on page load", async () => {
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      renderWithProviders(<HomePage />, {
        initialEntries: ["/?viewId=view-2"],
      });

      // Verify selector shows the correct view
      await waitFor(() => {
        expect(screen.getByRole("combobox")).toHaveTextContent("High Value");
      });

      // Verify API was called with the viewId
      expect(api.getCsmDashboard).toHaveBeenCalledWith(
        expect.objectContaining({ viewId: "view-2" })
      );
    });
  });

  describe("Graceful degradation on API failure (AC: 3)", () => {
    it("shows error state when initial dashboard load fails", async () => {
      (api.getCsmDashboard as Mock).mockRejectedValue(new Error("Failed to load"));

      renderWithProviders(<HomePage />);

      await waitFor(() => {
        expect(screen.getByText(/Failed to load dashboard/i)).toBeInTheDocument();
      });
    });

    it("cohort selector shows error when views API fails but dashboard still loads", async () => {
      // AC3: "Given the saved views API fails to load, When the cohort selector shows an error,
      // Then the widgets continue to display unfiltered data"
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData);
      (api.listViews as Mock).mockRejectedValue(new Error("Views API failed"));

      renderWithProviders(<HomePage />);

      // Wait for dashboard to load (despite views API failure)
      await waitFor(() => {
        expect(api.getCsmDashboard).toHaveBeenCalled();
      });

      // Wait for combobox to be available (CohortSelector renders even with error state)
      await waitFor(() => {
        expect(screen.getByRole("combobox")).toBeInTheDocument();
      });

      // Dashboard widgets should still be rendered
      expect(screen.getByTestId("portfolio-health-banner")).toBeInTheDocument();

      // Cohort selector should show error state when clicked
      const user = userEvent.setup();
      await user.click(screen.getByRole("combobox"));

      await waitFor(() => {
        expect(screen.getByText("Failed to load views")).toBeInTheDocument();
      });
    });
  });

  describe("Empty state handling (Story 3.3)", () => {
    const emptyDashboardData = {
      portfolioSummary: {
        totalAccounts: 0,
        atRiskCount: 0,
        healthyCount: 0,
        neutralCount: 0,
      },
      actionItems: [],
      atRiskAccounts: [],
      renewalsPipeline: { thisQuarter: 0, nextQuarter: 0 },
      sentimentRenewalsPipeline: { thisQuarter: 0, nextQuarter: 0 },
      healthMismatches: [],
    };

    it("shows empty state when filters are applied AND no results", async () => {
      (api.getCsmDashboard as Mock).mockResolvedValue(emptyDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      renderWithProviders(<HomePage />, {
        initialEntries: ["/?viewId=view-1"],
      });

      await waitFor(() => {
        expect(screen.getByTestId("dashboard-empty-state")).toBeInTheDocument();
      });

      // Dashboard widgets should NOT be rendered
      expect(screen.queryByTestId("portfolio-health-banner")).not.toBeInTheDocument();
      expect(screen.queryByTestId("at-risk-accounts-table")).not.toBeInTheDocument();
    });

    it("does NOT show empty state when no filters are applied (even if zero accounts)", async () => {
      (api.getCsmDashboard as Mock).mockResolvedValue(emptyDashboardData);
      (api.listViews as Mock).mockResolvedValue(mockViews);

      // No filters in URL
      renderWithProviders(<HomePage />);

      await waitFor(() => {
        // Dashboard widgets SHOULD be rendered even with zero accounts (no filters = fresh start)
        expect(screen.getByTestId("portfolio-health-banner")).toBeInTheDocument();
      });

      // Empty state should NOT be shown
      expect(screen.queryByTestId("dashboard-empty-state")).not.toBeInTheDocument();
    });

    it("shows dashboard widgets when filters are applied AND results exist", async () => {
      (api.getCsmDashboard as Mock).mockResolvedValue(mockDashboardData); // has totalAccounts > 0
      (api.listViews as Mock).mockResolvedValue(mockViews);

      renderWithProviders(<HomePage />, {
        initialEntries: ["/?viewId=view-1"],
      });

      await waitFor(() => {
        expect(screen.getByTestId("portfolio-health-banner")).toBeInTheDocument();
      });

      // Empty state should NOT be shown
      expect(screen.queryByTestId("dashboard-empty-state")).not.toBeInTheDocument();
    });
  });
});
