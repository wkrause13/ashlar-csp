import { useQuery } from "@tanstack/react-query";
import { useState, useEffect, useCallback, useRef, type KeyboardEvent } from "react";
import { api } from "@/api";
import type { DocsNavArticle, DocsNavResponse } from "@/api/types";
import { cn } from "@/lib/utils";
import { Loader2, ChevronDown, ChevronRight, BookOpen, Settings, Rocket } from "lucide-react";
import { ScrollArea } from "@/components/ui/scroll-area";

interface DocsSidebarNavProps {
  currentSlug?: string;
  onNavigate?: (slug: string) => void;
  className?: string;
}

// Storage key for persisting expanded categories
const STORAGE_KEY = "docs-nav-expanded-categories";

// Category configuration with icons and display names
const CATEGORIES = [
  { key: "onboarding" as const, label: "Getting Started", icon: Rocket },
  { key: "features" as const, label: "Features", icon: BookOpen },
  { key: "admin" as const, label: "Administration", icon: Settings },
] as const;

type CategoryKey = (typeof CATEGORIES)[number]["key"];

/**
 * Load expanded categories from localStorage
 */
function loadExpandedCategories(): Set<CategoryKey> {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    if (stored) {
      const parsed = JSON.parse(stored);
      return new Set(parsed as CategoryKey[]);
    }
  } catch {
    // Ignore parse errors, return default
  }
  // Default: all categories expanded
  return new Set(CATEGORIES.map(c => c.key));
}

/**
 * Save expanded categories to localStorage
 */
function saveExpandedCategories(expanded: Set<CategoryKey>): void {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify([...expanded]));
  } catch {
    // Ignore storage errors
  }
}

/**
 * DocsSidebarNav - Navigation sidebar for documentation
 *
 * Fetches navigation structure from API and displays articles grouped by category.
 * Supports highlighting current article, collapsible categories with persistence,
 * and full keyboard navigation.
 */
export function DocsSidebarNav({
  currentSlug,
  onNavigate,
  className,
}: DocsSidebarNavProps) {
  const [expandedCategories, setExpandedCategories] = useState<Set<CategoryKey>>(loadExpandedCategories);
  const navRef = useRef<HTMLElement>(null);

  const {
    data: navData,
    isLoading,
    error,
  } = useQuery<DocsNavResponse>({
    queryKey: ["docs-nav"],
    queryFn: () => api.getDocsNav(),
    staleTime: 5 * 60 * 1000, // 5 minutes
  });

  // Persist expanded state whenever it changes
  useEffect(() => {
    saveExpandedCategories(expandedCategories);
  }, [expandedCategories]);

  const toggleCategory = useCallback((key: CategoryKey) => {
    setExpandedCategories(prev => {
      const next = new Set(prev);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }, []);

  const handleClick = useCallback((slug: string) => {
    if (onNavigate) {
      onNavigate(slug);
    }
  }, [onNavigate]);

  // Keyboard navigation handler for category headers
  const handleCategoryKeyDown = useCallback((e: KeyboardEvent<HTMLButtonElement>, key: CategoryKey) => {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      toggleCategory(key);
    } else if (e.key === "ArrowRight" && !expandedCategories.has(key)) {
      e.preventDefault();
      setExpandedCategories(prev => new Set([...prev, key]));
    } else if (e.key === "ArrowLeft" && expandedCategories.has(key)) {
      e.preventDefault();
      setExpandedCategories(prev => {
        const next = new Set(prev);
        next.delete(key);
        return next;
      });
    }
  }, [expandedCategories, toggleCategory]);

  // Keyboard navigation handler for article links
  const handleArticleKeyDown = useCallback((e: KeyboardEvent<HTMLButtonElement>, slug: string) => {
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      handleClick(slug);
    }
  }, [handleClick]);

  if (isLoading) {
    return (
      <div className={cn("flex items-center justify-center py-8", className)}>
        <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
      </div>
    );
  }

  if (error) {
    return (
      <div className={cn("text-sm text-muted-foreground py-4", className)} role="alert">
        Unable to load navigation
      </div>
    );
  }

  if (!navData) {
    return null;
  }

  return (
    <ScrollArea className={cn("h-[calc(100vh-14rem)]", className)}>
      <nav
        ref={navRef}
        className="space-y-4 pr-2"
        aria-label="Documentation navigation"
      >
        {CATEGORIES.map(({ key, label, icon: Icon }) => {
          const articles = navData[key] || [];
          const isExpanded = expandedCategories.has(key);
          const categoryId = `docs-nav-${key}`;
          const contentId = `docs-nav-${key}-content`;

          if (articles.length === 0) {
            return null;
          }

          return (
            <div key={key} role="group" aria-labelledby={categoryId}>
              <button
                id={categoryId}
                type="button"
                onClick={() => toggleCategory(key)}
                onKeyDown={(e) => handleCategoryKeyDown(e, key)}
                className={cn(
                  "w-full flex items-center justify-between px-2 py-1.5 rounded-md",
                  "text-xs font-semibold tracking-wider text-muted-foreground uppercase",
                  "hover:bg-muted/50 transition-colors",
                  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-violet-500 focus-visible:ring-offset-2"
                )}
                aria-expanded={isExpanded}
                aria-controls={contentId}
              >
                <span className="flex items-center gap-2">
                  <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                  {label}
                </span>
                {isExpanded ? (
                  <ChevronDown className="h-3.5 w-3.5 transition-transform" aria-hidden="true" />
                ) : (
                  <ChevronRight className="h-3.5 w-3.5 transition-transform" aria-hidden="true" />
                )}
              </button>

              {isExpanded && (
                <ul
                  id={contentId}
                  className="mt-1 space-y-0.5 ml-2"
                  role="list"
                >
                  {articles.map((article: DocsNavArticle) => (
                    <li key={article.slug}>
                      <button
                        type="button"
                        onClick={() => handleClick(article.slug)}
                        onKeyDown={(e) => handleArticleKeyDown(e, article.slug)}
                        className={cn(
                          "w-full text-left px-2 py-1.5 text-sm rounded-md transition-colors",
                          "flex items-center gap-2 group",
                          "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-violet-500 focus-visible:ring-offset-2",
                          currentSlug === article.slug
                            ? "bg-violet-500/10 text-violet-700 dark:text-violet-400 font-medium"
                            : "text-muted-foreground hover:bg-muted hover:text-foreground"
                        )}
                        aria-current={currentSlug === article.slug ? "page" : undefined}
                      >
                        <ChevronRight
                          className={cn(
                            "h-3 w-3 flex-shrink-0 transition-transform",
                            currentSlug === article.slug
                              ? "text-violet-500"
                              : "text-muted-foreground/50 group-hover:text-muted-foreground"
                          )}
                          aria-hidden="true"
                        />
                        <span>{article.title}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          );
        })}
      </nav>
    </ScrollArea>
  );
}
