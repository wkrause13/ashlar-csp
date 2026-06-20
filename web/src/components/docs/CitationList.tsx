import { Link } from "react-router-dom";
import { ExternalLink, FileText } from "lucide-react";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import type { DocCitation } from "@/api/types";

interface CitationListProps {
  citations: DocCitation[];
  highlightedIndex?: number;
  onCitationHover?: (index: number | null) => void;
  className?: string;
}

/**
 * CitationList - Displays source citations for AI answers
 *
 * Features:
 * - Numbered citation badges [1], [2], etc.
 * - "View source" link that navigates to /docs/{doc_slug}#{heading_anchor}
 * - Hover state highlights citation in list
 * - Matches existing design system (violet accents, Card/Badge components)
 */
export function CitationList({
  citations,
  highlightedIndex,
  onCitationHover,
  className,
}: CitationListProps) {
  if (!citations || citations.length === 0) {
    return null;
  }

  return (
    <div className={cn("mt-4 pt-4 border-t border-border/30", className)}>
      <div className="flex items-center gap-1.5 mb-3">
        <FileText className="h-3.5 w-3.5 text-muted-foreground" />
        <p className="text-xs font-medium text-muted-foreground">
          Sources ({citations.length})
        </p>
      </div>

      <div className="space-y-2">
        {citations.map((citation, idx) => {
          const isHighlighted = highlightedIndex === idx;
          const href = citation.heading_anchor
            ? `/docs/${citation.doc_slug}#${citation.heading_anchor}`
            : `/docs/${citation.doc_slug}`;

          return (
            <Link
              key={`${citation.doc_slug}-${citation.heading_anchor}-${idx}`}
              to={href}
              onMouseEnter={() => onCitationHover?.(idx)}
              onMouseLeave={() => onCitationHover?.(null)}
              className={cn(
                "block w-full text-left p-2.5 rounded-lg",
                "bg-background/50 hover:bg-background",
                "border border-border/30 hover:border-violet-500/30",
                "transition-all duration-150 group",
                isHighlighted && "border-violet-500/50 bg-violet-500/5"
              )}
            >
              <div className="flex items-start gap-2.5">
                {/* Citation number badge */}
                <Badge
                  variant="outline"
                  className={cn(
                    "shrink-0 px-1.5 py-0 text-xs font-medium",
                    "bg-violet-500/10 text-violet-600 dark:text-violet-400",
                    "border-violet-500/20",
                    isHighlighted && "bg-violet-500/20 border-violet-500/40"
                  )}
                >
                  [{idx + 1}]
                </Badge>

                {/* Citation content */}
                <div className="min-w-0 flex-1">
                  <p
                    className={cn(
                      "text-sm font-medium text-foreground truncate",
                      "group-hover:text-violet-600 dark:group-hover:text-violet-400",
                      "transition-colors"
                    )}
                  >
                    {citation.doc_title}
                  </p>
                  {citation.heading && (
                    <p className="text-xs text-muted-foreground truncate mt-0.5">
                      {citation.heading}
                    </p>
                  )}
                  <div className="flex items-center gap-1 text-xs text-muted-foreground mt-1">
                    <span className="group-hover:text-violet-500 transition-colors">
                      View source
                    </span>
                    <ExternalLink
                      className={cn(
                        "h-3.5 w-3.5",
                        "text-muted-foreground group-hover:text-violet-500",
                        "transition-colors"
                      )}
                    />
                  </div>
                </div>
              </div>
            </Link>
          );
        })}
      </div>
    </div>
  );
}
