import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, fireEvent, waitFor } from '@testing-library/react'
import { BulkEmailButton } from './BulkEmailButton'
import { api } from '@/api/client'
import type { FilterGroup } from '@/api/types'

vi.mock('@/api/client', () => ({
  api: {
    queryEntities: vi.fn(),
  },
}))

// Capture what the dialog is handed so we can assert on the resolved recipients.
vi.mock('@/components/bulk-email/BulkEmailDialog', () => ({
  BulkEmailDialog: ({
    open,
    recipients,
  }: {
    open: boolean
    recipients: { email: string }[]
  }) =>
    open ? (
      <div data-testid="dialog">
        {recipients.map((r) => (
          <span key={r.email} data-testid="recipient">
            {r.email}
          </span>
        ))}
      </div>
    ) : null,
}))

const pageData = [
  { id: 'p1', email: 'page1@example.com' },
  { id: 'p2', email: 'page2@example.com' },
]

const filters: FilterGroup = {
  id: 'root',
  logic: 'AND',
  conditions: [{ id: 'c1', field: 'company_name', operator: 'eq', value: 'Acme' }],
}

describe('BulkEmailButton', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('fetches all matching contacts (not just the current page) when select-all is active', async () => {
    const allRows = [
      { id: 'p1', email: 'page1@example.com' },
      { id: 'p2', email: 'page2@example.com' },
      { id: 'p3', email: 'page3@example.com' },
      { id: 'p4', email: 'page4@example.com' },
      { id: 'p5', email: 'page5@example.com' },
    ]
    vi.mocked(api.queryEntities).mockResolvedValue({ data: allRows, total: 5 })

    render(
      <BulkEmailButton
        entityType="end_users"
        selectedIds={new Set()}
        queryResult={{ data: pageData, total: 5 }}
        totalCount={5}
        selectAllActive
        filters={filters}
        sort={[]}
      />,
    )

    fireEvent.click(screen.getByRole('button'))

    await waitFor(() => {
      expect(screen.getByTestId('dialog')).toBeInTheDocument()
    })

    // Must fetch the full result set, mirroring CSV export.
    expect(api.queryEntities).toHaveBeenCalledWith(
      'end_users',
      expect.objectContaining({ filters, limit: 5, offset: 0 }),
    )
    expect(screen.getAllByTestId('recipient')).toHaveLength(5)
  })

  it('uses current-page rows for a normal selection without an extra fetch', async () => {
    render(
      <BulkEmailButton
        entityType="end_users"
        selectedIds={new Set(['p1'])}
        queryResult={{ data: pageData, total: 5 }}
        totalCount={5}
        selectAllActive={false}
        filters={filters}
        sort={[]}
      />,
    )

    fireEvent.click(screen.getByRole('button'))

    await waitFor(() => {
      expect(screen.getByTestId('dialog')).toBeInTheDocument()
    })

    expect(api.queryEntities).not.toHaveBeenCalled()
    const recipients = screen.getAllByTestId('recipient')
    expect(recipients).toHaveLength(1)
    expect(recipients[0]).toHaveTextContent('page1@example.com')
  })
})
