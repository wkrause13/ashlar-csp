import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { BrowserRouter } from "react-router-dom";
import { DocsSearchResults } from "./DocsSearchResults";
import type { DocsSearchResult } from "@/api/types";

// Mock react-router-dom useNavigate and useSearchParams
const mockNavigate = vi.fn();
const mockSetSearchParams = vi.fn();

vi.mock("react-router-dom", async () => {
  const actual = await vi.importActual("react-router-dom");
  return {
    ...actual,
    useNavigate: () => mockNavigate,
    useSearchParams: () => [new URLSearchParams(), mockSetSearchParams],
  };
});

const mockResults: DocsSearchResult[] = [
  {
    doc_slug: "getting-started",
    doc_title: "Getting Started Guide",
    heading: "Installation",
    heading_anchor: "installation",
    snippet:
      "Follow these steps to install Customer360 in your environment. First, ensure you have the prerequisites...",
    score: 0.15,
  },
  {
    doc_slug: "sentiment-analysis",
    doc_title: "Sentiment Analysis",
    heading: "Understanding Scores",
    heading_anchor: "understanding-scores",
    snippet:
      "Sentiment scores range from -1 to 1, where negative values indicate negative sentiment and positive values...",
    score: 0.25,
  },
  {
    doc_slug: "risk-scoring",
    doc_title: "Risk Scoring Overview",
    heading: null,
    heading_anchor: "",
    snippet:
      "Risk scoring helps identify accounts that may need attention. The algorithm considers multiple factors...",
    score: 0.45,
  },
];

const renderComponent = (props: Partial<React.ComponentProps<typeof DocsSearchResults>> = {}) => {
  const defaultProps = {
    results: mockResults,
    isLoading: false,
    error: null,
    query: "test query",
    onClose: vi.fn(),
  };

  return render(
    <BrowserRouter>
      <DocsSearchResults {...defaultProps} {...props} />
    </BrowserRouter>
  );
};

