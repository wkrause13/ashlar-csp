import { useMemo, useState, useCallback } from 'react'
import { useSearchParams, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { api } from '@/api/client'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  HoverCard,
  HoverCardTrigger,
  HoverCardContent,
} from '@/components/ui/hover-card'
import { MarkdownRenderer } from '@/components/ui/markdown-renderer'
import {
  Calendar,
  ChevronLeft,
  ChevronRight,
  Loader2,
  AlertCircle,
  RefreshCw,
  Heart,
  Clock,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import type {
  RenewalListItem,
  RenewalsFilterParams,
  UrgencyLevel,
} from '@/api/types'
import { getUrgencyLevel } from '@/api/types'
import { RenewalUpdatesModal } from '@/components/renewals/RenewalUpdatesModal'
import { RenewalTimeline } from '@/components/renewals/RenewalTimeline'
import { InlineSelectCell } from '@/components/renewals/InlineSelectCell'
import { InlineToggleCell } from '@/components/renewals/InlineToggleCell'
import { RenewalsFilterBar } from '@/components/renewals/RenewalsFilterBar'
import { fetchAllRenewals, getClampedPage, hasActiveColumnFilters } from './renewals.data'
import type { ColumnFilters } from './renewals.data'

const PAGE_SIZE = 25

// Urgency badge styling
const urgencyStyles: Record<UrgencyLevel, string> = {
  past: 'bg-slate-100 text-slate-700 dark:bg-slate-800/40 dark:text-slate-300 ring-1 ring-slate-500/20',
  urgent: 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-400 ring-1 ring-red-500/20',
  approaching: 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-400 ring-1 ring-yellow-500/20',
  normal: 'bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-400 ring-1 ring-green-500/20',
}

const urgencyLabels: Record<UrgencyLevel, string> = {
  past: 'Lapsed',
  urgent: 'Urgent',
  approaching: 'Approaching',
  normal: 'On Track',
}

// CSM Health Score config - matches data explorer
const CSM_HEALTH_CONFIG: Record<number, { label: string; color: string; bgColor: string; borderColor: string }> = {
  1: { label: "Very Bad", color: "text-red-700 dark:text-red-400", bgColor: "bg-red-100 dark:bg-red-950/50", borderColor: "border-red-200 dark:border-red-800" },
  2: { label: "Bad", color: "text-orange-700 dark:text-orange-400", bgColor: "bg-orange-100 dark:bg-orange-950/50", borderColor: "border-orange-200 dark:border-orange-800" },
  3: { label: "Neutral", color: "text-yellow-700 dark:text-yellow-400", bgColor: "bg-yellow-100 dark:bg-yellow-950/50", borderColor: "border-yellow-200 dark:border-yellow-800" },
  4: { label: "Good", color: "text-green-600 dark:text-green-400", bgColor: "bg-green-100 dark:bg-green-950/50", borderColor: "border-green-200 dark:border-green-800" },
  5: { label: "Very Good", color: "text-emerald-700 dark:text-emerald-400", bgColor: "bg-emerald-100 dark:bg-emerald-950/50", borderColor: "border-emerald-200 dark:border-emerald-800" },
}

const CHURN_OPTIONS = [
  { value: 'full', label: 'Full' },
  { value: 'partial', label: 'Partial' },
]

const COMMERCIAL_OPTIONS = [
  { value: 'cs', label: 'CS' },
  { value: 'sales', label: 'Sales' },
]

function formatCurrency(value: number): string {
  if (value >= 1000000) {
    return `$${(value / 1000000).toFixed(1)}M`
  }
  if (value >= 1000) {
    return `$${(value / 1000).toFixed(0)}K`
  }
  return `$${value.toFixed(0)}`
}

function formatDate(dateStr: string): string {
  const date = new Date(dateStr)
  return date.toLocaleDateString('en-US', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  })
}

function formatDays(days: number): string {
  if (days < 0) return `${Math.abs(days)}d ago`
  return `${days}d`
}

