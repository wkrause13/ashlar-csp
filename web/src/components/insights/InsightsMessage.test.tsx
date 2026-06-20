import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { InsightsMessage, InsightsErrorMessage, InsightsWarningMessage } from './InsightsMessage'
import type { InsightsMessage as InsightsMessageType, InsightsAccount } from '@/api/types'

// Helper to wrap components with router context
const renderWithRouter = (ui: React.ReactElement) => {
  return render(<MemoryRouter>{ui}</MemoryRouter>)
}

describe('InsightsMessage', () => {
  describe('User message variant', () => {
    const userMessage: InsightsMessageType = {
      id: 'msg-1',
      role: 'user',
      content: 'Show me at-risk accounts',
      timestamp: new Date(),
    }

    it('renders user message content', () => {
      renderWithRouter(<InsightsMessage message={userMessage} />)
      expect(screen.getByText('Show me at-risk accounts')).toBeInTheDocument()
    })

    it('has appropriate aria-label', () => {
      renderWithRouter(<InsightsMessage message={userMessage} />)
      expect(screen.getByRole('article', { name: 'Your message' })).toBeInTheDocument()
    })

    it('applies user message styling with violet background', () => {
      renderWithRouter(<InsightsMessage message={userMessage} />)
      // User message should have violet background styling
      const article = screen.getByRole('article', { name: 'Your message' })
      const messageDiv = article.querySelector('.bg-violet-500')
      expect(messageDiv).toBeInTheDocument()
    })
  })

  describe('Assistant message variant', () => {
    const assistantMessage: InsightsMessageType = {
      id: 'msg-2',
      role: 'assistant',
      content: 'Here are the at-risk accounts in your portfolio.',
      timestamp: new Date(),
    }

    it('renders assistant message content', () => {
      renderWithRouter(<InsightsMessage message={assistantMessage} />)
      expect(screen.getByText('Here are the at-risk accounts in your portfolio.')).toBeInTheDocument()
    })

    it('has appropriate aria-label', () => {
      renderWithRouter(<InsightsMessage message={assistantMessage} />)
      expect(screen.getByRole('article', { name: 'Assistant response' })).toBeInTheDocument()
    })

    it('displays bot icon', () => {
      renderWithRouter(<InsightsMessage message={assistantMessage} />)
      const article = screen.getByRole('article', { name: 'Assistant response' })
      expect(article.querySelector('.rounded-lg')).toBeInTheDocument()
    })
  })

  describe('Streaming states', () => {
    it('shows thinking status indicator', () => {
      const streamingMessage: InsightsMessageType = {
        id: 'msg-3',
        role: 'assistant',
        content: '',
        timestamp: new Date(),
        isStreaming: true,
        streamingStatus: 'thinking',
      }
      renderWithRouter(<InsightsMessage message={streamingMessage} />)
      expect(screen.getByText('Thinking...')).toBeInTheDocument()
    })

    it('shows calling_tool status with tool name', () => {
      const streamingMessage: InsightsMessageType = {
        id: 'msg-4',
        role: 'assistant',
        content: '',
        timestamp: new Date(),
        isStreaming: true,
        streamingStatus: 'calling_tool',
        currentTool: 'filter_accounts',
      }
      renderWithRouter(<InsightsMessage message={streamingMessage} />)
      expect(screen.getByText('Calling filter_accounts...')).toBeInTheDocument()
    })

    it('shows searching status for semantic queries', () => {
      const streamingMessage: InsightsMessageType = {
        id: 'msg-4b',
        role: 'assistant',
        content: '',
        timestamp: new Date(),
        isStreaming: true,
        streamingStatus: 'searching',
      }
      renderWithRouter(<InsightsMessage message={streamingMessage} />)
      expect(screen.getByText('Searching interactions...')).toBeInTheDocument()
    })

    it('shows tool_complete status with account count summary', () => {
      const streamingMessage: InsightsMessageType = {
        id: 'msg-5',
        role: 'assistant',
        content: '',
        timestamp: new Date(),
        isStreaming: true,
        streamingStatus: 'tool_complete',
        accountCount: 12,
      }
      renderWithRouter(<InsightsMessage message={streamingMessage} />)
      expect(screen.getByText('Found 12 accounts')).toBeInTheDocument()
    })

    it('has aria-live for status announcements', () => {
      const streamingMessage: InsightsMessageType = {
        id: 'msg-6',
        role: 'assistant',
        content: '',
        timestamp: new Date(),
        isStreaming: true,
        streamingStatus: 'thinking',
      }
      renderWithRouter(<InsightsMessage message={streamingMessage} />)
      const statusElement = screen.getByRole('status')
      expect(statusElement).toHaveAttribute('aria-live', 'polite')
    })
  })

  describe('Completed message with accounts data', () => {
    const mockAccounts: InsightsAccount[] = [
      {
        id: 'acc-1',
        name: 'Acme Corp',
        arr: 150000,
        health_status: 'at_risk',
        renewal_date: '2026-02-15',
      },
      {
        id: 'acc-2',
        name: 'TechStart Inc',
        arr: 75000,
        health_status: 'healthy',
        renewal_date: '2026-06-30',
      },
    ]

    it('renders AccountResultsTable with account count when accounts data is present', () => {
      const messageWithAccounts: InsightsMessageType = {
        id: 'msg-7',
        role: 'assistant',
        content: 'Here are your at-risk accounts.',
        timestamp: new Date(),
        isStreaming: false,
        accounts: mockAccounts,
        accountCount: 2,
      }
      renderWithRouter(<InsightsMessage message={messageWithAccounts} />)

      // AccountResultsTable shows "Found X accounts" in its header
      expect(screen.getByText('Found 2 accounts')).toBeInTheDocument()
      // Account names should be visible in the table
      expect(screen.getByText('Acme Corp')).toBeInTheDocument()
      expect(screen.getByText('TechStart Inc')).toBeInTheDocument()
    })

    it('uses singular form for 1 account', () => {
      const messageWithOneAccount: InsightsMessageType = {
        id: 'msg-8',
        role: 'assistant',
        content: 'Found the following account.',
        timestamp: new Date(),
        isStreaming: false,
        accounts: [mockAccounts[0]],
        accountCount: 1,
      }
      renderWithRouter(<InsightsMessage message={messageWithOneAccount} />)
      expect(screen.getByText('Found 1 account')).toBeInTheDocument()
    })

    it('does not render AccountResultsTable when accounts array is empty', () => {
      const messageWithEmptyAccounts: InsightsMessageType = {
        id: 'msg-9',
        role: 'assistant',
        content: 'No accounts match your criteria.',
        timestamp: new Date(),
        isStreaming: false,
        accounts: [],
        accountCount: 0,
      }
      renderWithRouter(<InsightsMessage message={messageWithEmptyAccounts} />)

      // AccountResultsTable should not render when accounts is empty
      expect(screen.queryByText(/Found \d+ account/)).not.toBeInTheDocument()
    })

    it('does not render AccountResultsTable when accounts is undefined', () => {
      const messageWithoutAccounts: InsightsMessageType = {
        id: 'msg-10',
        role: 'assistant',
        content: 'Here is some general information.',
        timestamp: new Date(),
        isStreaming: false,
      }
      renderWithRouter(<InsightsMessage message={messageWithoutAccounts} />)

      // Verify the table doesn't appear
      expect(screen.queryByText(/Found \d+ account/)).not.toBeInTheDocument()
    })
  })

  describe('Empty state rendering (AC#1, AC#2, AC#3)', () => {
    const onFocusInput = vi.fn()
    const onSuggestionSelect = vi.fn()

    beforeEach(() => {
      vi.clearAllMocks()
    })

    it('renders InsightsEmptyResult when accounts array is empty and not streaming', () => {
      const emptyResultMessage: InsightsMessageType = {
        id: 'msg-empty-1',
        role: 'assistant',
        content: 'No accounts found matching: health_status=at_risk, arr_min=$500,000',
        timestamp: new Date(),
        isStreaming: false,
        accounts: [],
        accountCount: 0,
      }
      renderWithRouter(
        <InsightsMessage
          message={emptyResultMessage}
          onFocusInput={onFocusInput}
          onSuggestionSelect={onSuggestionSelect}
        />
      )

      // Should show the empty result component with its "No accounts found" message
      expect(screen.getByText(/no accounts found matching your criteria/i)).toBeInTheDocument()
      // Should show the AI explanation (appears in both message content and empty result explanation)
      expect(screen.getAllByText(/health_status=at_risk/).length).toBeGreaterThan(0)
      // Should show the "Try a different query" button (unique to InsightsEmptyResult)
      expect(screen.getByRole('button', { name: /try a different query/i })).toBeInTheDocument()
    })

    it('does not render InsightsEmptyResult while streaming', () => {
      const streamingEmptyMessage: InsightsMessageType = {
        id: 'msg-empty-2',
        role: 'assistant',
        content: '',
        timestamp: new Date(),
        isStreaming: true,
        streamingStatus: 'thinking',
        accounts: [],
        accountCount: 0,
      }
      renderWithRouter(
        <InsightsMessage
          message={streamingEmptyMessage}
          onFocusInput={onFocusInput}
          onSuggestionSelect={onSuggestionSelect}
        />
      )

      // Should show streaming status, not empty result
      expect(screen.getByText('Thinking...')).toBeInTheDocument()
      expect(screen.queryByText(/no accounts found matching your criteria/i)).not.toBeInTheDocument()
    })

    it('calls onFocusInput when "Try a different query" is clicked', () => {
      const emptyResultMessage: InsightsMessageType = {
        id: 'msg-empty-3',
        role: 'assistant',
        content: 'No accounts matched your criteria.',
        timestamp: new Date(),
        isStreaming: false,
        accounts: [],
        accountCount: 0,
      }
      renderWithRouter(
        <InsightsMessage
          message={emptyResultMessage}
          onFocusInput={onFocusInput}
          onSuggestionSelect={onSuggestionSelect}
        />
      )

      fireEvent.click(screen.getByRole('button', { name: /try a different query/i }))
      expect(onFocusInput).toHaveBeenCalledTimes(1)
    })

    it('calls onSuggestionSelect when a suggestion chip is clicked', () => {
      const emptyResultMessage: InsightsMessageType = {
        id: 'msg-empty-4',
        role: 'assistant',
        content: 'No accounts matched.',
        timestamp: new Date(),
        isStreaming: false,
        accounts: [],
        accountCount: 0,
      }
      renderWithRouter(
        <InsightsMessage
          message={emptyResultMessage}
          onFocusInput={onFocusInput}
          onSuggestionSelect={onSuggestionSelect}
        />
      )

      fireEvent.click(screen.getByRole('button', { name: /at-risk accounts/i }))
      expect(onSuggestionSelect).toHaveBeenCalledWith('Show me accounts that are at risk')
    })

    it('does not render InsightsEmptyResult when accounts is undefined (general text response)', () => {
      const generalMessage: InsightsMessageType = {
        id: 'msg-general',
        role: 'assistant',
        content: 'Your portfolio has 150 accounts.',
        timestamp: new Date(),
        isStreaming: false,
        // No accounts property - general informational response
      }
      renderWithRouter(
        <InsightsMessage
          message={generalMessage}
          onFocusInput={onFocusInput}
          onSuggestionSelect={onSuggestionSelect}
        />
      )

      // Should show the content, not empty result
      expect(screen.getByText('Your portfolio has 150 accounts.')).toBeInTheDocument()
      expect(screen.queryByText(/no accounts found matching your criteria/i)).not.toBeInTheDocument()
    })
  })
})