describe("DocsSearchResults", () => {
  beforeEach(() => {
    mockNavigate.mockClear();
    mockSetSearchParams.mockClear();
  });

  describe("Results Display (AC: 1, 2, 3)", () => {
    it("renders search results in a panel", () => {
      renderComponent();

      expect(screen.getByRole("listbox")).toBeInTheDocument();
      expect(screen.getAllByRole("option")).toHaveLength(3);
    });

    it("displays document title for each result", () => {
      renderComponent();

      expect(screen.getByText("Getting Started Guide")).toBeInTheDocument();
      expect(screen.getByText("Sentiment Analysis")).toBeInTheDocument();
      expect(screen.getByText("Risk Scoring Overview")).toBeInTheDocument();
    });

    it("displays heading when available", () => {
      renderComponent();

      expect(screen.getByText("Installation")).toBeInTheDocument();
      expect(screen.getByText("Understanding Scores")).toBeInTheDocument();
    });

    it("displays snippet for each result", () => {
      renderComponent();

      expect(screen.getByText(/Follow these steps to install/)).toBeInTheDocument();
      expect(screen.getByText(/Sentiment scores range from/)).toBeInTheDocument();
    });

    it("displays relevance indicator for each result", () => {
      renderComponent();

      expect(screen.getByText("High relevance")).toBeInTheDocument();
      expect(screen.getByText("Medium relevance")).toBeInTheDocument();
      expect(screen.getByText("Low relevance")).toBeInTheDocument();
    });

    it("results are ordered by score (pre-sorted from API)", () => {
      renderComponent();

      const options = screen.getAllByRole("option");
      // Results should be in order as received (already sorted by API)
      expect(options[0]).toHaveTextContent("Getting Started Guide");
      expect(options[1]).toHaveTextContent("Sentiment Analysis");
      expect(options[2]).toHaveTextContent("Risk Scoring Overview");
    });
  });

  describe("Click-to-Navigate (AC: 4)", () => {
    it("navigates to doc with anchor when result is clicked", () => {
      const onClose = vi.fn();
      renderComponent({ onClose });

      const firstResult = screen.getAllByRole("option")[0];
      fireEvent.click(firstResult);

      expect(mockNavigate).toHaveBeenCalledWith("/docs/getting-started#installation");
      expect(onClose).toHaveBeenCalled();
    });

    it("navigates to doc without anchor when heading_anchor is empty", () => {
      const onClose = vi.fn();
      renderComponent({ onClose });

      // Third result has no heading_anchor
      const thirdResult = screen.getAllByRole("option")[2];
      fireEvent.click(thirdResult);

      expect(mockNavigate).toHaveBeenCalledWith("/docs/risk-scoring");
      expect(onClose).toHaveBeenCalled();
    });

    it("navigates on Enter key press", () => {
      const onClose = vi.fn();
      renderComponent({ onClose });

      const firstResult = screen.getAllByRole("option")[0];
      fireEvent.keyDown(firstResult, { key: "Enter" });

      expect(mockNavigate).toHaveBeenCalledWith("/docs/getting-started#installation");
      expect(onClose).toHaveBeenCalled();
    });

    it("navigates on Space key press", () => {
      const onClose = vi.fn();
      renderComponent({ onClose });

      const firstResult = screen.getAllByRole("option")[0];
      fireEvent.keyDown(firstResult, { key: " " });

      expect(mockNavigate).toHaveBeenCalledWith("/docs/getting-started#installation");
    });
  });

  describe("No Results State (AC: 5)", () => {
    it("displays NoResultsState when results array is empty", () => {
      renderComponent({ results: [], query: "nonexistent query" });

      expect(screen.getAllByText(/No results found/i)).toHaveLength(2);
      expect(screen.getByText(/nonexistent query/)).toBeInTheDocument();
    });

    it("displays suggested queries in no-results state", () => {
      renderComponent({
        results: [],
        query: "xyz",
        suggestedQueries: ["sentiment analysis", "risk scoring"]
      });

      expect(screen.getByText("sentiment analysis")).toBeInTheDocument();
      expect(screen.getByText("risk scoring")).toBeInTheDocument();
    });

    it("calls onSuggestionClick when a suggestion button is clicked", () => {
      const onSuggestionClick = vi.fn();
      renderComponent({
        results: [],
        query: "xyz",
        suggestedQueries: ["getting started"],
        onSuggestionClick,
      });

      const button = screen.getByRole("button", { name: "getting started" });
      fireEvent.click(button);

      expect(onSuggestionClick).toHaveBeenCalledWith("getting started");
      expect(mockSetSearchParams).toHaveBeenCalledWith({ q: "getting started" });
    });
  });

  describe("Loading State (AC: 1)", () => {
    it("displays skeleton loading state when isLoading is true", () => {
      renderComponent({ isLoading: true });

      // Should show loading skeleton cards
      const container = screen.getByRole("status");
      expect(container).toHaveAttribute("aria-busy", "true");
    });

    it("shows skeleton cards during loading", () => {
      const { container } = renderComponent({ isLoading: true });

      // Should show animated skeleton cards
      const skeletonCards = container.querySelectorAll(".animate-pulse");
      expect(skeletonCards.length).toBeGreaterThan(0);
    });
  });

  describe("Accessibility (AC: 6)", () => {
    it("has role='listbox' on results container", () => {
      renderComponent();

      expect(screen.getByRole("listbox")).toBeInTheDocument();
    });

    it("has role='option' on each result item", () => {
      renderComponent();

      const options = screen.getAllByRole("option");
      expect(options).toHaveLength(3);
    });

    it("has aria-label describing the results", () => {
      renderComponent({ query: "installation" });

      const listbox = screen.getByRole("listbox");
      expect(listbox).toHaveAttribute("aria-label", expect.stringContaining("installation"));
    });

    it("result items are focusable with tabIndex", () => {
      renderComponent();

      const options = screen.getAllByRole("option");
      options.forEach((option) => {
        expect(option).toHaveAttribute("tabIndex", "0");
      });
    });

    it("sets aria-busy on loading container", () => {
      renderComponent({ isLoading: true });

      const container = screen.getByRole("status");
      expect(container).toHaveAttribute("aria-busy", "true");
    });
  });

  describe("Error Handling", () => {
    it("displays AI unavailable state on 503 error", () => {
      const error = Object.assign(new Error("AI unavailable"), {
        code: "AI_UNAVAILABLE",
      });
      renderComponent({ error, results: [] });

      expect(screen.getByText(/temporarily unavailable/i)).toBeInTheDocument();
    });

    it("displays generic error state on other errors", () => {
      const error = new Error("Network error");
      renderComponent({ error, results: [] });

      expect(screen.getByText(/Something went wrong/i)).toBeInTheDocument();
    });

    it("shows retry button on error", () => {
      const error = new Error("Network error");
      const onRetry = vi.fn();
      renderComponent({ error, results: [], onRetry });

      const retryButton = screen.getByRole("button", { name: /try again/i });
      fireEvent.click(retryButton);
      expect(onRetry).toHaveBeenCalledTimes(1);
    });
  });

  describe("UI Styling (AC: 6)", () => {
    it("uses Card component for result items", () => {
      const { container } = renderComponent();

      // Card component should add border and rounded styles
      const cards = container.querySelectorAll("[class*='rounded-lg']");
      expect(cards.length).toBeGreaterThan(0);
    });

    it("applies hover styles for interactivity", () => {
      const { container } = renderComponent();

      // Check for hover:bg-accent class pattern
      const hoverElements = container.querySelectorAll("[class*='hover:']");
      expect(hoverElements.length).toBeGreaterThan(0);
    });
  });
});
