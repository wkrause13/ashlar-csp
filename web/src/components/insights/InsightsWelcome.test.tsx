import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { InsightsWelcome } from './InsightsWelcome'

describe('InsightsWelcome', () => {
  it('renders welcome message with portfolio count', () => {
    render(<InsightsWelcome portfolioCount={147} onSuggestionSelect={() => {}} />)

    expect(screen.getByText('How can I help with your portfolio?')).toBeInTheDocument()
    expect(
      screen.getByText(/I can analyze your 147 accounts/)
    ).toBeInTheDocument()
  })

  it('formats large portfolio counts with locale string', () => {
    render(<InsightsWelcome portfolioCount={1234567} onSuggestionSelect={() => {}} />)

    expect(screen.getByText(/I can analyze your 1,234,567 accounts/)).toBeInTheDocument()
  })

  it('renders sparkles icon', () => {
    render(<InsightsWelcome portfolioCount={100} onSuggestionSelect={() => {}} />)

    // The Sparkles icon should be present but hidden from screen readers
    const icon = document.querySelector('svg[aria-hidden="true"]')
    expect(icon).toBeInTheDocument()
  })

  it('passes onSuggestionSelect to InsightsSuggestions', async () => {
    const onSelect = vi.fn()
    const user = userEvent.setup()

    render(<InsightsWelcome portfolioCount={100} onSuggestionSelect={onSelect} />)

    // Click a suggestion chip to verify callback is passed through
    await user.click(screen.getByRole('button', { name: /at-risk accounts/i }))
    expect(onSelect).toHaveBeenCalledTimes(1)
  })
})
