import { describe, expect, it } from 'vitest'
import { buildViewUpdatePayload } from './views'
import type { SavedFilter } from '@/api/types'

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

describe('buildViewUpdatePayload', () => {
  // The view update endpoint is a full PUT: any field missing from the payload
  // is cleared server-side. The builder must therefore carry over EVERY
  // persisted field, most importantly isPinned (a plain bool in Go — omitting
  // it silently unpins the view).
  it('preserves every persisted field from the existing view', () => {
    const view = makeView({
      isPinned: true,
      isPrivate: true,
      groupBy: 'team',
      icon: 'star',
      color: 'red',
      description: 'the description',
    })

    const payload = buildViewUpdatePayload(view, {})

    expect(payload).toEqual({
      name: 'Eng View',
      description: 'the description',
      config: view.config,
      categoryId: 'cat-eng',
      groupBy: 'team',
      icon: 'star',
      color: 'red',
      isPinned: true,
      isPrivate: true,
    })
  })

  it('applies overrides without disturbing other fields', () => {
    const view = makeView({ isPinned: true })

    const payload = buildViewUpdatePayload(view, { name: 'Renamed' })

    expect(payload.name).toBe('Renamed')
    expect(payload.isPinned).toBe(true)
    expect(payload.categoryId).toBe('cat-eng')
  })

  it('lets an explicit undefined override clear the category', () => {
    const view = makeView({ categoryId: 'cat-eng' })

    const payload = buildViewUpdatePayload(view, { categoryId: undefined })

    // undefined is dropped by JSON.stringify, which the backend treats as
    // NULL — i.e. "move to uncategorized".
    expect(payload.categoryId).toBeUndefined()
  })
})
