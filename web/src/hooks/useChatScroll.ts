import { useEffect, useRef, useCallback, useState, type RefObject } from 'react'

interface UseChatScrollOptions {
  /** Pixel threshold from bottom to consider "at bottom" */
  threshold?: number
}

interface UseChatScrollReturn {
  /** Ref to attach to the scrollable container */
  containerRef: RefObject<HTMLDivElement | null>
  /** Ref to attach to the element at the end of messages */
  endRef: RefObject<HTMLDivElement | null>
  /** Whether user has scrolled up from the bottom */
  userScrolledUp: boolean
  /** Handler to attach to container's onScroll */
  handleScroll: () => void
  /** Reset scroll tracking (call when new message is added) */
  resetScrollTracking: () => void
}

/**
 * Manages chat scroll behavior:
 * - Auto-scrolls to bottom on new messages (unless user scrolled up)
 * - Detects when user scrolls away from bottom
 * - Provides reset function for when new messages arrive
 */
export function useChatScroll(
  dependencies: unknown[],
  options: UseChatScrollOptions = {}
): UseChatScrollReturn {
  const { threshold = 50 } = options

  const containerRef = useRef<HTMLDivElement>(null)
  const endRef = useRef<HTMLDivElement>(null)
  const [userScrolledUp, setUserScrolledUp] = useState(false)

  // Auto-scroll on dependency changes (unless user scrolled up)
  useEffect(() => {
    if (endRef.current && !userScrolledUp) {
      endRef.current.scrollIntoView({ behavior: 'smooth' })
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...dependencies, userScrolledUp])

  // Detect user scroll position
  const handleScroll = useCallback(() => {
    const container = containerRef.current
    if (!container) return

    const { scrollTop, scrollHeight, clientHeight } = container
    const isAtBottom = scrollHeight - scrollTop - clientHeight < threshold
    setUserScrolledUp(!isAtBottom)
  }, [threshold])

  // Reset scroll tracking (typically called when messages.length changes)
  const resetScrollTracking = useCallback(() => {
    setUserScrolledUp(false)
  }, [])

  return {
    containerRef,
    endRef,
    userScrolledUp,
    handleScroll,
    resetScrollTracking,
  }
}
