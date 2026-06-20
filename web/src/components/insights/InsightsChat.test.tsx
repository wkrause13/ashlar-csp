import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, fireEvent, waitFor, act } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { InsightsChat } from './InsightsChat'

// Mock the streamInsights function
vi.mock('@/api/client', () => ({
  streamInsights: vi.fn(),
}))

import { streamInsights, StreamInsightsCallbacks } from '@/api/client'

const mockStreamInsights = vi.mocked(streamInsights)

// Mock scrollIntoView which is not implemented in JSDOM
Element.prototype.scrollIntoView = vi.fn()

// Helper to wrap components with router context
const renderWithRouter = (ui: React.ReactElement) => {
  return render(<MemoryRouter>{ui}</MemoryRouter>)
}

// Storage key for session persistence (matches component)
const STORAGE_KEY = 'customer360-insights-messages'

describe('InsightsChat', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    // Default mock: returns abort function, does nothing
    mockStreamInsights.mockReturnValue(() => {})
    // Clear sessionStorage before each test
    sessionStorage.clear()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    sessionStorage.clear()
  })

  describe('Initial render and welcome state', () => {
    it('renders welcome state when no messages exist', () => {
      renderWithRouter(<InsightsChat portfolioCount={147} />)

      expect(screen.getByText('How can I help with your portfolio?')).toBeInTheDocument()
      expect(screen.getByText(/I can analyze your 147 accounts/)).toBeInTheDocument()
    })

    it('renders suggestion chips in welcome state', () => {
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      expect(screen.getByRole('button', { name: /at-risk accounts/i })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: /accounts renewing this month/i })).toBeInTheDocument()
    })

    it('passes portfolioCount to welcome component', () => {
      renderWithRouter(<InsightsChat portfolioCount={1234} />)

      expect(screen.getByText(/I can analyze your 1,234 accounts/)).toBeInTheDocument()
    })
  })

  describe('Input field', () => {
    it('renders input field with placeholder', () => {
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      expect(screen.getByPlaceholderText('Ask about your portfolio...')).toBeInTheDocument()
    })

    it('shows Enter hint when input is empty', () => {
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // When input is empty, show "Enter" hint instead of button
      // There are two Enter texts - one in the button area hint and one in keyboard hints
      const enterTexts = screen.getAllByText('Enter')
      expect(enterTexts.length).toBeGreaterThanOrEqual(1)
      expect(screen.queryByRole('button', { name: /send message/i })).not.toBeInTheDocument()
    })

    it('shows submit button when input has text', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test')

      expect(screen.getByRole('button', { name: /send message/i })).toBeInTheDocument()
    })

    it('submit button is enabled when input has text', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Show me accounts')

      const submitButton = screen.getByRole('button', { name: /send message/i })
      expect(submitButton).not.toBeDisabled()
    })

    it('has aria-label for accessibility', () => {
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      expect(screen.getByLabelText('Message input')).toBeInTheDocument()
    })
  })

  describe('Submission behavior (AC #4, #5)', () => {
    it('submits query on Enter key press', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Show me at-risk accounts')
      await user.keyboard('{Enter}')

      expect(mockStreamInsights).toHaveBeenCalledTimes(1)
      expect(mockStreamInsights).toHaveBeenCalledWith(
        { message: 'Show me at-risk accounts', history: [] },
        expect.any(Object)
      )
    })

    it('does not submit on Shift+Enter (allows multi-line)', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Line 1')
      await user.keyboard('{Shift>}{Enter}{/Shift}')

      expect(mockStreamInsights).not.toHaveBeenCalled()
    })

    it('submits query on button click', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Show me accounts')

      const submitButton = screen.getByRole('button', { name: /send message/i })
      await user.click(submitButton)

      expect(mockStreamInsights).toHaveBeenCalledTimes(1)
    })

    it('clears input after submission', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...') as HTMLTextAreaElement
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      expect(input.value).toBe('')
    })

    it('does not submit empty query', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.click(input)
      await user.keyboard('{Enter}')

      expect(mockStreamInsights).not.toHaveBeenCalled()
    })

    it('does not submit whitespace-only query', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, '   ')
      await user.keyboard('{Enter}')

      expect(mockStreamInsights).not.toHaveBeenCalled()
    })
  })

  describe('Suggestion chip interaction (AC #2)', () => {
    it('submits query when suggestion chip is clicked', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const chip = screen.getByRole('button', { name: /at-risk accounts/i })
      await user.click(chip)

      expect(mockStreamInsights).toHaveBeenCalledTimes(1)
      expect(mockStreamInsights).toHaveBeenCalledWith(
        { message: 'Show me accounts that are at risk', history: [] },
        expect.any(Object)
      )
    })
  })

  describe('Streaming state', () => {
    it('disables input during streaming', async () => {
      const user = userEvent.setup()
      // Mock that doesn't complete - simulates ongoing stream
      mockStreamInsights.mockReturnValue(() => {})

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      // Input should be disabled during streaming
      expect(input).toBeDisabled()
    })

    it('shows cancel button during streaming', async () => {
      const user = userEvent.setup()
      mockStreamInsights.mockReturnValue(() => {})

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      expect(screen.getByRole('button', { name: /cancel/i })).toBeInTheDocument()
    })

    it('calls abort when cancel button is clicked', async () => {
      const user = userEvent.setup()
      const mockAbort = vi.fn()
      mockStreamInsights.mockReturnValue(mockAbort)

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      const cancelButton = screen.getByRole('button', { name: /cancel/i })
      await user.click(cancelButton)

      expect(mockAbort).toHaveBeenCalledTimes(1)
    })

    it('cancels streaming on Escape key', async () => {
      const user = userEvent.setup()
      const mockAbort = vi.fn()
      mockStreamInsights.mockReturnValue(mockAbort)

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      // Escape key must be triggered on the textarea element
      fireEvent.keyDown(input, { key: 'Escape' })

      expect(mockAbort).toHaveBeenCalledTimes(1)
    })
  })

  describe('Message display', () => {
    it('displays user message after submission', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Show me at-risk accounts')
      await user.keyboard('{Enter}')

      expect(screen.getByText('Show me at-risk accounts')).toBeInTheDocument()
    })

    it('hides welcome state after first message', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test')
      await user.keyboard('{Enter}')

      expect(screen.queryByText('How can I help with your portfolio?')).not.toBeInTheDocument()
    })
  })

  describe('Streaming callbacks', () => {
    it('updates message with status events', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test')
      await user.keyboard('{Enter}')

      // Simulate thinking status - wrap in act to avoid warnings
      await act(async () => {
        capturedCallbacks.onStatus({ type: 'status', status: 'thinking' })
      })

      await waitFor(() => {
        expect(screen.getByText('Thinking...')).toBeInTheDocument()
      })
    })

    it('updates message with response content', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test')
      await user.keyboard('{Enter}')

      // Simulate response content - wrap in act to avoid warnings
      await act(async () => {
        capturedCallbacks.onResponse('Here are your accounts')
      })

      await waitFor(() => {
        expect(screen.getByText('Here are your accounts')).toBeInTheDocument()
      })
    })

    it('calls onAccountsReceived when accounts arrive', async () => {
      const user = userEvent.setup()
      const onAccountsReceived = vi.fn()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(
        <InsightsChat portfolioCount={100} onAccountsReceived={onAccountsReceived} />
      )

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test')
      await user.keyboard('{Enter}')

      const mockAccounts = [{ id: '1', name: 'Acme Corp' }]
      await act(async () => {
        capturedCallbacks.onAccounts(mockAccounts)
      })

      expect(onAccountsReceived).toHaveBeenCalledWith(mockAccounts)
    })

    it('re-enables input after stream completes', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test')
      await user.keyboard('{Enter}')

      expect(input).toBeDisabled()

      // Simulate completion - wrap in act to avoid warnings
      await act(async () => {
        capturedCallbacks.onComplete()
      })

      await waitFor(() => {
        expect(input).not.toBeDisabled()
      })
    })
  })

  describe('Error handling', () => {
    it('displays error message on stream error', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test')
      await user.keyboard('{Enter}')

      await act(async () => {
        capturedCallbacks.onError('Something went wrong')
      })

      await waitFor(() => {
        expect(screen.getByText('Something went wrong')).toBeInTheDocument()
      })
    })

    it('shows retry button on error with failed query (Story 4.3 AC#4)', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: StreamInsightsCallbacks

      mockStreamInsights.mockImplementation((_req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      await act(async () => {
        capturedCallbacks!.onError('Something went wrong', 'AI_ERROR')
      })

      await waitFor(() => {
        // New error component shows "Retry query" button when failedQuery is set
        expect(screen.getByRole('button', { name: /retry query/i })).toBeInTheDocument()
      })
    })
  })

  describe('Partial results warning (Story 4.3 NFR6)', () => {
    it('displays warning message when response includes warning', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      // Simulate response with warning
      await act(async () => {
        capturedCallbacks.onResponse('Here are partial results', 'Showing partial results. filter_accounts tool encountered an issue.')
        capturedCallbacks.onComplete()
      })

      await waitFor(() => {
        expect(screen.getByRole('alert')).toBeInTheDocument()
        expect(screen.getByText(/showing partial results/i)).toBeInTheDocument()
      })
    })

    it('does not display warning when response has no warning', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      // Simulate response without warning
      await act(async () => {
        capturedCallbacks.onResponse('Here are your results')
        capturedCallbacks.onComplete()
      })

      await waitFor(() => {
        expect(screen.getByText('Here are your results')).toBeInTheDocument()
      })

      // Warning alert should not appear
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })

    it('clears warning when starting new query', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'First query')
      await user.keyboard('{Enter}')

      // First response with warning
      await act(async () => {
        capturedCallbacks.onResponse('Partial results', 'Tool had issues')
        capturedCallbacks.onComplete()
      })

      await waitFor(() => {
        expect(screen.getByRole('alert')).toBeInTheDocument()
      })

      // Start new query - warning should clear
      await user.type(input, 'Second query')
      await user.keyboard('{Enter}')

      // Warning should be cleared immediately on new query
      expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    })
  })

  describe('Accessibility', () => {
    it('has role="log" on message container', () => {
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      expect(screen.getByRole('log')).toBeInTheDocument()
    })

    it('has aria-live="polite" on message container', () => {
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const log = screen.getByRole('log')
      expect(log).toHaveAttribute('aria-live', 'polite')
    })

    it('has aria-label on message container', () => {
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      expect(screen.getByLabelText('Insights conversation')).toBeInTheDocument()
    })

    it('shows keyboard hint text', () => {
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // The keyboard hints contain "Press Enter to send"
      expect(screen.getByText(/Press/)).toBeInTheDocument()
      expect(screen.getByText(/to send/)).toBeInTheDocument()
    })

    it('shows Esc hint during streaming', async () => {
      const user = userEvent.setup()
      mockStreamInsights.mockReturnValue(() => {})

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test')
      await user.keyboard('{Enter}')

      expect(screen.getByText('Esc')).toBeInTheDocument()
      expect(screen.getByText(/to cancel/)).toBeInTheDocument()
    })
  })

  describe('Prevents duplicate submissions', () => {
    it('does not submit while already streaming', async () => {
      const user = userEvent.setup()
      mockStreamInsights.mockReturnValue(() => {})

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'First query')
      await user.keyboard('{Enter}')

      // Try to click suggestion while streaming
      const chip = screen.queryByRole('button', { name: /at-risk accounts/i })
      // Chips should be gone since welcome state is hidden
      expect(chip).not.toBeInTheDocument()

      // streamInsights should only have been called once
      expect(mockStreamInsights).toHaveBeenCalledTimes(1)
    })
  })

  describe('Conversation history (AC #1, #2, #3, #4)', () => {
    it('passes empty history on first message', async () => {
      const user = userEvent.setup()
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Show me at-risk accounts')
      await user.keyboard('{Enter}')

      expect(mockStreamInsights).toHaveBeenCalledWith(
        { message: 'Show me at-risk accounts', history: [] },
        expect.any(Object)
      )
    })

    it('passes previous messages as history on follow-up', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // First message
      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Show me at-risk accounts')
      await user.keyboard('{Enter}')

      // Complete first message
      await act(async () => {
        capturedCallbacks.onResponse('Here are your at-risk accounts')
        capturedCallbacks.onComplete()
      })

      // Clear the call history
      mockStreamInsights.mockClear()

      // Second message (follow-up)
      await user.type(input, 'Which are renewing soon?')
      await user.keyboard('{Enter}')

      // Verify history includes the previous exchange
      expect(mockStreamInsights).toHaveBeenCalledWith(
        {
          message: 'Which are renewing soon?',
          history: [
            { role: 'user', content: 'Show me at-risk accounts' },
            { role: 'assistant', content: 'Here are your at-risk accounts' },
          ],
        },
        expect.any(Object)
      )
    })
  })

  describe('Session persistence (AC #5, #6)', () => {
    it('saves messages to sessionStorage after completion', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      // Complete the stream
      await act(async () => {
        capturedCallbacks.onResponse('Test response')
        capturedCallbacks.onComplete()
      })

      // Wait for effect to run
      await waitFor(() => {
        const saved = sessionStorage.getItem(STORAGE_KEY)
        expect(saved).not.toBeNull()
        const parsed = JSON.parse(saved!)
        expect(parsed).toHaveLength(2) // user + assistant
        expect(parsed[0].role).toBe('user')
        expect(parsed[0].content).toBe('Test query')
        expect(parsed[1].role).toBe('assistant')
        expect(parsed[1].content).toBe('Test response')
      })
    })

    it('loads messages from sessionStorage on mount', async () => {
      // Pre-populate sessionStorage with previous conversation
      const savedMessages = [
        {
          id: 'msg-1',
          role: 'user',
          content: 'Previous question',
          timestamp: new Date().toISOString(),
        },
        {
          id: 'msg-2',
          role: 'assistant',
          content: 'Previous answer',
          timestamp: new Date().toISOString(),
        },
      ]
      sessionStorage.setItem(STORAGE_KEY, JSON.stringify(savedMessages))

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // Verify messages are restored
      await waitFor(() => {
        expect(screen.getByText('Previous question')).toBeInTheDocument()
        expect(screen.getByText('Previous answer')).toBeInTheDocument()
      })

      // Welcome state should not be shown
      expect(screen.queryByText('How can I help with your portfolio?')).not.toBeInTheDocument()
    })

    it('starts fresh with no sessionStorage (new session)', () => {
      // Ensure sessionStorage is empty (simulates new browser session)
      expect(sessionStorage.getItem(STORAGE_KEY)).toBeNull()

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // Should show welcome state
      expect(screen.getByText('How can I help with your portfolio?')).toBeInTheDocument()
    })

    it('clears corrupted sessionStorage data gracefully', () => {
      // Simulate corrupted data
      sessionStorage.setItem(STORAGE_KEY, 'not valid json{{{')

      // Should not throw
      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // Should show welcome state (corrupted data cleared)
      expect(screen.getByText('How can I help with your portfolio?')).toBeInTheDocument()
      // Storage should be cleared
      expect(sessionStorage.getItem(STORAGE_KEY)).toBeNull()
    })

    it('does not save streaming messages to sessionStorage', async () => {
      const user = userEvent.setup()

      // Mock that never completes
      mockStreamInsights.mockReturnValue(() => {})

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Test query')
      await user.keyboard('{Enter}')

      // Wait a bit for effects
      await waitFor(() => {
        const saved = sessionStorage.getItem(STORAGE_KEY)
        // Only user message should be saved, not the streaming assistant message
        if (saved) {
          const parsed = JSON.parse(saved)
          expect(parsed.every((m: any) => !m.isStreaming)).toBe(true)
        }
      })
    })
  })

  describe('Empty state interactions (AC#4, AC#5, AC#6)', () => {
    it('focuses input when "Try a different query" is clicked in empty result state', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // Submit a query
      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Show me at-risk accounts over $1M')
      await user.keyboard('{Enter}')

      // Simulate empty result
      await act(async () => {
        capturedCallbacks.onAccounts([]) // Empty accounts array
        capturedCallbacks.onResponse('No accounts found matching: health_status=at_risk, arr_min=$1,000,000')
        capturedCallbacks.onComplete()
      })

      // Wait for empty result UI to appear
      await waitFor(() => {
        expect(screen.getByRole('button', { name: /try a different query/i })).toBeInTheDocument()
      })

      // Click "Try a different query"
      const tryDifferentButton = screen.getByRole('button', { name: /try a different query/i })
      await user.click(tryDifferentButton)

      // Input should now be focused
      expect(input).toHaveFocus()
    })

    it('submits suggestion when clicked in empty result state', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // Submit a query
      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Find unicorns')
      await user.keyboard('{Enter}')

      // Simulate empty result
      await act(async () => {
        capturedCallbacks.onAccounts([]) // Empty accounts array
        capturedCallbacks.onResponse('No accounts found')
        capturedCallbacks.onComplete()
      })

      // Clear the mock to check next call
      mockStreamInsights.mockClear()

      // Wait for empty result UI to appear and click a suggestion
      await waitFor(() => {
        expect(screen.getAllByRole('button', { name: /at-risk accounts/i })[0]).toBeInTheDocument()
      })

      // Click the suggestion in the empty result area
      const suggestionButtons = screen.getAllByRole('button', { name: /at-risk accounts/i })
      await user.click(suggestionButtons[suggestionButtons.length - 1]) // Click the one in empty result

      // Should submit the suggestion query
      await waitFor(() => {
        expect(mockStreamInsights).toHaveBeenCalledWith(
          expect.objectContaining({ message: 'Show me accounts that are at risk' }),
          expect.any(Object)
        )
      })
    })

    it('shows suggestion chips in empty result state', async () => {
      const user = userEvent.setup()
      let capturedCallbacks: any

      mockStreamInsights.mockImplementation((req, callbacks) => {
        capturedCallbacks = callbacks
        return () => {}
      })

      renderWithRouter(<InsightsChat portfolioCount={100} />)

      // Submit a query
      const input = screen.getByPlaceholderText('Ask about your portfolio...')
      await user.type(input, 'Bad query')
      await user.keyboard('{Enter}')

      // Simulate empty result
      await act(async () => {
        capturedCallbacks.onAccounts([])
        capturedCallbacks.onResponse('No accounts matched.')
        capturedCallbacks.onComplete()
      })

      // Verify suggestion chips are visible in empty result
      await waitFor(() => {
        // Should have suggestion chips visible
        expect(screen.getAllByRole('button', { name: /at-risk accounts/i }).length).toBeGreaterThan(0)
        expect(screen.getAllByRole('button', { name: /accounts renewing this month/i }).length).toBeGreaterThan(0)
      })
    })
  })
})
