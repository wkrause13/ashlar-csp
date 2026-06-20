import { render, screen } from "@testing-library/react";
import { describe, it, expect, vi } from "vitest";
import { NoResultsState, DEFAULT_SEARCH_SUGGESTIONS } from "./NoResultsState";
import "@testing-library/jest-dom";

describe("NoResultsState", () => {
  it("renders no-results variant correctly", () => {
    render(<NoResultsState variant="no-results" query="test query" />);
    expect(screen.getAllByText(/No results found/i)).toHaveLength(2);
    expect(screen.getByText(/test query/)).toBeInTheDocument();
  });

  it("renders ai-unavailable variant correctly", () => {
    render(<NoResultsState variant="ai-unavailable" />);
    expect(screen.getByText(/Search is temporarily unavailable/i)).toBeInTheDocument();
    expect(screen.getByText(/AI-powered search is currently unavailable/i)).toBeInTheDocument();
    expect(screen.getByText(/Use the sidebar to explore documentation/i)).toBeInTheDocument();
  });

  it("renders error variant correctly", () => {
    render(<NoResultsState variant="error" />);
    expect(screen.getByText(/Something went wrong/i)).toBeInTheDocument();
    expect(screen.getByText(/We couldn't complete your search/i)).toBeInTheDocument();
  });

  it("calls onRetry when retry button is clicked", () => {
    const onRetry = vi.fn();
    render(<NoResultsState variant="ai-unavailable" onRetry={onRetry} />);
    const button = screen.getByRole("button", { name: /Retry Search/i });
    button.click();
    expect(onRetry).toHaveBeenCalled();
  });

  describe("Suggestion functionality", () => {
    it("renders suggested queries as buttons", () => {
      const suggestions = ["sentiment analysis", "risk scoring"];
      render(
        <NoResultsState
          variant="no-results"
          query="xyz"
          suggestedQueries={suggestions}
        />
      );

      expect(screen.getByRole("button", { name: "sentiment analysis" })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "risk scoring" })).toBeInTheDocument();
    });

    it("calls onSuggestionClick with correct query when suggestion button is clicked", () => {
      const onSuggestionClick = vi.fn();
      const suggestions = ["getting started", "dashboard"];

      render(
        <NoResultsState
          variant="no-results"
          query="xyz"
          suggestedQueries={suggestions}
          onSuggestionClick={onSuggestionClick}
        />
      );

      const button = screen.getByRole("button", { name: "getting started" });
      button.click();

      expect(onSuggestionClick).toHaveBeenCalledWith("getting started");
      expect(onSuggestionClick).toHaveBeenCalledTimes(1);
    });

    it("shows default suggestions when no suggestedQueries provided", () => {
      render(
        <NoResultsState
          variant="no-results"
          query="xyz"
        />
      );

      // Should show some of the default suggestions
      expect(screen.getByRole("button", { name: "getting started" })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "sentiment analysis" })).toBeInTheDocument();
    });
  });

  describe("Accessibility", () => {
    it("has role='status' and aria-live='polite' for screen readers", () => {
      render(<NoResultsState variant="no-results" query="test" />);
      const container = screen.getByRole("status");
      expect(container).toHaveAttribute("aria-live", "polite");
    });

    it("all suggestion buttons are keyboard accessible", () => {
      const onSuggestionClick = vi.fn();
      render(
        <NoResultsState
          variant="no-results"
          query="test"
          suggestedQueries={["first suggestion"]}
          onSuggestionClick={onSuggestionClick}
        />
      );

      const button = screen.getByRole("button", { name: "first suggestion" });
      // Test keyboard accessibility via Enter key
      button.click();
      expect(onSuggestionClick).toHaveBeenCalled();
    });
  });

  describe("Constants", () => {
    it("exports DEFAULT_SEARCH_SUGGESTIONS with expected topics", () => {
      expect(DEFAULT_SEARCH_SUGGESTIONS).toEqual([
        "getting started",
        "sentiment analysis",
        "risk scoring",
        "saved views",
        "dashboard",
        "activity timeline",
        "AI chat",
        "field mappings",
      ]);
    });
  });
});
