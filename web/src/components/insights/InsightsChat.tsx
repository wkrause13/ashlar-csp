import { useState, useRef, useEffect, useCallback } from 'react'
import { Button } from '@/components/ui/button'
import { Trash2, Maximize2, Minimize2, Sparkles } from 'lucide-react'
import type { InsightsMessage as InsightsMessageType, InsightsAccount, InsightsStatusEvent, StreamingStatus, InsightsConversationMessage, InsightsErrorCode } from '@/api/types'
import { streamInsights } from '@/api/client'
import { InsightsWelcome } from './InsightsWelcome'
import { InsightsMessage, InsightsErrorMessage, InsightsWarningMessage } from './InsightsMessage'
import { ChatInput, type ChatInputHandle } from '@/components/chat/ChatInput'
import { generateMessageId } from '@/utils/chat'

interface InsightsChatProps {
  portfolioCount: number
  onAccountsReceived?: (accounts: InsightsAccount[]) => void
  isFullScreen?: boolean
  onToggleFullScreen?: () => void
  viewId?: string
  days?: number
  start?: string
  end?: string
}

// Parse account count from summary string like "Found 12 accounts"
const parseAccountCount = (summary: string): number | undefined => {
  const match = summary.match(/(\d+)\s*account/i)
  return match ? parseInt(match[1], 10) : undefined
}

// Storage key for session persistence
const STORAGE_KEY = 'customer360-insights-messages'

// Maximum messages to store (to stay within sessionStorage limits)
const MAX_STORED_MESSAGES = 50

// Build history array from messages for API request
const buildHistory = (messages: InsightsMessageType[]): InsightsConversationMessage[] =>
  messages
    .filter((m) => !m.isStreaming)
    .slice(-MAX_STORED_MESSAGES)
    .map((m) => ({
      role: m.role as 'user' | 'assistant',
      content: m.content,
    }))

