import { cn } from "@/lib/utils"
import type { InsightsMessage as InsightsMessageType, StreamingStatus, InsightsErrorCode } from "@/api/types"
import { Loader2, Wrench, Check, X, Sparkles, Search, RefreshCw, AlertTriangle, Copy as CopyIcon } from "lucide-react"
import ReactMarkdown from "react-markdown"
import remarkGfm from "remark-gfm"
import { AccountResultsTable } from "./AccountResultsTable"
import { InsightsEmptyResult } from "./InsightsEmptyResult"
import { useState, useCallback } from "react"

interface StreamingStatusIndicatorProps {
  status: StreamingStatus
  tool?: string
  summary?: string
}

/**
 * Displays the current streaming status with appropriate icon and text.
 * Announces status changes to screen readers via aria-live.
 */
function StreamingStatusIndicator({ status, tool, summary }: StreamingStatusIndicatorProps) {
  const getStatusContent = () => {
    switch (status) {
      case "thinking":
        return {
          icon: <Loader2 className="h-4 w-4 animate-spin text-violet-400" />,
          text: "Thinking...",
          className: "text-violet-400",
        }
      case "searching":
        return {
          icon: <Search className="h-4 w-4 text-cyan-400" />,
          text: "Searching interactions...",
          className: "text-cyan-400",
        }
      case "calling_tool":
        return {
          icon: <Wrench className="h-4 w-4 text-blue-400" />,
          text: tool ? `Calling ${tool}...` : "Calling tool...",
          className: "text-blue-400",
        }
      case "tool_complete":
        return {
          icon: <Check className="h-4 w-4 text-emerald-400" />,
          text: summary || "Complete",
          className: "text-emerald-400",
        }
      default:
        return null
    }
  }

  const content = getStatusContent()
  if (!content) return null

  return (
    <div
      className={cn(
        "flex items-center gap-2 text-sm",
        content.className
      )}
      role="status"
      aria-live="polite"
    >
      {content.icon}
      <span>{content.text}</span>
    </div>
  )
}

interface InsightsMessageProps {
  message: InsightsMessageType
  /** Set of account IDs that were shown in previous messages */
  previousAccountIds?: Set<string>
  onFocusInput?: () => void
  onSuggestionSelect?: (query: string) => void
}

/**
 * Renders a single message in the insights conversation.
 * Supports both user and assistant message variants with streaming states.
 */
export function InsightsMessage({ message, previousAccountIds, onFocusInput, onSuggestionSelect }: InsightsMessageProps) {
  const { role, content, isStreaming, streamingStatus, currentTool, accountCount } = message
  const [copiedMessageId, setCopiedMessageId] = useState<string | null>(null)

  // Handle copying response as markdown
  const handleCopyMarkdown = useCallback((messageId: string, content: string) => {
    navigator.clipboard.writeText(content)
    setCopiedMessageId(messageId)
    setTimeout(() => setCopiedMessageId(null), 2000)
  }, [])

  // Determine if we should show the empty result state
  // Empty state: accounts array exists, is empty, message is complete (not streaming)
  const isEmptyResult = !isStreaming && message.accounts !== undefined && message.accounts.length === 0

  // Compute whether to hide accounts widget at render time (not callback time)
  // Hide if current accounts are a subset of previously shown accounts
  const shouldHideAccounts = (() => {
    if (!message.accounts || message.accounts.length === 0) return false
    if (!previousAccountIds || previousAccountIds.size === 0) return false
    return message.accounts.every(a => previousAccountIds.has(a.id))
  })()

  // User message variant - styled to match account AI Chat
  if (role === "user") {
    return (
      <article
        role="article"
        aria-label="Your message"
        className="ai-message flex gap-3 justify-end"
      >
        <div className="rounded-xl px-4 py-3 max-w-[85%] bg-violet-500 text-white">
          <p className="text-sm whitespace-pre-wrap">{content}</p>
        </div>
      </article>
    )
  }

  // Assistant message variant - styled to match account AI Chat
  return (
    <article
      role="article"
      aria-label="Assistant response"
      className="ai-message flex gap-3 justify-start"
    >
      <div className="h-7 w-7 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center shrink-0 mt-0.5">
        <Sparkles className="h-3.5 w-3.5 text-white" />
      </div>
      <div className="rounded-xl px-4 py-3 max-w-[85%] bg-muted/70">
        {/* Streaming status indicator */}
        {isStreaming && streamingStatus && (
          <div className="pb-2 mb-2 border-b border-border/30">
            <StreamingStatusIndicator
              status={streamingStatus}
              tool={currentTool}
              summary={accountCount !== undefined ? `Found ${accountCount} accounts` : undefined}
            />
          </div>
        )}

        {/* Message content - show if available or show placeholder during initial thinking */}
        {content ? (
          <>
            <div className="prose prose-sm max-w-none dark:prose-invert break-words overflow-hidden prose-headings:font-display prose-headings:font-semibold prose-headings:text-sm prose-headings:mt-3 prose-headings:mb-2 prose-p:my-2 prose-ul:my-2 prose-li:my-0.5 prose-strong:text-foreground prose-table:text-xs prose-th:px-2 prose-th:py-1 prose-td:px-2 prose-td:py-1">
              <ReactMarkdown remarkPlugins={[remarkGfm]}>{content}</ReactMarkdown>
            </div>
            {/* Copy markdown button */}
            <button
              onClick={() => handleCopyMarkdown(message.id, content)}
              className="mt-2 flex items-center gap-1.5 text-xs text-muted-foreground hover:text-violet-500 transition-colors"
            >
              {copiedMessageId === message.id ? (
                <Check className="h-3.5 w-3.5" />
              ) : (
                <CopyIcon className="h-3.5 w-3.5" />
              )}
              <span>{copiedMessageId === message.id ? 'Copied!' : 'Copy markdown'}</span>
            </button>
          </>
        ) : isStreaming && streamingStatus === "thinking" ? (
          <div className="h-5" /> // Placeholder for alignment during initial thinking
        ) : null}

        {/* Account count badge for completed messages with results (hidden for follow-up queries) */}
        {!isStreaming && accountCount !== undefined && accountCount > 0 && !shouldHideAccounts && message.accounts && message.accounts.length > 0 && (
          <div className="flex items-center gap-1.5 text-xs text-muted-foreground mt-3 pt-2 border-t border-border/30">
            <Check className="h-3 w-3 text-emerald-400" />
            <span>{accountCount} {accountCount === 1 ? 'account' : 'accounts'} found</span>
          </div>
        )}

        {/* Account results table when accounts data is present (hidden for follow-up queries) */}
        {message.accounts && message.accounts.length > 0 && !shouldHideAccounts && (
          <AccountResultsTable
            accounts={message.accounts}
            totalCount={accountCount}
          />
        )}

        {/* Empty result state when query returned zero accounts */}
        {isEmptyResult && (
          <InsightsEmptyResult
            explanation={content}
            onTryDifferent={onFocusInput}
            onSuggestionSelect={onSuggestionSelect}
          />
        )}
      </div>
    </article>
  )
}

