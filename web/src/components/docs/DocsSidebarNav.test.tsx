import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { DocsSidebarNav } from "./DocsSidebarNav";
import "@testing-library/jest-dom";
import type { DocsNavResponse } from "@/api/types";

// Mock the API module
vi.mock("@/api", () => ({
  api: {
    getDocsNav: vi.fn(),
  },
}));

import { api } from "@/api";

const mockNavData: DocsNavResponse = {
  onboarding: [
    { slug: "intro-guide", title: "Introduction Guide", category: "onboarding", order: 1, description: "Get started with the platform" },
    { slug: "quickstart", title: "Quick Start", category: "onboarding", order: 2, description: "Quick start guide" },
  ],
  features: [
    { slug: "dashboard", title: "Dashboard Overview", category: "features", order: 1, description: "Dashboard overview" },
    { slug: "analytics", title: "Analytics", category: "features", order: 2, description: "Analytics features" },
  ],
  admin: [
    { slug: "user-management", title: "User Management", category: "admin", order: 1, description: "Manage users" },
  ],
};

// Create a fresh QueryClient for each test
function createTestQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
  });
}

// Wrapper with QueryClientProvider
function renderWithProvider(ui: React.ReactNode) {
  const queryClient = createTestQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      {ui}
    </QueryClientProvider>
  );
}

