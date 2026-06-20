import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { InsightsSuggestions } from './InsightsSuggestions'

describe('InsightsSuggestions', () => {
  it('renders all suggestion chips', () => {
    render(<InsightsSuggestions onSelect={() => {}} />)

    expect(screen.getByRole('button', { name: /at-risk accounts/i })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /accounts renewing this month/i })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /accounts silent 2\+ weeks/i })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: /high arr accounts/i })).toBeInTheDocument()
  })

  it('calls onSelect with query text when chip is clicked', async () => {
    const onSelect = vi.fn()
    const user = userEvent.setup()

    render(<InsightsSuggestions onSelect={onSelect} />)

    await user.click(screen.getByRole('button', { name: /at-risk accounts/i }))
    expect(onSelect).toHaveBeenCalledTimes(1)
    expect(onSelect).toHaveBeenCalledWith('Show me accounts that are at risk')
  })

  it('calls onSelect with correct query for each suggestion', async () => {
    const onSelect = vi.fn()
    const user = userEvent.setup()

    render(<InsightsSuggestions onSelect={onSelect} />)

    await user.click(screen.getByRole('button', { name: /accounts renewing this month/i }))
    expect(onSelect).toHaveBeenCalledWith('Which accounts are renewing this month?')

    await user.click(screen.getByRole('button', { name: /accounts silent 2\+ weeks/i }))
    expect(onSelect).toHaveBeenCalledWith('Find accounts with no activity in the past 2 weeks')

    await user.click(screen.getByRole('button', { name: /high arr accounts/i }))
    expect(onSelect).toHaveBeenCalledWith('Show me high ARR accounts')
  })

  it('renders styled suggestion cards with icons', () => {
    render(<InsightsSuggestions onSelect={() => {}} />)

    const buttons = screen.getAllByRole('button')
    expect(buttons.length).toBe(4)
    // Each button should have the ai-suggestion-card styling class
    buttons.forEach((button) => {
      expect(button).toHaveClass('ai-suggestion-card')
    })
  })
})
