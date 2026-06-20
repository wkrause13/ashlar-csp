import { BookOpen, Menu } from "lucide-react";
import { useState, useCallback, useEffect } from "react";
import { useNavigate, useParams, useSearchParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { api } from "@/api";
import type { DocsSearchResponse } from "@/api/types";
import {
  DocsSidebarNav,
  DocContent,
  DocsSearchBar,
  DocsSearchResults,
  DocsAIChat,
} from "@/components/docs";
import { DocsErrorBoundary } from "@/components/docs/DocsErrorBoundary";

/**
 * DocsPage - Two-column documentation layout with floating AI assistant
 *
 * Layout: [Left Nav (240px)] [Content (1fr)]
 *
 * Responsive behavior:
 * - Desktop (lg+): Two columns visible
 * - Tablet/Mobile (<lg): Single column with mobile nav drawer
 * - AI assistant: Floating button/modal (like account details page)
 */
export function DocsPage() {
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const navigate = useNavigate();
  const params = useParams();
  const rawSlug = params.slug ?? params["*"];
  const slug = rawSlug
    ? rawSlug.replace(/^\/+|\/+$/g, "").split("/").filter(Boolean).pop()
    : undefined;
  const [searchParams, setSearchParams] = useSearchParams();
  const searchQuery = searchParams.get("q") || "";
  const hasSearchQuery = searchQuery.trim().length > 0;

  useEffect(() => {
    const scrollContainer = document.querySelector<HTMLElement>("[data-app-scroll-container]");
    if (scrollContainer) {
      scrollContainer.scrollTop = 0;
      return;
    }
    window.scrollTo(0, 0);
  }, [slug]);

  const {
    data: searchData,
    isLoading: isSearchLoading,
    isFetching: isSearchFetching,
    error: searchError,
    refetch: refetchSearch,
  } = useQuery<DocsSearchResponse, Error & { code?: string }>({
    queryKey: ["docs", "search", searchQuery],
    queryFn: () => api.searchDocs(searchQuery),
    enabled: hasSearchQuery,
  });

  const handleNavigate = (articleSlug: string) => {
    navigate(`/docs/${articleSlug}`);
    setMobileNavOpen(false);
  };

  const handleCloseSearch = useCallback(() => {
    const nextParams = new URLSearchParams(searchParams);
    nextParams.delete("q");
    setSearchParams(nextParams);
  }, [searchParams, setSearchParams]);

  return (
    <div className="min-h-[calc(100vh-8rem)]">
      {/* Search area with error boundary and mobile navigation trigger */}
      <div className="mb-6 flex flex-col md:flex-row gap-4 items-start md:items-center justify-between">
        <div className="w-full max-w-lg">
          <DocsErrorBoundary>
            <div className="space-y-2">
              <DocsSearchBar isLoading={isSearchFetching} />
              {hasSearchQuery && (
                <Card className="border-border/50 shadow-sm">
                  <CardContent className="p-0">
                    <DocsSearchResults
                      results={searchData?.results || []}
                      isLoading={isSearchLoading || isSearchFetching}
                      error={searchError}
                      query={searchQuery}
                      onClose={handleCloseSearch}
                      onRetry={() => refetchSearch()}
                    />
                  </CardContent>
                </Card>
              )}
            </div>
          </DocsErrorBoundary>
        </div>

        <div className="lg:hidden">
          <Button
            variant="outline"
            size="sm"
            onClick={() => setMobileNavOpen(true)}
            className="gap-2"
          >
            <Menu className="h-4 w-4" />
            Navigation
          </Button>
        </div>
      </div>

      {/* Mobile Navigation Sheet */}
      <Sheet open={mobileNavOpen} onOpenChange={setMobileNavOpen}>
        <SheetContent side="left" className="w-72 p-0">
          <SheetHeader className="px-4 pt-5 pb-3 border-b border-border/50">
            <SheetTitle className="flex items-center gap-2">
              <BookOpen className="h-5 w-5 text-violet-500" />
              Documentation
            </SheetTitle>
          </SheetHeader>
          <nav className="px-4 py-4">
            <DocsSidebarNav
              currentSlug={slug}
              onNavigate={handleNavigate}
            />
          </nav>
        </SheetContent>
      </Sheet>

      {/* Two-column grid layout */}
      <div className="grid gap-6 lg:grid-cols-[240px_1fr]">
        {/* Left Column: Navigation sidebar */}
        <aside className="hidden lg:block">
          <nav className="sticky top-6">
            <Card className="border-border/50">
              <CardHeader className="pb-3">
                <CardTitle className="text-sm font-medium flex items-center gap-2">
                  <BookOpen className="h-4 w-4 text-violet-500" />
                  Documentation
                </CardTitle>
              </CardHeader>
              <CardContent className="pt-0">
                <DocsSidebarNav
                  currentSlug={slug}
                  onNavigate={handleNavigate}
                />
              </CardContent>
            </Card>
          </nav>
        </aside>

        {/* Main Column: Documentation content */}
        <main className="min-w-0">
          <DocContent slug={slug} />
        </main>
      </div>

      {/* Floating AI Assistant */}
      <DocsErrorBoundary>
        <DocsAIChat />
      </DocsErrorBoundary>
    </div>
  );
}
