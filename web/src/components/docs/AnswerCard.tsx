import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";
import type { DocCitation } from "@/api/types";
import { Card, CardContent } from "@/components/ui/card";

interface AnswerCardProps {
  content: string;
  isLoading?: boolean;
  citations?: DocCitation[];
  highlightedCitationIndex?: number;
  onCitationHover?: (index: number | null) => void;
  className?: string;
}

/**
 * AnswerCard - Displays AI-generated answers with markdown rendering
 *
 * Features:
 * - Markdown rendering for headings, lists, code blocks
 * - Typing indicator when loading
 * - Citation number highlighting in answer text
 * - Styled to match existing design system (violet accent, prose classes)
 */
export function AnswerCard({
  content,
  isLoading,
  highlightedCitationIndex,
  onCitationHover,
  className,
}: AnswerCardProps) {
  // Show typing indicator when loading with no content
  if (isLoading && !content) {
    return (
      <Card className={cn("border-border/60 rounded-xl", className)}>
        <CardContent className="p-4 pt-4">
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            <Loader2 className="h-4 w-4 animate-spin text-violet-500" />
            <span>Thinking...</span>
          </div>
        </CardContent>
      </Card>
    );
  }

  // Process content to add hover handlers to citation references [1], [2], etc.
  const processedContent = content;

  return (
    <Card className={cn("border-border/60 rounded-xl overflow-hidden", className)}>
      <CardContent className="p-4 pt-4 overflow-hidden">
        {/* Show loading indicator above content if still streaming */}
        {isLoading && content && (
          <div className="flex items-center gap-2 pb-2 mb-2 border-b border-border/30 text-xs text-muted-foreground">
            <Loader2 className="h-3 w-3 animate-spin text-violet-500" />
            <span>Generating response...</span>
          </div>
        )}

        {/* Markdown content with prose styling */}
        <div
          className={cn(
            "prose prose-sm max-w-none dark:prose-invert break-words overflow-hidden",
            "prose-headings:font-display prose-headings:font-semibold prose-headings:text-sm",
            "prose-headings:mt-3 prose-headings:mb-2",
            "prose-p:my-2 prose-p:text-muted-foreground prose-p:leading-relaxed",
            "prose-ul:my-2 prose-li:my-0.5",
            "prose-strong:text-foreground prose-strong:font-semibold",
            "prose-code:text-violet-600 dark:prose-code:text-violet-400",
            "prose-code:bg-muted/50 prose-code:px-1 prose-code:py-0.5 prose-code:rounded prose-code:text-xs",
            "prose-pre:bg-muted/50 prose-pre:border prose-pre:border-border/50 prose-pre:rounded-lg",
            "prose-a:text-violet-500 hover:prose-a:text-violet-600 prose-a:no-underline hover:prose-a:underline"
          )}
        >
          <ReactMarkdown
            remarkPlugins={[remarkGfm]}
            components={{
              // Custom rendering for citation references [1], [2], etc.
              p: ({ children, ...props }) => {
                // Process children to highlight citation references
                const processChildren = (child: React.ReactNode): React.ReactNode => {
                  if (typeof child === "string") {
                    // Match citation patterns like [1], [2], etc.
                    const parts = child.split(/(\[\d+\])/g);
                    return parts.map((part, index) => {
                      const match = part.match(/\[(\d+)\]/);
                      if (match) {
                        const citationNum = parseInt(match[1], 10);
                        const isHighlighted =
                          highlightedCitationIndex !== undefined &&
                          highlightedCitationIndex === citationNum - 1;
                        return (
                          <span
                            key={index}
                            className={cn(
                              "inline-flex items-center justify-center",
                              "px-1.5 py-0.5 mx-0.5 rounded text-xs font-medium",
                              "bg-violet-500/10 text-violet-600 dark:text-violet-400",
                              "cursor-pointer transition-all",
                              isHighlighted && "bg-violet-500/20 ring-1 ring-violet-500/50"
                            )}
                            onMouseEnter={() => onCitationHover?.(citationNum - 1)}
                            onMouseLeave={() => onCitationHover?.(null)}
                          >
                            {part}
                          </span>
                        );
                      }
                      return part;
                    });
                  }
                  return child;
                };

                return (
                  <p {...props}>
                    {Array.isArray(children)
                      ? children.map((child, i) => (
                          <span key={i}>{processChildren(child)}</span>
                        ))
                      : processChildren(children)}
                  </p>
                );
              },
            }}
          >
            {processedContent}
          </ReactMarkdown>
        </div>
      </CardContent>
    </Card>
  );
}
