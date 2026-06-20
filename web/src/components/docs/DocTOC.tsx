import { useState, useEffect, useCallback } from "react";
import { cn } from "@/lib/utils";
import type { DocTocEntry } from "@/api/types";

interface DocTOCProps {
  toc: DocTocEntry[];
  className?: string;
}

/**
 * Custom hook for scroll spy functionality using Intersection Observer.
 * Tracks which heading is currently in view and returns its anchor.
 */
function useActiveHeading(anchors: string[]): string {
  const [activeId, setActiveId] = useState<string>("");

  useEffect(() => {
    if (anchors.length === 0) return;

    // Map to track visibility state of each heading
    const visibilityMap = new Map<string, boolean>();

    const observer = new IntersectionObserver(
      (entries) => {
        entries.forEach((entry) => {
          visibilityMap.set(entry.target.id, entry.isIntersecting);
        });

        // Find the first visible heading (topmost in document order)
        for (const anchor of anchors) {
          if (visibilityMap.get(anchor)) {
            setActiveId(anchor);
            return;
          }
        }
      },
      {
        // Trigger when heading is near top of viewport
        rootMargin: "-80px 0px -66%",
        threshold: 0,
      }
    );

    // Observe all heading elements
    anchors.forEach((anchor) => {
      const element = document.getElementById(anchor);
      if (element) {
        observer.observe(element);
      }
    });

    return () => observer.disconnect();
  }, [anchors]);

  return activeId;
}

/**
 * DocTOC - Table of Contents component for documentation articles
 *
 * Displays H2 and H3 headings from the article with scroll spy highlighting.
 * Clicking a heading scrolls smoothly to that section and updates the URL hash.
 *
 * Features:
 * - Hierarchical display with H3 indented under H2
 * - Scroll spy to highlight current section
 * - Smooth scrolling to anchors
 * - Sticky positioning on desktop
 * - Hidden on mobile (visible on lg+)
 * - Keyboard navigation support
 */
export function DocTOC({ toc, className }: DocTOCProps) {
  // Extract anchors for scroll spy
  const anchors = toc.map((item) => item.anchor);
  const activeId = useActiveHeading(anchors);

  /**
   * Handle click on TOC item - scroll to section and update URL hash
   */
  const handleClick = useCallback((anchor: string) => {
    const element = document.getElementById(anchor);
    if (element) {
      // Scroll smoothly to the heading with offset for fixed header
      element.scrollIntoView({ behavior: "smooth", block: "start" });

      // Update URL hash without triggering scroll (already scrolling)
      window.history.replaceState(null, "", `#${anchor}`);
    }
  }, []);

  /**
   * Handle keyboard navigation
   */
  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent, anchor: string) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        handleClick(anchor);
      }
    },
    [handleClick]
  );

  // Don't render if no headings
  if (toc.length === 0) {
    return null;
  }

  return (
    <nav
      className={cn(
        // Sticky positioning for desktop
        "sticky top-20 self-start",
        // Max height with scroll for long TOCs
        "max-h-[calc(100vh-6rem)] overflow-y-auto",
        // Hidden on mobile, visible on large screens
        "hidden lg:block",
        // Base styling
        "text-sm",
        className
      )}
      aria-label="Table of contents"
    >
      <div className="font-medium text-foreground mb-3">On this page</div>
      <ul className="space-y-1" role="list">
        {toc.map((item) => {
          const isActive = activeId === item.anchor;
          const isH3 = item.level === 3;

          return (
            <li key={item.anchor}>
              <button
                type="button"
                onClick={() => handleClick(item.anchor)}
                onKeyDown={(e) => handleKeyDown(e, item.anchor)}
                className={cn(
                  // Base styles
                  "w-full text-left py-1 px-2 rounded-sm transition-colors",
                  "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-violet-500 focus-visible:ring-offset-2",
                  // H3 indentation
                  isH3 && "ml-3 pl-2 border-l border-muted",
                  // Active state with violet theme
                  isActive
                    ? "bg-violet-500/10 text-violet-700 dark:text-violet-400 font-medium border-l-2 border-violet-500"
                    : "text-muted-foreground hover:text-foreground hover:bg-muted/50"
                )}
                aria-current={isActive ? "location" : undefined}
              >
                <span className="line-clamp-2">{item.text}</span>
              </button>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
