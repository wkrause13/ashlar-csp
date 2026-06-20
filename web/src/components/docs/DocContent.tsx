import { useQuery } from "@tanstack/react-query";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import rehypeHighlight from "rehype-highlight";
import rehypeRaw from "rehype-raw";
import rehypeSlug from "rehype-slug";
import { Link } from "react-router-dom";
import { BookOpen, Loader2, AlertCircle } from "lucide-react";
import { Card, CardContent } from "@/components/ui/card";
import { cn } from "@/lib/utils";
import { type DocDetail } from "@/api/types";
import type { Components } from "react-markdown";
import { DocTOC } from "./DocTOC";

interface DocContentProps {
  slug?: string;
  className?: string;
}

/**
 * Custom markdown components for DocContent
 * Handles internal/external link routing per AC 6 & 7
 */
const markdownComponents: Components = {
  a: ({ href, children, ...props }) => {
    // Filter out react-markdown internal props that shouldn't be rendered
    const { node, ...restProps } = props as { node?: unknown; [key: string]: unknown };

    // Anchor links (same-page navigation) - keep as-is
    if (href?.startsWith("#")) {
      return <a href={href} {...restProps}>{children}</a>;
    }
    // Special protocols (mailto:, tel:, sms:) - keep as-is without target blank
    if (href?.startsWith("mailto:") || href?.startsWith("tel:") || href?.startsWith("sms:")) {
      return <a href={href} {...restProps}>{children}</a>;
    }
    // Internal link: no protocol, no domain, just a slug or relative path
    if (href && !href.startsWith("http") && !href.startsWith("//")) {
      // Remove leading slash if present and construct docs path
      const slug = href.startsWith("/") ? href.slice(1) : href;
      return (
        <Link to={`/docs/${slug}`} {...restProps}>
          {children}
        </Link>
      );
    }
    // External link: open in new tab with security attributes
    return (
      <a href={href} target="_blank" rel="noopener noreferrer" {...restProps}>
        {children}
      </a>
    );
  },
};

/**
 * DocContent - Fetches and renders documentation article content
 * 
 * Uses TanStack Query for data fetching and react-markdown for rendering.
 * This component is designed to work without any AI dependencies to ensure
 * documentation remains accessible even if AI features fail (Story 5.4).
 */
export function DocContent({ slug, className }: DocContentProps) {
  const { data, isLoading, error } = useQuery<DocDetail>({
    queryKey: ["docs", slug],
    queryFn: async () => {
      if (!slug) throw new Error("No slug provided");
      const res = await fetch(`/api/docs/${slug}`);
      if (!res.ok) {
        if (res.status === 404) throw new Error("Article not found");
        throw new Error("Failed to load article");
      }
      return res.json();
    },
    enabled: !!slug,
  });

  if (!slug) {
    return (
      <Card className="border-border/50">
        <CardContent className="pt-6">
          <div className="text-center py-12">
            <BookOpen className="h-12 w-12 mx-auto text-muted-foreground/50 mb-4" />
            <h2 className="text-lg font-medium text-foreground mb-2">
              Select a document to view
            </h2>
            <p className="text-sm text-muted-foreground max-w-md mx-auto">
              Choose a topic from the navigation menu to get started with
              Customer360 documentation.
            </p>
          </div>
        </CardContent>
      </Card>
    );
  }

  if (isLoading) {
    return (
      <div className="flex flex-col items-center justify-center py-24 text-muted-foreground">
        <Loader2 className="h-8 w-8 animate-spin mb-4" />
        <p className="text-sm">Loading documentation...</p>
      </div>
    );
  }

  if (error) {
    return (
      <div className="flex flex-col items-center justify-center py-24 text-center">
        <div className="h-12 w-12 rounded-full bg-destructive/10 flex items-center justify-center mb-4">
          <AlertCircle className="h-6 w-6 text-destructive" />
        </div>
        <h2 className="text-lg font-medium text-foreground mb-2">
          Failed to load article
        </h2>
        <p className="text-sm text-muted-foreground max-w-md mx-auto">
          {error instanceof Error ? error.message : "An unexpected error occurred."}
        </p>
      </div>
    );
  }

  if (!data) return null;

  return (
    <div className="flex gap-8">
      {/* Main article content */}
      <article
        className={cn(
          "flex-1 min-w-0",
          "prose prose-slate dark:prose-invert max-w-none",
          "prose-headings:font-display prose-headings:font-bold",
          "prose-h1:text-4xl prose-h2:text-2xl prose-h2:mt-10 prose-h2:mb-4",
          "prose-p:text-muted-foreground prose-p:leading-relaxed",
          "prose-pre:bg-muted/50 prose-pre:border prose-pre:border-border/50",
          "prose-a:text-violet-500 hover:prose-a:text-violet-600 prose-a:no-underline hover:prose-a:underline",
          className
        )}
      >
        <header className="mb-8 pb-8 border-b border-border/50">
          <div className="flex items-center gap-2 text-xs font-medium text-violet-500 uppercase tracking-wider mb-2">
            <span>{data.category}</span>
          </div>
          <h1 className="text-4xl font-display font-bold text-foreground mb-4">
            {data.title}
          </h1>
          {data.description && (
            <p className="text-lg text-muted-foreground leading-relaxed">
              {data.description}
            </p>
          )}
        </header>

        <ReactMarkdown
          remarkPlugins={[remarkGfm]}
          rehypePlugins={[rehypeRaw, rehypeSlug, rehypeHighlight]}
          components={markdownComponents}
        >
          {data.content}
        </ReactMarkdown>
      </article>

      {/* Table of Contents - only shown if there are headings */}
      {data.toc && data.toc.length > 0 && (
        <aside className="hidden lg:block w-48 shrink-0">
          <DocTOC toc={data.toc} />
        </aside>
      )}
    </div>
  );
}
