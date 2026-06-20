import { describe, it, expect, vi } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { RenameViewDialog } from './RenameViewDialog'
import type { FilterCategory, SavedFilter } from '@/api/types'

const categories: FilterCategory[] = [
  {
    id: 'cat-eng',
    name: 'Engineering',
    order: 0,
    entityType: 'end_users',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'cat-sales',
    name: 'Sales',
    order: 1,
    entityType: 'end_users',
    createdAt: '',
    updatedAt: '',
  },
]

function makeView(overrides: Partial<SavedFilter> = {}): SavedFilter {
  return {
    id: 'view-1',
    entityType: 'end_users',
    name: 'Eng View',
    isDefault: false,
    config: { columns: [], filters: { id: 'r', logic: 'AND', conditions: [] }, sort: [], pageSize: 25 },
    categoryId: 'cat-eng',
    isPinned: false,
    isPrivate: false,
    createdAt: '',
    updatedAt: '',
    ...overrides,
  }
}

describe('RenameViewDialog', () => {
  it('shows the view\'s current category in the selector', () => {
    render(
      <RenameViewDialog
        open
        onOpenChange={() => {}}
        view={makeView()}
        categories={categories}
        onSave={vi.fn()}
      />,
    )

    expect(screen.getByText('Category')).toBeInTheDocument()
    // The trigger should reflect the view's current category.
    expect(screen.getByText('Engineering')).toBeInTheDocument()
  })

  it('passes the categoryId through onSave', () => {
    const onSave = vi.fn()
    render(
      <RenameViewDialog
        open
        onOpenChange={() => {}}
        view={makeView()}
        categories={categories}
        onSave={onSave}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: /save changes/i }))

    expect(onSave).toHaveBeenCalledWith('view-1', 'Eng View', undefined, false, 'cat-eng')
  })

  it('reports an uncategorized view as no category (undefined)', () => {
    const onSave = vi.fn()
    render(
      <RenameViewDialog
        open
        onOpenChange={() => {}}
        view={makeView({ categoryId: undefined })}
        categories={categories}
        onSave={onSave}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: /save changes/i }))

    expect(onSave).toHaveBeenCalledWith('view-1', 'Eng View', undefined, false, undefined)
  })
})
