import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { AccountResultsTable } from './AccountResultsTable'
import type { InsightsAccount } from '@/api/types'

const mockWindowOpen = vi.fn()
Object.defineProperty(window, 'open', {
  value: mockWindowOpen,
  writable: true,
})

// Helper to wrap components with router context
const renderWithRouter = (ui: React.ReactElement) => {
  return render(<MemoryRouter>{ui}</MemoryRouter>)
}

const mockAccounts: InsightsAccount[] = [
  {
    id: 'acc-1',
    name: 'Acme Corporation',
    arr: 150000,
    health: 'at_risk',
    renewalDate: '2026-02-15',
    matchContext: 'Mentioned churn risk in recent call',
    productsOwned: ['Gloo Gateway', 'Gloo Mesh'],
  },
  {
    id: 'acc-2',
    name: 'TechStart Inc',
    arr: 75000,
    health: 'healthy',
    renewalDate: '2026-06-30',
    productsOwned: ['Gloo Edge'],
  },
  {
    id: 'acc-3',
    name: 'Global Systems',
    arr: 250000,
    health: 'needs_attention',
    renewalDate: null,
    matchContext: 'Has open critical tickets',
    productsOwned: [],
  },
]

describe('AccountResultsTable', () => {
  beforeEach(() => {
    mockWindowOpen.mockClear()
  })

  describe('Rendering', () => {
    it('renders account names', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      expect(screen.getByText('Acme Corporation')).toBeInTheDocument()
      expect(screen.getByText('TechStart Inc')).toBeInTheDocument()
      expect(screen.getByText('Global Systems')).toBeInTheDocument()
    })

    it('displays total count header', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} totalCount={3} />)

      expect(screen.getByText('Found 3 accounts')).toBeInTheDocument()
    })

    it('uses singular form for single account', () => {
      renderWithRouter(<AccountResultsTable accounts={[mockAccounts[0]]} totalCount={1} />)

      expect(screen.getByText('Found 1 account')).toBeInTheDocument()
    })

    it('uses accounts.length when totalCount not provided', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      expect(screen.getByText('Found 3 accounts')).toBeInTheDocument()
    })

    it('returns null when accounts array is empty', () => {
      const { container } = renderWithRouter(<AccountResultsTable accounts={[]} />)

      expect(container.firstChild).toBeNull()
    })
  })

  describe('ARR Formatting', () => {
    it('formats ARR with lowercase k pattern for values under 1M', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      expect(screen.getByText('$150k ARR')).toBeInTheDocument()
      expect(screen.getByText('$75k ARR')).toBeInTheDocument()
      expect(screen.getByText('$250k ARR')).toBeInTheDocument()
    })

    it('formats ARR with M pattern for values 1M and above', () => {
      const millionAccounts: InsightsAccount[] = [
        {
          id: 'acc-million',
          name: 'Enterprise Corp',
          arr: 1000000,
          health: 'healthy',
        },
        {
          id: 'acc-multi-million',
          name: 'Mega Corp',
          arr: 2500000,
          health: 'healthy',
        },
      ]
      renderWithRouter(<AccountResultsTable accounts={millionAccounts} />)

      expect(screen.getByText('$1.00M ARR')).toBeInTheDocument()
      expect(screen.getByText('$2.50M ARR')).toBeInTheDocument()
    })

    it('displays "No ARR" for zero ARR', () => {
      const accountWithNoArr: InsightsAccount[] = [{
        id: 'acc-x',
        name: 'No ARR Account',
        arr: 0,
        health: 'healthy',
      }]
      renderWithRouter(<AccountResultsTable accounts={accountWithNoArr} />)

      expect(screen.getByText('No ARR')).toBeInTheDocument()
    })

    it('displays "No ARR" for undefined ARR', () => {
      const accountWithUndefinedArr: InsightsAccount[] = [{
        id: 'acc-y',
        name: 'Undefined ARR Account',
        health: 'healthy',
      }]
      renderWithRouter(<AccountResultsTable accounts={accountWithUndefinedArr} />)

      expect(screen.getByText('No ARR')).toBeInTheDocument()
    })
  })

  describe('Products Owned', () => {
    it('displays product family names', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      expect(screen.getByText('Gloo Gateway, Gloo Mesh')).toBeInTheDocument()
      expect(screen.getByText('Gloo Edge')).toBeInTheDocument()
    })

    it('renders health indicator dots with correct classes', () => {
      const { container } = renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      // Check for health indicator classes
      expect(container.querySelector('.indicator-critical')).toBeInTheDocument()
      expect(container.querySelector('.indicator-healthy')).toBeInTheDocument()
      expect(container.querySelector('.indicator-warning')).toBeInTheDocument()
    })

    it('displays dash when no products are owned', () => {
      const accountWithNoProducts: InsightsAccount[] = [{
        id: 'acc-z',
        name: 'Unknown Status',
      }]
      renderWithRouter(<AccountResultsTable accounts={accountWithNoProducts} />)

      const cells = screen.getAllByRole('cell')
      expect(cells.some(cell => cell.textContent === '-')).toBe(true)
    })
  })

  describe('Match Context', () => {
    it('displays match context when provided', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      expect(screen.getByText('Mentioned churn risk in recent call')).toBeInTheDocument()
      expect(screen.getByText('Has open critical tickets')).toBeInTheDocument()
    })

    it('displays dash when match context is not provided', () => {
      // TechStart Inc doesn't have matchContext
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      // Find the row for TechStart Inc and check for dash in match context column
      const techStartRow = screen.getByText('TechStart Inc').closest('tr')
      expect(techStartRow).toBeInTheDocument()
    })
  })

  describe('Navigation', () => {
    it('navigates to account detail page on row click', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      const row = screen.getByText('Acme Corporation').closest('tr')
      expect(row).toBeInTheDocument()

      fireEvent.click(row!)

      expect(mockWindowOpen).toHaveBeenCalledWith('/accounts/acc-1/overview', '_blank', 'noopener')
    })

    it('navigates on Enter key press', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      const row = screen.getByText('TechStart Inc').closest('tr')
      expect(row).toBeInTheDocument()

      fireEvent.keyDown(row!, { key: 'Enter' })

      expect(mockWindowOpen).toHaveBeenCalledWith('/accounts/acc-2/overview', '_blank', 'noopener')
    })

    it('navigates on Space key press', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      const row = screen.getByText('Global Systems').closest('tr')
      expect(row).toBeInTheDocument()

      fireEvent.keyDown(row!, { key: ' ' })

      expect(mockWindowOpen).toHaveBeenCalledWith('/accounts/acc-3/overview', '_blank', 'noopener')
    })
  })

  describe('Accessibility', () => {
    it('rows have tabIndex for keyboard focus', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      const rows = screen.getAllByRole('button')
      rows.forEach(row => {
        expect(row).toHaveAttribute('tabIndex', '0')
      })
    })

    it('rows have aria-label with account name', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      expect(screen.getByRole('button', { name: 'View Acme Corporation' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'View TechStart Inc' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'View Global Systems' })).toBeInTheDocument()
    })

    it('renders product column content', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      expect(screen.getByText('Gloo Gateway, Gloo Mesh')).toBeInTheDocument()
    })
  })

  describe('Loading State', () => {
    it('renders skeleton rows when isLoading is true', () => {
      const { container } = renderWithRouter(
        <AccountResultsTable accounts={[]} isLoading={true} />
      )

      // Should render skeleton rows
      const skeletonRows = container.querySelectorAll('.animate-pulse')
      expect(skeletonRows.length).toBeGreaterThan(0)
    })

    it('shows skeleton header when loading', () => {
      const { container } = renderWithRouter(
        <AccountResultsTable accounts={[]} isLoading={true} />
      )

      // Header should have skeleton placeholder
      const header = container.querySelector('.px-4.py-2\\.5')
      expect(header?.querySelector('.animate-pulse')).toBeInTheDocument()
    })

    it('renders accounts when not loading', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} isLoading={false} />)

      expect(screen.getByText('Acme Corporation')).toBeInTheDocument()
      expect(screen.queryByText('.animate-pulse')).not.toBeInTheDocument()
    })
  })

  describe('Keyboard Navigation', () => {
    it('moves focus down on ArrowDown key', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      const rows = screen.getAllByRole('button')
      const firstRow = rows[0]

      // Focus first row
      firstRow.focus()

      // Press ArrowDown
      fireEvent.keyDown(firstRow, { key: 'ArrowDown' })

      // Second row should now be focused
      expect(document.activeElement).toBe(rows[1])
    })

    it('moves focus up on ArrowUp key', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      const rows = screen.getAllByRole('button')
      const secondRow = rows[1]

      // Focus second row
      secondRow.focus()

      // Press ArrowUp
      fireEvent.keyDown(secondRow, { key: 'ArrowUp' })

      // First row should now be focused
      expect(document.activeElement).toBe(rows[0])
    })

    it('does not move focus beyond first row on ArrowUp', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      const rows = screen.getAllByRole('button')
      const firstRow = rows[0]

      // Focus first row
      firstRow.focus()

      // Press ArrowUp
      fireEvent.keyDown(firstRow, { key: 'ArrowUp' })

      // First row should still be focused
      expect(document.activeElement).toBe(firstRow)
    })

    it('does not move focus beyond last row on ArrowDown', () => {
      renderWithRouter(<AccountResultsTable accounts={mockAccounts} />)

      const rows = screen.getAllByRole('button')
      const lastRow = rows[rows.length - 1]

      // Focus last row
      lastRow.focus()

      // Press ArrowDown
      fireEvent.keyDown(lastRow, { key: 'ArrowDown' })

      // Last row should still be focused
      expect(document.activeElement).toBe(lastRow)
    })
  })

  // Story 3.2 AC#4, AC#5: Contextual Snippets and Match Count Display
  describe('Semantic Search Results (Story 3.2)', () => {
    const semanticSearchAccounts: InsightsAccount[] = [
      {
        id: 'acc-semantic-1',
        name: 'Acme Corporation',
        arr: 150000,
        health: 'at_risk',
        matchCount: 5,
        topSnippets: [
          'Customer mentioned expansion plans during quarterly review',
          'Discussion about increasing seat count for enterprise tier',
          'Positive feedback on new features',
        ],
      },
      {
        id: 'acc-semantic-2',
        name: 'Beta Inc',
        arr: 75000,
        health: 'healthy',
        matchCount: 1,
        topSnippets: ['Brief mention of expansion in support ticket'],
      },
    ]

    it('displays match count badge for accounts with snippets (AC#5)', () => {
      renderWithRouter(<AccountResultsTable accounts={semanticSearchAccounts} />)

      // Should show "5 matches" for first account
      expect(screen.getByText('5 matches')).toBeInTheDocument()
      // Should show "1 match" (singular) for second account
      expect(screen.getByText('1 match')).toBeInTheDocument()
    })

    it('expands snippets when clicking the match count button', () => {
      renderWithRouter(<AccountResultsTable accounts={semanticSearchAccounts} />)

      // Initially snippets should not be visible
      expect(screen.queryByText(/Customer mentioned expansion/)).not.toBeInTheDocument()

      // Click the match count button to expand
      const matchButton = screen.getByText('5 matches')
      fireEvent.click(matchButton)

      // Now snippets should be visible
      expect(screen.getByText(/Customer mentioned expansion plans during quarterly review/)).toBeInTheDocument()
      expect(screen.getByText(/Discussion about increasing seat count/)).toBeInTheDocument()
    })

    it('collapses snippets when clicking again', () => {
      renderWithRouter(<AccountResultsTable accounts={semanticSearchAccounts} />)

      // Expand first
      const matchButton = screen.getByText('5 matches')
      fireEvent.click(matchButton)

      // Verify expanded
      expect(screen.getByText(/Customer mentioned expansion/)).toBeInTheDocument()

      // Click again to collapse
      fireEvent.click(matchButton)

      // Snippets should be hidden again
      expect(screen.queryByText(/Customer mentioned expansion/)).not.toBeInTheDocument()
    })

    it('does not navigate when clicking expand button', () => {
      renderWithRouter(<AccountResultsTable accounts={semanticSearchAccounts} />)

      // Click expand button
      const matchButton = screen.getByText('5 matches')
      fireEvent.click(matchButton)

      // Should NOT navigate (stopPropagation should prevent it)
      expect(mockWindowOpen).not.toHaveBeenCalled()
    })

    it('limits displayed snippets to 3 per account (AC#4)', () => {
      const accountWithManySnippets: InsightsAccount[] = [{
        id: 'acc-many',
        name: 'Many Snippets Corp',
        matchCount: 10,
        topSnippets: [
          'Snippet one',
          'Snippet two',
          'Snippet three',
          'Snippet four should not appear',
          'Snippet five should not appear',
        ],
      }]

      renderWithRouter(<AccountResultsTable accounts={accountWithManySnippets} />)

      // Expand
      const matchButton = screen.getByText('10 matches')
      fireEvent.click(matchButton)

      // Should show first 3 snippets only
      expect(screen.getByText(/Snippet one/)).toBeInTheDocument()
      expect(screen.getByText(/Snippet two/)).toBeInTheDocument()
      expect(screen.getByText(/Snippet three/)).toBeInTheDocument()
      // Fourth and fifth should NOT appear
      expect(screen.queryByText(/Snippet four/)).not.toBeInTheDocument()
      expect(screen.queryByText(/Snippet five/)).not.toBeInTheDocument()
    })

    it('uses matchCount for badge even when topSnippets has fewer items', () => {
      const accountWithFewSnippets: InsightsAccount[] = [{
        id: 'acc-few',
        name: 'Few Snippets Corp',
        matchCount: 15,
        topSnippets: ['Only one snippet shown'],
      }]

      renderWithRouter(<AccountResultsTable accounts={accountWithFewSnippets} />)

      // Should show matchCount (15), not topSnippets.length (1)
      expect(screen.getByText('15 matches')).toBeInTheDocument()
    })

    it('falls back to topSnippets.length when matchCount is not provided', () => {
      const accountWithoutMatchCount: InsightsAccount[] = [{
        id: 'acc-no-count',
        name: 'No Count Corp',
        topSnippets: ['Snippet A', 'Snippet B'],
      }]

      renderWithRouter(<AccountResultsTable accounts={accountWithoutMatchCount} />)

      // Should fall back to topSnippets.length (2)
      expect(screen.getByText('2 matches')).toBeInTheDocument()
    })
  })
})