describe('InsightsErrorMessage', () => {
  describe('Basic error rendering', () => {
    it('renders error message', () => {
      render(<InsightsErrorMessage error="Something went wrong" />)
      expect(screen.getByText('Something went wrong')).toBeInTheDocument()
    })

    it('has error aria-label', () => {
      render(<InsightsErrorMessage error="Something went wrong" />)
      expect(screen.getByRole('article', { name: 'Error message' })).toBeInTheDocument()
    })
  })

  describe('Error codes and user-friendly messages (Story 4.3 AC#1, AC#2)', () => {
    it('displays NETWORK_ERROR with network-specific suggestion', () => {
      render(<InsightsErrorMessage error="Connection lost" errorCode="NETWORK_ERROR" />)
      expect(screen.getByText('Connection lost')).toBeInTheDocument()
      expect(screen.getByText(/check your internet connection/i)).toBeInTheDocument()
      expect(screen.getByText('Error: NETWORK_ERROR')).toBeInTheDocument()
    })

    it('displays AI_ERROR with AI-specific suggestion', () => {
      render(<InsightsErrorMessage error="AI unavailable" errorCode="AI_ERROR" />)
      expect(screen.getByText('AI unavailable')).toBeInTheDocument()
      expect(screen.getByText(/ai service may be experiencing issues/i)).toBeInTheDocument()
    })

    it('displays TIMEOUT with timeout-specific suggestion', () => {
      render(<InsightsErrorMessage error="Request timed out" errorCode="TIMEOUT" />)
      expect(screen.getByText('Request timed out')).toBeInTheDocument()
      expect(screen.getByText(/try a simpler or more specific query/i)).toBeInTheDocument()
    })

    it('displays TOOL_ERROR with tool-specific suggestion', () => {
      render(<InsightsErrorMessage error="Failed to retrieve data" errorCode="TOOL_ERROR" />)
      expect(screen.getByText('Failed to retrieve data')).toBeInTheDocument()
      expect(screen.getByText(/try a different query or check back later/i)).toBeInTheDocument()
    })

    it('displays generic suggestion when no error code provided', () => {
      render(<InsightsErrorMessage error="Unknown error occurred" />)
      expect(screen.getByText('Unknown error occurred')).toBeInTheDocument()
      expect(screen.getByText(/try again or rephrase your question/i)).toBeInTheDocument()
    })
  })

  describe('Retry functionality (Story 4.3 AC#4)', () => {
    it('shows retry button when failedQuery and onRetry are provided', () => {
      const handleRetry = vi.fn()
      render(
        <InsightsErrorMessage
          error="Something went wrong"
          failedQuery="Show me at-risk accounts"
          onRetry={handleRetry}
        />
      )
      expect(screen.getByRole('button', { name: /retry query/i })).toBeInTheDocument()
    })

    it('calls onRetry with the failed query when retry button is clicked', () => {
      const handleRetry = vi.fn()
      const failedQuery = "Show me at-risk accounts"
      render(
        <InsightsErrorMessage
          error="Something went wrong"
          failedQuery={failedQuery}
          onRetry={handleRetry}
        />
      )
      fireEvent.click(screen.getByRole('button', { name: /retry query/i }))
      expect(handleRetry).toHaveBeenCalledTimes(1)
      expect(handleRetry).toHaveBeenCalledWith(failedQuery)
    })

    it('does not show retry button when failedQuery is not provided', () => {
      const handleRetry = vi.fn()
      render(<InsightsErrorMessage error="Something went wrong" onRetry={handleRetry} />)
      expect(screen.queryByRole('button', { name: /retry query/i })).not.toBeInTheDocument()
    })

    it('does not show retry button when onRetry is not provided', () => {
      render(<InsightsErrorMessage error="Something went wrong" failedQuery="test query" />)
      expect(screen.queryByRole('button', { name: /retry query/i })).not.toBeInTheDocument()
    })
  })
})

describe('InsightsWarningMessage (Story 4.3 NFR6 - Partial Results)', () => {
  it('renders warning message', () => {
    render(<InsightsWarningMessage warning="Showing partial results. filter_accounts tool encountered an issue." />)
    expect(screen.getByText(/showing partial results/i)).toBeInTheDocument()
  })

  it('has role="alert" for accessibility', () => {
    render(<InsightsWarningMessage warning="Some data unavailable" />)
    expect(screen.getByRole('alert')).toBeInTheDocument()
  })

  it('displays full warning text', () => {
    const warningText = "Showing partial results. search_portfolio_interactions tool encountered an issue."
    render(<InsightsWarningMessage warning={warningText} />)
    expect(screen.getByText(warningText)).toBeInTheDocument()
  })
})
