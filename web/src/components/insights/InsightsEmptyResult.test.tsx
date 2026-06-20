import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { InsightsEmptyResult } from './InsightsEmptyResult'

describe('InsightsEmptyResult', () => {
  const defaultProps = {
    onTryDifferent: vi.fn(),
    onSuggestionSelect: vi.fn(),
  }

  beforeEach(() => {
    vi.clearAllMocks()
  })

  describe('Display and accessibility', () => {
    it('renders empty state message', () => {
      render(<InsightsEmptyResult {...defaultProps} />)
      expect(screen.getByText(/no accounts found/i)).toBeInTheDocument()
    })

    it('displays AI explanation when provided', () => {
      render(
        <InsightsEmptyResult
          {...defaultProps}
          explanation="No accounts matched: health_status=at_risk, arr_min=$500,000"
        />
      )
      expect(screen.getByText(/health_status=at_risk/)).toBeInTheDocument()
    })

    it('renders empty state icon (SearchX)', () => {
      render(<InsightsEmptyResult {...defaultProps} />)
      // Check for the icon container with the expected styling
      const iconContainer = screen.getByTestId('empty-state-icon')
      expect(iconContainer).toBeInTheDocument()
    })

    it('has accessible aria-live region for screen readers', () => {
      render(<InsightsEmptyResult {...defaultProps} />)
      const liveRegion = screen.getByRole('status')
      expect(liveRegion).toHaveAttribute('aria-live', 'polite')
    })
  })

  describe('Try different query interaction (AC#5)', () => {
    it('renders "Try a different query" button', () => {
      render(<InsightsEmptyResult {...defaultProps} />)
      expect(screen.getByRole('button', { name: /try a different query/i })).toBeInTheDocument()
    })

    it('calls onTryDifferent when button is clicked', () => {
      const onTryDifferent = vi.fn()
      render(<InsightsEmptyResult {...defaultProps} onTryDifferent={onTryDifferent} />)

      fireEvent.click(screen.getByRole('button', { name: /try a different query/i }))
      expect(onTryDifferent).toHaveBeenCalledTimes(1)
    })
  })

  describe('Suggestion chips (AC#6)', () => {
    it('renders suggestion chips', () => {
      render(<InsightsEmptyResult {...defaultProps} />)
      // InsightsSuggestions renders buttons with suggestion labels
      expect(screen.getByRole('button', { name: /at-risk accounts/i })).toBeInTheDocument()
    })

    it('calls onSuggestionSelect when a suggestion is clicked', () => {
      const onSuggestionSelect = vi.fn()
      render(<InsightsEmptyResult {...defaultProps} onSuggestionSelect={onSuggestionSelect} />)

      fireEvent.click(screen.getByRole('button', { name: /at-risk accounts/i }))
      expect(onSuggestionSelect).toHaveBeenCalledWith('Show me accounts that are at risk')
    })
  })

  describe('Styling consistency', () => {
    it('uses violet color scheme matching InsightsWelcome', () => {
      const { container } = render(<InsightsEmptyResult {...defaultProps} />)
      // Check for violet gradient styling on icon container
      const iconContainer = container.querySelector('[class*="violet"]')
      expect(iconContainer).toBeInTheDocument()
    })
  })

  describe('Optional callbacks (graceful degradation)', () => {
    it('renders empty state message without any callbacks', () => {
      render(<InsightsEmptyResult />)
      expect(screen.getByText(/no accounts found/i)).toBeInTheDocument()
      expect(screen.getByTestId('empty-state-icon')).toBeInTheDocument()
    })

    it('hides "Try a different query" button when onTryDifferent is not provided', () => {
      render(<InsightsEmptyResult onSuggestionSelect={vi.fn()} />)
      expect(screen.queryByRole('button', { name: /try a different query/i })).not.toBeInTheDocument()
    })

    it('hides suggestion chips when onSuggestionSelect is not provided', () => {
      render(<InsightsEmptyResult onTryDifferent={vi.fn()} />)
      expect(screen.queryByRole('button', { name: /at-risk accounts/i })).not.toBeInTheDocument()
      expect(screen.queryByText(/try one of these suggestions/i)).not.toBeInTheDocument()
    })

    it('shows explanation even without callbacks', () => {
      render(<InsightsEmptyResult explanation="Filter criteria: health=at_risk" />)
      expect(screen.getByText(/filter criteria/i)).toBeInTheDocument()
    })
  })
})
