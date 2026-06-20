import type { RenewalListResponse, RenewalsFilterParams } from '@/api/types'

const MAX_RENEWALS_PAGE_SIZE = 1000

export interface ColumnFilters {
  account: string
  arrMin: string
  arrMax: string
  renewalDateFrom: string
  renewalDateTo: string
  daysMin: string
  daysMax: string
  health: string
  churn: string
  expansion: string
  commercial: string
  owner: string
  notes: string
}

export async function fetchAllRenewals(
  baseParams: Omit<RenewalsFilterParams, 'limit' | 'offset'>,
  listRenewals: (params: RenewalsFilterParams) => Promise<RenewalListResponse>,
): Promise<RenewalListResponse> {
  let offset = 0
  let total = 0
  const renewals = [] as RenewalListResponse['renewals']

  while (true) {
    const response = await listRenewals({
      ...baseParams,
      limit: MAX_RENEWALS_PAGE_SIZE,
      offset,
    })

    total = response.total
    renewals.push(...response.renewals)

    if (response.renewals.length === 0) {
      break
    }

    offset += response.renewals.length
    if (offset >= response.total) {
      break
    }
  }

  return {
    renewals,
    total,
    limit: MAX_RENEWALS_PAGE_SIZE,
    offset: 0,
  }
}

export function getClampedPage(page: number, totalRows: number, pageSize: number): number {
  if (!Number.isFinite(page) || !Number.isFinite(pageSize) || pageSize <= 0) return 1
  const maxPage = Math.max(1, Math.ceil(totalRows / pageSize))
  if (page < 1) return 1
  if (page > maxPage) return maxPage
  return page
}

export function hasActiveColumnFilters(filters: ColumnFilters): boolean {
  return Boolean(
    filters.account
      || filters.arrMin
      || filters.arrMax
      || filters.renewalDateFrom
      || filters.renewalDateTo
      || filters.daysMin
      || filters.daysMax
      || filters.health !== 'all'
      || filters.churn !== 'all'
      || filters.expansion !== 'all'
      || filters.commercial !== 'all'
      || filters.owner !== 'all'
      || filters.notes !== 'all',
  )
}
