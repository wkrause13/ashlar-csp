import { useState, useCallback, useEffect } from "react";
import { Search, X, Sparkles, Type, Zap } from "lucide-react";
import { cn } from "@/lib/utils";
import type { SortBy, ActivityFilters, SearchMode } from "@/api/types";
import { SEARCH_MODE_LABELS, SEARCH_MODE_DESCRIPTIONS } from "@/api/types";
import { ActivityFilterBar } from "./ActivityFilterBar";
import { ActivitySortSelect } from "./ActivitySortSelect";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";

interface ActivityToolbarProps {
  sortBy: SortBy;
  onSortChange: (value: SortBy) => void;
  onFiltersChange: (filters: Partial<ActivityFilters>) => void;
  filters: ActivityFilters;
  loadedCount: number;
  totalCount: number;
  className?: string;
}

const SEARCH_MODE_ICONS: Record<SearchMode, typeof Zap> = {
  hybrid: Zap,
  exact: Type,
  semantic: Sparkles,
};

export function ActivityToolbar({
  sortBy,
  onSortChange,
  onFiltersChange,
  filters,
  loadedCount,
  totalCount,
  className,
}: ActivityToolbarProps) {
  const [searchInput, setSearchInput] = useState(filters.search ?? "");
  const currentMode = filters.searchMode ?? "hybrid";
  const hasActiveSearch = Boolean(filters.search);

  // Sync local input with filters (for when URL changes externally)
  useEffect(() => {
    setSearchInput(filters.search ?? "");
  }, [filters.search]);

  // Debounced search - apply after user stops typing
  const handleSearchChange = useCallback(
    (value: string) => {
      setSearchInput(value);
    },
    []
  );

  // Apply search on Enter or blur
  const applySearch = useCallback(() => {
    const trimmed = searchInput.trim();
    if (trimmed !== (filters.search ?? "")) {
      onFiltersChange({ search: trimmed || undefined });
    }
  }, [searchInput, filters.search, onFiltersChange]);

  const clearSearch = useCallback(() => {
    setSearchInput("");
    onFiltersChange({ search: undefined, searchMode: undefined });
  }, [onFiltersChange]);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") {
      applySearch();
    } else if (e.key === "Escape") {
      clearSearch();
    }
  };

  const handleSearchModeChange = useCallback(
    (mode: SearchMode) => {
      onFiltersChange({ searchMode: mode });
    },
    [onFiltersChange]
  );

  return (
    <div className={cn("flex flex-col gap-2", className)}>
      {/* Search input with mode toggle */}
      <div className="flex gap-2">
        <div className="relative flex-1">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
          <input
            type="text"
            placeholder="Search activities..."
            value={searchInput}
            onChange={(e) => handleSearchChange(e.target.value)}
            onBlur={applySearch}
            onKeyDown={handleKeyDown}
            className="w-full h-8 pl-8 pr-8 text-sm border rounded-md bg-background focus:outline-none focus:ring-1 focus:ring-ring"
          />
          {searchInput && (
            <button
              onClick={clearSearch}
              className="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
            >
              <X className="h-4 w-4" />
            </button>
          )}
        </div>

        {/* Search mode toggle - visible when search has value */}
        {(hasActiveSearch || searchInput) && (
          <TooltipProvider delayDuration={300}>
            <div className="flex border rounded-md overflow-hidden">
              {(["hybrid", "exact", "semantic"] as SearchMode[]).map((mode) => {
                const Icon = SEARCH_MODE_ICONS[mode];
                const isActive = mode === currentMode;
                return (
                  <Tooltip key={mode}>
                    <TooltipTrigger asChild>
                      <button
                        onClick={() => handleSearchModeChange(mode)}
                        className={cn(
                          "px-2 h-8 flex items-center justify-center transition-colors",
                          isActive
                            ? "bg-primary text-primary-foreground"
                            : "bg-background text-muted-foreground hover:text-foreground hover:bg-muted"
                        )}
                      >
                        <Icon className="h-4 w-4" />
                      </button>
                    </TooltipTrigger>
                    <TooltipContent side="bottom" className="max-w-xs">
                      <p className="font-medium">{SEARCH_MODE_LABELS[mode]}</p>
                      <p className="text-xs text-muted-foreground">
                        {SEARCH_MODE_DESCRIPTIONS[mode]}
                      </p>
                    </TooltipContent>
                  </Tooltip>
                );
              })}
            </div>
          </TooltipProvider>
        )}
      </div>

      {/* Filter and sort row */}
      <div className="flex items-center justify-between gap-2">
        <ActivityFilterBar filters={filters} onFiltersChange={onFiltersChange} />

        <div className="flex items-center gap-2">
          {/* Show "sorted by relevance" indicator when searching */}
          {hasActiveSearch && (
            <span className="text-xs text-muted-foreground bg-muted px-2 py-0.5 rounded">
              Sorted by relevance
            </span>
          )}
          <span className="text-sm text-muted-foreground">
            {loadedCount > 0 && `${loadedCount} of ${totalCount}`}
          </span>

          <ActivitySortSelect value={sortBy} onChange={onSortChange} />
        </div>
      </div>
    </div>
  );
}
