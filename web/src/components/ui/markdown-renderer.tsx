import ReactMarkdown, { defaultUrlTransform } from "react-markdown"
import remarkGfm from "remark-gfm"
import rehypeHighlight from "rehype-highlight"
import rehypeRaw from "rehype-raw"
import { cn } from "@/lib/utils"

// Allow inline base64 images (used by the architecture editor's paste/drop flow);
// react-markdown's default transform strips `data:` URIs.
const DATA_IMAGE_PATTERN = /^data:image\/(png|jpe?g|gif|webp|svg\+xml|avif);/i
function urlTransform(url: string, key: string, node: { tagName?: string }): string {
  if ((key === "src" || node.tagName === "img") && DATA_IMAGE_PATTERN.test(url)) {
    return url
  }
  return defaultUrlTransform(url)
}

/**
 * Shared markdown rendering component used across all read-only markdown
 * display contexts (modals, tabs, previews, chat messages, inline cells).
 *
 * Centralises prose styling so every rendering site uses the same
 * typographic treatment and rehype/remark plugin set.
 */

type MarkdownVariant = "default" | "compact" | "chat"

interface MarkdownRendererProps {
  children: string | null | undefined
  /** Visual density variant */
  variant?: MarkdownVariant
  /** Allow raw HTML pass-through (for content with embedded markup) */
  allowHtml?: boolean
  className?: string
}

const variantStyles: Record<MarkdownVariant, string> = {
  default: [
    "prose prose-sm max-w-none dark:prose-invert",
    // Headings: use the project's display font
    "prose-headings:font-display prose-headings:font-semibold",
    // Relaxed spacing
    "prose-p:my-2 prose-ul:my-2 prose-ol:my-2 prose-li:my-0.5",
    "prose-headings:mt-4 prose-headings:mb-2",
    // Colors bound to theme tokens (reinforces index.css prose vars)
    "prose-strong:text-foreground",
    // Tables
    "prose-table:text-xs prose-th:px-2 prose-th:py-1 prose-td:px-2 prose-td:py-1",
  ].join(" "),

  compact: [
    "prose prose-sm max-w-none dark:prose-invert",
    "prose-headings:font-display prose-headings:font-semibold prose-headings:text-sm",
    "prose-headings:mt-3 prose-headings:mb-1",
    "prose-p:my-1.5 prose-ul:my-1.5 prose-ol:my-1.5 prose-li:my-0",
    "prose-strong:text-foreground",
    "prose-table:text-xs prose-th:px-2 prose-th:py-1 prose-td:px-2 prose-td:py-1",
  ].join(" "),

  chat: [
    "prose prose-sm max-w-none dark:prose-invert",
    "prose-headings:font-display prose-headings:font-semibold prose-headings:text-sm",
    "prose-headings:mt-3 prose-headings:mb-2",
    "prose-p:my-2 prose-ul:my-2 prose-ol:my-2 prose-li:my-0.5",
    "prose-strong:text-foreground",
    "prose-table:text-xs prose-th:px-2 prose-th:py-1 prose-td:px-2 prose-td:py-1",
  ].join(" "),
}

export function MarkdownRenderer({
  children,
  variant = "default",
  allowHtml = false,
  className,
}: MarkdownRendererProps) {
  const rehypePlugins = allowHtml
    ? [rehypeHighlight, rehypeRaw]
    : [rehypeHighlight]

  return (
    <div className={cn(variantStyles[variant], className)}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={rehypePlugins}
        urlTransform={urlTransform}
      >
        {children}
      </ReactMarkdown>
    </div>
  )
}