function formatRelativeDate(dateStr: string): string {
  const date = new Date(dateStr)
  const now = new Date()
  const diffMs = now.getTime() - date.getTime()
  const diffMins = Math.floor(diffMs / 60000)
  const diffHours = Math.floor(diffMs / 3600000)
  const diffDays = Math.floor(diffMs / 86400000)

  if (diffMins < 1) return 'Just now'
  if (diffMins < 60) return `${diffMins}m ago`
  if (diffHours < 24) return `${diffHours}h ago`
  if (diffDays < 7) return `${diffDays}d ago`
  if (diffDays < 30) return `${Math.floor(diffDays / 7)}w ago`
  return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

export function RenewalsPage() {
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()

  // Parse URL params for filters
  const page = parseInt(searchParams.get('page') || '1', 10)
  const csmOwner = searchParams.get('csm_owner') || ''
  const healthScoreMin = searchParams.get('health_score_min') || ''
  const healthScoreMax = searchParams.get('health_score_max') || ''
  const dateFrom = searchParams.get('date_from') || ''
  const dateTo = searchParams.get('date_to') || ''
  const search = searchParams.get('search') || ''

  // Derive health score range key for the filter bar
  const healthScoreRange = healthScoreMin && healthScoreMax
    ? healthScoreMin === '1' && healthScoreMax === '2'
      ? 'at-risk'
      : healthScoreMin === '3' && healthScoreMax === '3'
        ? 'needs-attention'
        : healthScoreMin === '4' && healthScoreMax === '5'
          ? 'healthy'
          : 'all'
    : 'all'

  // Local search input state (for debouncing)
  const [searchInput, setSearchInput] = useState(search)
  const [renewalUpdatesFor, setRenewalUpdatesFor] = useState<{ id: string; name: string } | null>(null)
  const [columnFilters, setColumnFilters] = useState<ColumnFilters>({
    account: '',
    arrMin: '',
    arrMax: '',
    renewalDateFrom: '',
    renewalDateTo: '',
    daysMin: '',
    daysMax: '',
    health: 'all',
    churn: 'all',
    expansion: 'all',
    commercial: 'all',
    owner: 'all',
    notes: 'all',
  })

  // Build base filter params for fetching all renewal pages
  const filterParams: Omit<RenewalsFilterParams, 'limit' | 'offset'> = {}
  if (csmOwner) filterParams.csm_owner = csmOwner
  if (healthScoreMin) filterParams.health_score_min = parseInt(healthScoreMin, 10)
  if (healthScoreMax) filterParams.health_score_max = parseInt(healthScoreMax, 10)
  if (dateFrom) filterParams.date_from = dateFrom
  if (dateTo) filterParams.date_to = dateTo
  if (search) filterParams.search = search

  // Fetch renewals for table (all pages, used for client-side column filtering)
  const {
    data,
    isLoading,
    isError,
    error,
    refetch,
  } = useQuery({
    queryKey: ['renewals', filterParams],
    queryFn: () => fetchAllRenewals(filterParams, api.listRenewals),
  })

  // Fetch all renewals for timeline (unpaginated, respects filters)
  const { data: timelineData } = useQuery({
    queryKey: ['renewals-timeline', csmOwner, healthScoreMin, healthScoreMax, dateFrom, dateTo, search],
    queryFn: () => {
      const params: RenewalsFilterParams = { limit: 1000 }
      if (csmOwner) params.csm_owner = csmOwner
      if (healthScoreMin) params.health_score_min = parseInt(healthScoreMin, 10)
      if (healthScoreMax) params.health_score_max = parseInt(healthScoreMax, 10)
      if (dateFrom) params.date_from = dateFrom
      if (dateTo) params.date_to = dateTo
      if (search) params.search = search
      return api.listRenewals(params)
    },
  })

  // Fetch filter options
  const { data: filterOptions } = useQuery({
    queryKey: ['renewals-filter-options'],
    queryFn: () => api.getRenewalsFilterOptions(),
  })

  // Check if any filters are active
  const hasActiveFilters = !!(csmOwner || healthScoreMin || healthScoreMax || dateFrom || dateTo || search)
  const hasColumnFilters = hasActiveColumnFilters(columnFilters)

  // Update URL params helper
  const updateParams = (updates: Record<string, string | null>) => {
    const newParams = new URLSearchParams(searchParams)
    for (const [key, value] of Object.entries(updates)) {
      if (value === null || value === '') {
        newParams.delete(key)
      } else {
        newParams.set(key, value)
      }
    }
    // Reset to page 1 when filters change (except when changing page itself)
    if (!('page' in updates)) {
      newParams.delete('page')
    }
    setSearchParams(newParams)
  }

  // Clear all filters
  const clearFilters = () => {
    setSearchParams(new URLSearchParams())
    setSearchInput('')
  }

  // Handle search submit
  const handleSearchSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    updateParams({ search: searchInput || null })
  }

  // Handle row click for navigation
  const handleRowClick = (renewal: RenewalListItem) => {
    navigate(`/accounts/${renewal.id}/overview`)
  }

  const handleColumnFilterChange = useCallback(
    <K extends keyof ColumnFilters>(key: K, value: ColumnFilters[K]) => {
      setColumnFilters((prev) => ({ ...prev, [key]: value }))
    },
    []
  )

  const filteredRenewals = useMemo(() => {
    if (!data) return []

    const arrMin = columnFilters.arrMin ? Number(columnFilters.arrMin) : null
    const arrMax = columnFilters.arrMax ? Number(columnFilters.arrMax) : null
    const daysMin = columnFilters.daysMin ? Number(columnFilters.daysMin) : null
    const daysMax = columnFilters.daysMax ? Number(columnFilters.daysMax) : null

    return data.renewals.filter((renewal) => {
      const accountMatch = !columnFilters.account || renewal.name.toLowerCase().includes(columnFilters.account.toLowerCase())
      const arrMinMatch = arrMin === null || renewal.closedWonArr >= arrMin
      const arrMaxMatch = arrMax === null || renewal.closedWonArr <= arrMax
      const dateFromMatch = !columnFilters.renewalDateFrom || renewal.nextRenewalDate >= columnFilters.renewalDateFrom
      const dateToMatch = !columnFilters.renewalDateTo || renewal.nextRenewalDate <= columnFilters.renewalDateTo
      const daysMinMatch = daysMin === null || renewal.daysUntilRenewal >= daysMin
      const daysMaxMatch = daysMax === null || renewal.daysUntilRenewal <= daysMax
      const healthMatch = columnFilters.health === 'all' || String(renewal.csmHealthScore ?? 'none') === columnFilters.health
      const churnMatch = columnFilters.churn === 'all' || (renewal.csmChurnExpected ?? 'none') === columnFilters.churn
      const expansionMatch = columnFilters.expansion === 'all' || String(renewal.csmExpansionExpected) === columnFilters.expansion
      const commercialMatch = columnFilters.commercial === 'all' || (renewal.csmCommercialResponsibility ?? 'none') === columnFilters.commercial
      const ownerMatch = columnFilters.owner === 'all' || (renewal.csmOwner ?? 'unassigned') === columnFilters.owner

      const hasNotes = Boolean(renewal.csmRenewalNotes && renewal.csmRenewalNotes.trim())
      const notesMatch = columnFilters.notes === 'all'
        || (columnFilters.notes === 'has-notes' && hasNotes)
        || (columnFilters.notes === 'no-notes' && !hasNotes)

      return accountMatch
        && arrMinMatch
        && arrMaxMatch
        && dateFromMatch
        && dateToMatch
        && daysMinMatch
        && daysMaxMatch
        && healthMatch
        && churnMatch
        && expansionMatch
        && commercialMatch
        && ownerMatch
        && notesMatch
    })
  }, [data, columnFilters])

  // Pagination
  const totalPages = Math.ceil(filteredRenewals.length / PAGE_SIZE)
  const currentPage = getClampedPage(page, filteredRenewals.length, PAGE_SIZE)

  const pagedRenewals = useMemo(() => {
    const start = (currentPage - 1) * PAGE_SIZE
    return filteredRenewals.slice(start, start + PAGE_SIZE)
  }, [filteredRenewals, currentPage])

  const clearColumnFilters = () => {
    setColumnFilters({
      account: '',
      arrMin: '',
      arrMax: '',
      renewalDateFrom: '',
      renewalDateTo: '',
      daysMin: '',
      daysMax: '',
      health: 'all',
      churn: 'all',
      expansion: 'all',
      commercial: 'all',
      owner: 'all',
      notes: 'all',
    })
  }

  const clearAllFilters = () => {
    clearFilters()
    clearColumnFilters()
  }

  return (
    <TooltipProvider>
      <div className="space-y-6">
        {/* Header */}
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Renewals</h1>
          <p className="text-sm text-muted-foreground mt-1">
            Track upcoming renewals, or pick a past date range to review prior renewals and churn
          </p>
        </div>

        {/* Filter Bar */}
        <RenewalsFilterBar
          searchInput={searchInput}
          onSearchInputChange={setSearchInput}
          onSearchSubmit={handleSearchSubmit}
          onSearchClear={() => {
            setSearchInput('')
            updateParams({ search: null })
          }}
          csmOwner={csmOwner}
          onCsmOwnerChange={(v) => updateParams({ csm_owner: v === 'all' ? null : v })}
          healthScoreRange={healthScoreRange}
          onHealthScoreRangeChange={(v) => {
            if (v === 'all') {
              updateParams({ health_score_min: null, health_score_max: null })
            } else if (v === 'at-risk') {
              updateParams({ health_score_min: '1', health_score_max: '2' })
            } else if (v === 'needs-attention') {
              updateParams({ health_score_min: '3', health_score_max: '3' })
            } else if (v === 'healthy') {
              updateParams({ health_score_min: '4', health_score_max: '5' })
            }
          }}
          dateFrom={dateFrom}
          dateTo={dateTo}
          onDateFromChange={(v) => updateParams({ date_from: v || null })}
          onDateToChange={(v) => updateParams({ date_to: v || null })}
          columnFilters={columnFilters}
          onColumnFilterChange={handleColumnFilterChange}
          csmOwners={filterOptions?.csmOwners ?? []}
          hasActiveFilters={hasActiveFilters}
          hasColumnFilters={hasColumnFilters}
          totalCount={data?.renewals.length ?? 0}
          filteredCount={filteredRenewals.length}
          onClearAll={clearAllFilters}
          onClearColumnFilters={clearColumnFilters}
        />

        {/* Timeline Visualization */}
        {timelineData && timelineData.renewals.length > 0 && (
          <RenewalTimeline
            renewals={timelineData.renewals}
            onAccountClick={handleRowClick}
            dateFrom={dateFrom || undefined}
            dateTo={dateTo || undefined}
          />
        )}

        {/* Content */}
        {isLoading ? (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        ) : isError ? (
          <div className="flex flex-col items-center justify-center py-12 text-center">
            <AlertCircle className="h-12 w-12 text-destructive mb-4" />
            <h3 className="text-lg font-medium">Failed to load renewals</h3>
            <p className="text-sm text-muted-foreground mt-1 mb-4">
              {error instanceof Error ? error.message : 'An unexpected error occurred'}
            </p>
            <Button onClick={() => refetch()} variant="outline" size="sm">
              <RefreshCw className="h-4 w-4 mr-2" />
              Retry
            </Button>
          </div>
        ) : filteredRenewals.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-12 text-center">
            <Calendar className="h-12 w-12 text-muted-foreground mb-4" />
            <h3 className="text-lg font-medium">No renewals found</h3>
            <p className="text-sm text-muted-foreground mt-1">
              {hasActiveFilters || hasColumnFilters
                ? 'No renewals match the selected window. Try adjusting your filters.'
                : 'There are no accounts with renewals.'}
            </p>
            {(hasActiveFilters || hasColumnFilters) && (
              <Button onClick={clearAllFilters} variant="outline" size="sm" className="mt-4">
                Clear filters
              </Button>
            )}
          </div>
        ) : (
          <>
            {/* Table */}
            <div className="border border-border/50 rounded-lg overflow-hidden">
              <Table>
                <TableHeader>
                  <TableRow className="bg-muted/30 hover:bg-muted/30">
                    <TableHead className="w-[250px]">Account</TableHead>
                    <TableHead className="w-[120px] text-right">ARR</TableHead>
                    <TableHead className="w-[140px]">Renewal Date</TableHead>
                    <TableHead className="w-[100px] text-center">Days</TableHead>
                    <TableHead className="w-[100px] text-center">Health</TableHead>
                    <TableHead className="w-[100px] text-center">Churn</TableHead>
                    <TableHead className="w-[100px] text-center">Expansion</TableHead>
                    <TableHead className="w-[110px] text-center">Commercial</TableHead>
                    <TableHead className="w-[140px]">CSM Owner</TableHead>
                    <TableHead className="min-w-[200px]">Notes</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {pagedRenewals.map((renewal) => {
                    const urgency = getUrgencyLevel(renewal.daysUntilRenewal)
                    return (
                      <TableRow
                        key={renewal.id}
                        onClick={() => handleRowClick(renewal)}
                        className={cn(
                          'cursor-pointer hover:bg-muted/50 transition-colors',
                          renewal.isExCustomer && 'bg-muted/20'
                        )}
                      >
                        <TableCell className="font-medium">
                          <div className="flex items-center gap-2">
                            <span className={cn(renewal.isExCustomer && 'text-muted-foreground')}>
                              {renewal.name}
                            </span>
                            {renewal.isExCustomer && (
                              <Badge
                                variant="secondary"
                                className="font-normal bg-slate-100 text-slate-600 dark:bg-slate-800/40 dark:text-slate-300 ring-1 ring-slate-500/20"
                              >
                                Churned
                              </Badge>
                            )}
                          </div>
                        </TableCell>
                        <TableCell className="text-right font-mono">
                          {formatCurrency(renewal.closedWonArr)}
                        </TableCell>
                        <TableCell>
                          {formatDate(renewal.nextRenewalDate)}
                        </TableCell>
                        <TableCell className="text-center">
                          <Tooltip>
                            <TooltipTrigger asChild>
                              <Badge
                                variant="secondary"
                                className={cn(
                                  'font-normal cursor-default',
                                  urgencyStyles[urgency]
                                )}
                              >
                                {formatDays(renewal.daysUntilRenewal)}
                              </Badge>
                            </TooltipTrigger>
                            <TooltipContent>
                              <p>{urgency === 'past' && renewal.isExCustomer ? 'Churned' : urgencyLabels[urgency]}</p>
                            </TooltipContent>
                          </Tooltip>
                        </TableCell>
                        <TableCell className="text-center">
                          {renewal.csmHealthScore !== null && renewal.csmHealthScore >= 1 && renewal.csmHealthScore <= 5 ? (
                            <Tooltip>
                              <TooltipTrigger asChild>
                                <div
                                  className={cn(
                                    'inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-xs font-medium border',
                                    CSM_HEALTH_CONFIG[renewal.csmHealthScore].bgColor,
                                    CSM_HEALTH_CONFIG[renewal.csmHealthScore].color,
                                    CSM_HEALTH_CONFIG[renewal.csmHealthScore].borderColor
                                  )}
                                >
                                  <Heart className="h-3 w-3" />
                                  <span>{renewal.csmHealthScore}</span>
                                </div>
                              </TooltipTrigger>
                              <TooltipContent>
                                <p>{CSM_HEALTH_CONFIG[renewal.csmHealthScore].label}</p>
                              </TooltipContent>
                            </Tooltip>
                          ) : (
                            <span className="text-muted-foreground text-sm">-</span>
                          )}
                        </TableCell>
                        <TableCell className="text-center" onClick={(e) => e.stopPropagation()}>
                          <InlineSelectCell
                            companyId={renewal.id}
                            field="csmChurnExpected"
                            value={renewal.csmChurnExpected}
                            options={CHURN_OPTIONS}
                            emptyLabel="-"
                          />
                        </TableCell>
                        <TableCell className="text-center" onClick={(e) => e.stopPropagation()}>
                          <InlineToggleCell
                            companyId={renewal.id}
                            value={renewal.csmExpansionExpected}
                            emptyLabel="-"
                          />
                        </TableCell>
                        <TableCell className="text-center" onClick={(e) => e.stopPropagation()}>
                          <InlineSelectCell
                            companyId={renewal.id}
                            field="csmCommercialResponsibility"
                            value={renewal.csmCommercialResponsibility}
                            options={COMMERCIAL_OPTIONS}
                            emptyLabel="-"
                          />
                        </TableCell>
                        <TableCell>
                          {renewal.csmOwner || (
                            <span className="text-muted-foreground text-sm">Unassigned</span>
                          )}
                        </TableCell>
                        <TableCell
                          onClick={(e) => {
                            e.stopPropagation()
                            setRenewalUpdatesFor({ id: renewal.id, name: renewal.name })
                          }}
                          className="cursor-pointer"
                        >
                          {renewal.csmRenewalNotes && renewal.csmRenewalNotes.trim().length > 0 ? (
                            <HoverCard openDelay={300} closeDelay={100}>
                              <HoverCardTrigger asChild>
                                <div>
                                  <div className="text-sm line-clamp-2 leading-relaxed">
                                    {renewal.csmRenewalNotes}
                                  </div>
                                  {renewal.csmRenewalNotesUpdatedAt && (
                                    <div className="flex items-center gap-1 mt-1 text-xs text-muted-foreground">
                                      <Clock className="h-3 w-3 flex-shrink-0" />
                                      <span>{formatRelativeDate(renewal.csmRenewalNotesUpdatedAt)}</span>
                                    </div>
                                  )}
                                </div>
                              </HoverCardTrigger>
                              <HoverCardContent
                                side="left"
                                align="start"
                                className="w-[400px] max-h-[300px] overflow-y-auto"
                              >
                                <div className="flex items-center justify-between mb-2">
                                  <div className="text-xs font-medium text-muted-foreground">Latest Renewal Update</div>
                                  {renewal.csmRenewalNotesUpdatedAt && (
                                    <div className="flex items-center gap-1 text-xs text-muted-foreground">
                                      <Clock className="h-3 w-3" />
                                      <span>{formatDate(renewal.csmRenewalNotesUpdatedAt)}</span>
                                    </div>
                                  )}
                                </div>
                                <MarkdownRenderer variant="compact">{renewal.csmRenewalNotes}</MarkdownRenderer>
                              </HoverCardContent>
                            </HoverCard>
                          ) : (
                            <div className="text-sm text-muted-foreground italic">Add update...</div>
                          )}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </div>

            {/* Pagination */}
            {totalPages > 1 && (
              <div className="flex items-center justify-between">
                <div className="text-sm text-muted-foreground">
                  Showing {((currentPage - 1) * PAGE_SIZE) + 1} to {Math.min(currentPage * PAGE_SIZE, filteredRenewals.length)} of {filteredRenewals.length} results
                </div>
                <div className="flex items-center gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => updateParams({ page: String(currentPage - 1) })}
                    disabled={currentPage <= 1}
                  >
                    <ChevronLeft className="h-4 w-4" />
                    Previous
                  </Button>
                  <div className="text-sm text-muted-foreground px-2">
                    Page {currentPage} of {totalPages}
                  </div>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => updateParams({ page: String(currentPage + 1) })}
                    disabled={currentPage >= totalPages}
                  >
                    Next
                    <ChevronRight className="h-4 w-4" />
                  </Button>
                </div>
              </div>
            )}
          </>
        )}
      </div>

      <RenewalUpdatesModal
        open={Boolean(renewalUpdatesFor)}
        onOpenChange={(open) => {
          if (!open) setRenewalUpdatesFor(null)
        }}
        companyId={renewalUpdatesFor?.id ?? ""}
        companyName={renewalUpdatesFor?.name}
      />
    </TooltipProvider>
  )
}