interface InsightsErrorMessageProps {
  error: string
  errorCode?: InsightsErrorCode
  failedQuery?: string
  onRetry?: (query: string) => void
}

/**
 * Get user-friendly error message based on error code.
 */
function getErrorDisplayInfo(code?: InsightsErrorCode, fallbackMessage?: string): { message: string; suggestion: string } {
  switch (code) {
    case 'NETWORK_ERROR':
      return {
        message: fallbackMessage || 'Connection lost. Please check your network.',
        suggestion: 'Check your internet connection and try again.',
      }
    case 'AI_ERROR':
      return {
        message: fallbackMessage || 'AI assistant is temporarily unavailable.',
        suggestion: 'The AI service may be experiencing issues. Try again in a moment.',
      }
    case 'TOOL_ERROR':
      return {
        message: fallbackMessage || 'Failed to retrieve data.',
        suggestion: 'Try a different query or check back later.',
      }
    case 'TIMEOUT':
      return {
        message: fallbackMessage || 'Request timed out.',
        suggestion: 'Try a simpler or more specific query.',
      }
    default:
      return {
        message: fallbackMessage || 'An unexpected error occurred.',
        suggestion: 'Try again or rephrase your question.',
      }
  }
}

/**
 * Displays an error message with retry action (Story 4.3 - Error Handling).
 * Shows user-friendly error messages based on error codes and allows retry
 * of the failed query without losing conversation context.
 */
export function InsightsErrorMessage({ error, errorCode, failedQuery, onRetry }: InsightsErrorMessageProps) {
  const { message, suggestion } = getErrorDisplayInfo(errorCode, error)

  const handleRetry = () => {
    if (onRetry && failedQuery) {
      onRetry(failedQuery)
    }
  }

  return (
    <article
      role="article"
      aria-label="Error message"
      className="flex justify-start"
    >
      <div className={cn(
        "max-w-[80%] rounded-lg p-4",
        "bg-red-500/5 border border-red-500/20"
      )}>
        <div className="flex items-start gap-3">
          <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-red-500/20 ring-1 ring-red-500/30">
            <X className="h-3.5 w-3.5 text-red-400" />
          </div>
          <div className="flex-1 space-y-2">
            <p className="text-sm text-red-400">{message}</p>
            {suggestion && (
              <p className="text-xs text-red-400/60">{suggestion}</p>
            )}
            {errorCode && (
              <p className="text-xs text-red-400/40">Error: {errorCode}</p>
            )}
            {failedQuery && onRetry && (
              <button
                type="button"
                onClick={handleRetry}
                className="flex items-center gap-1.5 text-xs text-red-400 hover:text-red-300 transition-colors mt-2"
              >
                <RefreshCw className="h-3 w-3" />
                Retry query
              </button>
            )}
          </div>
        </div>
      </div>
    </article>
  )
}

/**
 * Displays a warning message for partial results (NFR6).
 * Shown when some data sources were unavailable but results were still returned.
 */
interface InsightsWarningMessageProps {
  warning: string
}

export function InsightsWarningMessage({ warning }: InsightsWarningMessageProps) {
  return (
    <div
      role="alert"
      className="flex items-start gap-2 rounded-lg bg-amber-500/5 border border-amber-500/20 p-3 mt-2"
    >
      <AlertTriangle className="h-4 w-4 text-amber-400 shrink-0 mt-0.5" />
      <p className="text-xs text-amber-400">{warning}</p>
    </div>
  )
}
