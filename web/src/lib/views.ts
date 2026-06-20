import type { SavedFilter, UpdateViewRequest } from '@/api/types'

/**
 * Builds a full update payload for PUT /views/:id from the current view plus
 * the fields the caller intends to change.
 *
 * The endpoint is a full update: any field omitted from the payload is
 * cleared server-side (isPinned is a plain bool in Go, so omitting it
 * silently unpins the view; categoryId/icon/color become NULL). Every
 * updateView caller must therefore start from the complete current view and
 * override only what it means to change.
 *
 * An override key explicitly set to undefined is dropped by JSON.stringify,
 * which the backend stores as NULL — use that to clear a field deliberately
 * (e.g. moving a view to "uncategorized").
 */
export function buildViewUpdatePayload(
  view: SavedFilter,
  overrides: Partial<UpdateViewRequest>,
): UpdateViewRequest {
  return {
    name: view.name,
    description: view.description,
    config: view.config,
    categoryId: view.categoryId,
    groupBy: view.groupBy,
    icon: view.icon,
    color: view.color,
    isPinned: view.isPinned,
    isPrivate: view.isPrivate,
    ...overrides,
  }
}