export function InsightsChat({
  portfolioCount,
  onAccountsReceived,
  isFullScreen,
  onToggleFullScreen,
  viewId,
  days,
  start,
  end,
}: InsightsChatProps) {
  // Conversation state
  const [messages, setMessages] = useState<InsightsMessageType[]>([])
  const [inputValue, setInputValue] = useState('')
  const [isStreaming, setIsStreaming] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [errorCode, setErrorCode] = useState<InsightsErrorCode | undefined>(undefined)
  const [failedQuery, setFailedQuery] = useState<string | null>(null)
  const [warning, setWarning] = useState<string | null>(null)
  const [contextId, setContextId] = useState<string | undefined>(undefined)

  // Refs
  const messagesEndRef = useRef<HTMLDivElement>(null)
  const messagesContainerRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<ChatInputHandle>(null)
  const abortStreamRef = useRef<(() => void) | null>(null)
  const [userScrolledUp, setUserScrolledUp] = useState(false)

  // Load messages from sessionStorage on mount
  useEffect(() => {
    const saved = sessionStorage.getItem(STORAGE_KEY)
    if (saved) {
      try {
        const parsed = JSON.parse(saved) as InsightsMessageType[]
        // Restore timestamp as Date objects
        const restored = parsed.map((m) => ({
          ...m,
          timestamp: new Date(m.timestamp),
        }))
        setMessages(restored)
      } catch {
        // Clear corrupted storage
        sessionStorage.removeItem(STORAGE_KEY)
      }
    }
  }, [])

  // Save messages to sessionStorage when completed messages change
  useEffect(() => {
    const completedMessages = messages.filter((m) => !m.isStreaming)
    if (completedMessages.length > 0) {
      // Limit stored messages to prevent sessionStorage overflow
      const toStore = completedMessages.slice(-MAX_STORED_MESSAGES)
      sessionStorage.setItem(STORAGE_KEY, JSON.stringify(toStore))
    }
  }, [messages])

  // Auto-scroll on new messages (unless user scrolled up)
  useEffect(() => {
    if (messagesEndRef.current && !userScrolledUp) {
      messagesEndRef.current.scrollIntoView({ behavior: 'smooth' })
    }
  }, [messages, userScrolledUp])

  // Detect user scroll to preserve position
  const handleScroll = useCallback(() => {
    const container = messagesContainerRef.current
    if (!container) return

    const { scrollTop, scrollHeight, clientHeight } = container
    const isAtBottom = scrollHeight - scrollTop - clientHeight < 50
    setUserScrolledUp(!isAtBottom)
  }, [])

  // Reset scroll tracking when new message is added
  useEffect(() => {
    setUserScrolledUp(false)
  }, [messages.length])

  // Start a streaming query
  const startStream = useCallback((query: string) => {
    if (!query.trim() || isStreaming) return

    // Clear any previous error/warning state
    setError(null)
    setErrorCode(undefined)
    setFailedQuery(null)
    setWarning(null)

    // Build history from current messages before adding new ones
    const history = buildHistory(messages)

    // Add user message
    const userMessage: InsightsMessageType = {
      id: generateMessageId(),
      role: 'user',
      content: query,
      timestamp: new Date(),
    }

    // Create assistant message placeholder
    const assistantMessageId = generateMessageId()
    const assistantMessage: InsightsMessageType = {
      id: assistantMessageId,
      role: 'assistant',
      content: '',
      timestamp: new Date(),
      isStreaming: true,
      streamingStatus: 'thinking',
    }

    setMessages((prev) => [...prev, userMessage, assistantMessage])
    setInputValue('')
    setIsStreaming(true)

    // Track accumulated response and accounts
    let accumulatedContent = ''
    let receivedAccounts: InsightsAccount[] = []

    // Start streaming with message and conversation history
    const abort = streamInsights(
      { message: query, history, context_id: contextId, view_id: viewId, days, start, end },
      {
        onStatus: (statusEvent: InsightsStatusEvent) => {
          setMessages((prev) =>
            prev.map((msg) =>
              msg.id === assistantMessageId
                ? {
                    ...msg,
                    streamingStatus: statusEvent.status as StreamingStatus,
                    currentTool: statusEvent.tool,
                    accountCount:
                      statusEvent.status === 'tool_complete' && statusEvent.summary
                        ? parseAccountCount(statusEvent.summary)
                        : msg.accountCount,
                  }
                : msg
            )
          )
        },
        onAccounts: (accounts: InsightsAccount[]) => {
          receivedAccounts = accounts
          setMessages((prev) =>
            prev.map((msg) =>
              msg.id === assistantMessageId
                ? {
                    ...msg,
                    accounts,
                    accountCount: accounts.length,
                  }
                : msg
            )
          )
          // Notify parent component of accounts
          onAccountsReceived?.(accounts)
        },
        onResponse: (content: string, responseWarning?: string) => {
          accumulatedContent += content
          setMessages((prev) =>
            prev.map((msg) =>
              msg.id === assistantMessageId
                ? { ...msg, content: accumulatedContent }
                : msg
            )
          )
          // Store warning for partial results display (NFR6)
          if (responseWarning) {
            setWarning(responseWarning)
          }
        },
        onError: (errorMessage: string, code?: string) => {
          setError(errorMessage)
          setErrorCode(code as InsightsErrorCode)
          setFailedQuery(query) // Store for retry (Story 4.3 AC#4)

          // Preserve conversation history but remove the streaming placeholder
          // The user message is kept so context is maintained (AC#3)
          setMessages((prev) => prev.filter((msg) => msg.id !== assistantMessageId))
          setIsStreaming(false)
        },
        onSession: (newContextId: string) => {
          setContextId(newContextId)
        },
        onComplete: () => {
          setMessages((prev) =>
            prev.map((msg) =>
              msg.id === assistantMessageId
                ? {
                    ...msg,
                    isStreaming: false,
                    streamingStatus: undefined,
                    accounts: receivedAccounts.length > 0 ? receivedAccounts : msg.accounts,
                    accountCount:
                      receivedAccounts.length > 0 ? receivedAccounts.length : msg.accountCount,
                  }
                : msg
            )
          )
          setIsStreaming(false)
        },
      }
    )

    abortStreamRef.current = abort
  }, [isStreaming, messages, onAccountsReceived, contextId, viewId, days, start, end])

  // Handle submit from input
  const handleSubmit = useCallback(() => {
    startStream(inputValue.trim())
  }, [inputValue, startStream])

  // Cancel streaming
  const handleCancel = useCallback(() => {
    if (abortStreamRef.current) {
      abortStreamRef.current()
      abortStreamRef.current = null
    }
    setIsStreaming(false)
    // Mark any streaming message as complete
    setMessages((prev) =>
      prev.map((msg) =>
        msg.isStreaming ? { ...msg, isStreaming: false, streamingStatus: undefined } : msg
      )
    )
  }, [])

  // Handle suggestion chip click - submit immediately
  const handleSuggestionSelect = useCallback(
    (query: string) => {
      startStream(query)
    },
    [startStream]
  )

  // Focus the input field (used by empty result "Try a different query" button)
  const handleFocusInput = useCallback(() => {
    inputRef.current?.focus()
  }, [])

  // Retry the failed query (Story 4.3 AC#4)
  const handleRetry = useCallback((query: string) => {
    // Clear error state
    setError(null)
    setErrorCode(undefined)

    // Resubmit the query
    startStream(query)
  }, [startStream])

  // Clear chat history
  const handleClearChat = useCallback(() => {
    // Cancel any in-progress stream
    if (abortStreamRef.current) {
      abortStreamRef.current()
      abortStreamRef.current = null
    }
    // Reset all state
    setMessages([])
    setError(null)
    setErrorCode(undefined)
    setFailedQuery(null)
    setWarning(null)
    setIsStreaming(false)
    setContextId(undefined)
    // Clear sessionStorage
    sessionStorage.removeItem(STORAGE_KEY)
  }, [])

  return (
    <div className="flex flex-col h-full">
      {/* Header - styled to match account AI Chat */}
      <div className="flex items-center justify-between px-5 py-4 border-b border-border/50 shrink-0">
        <div className="flex items-center gap-3">
          <div className="ai-assistant-icon h-9 w-9 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center">
            <Sparkles className="h-4.5 w-4.5 text-white" />
          </div>
          <div>
            <h3 className="font-display font-semibold text-sm">AI Insights</h3>
            <p className="text-xs text-muted-foreground flex items-center gap-1.5">
              <span className="ai-context-dot h-1.5 w-1.5 rounded-full bg-emerald-500" />
              Portfolio Analysis
            </p>
          </div>
        </div>
        <div className="flex items-center gap-1">
          {messages.length > 0 && (
            <Button
              variant="ghost"
              size="sm"
              onClick={handleClearChat}
              className="text-xs text-muted-foreground hover:text-foreground gap-1.5"
              aria-label="Clear chat history"
            >
              <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
              Clear
            </Button>
          )}
          {onToggleFullScreen && (
            <Button
              variant="ghost"
              size="icon"
              onClick={onToggleFullScreen}
              className="h-8 w-8 text-muted-foreground hover:text-foreground"
              aria-label={isFullScreen ? "Exit fullscreen" : "Enter fullscreen"}
            >
              {isFullScreen ? (
                <Minimize2 className="h-4 w-4" />
              ) : (
                <Maximize2 className="h-4 w-4" />
              )}
            </Button>
          )}
        </div>
      </div>

      {/* Messages area - scrollable */}
      <div
        ref={messagesContainerRef}
        onScroll={handleScroll}
        role="log"
        aria-live="polite"
        aria-label="Insights conversation"
        className="flex-1 overflow-y-auto px-5 py-4 space-y-4 min-h-0"
      >
        {messages.length === 0 ? (
          <InsightsWelcome
            portfolioCount={portfolioCount}
            onSuggestionSelect={handleSuggestionSelect}
          />
        ) : (
          <>
            {messages.map((message, index) => {
              // Compute previous account IDs for this message (all accounts shown before this message)
              const previousAccountIds = new Set<string>()
              for (let i = 0; i < index; i++) {
                const prevMsg = messages[i]
                if (prevMsg.role === 'assistant' && prevMsg.accounts) {
                  prevMsg.accounts.forEach(a => previousAccountIds.add(a.id))
                }
              }

              return (
                <InsightsMessage
                  key={message.id}
                  message={message}
                  previousAccountIds={previousAccountIds}
                  onFocusInput={handleFocusInput}
                  onSuggestionSelect={handleSuggestionSelect}
                />
              )
            })}
            {error && (
              <InsightsErrorMessage
                error={error}
                errorCode={errorCode}
                failedQuery={failedQuery || undefined}
                onRetry={handleRetry}
              />
            )}
            {warning && !isStreaming && (
              <InsightsWarningMessage warning={warning} />
            )}
            <div ref={messagesEndRef} />
          </>
        )}
      </div>

      {/* Input area - styled to match account AI Chat */}
      <div className="px-5 py-4 border-t border-border/50 shrink-0">
        <ChatInput
          ref={inputRef}
          value={inputValue}
          onChange={setInputValue}
          onSubmit={handleSubmit}
          onCancel={handleCancel}
          isLoading={isStreaming}
          placeholder="Ask about your portfolio..."
          showCancelWhenLoading
          showKeyboardHints
        />
      </div>
    </div>
  )
}
