import { AlertCircle, RefreshCw, Search, BookOpen } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/**
 * Default suggested queries for documentation search.
 * These are common topics users search for in the Customer360 documentation.
 */
export const DEFAULT_SEARCH_SUGGESTIONS = [
  "getting started",
  "sentiment analysis",
  "risk scoring",
  "saved views",
  "dashboard",
  "activity timeline",
  "AI chat",
  "field mappings",
] as const;

/**
 * Variant types for NoResultsState component:
 * - no-results: When search returns empty results
 * - ai-unavailable: When AI search service is unavailable (HTTP 503)
 * - error: Generic error state with retry option
 */
export type NoResultsVariant = "no-results" | "ai-unavailable" | "error";

export interface NoResultsStateProps {
  variant: NoResultsVariant;
  query?: string;
  onRetry?: () => void;
  onSuggestionClick?: (query: string) => void;
  suggestedQueries?: readonly string[];
  className?: string;
}

/**
 * NoResultsState - Displays empty/error states for documentation search
 *
 * Variants:
 * - no-results: "No results found for '{query}'" + suggested queries
 * - ai-unavailable: "Search is temporarily unavailable" + browse fallback message
 * - error: Generic error with retry button
 *
 * This component is part of the graceful degradation strategy (Story 5.4)
 * to ensure users can still access documentation when AI features fail.
 */
export function NoResultsState({
  variant,
  query,
  onRetry,
  onSuggestionClick,
  suggestedQueries = DEFAULT_SEARCH_SUGGESTIONS,
  className,
}: NoResultsStateProps) {
  return (
    <div
      className={cn(
        "flex flex-col items-center justify-center py-8 px-4 text-center",
        className
      )}
      role="status"
      aria-live="polite"
    >
      {variant === "no-results" && (
        <>
          <div className="h-12 w-12 rounded-full bg-muted flex items-center justify-center mb-4">
            <Search className="h-6 w-6 text-muted-foreground" />
          </div>
          <h3 className="text-lg font-medium text-foreground mb-2">
            No results found
          </h3>
          <p className="text-sm text-muted-foreground max-w-sm mb-4">
            {query ? (
              <>
                No results found for &quot;{query}&quot;. Try adjusting your
                search terms.
              </>
            ) : (
              "No documentation matched your search criteria."
            )}
          </p>
          {suggestedQueries.length > 0 && (
            <div className="space-y-2">
              <p className="text-xs text-muted-foreground">Try searching for:</p>
              <div className="flex flex-wrap gap-2 justify-center">
                {suggestedQueries.map((suggestion) => (
                  <Button
                    key={suggestion}
                    variant="outline"
                    size="sm"
                    className="text-xs"
                    onClick={() => onSuggestionClick?.(suggestion)}
                  >
                    {suggestion}
                  </Button>
                ))}
              </div>
            </div>
          )}
        </>
      )}

      {variant === "ai-unavailable" && (
        <>
          <div className="h-12 w-12 rounded-full bg-amber-500/10 flex items-center justify-center mb-4">
            <AlertCircle className="h-6 w-6 text-amber-500" />
          </div>
          <h3 className="text-lg font-medium text-foreground mb-2">
            Search is temporarily unavailable
          </h3>
          <p className="text-sm text-muted-foreground max-w-sm mb-4">
            AI-powered search is currently unavailable. You can still browse
            documentation using the sidebar navigation.
          </p>
          <div className="flex items-center gap-2 text-sm text-muted-foreground mb-4">
            <BookOpen className="h-4 w-4" />
            <span>Use the sidebar to explore documentation</span>
          </div>
          {onRetry && (
            <Button
              variant="outline"
              size="sm"
              onClick={onRetry}
              className="gap-2"
            >
              <RefreshCw className="h-4 w-4" />
              Retry Search
            </Button>
          )}
        </>
      )}

      {variant === "error" && (
        <>
          <div className="h-12 w-12 rounded-full bg-destructive/10 flex items-center justify-center mb-4">
            <AlertCircle className="h-6 w-6 text-destructive" />
          </div>
          <h3 className="text-lg font-medium text-foreground mb-2">
            Something went wrong
          </h3>
          <p className="text-sm text-muted-foreground max-w-sm mb-4">
            We couldn&apos;t complete your search. Please try again.
          </p>
          {onRetry && (
            <Button
              variant="outline"
              size="sm"
              onClick={onRetry}
              className="gap-2"
            >
              <RefreshCw className="h-4 w-4" />
              Try Again
            </Button>
          )}
        </>
      )}
    </div>
  );
}