describe("DocsSidebarNav", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    (api.getDocsNav as ReturnType<typeof vi.fn>).mockResolvedValue(mockNavData);
  });

  afterEach(() => {
    localStorage.clear();
  });

  describe("Data Fetching", () => {
    it("shows loading state while fetching", () => {
      // Make the API hang
      (api.getDocsNav as ReturnType<typeof vi.fn>).mockImplementation(() => new Promise(() => {}));
      renderWithProvider(<DocsSidebarNav />);
      // Loading spinner should be visible (SVG with animate-spin class)
      const spinner = document.querySelector(".animate-spin");
      expect(spinner).toBeInTheDocument();
    });

    it("fetches from /api/docs using TanStack Query", async () => {
      renderWithProvider(<DocsSidebarNav />);
      await waitFor(() => {
        expect(api.getDocsNav).toHaveBeenCalled();
      });
    });

    it("shows error state when fetch fails", async () => {
      (api.getDocsNav as ReturnType<typeof vi.fn>).mockRejectedValue(new Error("Network error"));
      renderWithProvider(<DocsSidebarNav />);
      await waitFor(() => {
        expect(screen.getByRole("alert")).toHaveTextContent(/Unable to load navigation/i);
      });
    });
  });

  describe("Category Grouping (AC: 2)", () => {
    it("displays articles grouped by category", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        // Category headers
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
        expect(screen.getByRole("button", { name: /Features/i })).toBeInTheDocument();
        expect(screen.getByRole("button", { name: /Administration/i })).toBeInTheDocument();
      });
    });

    it("renders articles under correct categories", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        // Onboarding articles
        expect(screen.getByText("Introduction Guide")).toBeInTheDocument();
        expect(screen.getByText("Quick Start")).toBeInTheDocument();
        // Features articles
        expect(screen.getByText("Dashboard Overview")).toBeInTheDocument();
        expect(screen.getByText("Analytics")).toBeInTheDocument();
        // Admin articles
        expect(screen.getByText("User Management")).toBeInTheDocument();
      });
    });
  });

  describe("Collapsible Categories (AC: 3)", () => {
    it("categories are collapsible", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
      });

      // Find and click the category header button
      const categoryButton = screen.getByRole("button", { name: /Getting Started/i });
      expect(categoryButton).toHaveAttribute("aria-expanded", "true");

      fireEvent.click(categoryButton);
      expect(categoryButton).toHaveAttribute("aria-expanded", "false");

      // Articles should be hidden
      expect(screen.queryByText("Quick Start")).not.toBeInTheDocument();
    });

    it("categories are expandable", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
      });

      const categoryButton = screen.getByRole("button", { name: /Getting Started/i });

      // Collapse
      fireEvent.click(categoryButton);
      expect(screen.queryByText("Quick Start")).not.toBeInTheDocument();

      // Expand
      fireEvent.click(categoryButton);
      expect(screen.getByText("Quick Start")).toBeInTheDocument();
    });
  });

  describe("Active State (AC: 4)", () => {
    it("highlights currently viewing article", async () => {
      renderWithProvider(<DocsSidebarNav currentSlug="dashboard" />);

      await waitFor(() => {
        const dashboardButton = screen.getByRole("button", { name: /Dashboard Overview/i });
        expect(dashboardButton).toHaveAttribute("aria-current", "page");
        expect(dashboardButton).toHaveClass("bg-violet-500/10");
      });
    });

    it("does not highlight non-active articles", async () => {
      renderWithProvider(<DocsSidebarNav currentSlug="dashboard" />);

      await waitFor(() => {
        const analyticsButton = screen.getByRole("button", { name: /Analytics/i });
        expect(analyticsButton).not.toHaveAttribute("aria-current");
        expect(analyticsButton).not.toHaveClass("bg-violet-500/10");
      });
    });
  });

  describe("Navigation (AC: 5)", () => {
    it("calls onNavigate with slug when article clicked", async () => {
      const onNavigate = vi.fn();
      renderWithProvider(<DocsSidebarNav onNavigate={onNavigate} />);

      await waitFor(() => {
        expect(screen.getByText("Dashboard Overview")).toBeInTheDocument();
      });

      const dashboardButton = screen.getByRole("button", { name: /Dashboard Overview/i });
      fireEvent.click(dashboardButton);

      expect(onNavigate).toHaveBeenCalledWith("dashboard");
    });
  });

  describe("State Persistence (AC: 6)", () => {
    it("persists expanded state to localStorage", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
      });

      // Collapse a category
      const categoryButton = screen.getByRole("button", { name: /Getting Started/i });
      fireEvent.click(categoryButton);

      // Check localStorage
      const stored = JSON.parse(localStorage.getItem("docs-nav-expanded-categories") || "[]");
      expect(stored).not.toContain("onboarding");
    });

    it("restores expanded state from localStorage", async () => {
      // Pre-set localStorage with only features expanded
      localStorage.setItem("docs-nav-expanded-categories", JSON.stringify(["features"]));

      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Features/i })).toBeInTheDocument();
      });

      // Features should be expanded (articles visible)
      expect(screen.getByText("Dashboard Overview")).toBeInTheDocument();

      // Onboarding should be collapsed (articles not visible)
      expect(screen.queryByText("Quick Start")).not.toBeInTheDocument();
    });
  });

  describe("Keyboard Navigation (AC: 7)", () => {
    it("supports Tab navigation", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
      });

      const firstCategoryButton = screen.getByRole("button", { name: /Getting Started/i });
      firstCategoryButton.focus();
      expect(document.activeElement).toBe(firstCategoryButton);
    });

    it("supports Enter key to toggle category", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
      });

      const categoryButton = screen.getByRole("button", { name: /Getting Started/i });
      categoryButton.focus();

      fireEvent.keyDown(categoryButton, { key: "Enter" });
      expect(categoryButton).toHaveAttribute("aria-expanded", "false");
    });

    it("supports Space key to toggle category", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
      });

      const categoryButton = screen.getByRole("button", { name: /Getting Started/i });
      categoryButton.focus();

      fireEvent.keyDown(categoryButton, { key: " " });
      expect(categoryButton).toHaveAttribute("aria-expanded", "false");
    });

    it("supports ArrowRight to expand collapsed category", async () => {
      localStorage.setItem("docs-nav-expanded-categories", JSON.stringify([])); // All collapsed
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
      });

      const categoryButton = screen.getByRole("button", { name: /Getting Started/i });
      expect(categoryButton).toHaveAttribute("aria-expanded", "false");

      fireEvent.keyDown(categoryButton, { key: "ArrowRight" });
      expect(categoryButton).toHaveAttribute("aria-expanded", "true");
    });

    it("supports ArrowLeft to collapse expanded category", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("button", { name: /Getting Started/i })).toBeInTheDocument();
      });

      const categoryButton = screen.getByRole("button", { name: /Getting Started/i });
      expect(categoryButton).toHaveAttribute("aria-expanded", "true");

      fireEvent.keyDown(categoryButton, { key: "ArrowLeft" });
      expect(categoryButton).toHaveAttribute("aria-expanded", "false");
    });

    it("supports Enter key to navigate to article", async () => {
      const onNavigate = vi.fn();
      renderWithProvider(<DocsSidebarNav onNavigate={onNavigate} />);

      await waitFor(() => {
        expect(screen.getByText("Dashboard Overview")).toBeInTheDocument();
      });

      const articleButton = screen.getByRole("button", { name: /Dashboard Overview/i });
      articleButton.focus();

      fireEvent.keyDown(articleButton, { key: "Enter" });
      expect(onNavigate).toHaveBeenCalledWith("dashboard");
    });
  });

  describe("Accessibility", () => {
    it("has proper aria-label on navigation", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        expect(screen.getByRole("navigation", { name: /documentation navigation/i })).toBeInTheDocument();
      });
    });

    it("has aria-expanded on category buttons", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        // Get all category buttons specifically by their unique names
        const gettingStartedBtn = screen.getByRole("button", { name: /Getting Started/i });
        const featuresBtn = screen.getByRole("button", { name: /^Features$/i });
        const adminBtn = screen.getByRole("button", { name: /Administration/i });

        expect(gettingStartedBtn).toHaveAttribute("aria-expanded");
        expect(featuresBtn).toHaveAttribute("aria-expanded");
        expect(adminBtn).toHaveAttribute("aria-expanded");
      });
    });

    it("has aria-controls linking category to content", async () => {
      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        const categoryButton = screen.getByRole("button", { name: /^Features$/i });
        expect(categoryButton).toHaveAttribute("aria-controls", "docs-nav-features-content");
      });
    });
  });

  describe("Empty State", () => {
    it("handles empty navigation data gracefully", async () => {
      (api.getDocsNav as ReturnType<typeof vi.fn>).mockResolvedValue({
        onboarding: [],
        features: [],
        admin: [],
      });

      renderWithProvider(<DocsSidebarNav />);

      await waitFor(() => {
        // Should not crash, just render empty nav
        expect(screen.getByRole("navigation")).toBeInTheDocument();
      });

      // No category buttons should be visible
      expect(screen.queryByRole("button")).not.toBeInTheDocument();
    });
  });
});
