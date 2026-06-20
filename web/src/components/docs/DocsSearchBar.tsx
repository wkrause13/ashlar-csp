import { useState, useEffect, useRef, useCallback } from "react";
import { Search, X, Loader2 } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { useSearchParams } from "react-router-dom";

interface DocsSearchBarProps {
  /** Callback when search query changes (after debounce or submit) */
  onSearch?: (query: string) => void;
  /** Loading state for the search */
  isLoading?: boolean;
  /** Additional CSS classes */
  className?: string;
}

export function DocsSearchBar({ onSearch, isLoading = false, className }: DocsSearchBarProps) {
  const [searchParams, setSearchParams] = useSearchParams();
  const initialQuery = searchParams.get("q") || "";
  const [query, setQuery] = useState(initialQuery);
  const inputRef = useRef<HTMLInputElement>(null);

  // Sync with URL when params change externally
  useEffect(() => {
    setQuery(searchParams.get("q") || "");
  }, [searchParams]);

  // Update URL helper
  const updateURL = useCallback((newQuery: string) => {
    if (newQuery.trim()) {
      setSearchParams({ q: newQuery });
    } else {
      // Remove q param when empty
      const newParams = new URLSearchParams(searchParams);
      newParams.delete("q");
      setSearchParams(newParams);
    }
  }, [searchParams, setSearchParams]);

  // Debounce logic (300ms) - auto-submit on typing pause (AC: 6)
  useEffect(() => {
    const timer = setTimeout(() => {
      if (query.trim()) {
        updateURL(query);
        onSearch?.(query);
      }
    }, 300);
    return () => clearTimeout(timer);
  }, [query, onSearch, updateURL]);

  // Handle form submit (Enter key) (AC: 5)
  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!query.trim()) return;
    updateURL(query);
    onSearch?.(query);
  };

  // Handle clear button
  const handleClear = () => {
    setQuery("");
    updateURL("");
    onSearch?.("");
    inputRef.current?.focus();
  };

  return (
    <form
      onSubmit={handleSubmit}
      className={cn("relative w-full max-w-lg", className)}
      role="search"
    >
      <div className="relative">
        {/* Search Icon (AC: 2) */}
        <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground pointer-events-none" />

        {/* Input Field (AC: 1, 10) */}
        <Input
          ref={inputRef}
          id="docs-search-input"
          type="search"
          placeholder="Search documentation..."
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="pl-9 pr-12"
          aria-label="Search documentation"
        />

        {/* Right side actions container */}
        <div className="absolute right-2 top-1/2 -translate-y-1/2 flex items-center gap-1">
          {/* Loading Spinner (AC: 8) */}
          {isLoading && (
            <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" />
          )}

          {/* Clear Button (AC: 3) - hidden when loading or empty */}
          {!isLoading && query && (
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="h-6 w-6 text-muted-foreground hover:text-foreground"
              onClick={handleClear}
              aria-label="Clear search"
            >
              <X className="h-4 w-4" />
            </Button>
          )}
        </div>
      </div>
    </form>
  );
}
