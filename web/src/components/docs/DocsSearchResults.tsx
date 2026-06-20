import { useNavigate, useSearchParams } from "react-router-dom";
import { FileText } from "lucide-react";
import { Card } from "@/components/ui/card";
import { ScrollArea } from "@/components/ui/scroll-area";
import { NoResultsState, DEFAULT_SEARCH_SUGGESTIONS } from "./NoResultsState";
import { cn } from "@/lib/utils";
import type { DocsSearchResult } from "@/api/types";

interface DocsSearchResultsProps {
  /** Array of search results from the API */
  results: DocsSearchResult[];
  /** Whether a search is currently in progress */
  isLoading: boolean;
  /** Error from the search request, if any */
  error?: (Error & { code?: string }) | null;
  /** The current search query */
  query: string;
  /** Callback to close the search panel after navigation */
  onClose: () => void;
  /** Suggested queries to show when no results found */
  suggestedQueries?: readonly string[];
  /** Callback for retry when error occurs */
  onRetry?: () => void;
  /** Callback when a suggested query is clicked - triggers search with that query */
  onSuggestionClick?: (query: string) => void;
  /** Additional CSS classes */
  className?: string;
}

const getRelevanceBadge = (score: number) => {
  if (score <= 0.2) {
    return { label: "High relevance", className: "bg-primary/10 text-primary" };
  }
  if (score <= 0.4) {
    return { label: "Medium relevance", className: "bg-muted text-foreground" };
  }
  return { label: "Low relevance", className: "bg-muted/60 text-muted-foreground" };
};

/**
 * DocsSearchResults - Displays search results in a scrollable panel
 *
 * Features:
 * - Shows loading skeleton during search
 * - Displays results with title, heading, snippet, and relevance indicator
 * - Click to navigate to document section
 * - Keyboard accessible (Tab, Enter, Space)
 * - Graceful error handling with NoResultsState
 *
 * Part of Story 2.4: Search Results Display
 */
export function DocsSearchResults({
  results,
  isLoading,
  error,
  query,
  onClose,
  suggestedQueries = DEFAULT_SEARCH_SUGGESTIONS,
  onRetry,
  onSuggestionClick,
  className,
}: DocsSearchResultsProps) {
  const navigate = useNavigate();
  const [, setSearchParams] = useSearchParams();

  // Handle suggestion click - update URL and trigger search
  const handleSuggestionClick = (suggestion: string) => {
    setSearchParams({ q: suggestion });
    onSuggestionClick?.(suggestion);
  };

  // Handle result click - navigate to document section
  const handleResultClick = (result: DocsSearchResult) => {
    const anchor = result.heading_anchor ? `#${result.heading_anchor}` : "";
    navigate(`/docs/${result.doc_slug}${anchor}`);
    onClose();
  };

  // Handle keyboard navigation
  const handleKeyDown = (e: React.KeyboardEvent, result: DocsSearchResult) => {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      handleResultClick(result);
    }
  };

  // Loading state - show skeleton cards
  if (isLoading) {
    return (
      <div
        className={cn("p-4 space-y-3", className)}
        role="status"
        aria-busy="true"
        aria-label="Loading search results"
      >
        {[...Array(3)].map((_, i) => (
          <Card key={i} className="p-4 animate-pulse">
            <div className="flex items-start gap-3">
              <div className="h-5 w-5 bg-muted rounded flex-shrink-0 mt-0.5" />
              <div className="flex-1 min-w-0">
                <div className="h-5 bg-muted rounded w-3/4 mb-2" />
                <div className="h-4 bg-muted rounded w-1/2 mb-3" />
                <div className="space-y-2">
                  <div className="h-3 bg-muted rounded w-full" />
                  <div className="h-3 bg-muted rounded w-5/6" />
                </div>
              </div>
            </div>
          </Card>
        ))}
      </div>
    );
  }

  // Error state - AI unavailable (503)
  if (error?.code === "AI_UNAVAILABLE" || error?.message?.includes("AI_UNAVAILABLE")) {
    return (
      <NoResultsState
        variant="ai-unavailable"
        onRetry={onRetry}
        className={className}
      />
    );
  }

  // Error state - generic error
  if (error) {
    return (
      <NoResultsState
        variant="error"
        onRetry={onRetry}
        className={className}
      />
    );
  }

  // No results state
  if (results.length === 0 && query) {
    return (
      <NoResultsState
        variant="no-results"
        query={query}
        suggestedQueries={suggestedQueries}
        onSuggestionClick={handleSuggestionClick}
        className={className}
      />
    );
  }

  // Empty query - don't show anything
  if (!query) {
    return null;
  }

  // Results list
  return (
    <ScrollArea className={cn("max-h-[500px]", className)}>
      <div
        role="listbox"
        aria-label={`Search results for ${query}`}
        className="p-2"
      >
        {results.map((result, index) => {
          const relevance = getRelevanceBadge(result.score);
          return (
            <Card
              key={`${result.doc_slug}-${result.heading_anchor || "main"}-${index}`}
              role="option"
              className="p-4 mb-2 cursor-pointer hover:bg-accent/50 transition-colors"
              onClick={() => handleResultClick(result)}
              tabIndex={0}
              onKeyDown={(e) => handleKeyDown(e, result)}
            >
              {/* Result content with icon */}
              <div className="flex items-start gap-3">
                <FileText className="h-5 w-5 text-muted-foreground mt-0.5 flex-shrink-0" />
                <div className="flex-1 min-w-0">
                  {/* Document Title */}
                  <h4 className="font-semibold text-foreground text-sm mb-1">
                    {result.doc_title}
                  </h4>

                  {/* Heading (if available) */}
                  {result.heading && (
                    <p className="text-xs text-muted-foreground mb-2">
                      {result.heading}
                    </p>
                  )}

                  {/* Snippet - truncated with ellipsis */}
                  <p className="text-xs text-muted-foreground line-clamp-2">
                    {result.snippet}
                  </p>

                  {/* Relevance indicator */}
                  <span
                    className={cn(
                      "inline-block mt-2 text-xs px-2 py-0.5 rounded",
                      relevance.className
                    )}
                  >
                    {relevance.label}
                  </span>
                </div>
              </div>
            </Card>
          );
        })}
      </div>
    </ScrollArea>
  );
}
