import type { InsightsAccount } from '@/api/types'
import { useStaggeredAnimation } from '@/hooks/useAnimateOnce'
import { ArrowRight, MessageSquareText, ChevronDown, ChevronUp } from 'lucide-react'
import { useRef, useCallback, useState } from 'react'
import { formatCurrency } from '@/lib/utils'

interface AccountResultsTableProps {
  accounts: InsightsAccount[]
  totalCount?: number
  isLoading?: boolean
}

/**
 * Skeleton row for loading state.
 */
function SkeletonRow() {
  return (
    <tr className="animate-pulse">
      <td className="px-4 py-3">
        <div className="flex items-center gap-2.5">
          <div className="h-2.5 w-2.5 rounded-full bg-muted-foreground/20" />
          <div className="h-4 w-32 bg-muted-foreground/20 rounded" />
        </div>
      </td>
      <td className="px-3 py-3 hidden sm:table-cell">
        <div className="h-4 w-16 bg-muted-foreground/20 rounded" />
      </td>
      <td className="px-3 py-3">
        <div className="h-4 w-14 bg-muted-foreground/20 rounded" />
      </td>
      <td className="px-3 py-3 hidden md:table-cell">
        <div className="h-4 w-12 bg-muted-foreground/20 rounded" />
      </td>
      <td className="px-3 py-3 hidden lg:table-cell">
        <div className="h-4 w-24 bg-muted-foreground/20 rounded" />
      </td>
      <td className="px-2 py-3 w-8" />
    </tr>
  )
}

/**
 * Formats ARR value with appropriate k/M suffix.
 */
function formatArr(arr: number | undefined): string {
  if (arr === undefined || arr === null || arr === 0) {
    return 'No ARR'
  }
  return `${formatCurrency(arr)} ARR`
}

/**
 * Formats renewal date as relative or absolute date.
 * Returns urgency information for styling.
 */
function formatRenewalDate(dateStr: string | null | undefined): { text: string; isUrgent: boolean } {
  if (!dateStr) return { text: '-', isUrgent: false }

  const date = new Date(dateStr)
  const now = new Date()
  const diffMs = date.getTime() - now.getTime()
  const diffDays = Math.ceil(diffMs / 86400000)

  if (diffDays <= 0) return { text: 'Past due', isUrgent: true }
  if (diffDays <= 30) return { text: `${diffDays}d`, isUrgent: true }
  if (diffDays <= 60) return { text: `${diffDays}d`, isUrgent: false }
  return {
    text: date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' }),
    isUrgent: false
  }
}

/**
 * Maps health status to CSS indicator class.
 */
function getHealthIndicatorClass(status: InsightsAccount['health']): string {
  switch (status) {
    case 'at_risk':
      return 'indicator-critical'
    case 'needs_attention':
      return 'indicator-warning'
    case 'healthy':
      return 'indicator-healthy'
    default:
      return 'bg-muted-foreground/30'
  }
}

function getModalTypeForSource(sourceType?: string): 'email' | 'meeting' | 'ticket' | 'call' | null {
  switch (sourceType) {
    case 'gmail_email':
      return 'email'
    case 'calendar_event':
      return 'meeting'
    case 'zendesk_comment':
      return 'ticket'
    case 'gong_call':
      return 'call'
    default:
      return null
  }
}

/**
 * MatchCell component for displaying match context and snippets.
 * Shows match count badge for semantic search results with expandable snippets.
 */
function MatchCell({ account }: { account: InsightsAccount }) {
  const [expanded, setExpanded] = useState(false)
  const hasSnippets = account.topSnippets && account.topSnippets.length > 0
  const matchCount = account.matchCount

  // For semantic search results with snippets
  if (hasSnippets) {
    return (
      <div className="max-w-[280px]">
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation()
            setExpanded(!expanded)
          }}
          className="flex items-center gap-1.5 text-sm text-muted-foreground/80 hover:text-foreground transition-colors"
        >
          <MessageSquareText className="h-3.5 w-3.5 shrink-0" />
          <span className="font-medium text-accent">
            {matchCount ?? account.topSnippets!.length} match{(matchCount ?? account.topSnippets!.length) !== 1 ? 'es' : ''}
          </span>
          {expanded ? (
            <ChevronUp className="h-3.5 w-3.5 shrink-0" />
          ) : (
            <ChevronDown className="h-3.5 w-3.5 shrink-0" />
          )}
        </button>

        {expanded && (
          <div className="mt-2 space-y-1.5">
            {account.topSnippets!.slice(0, 3).map((snippet, idx) => (
              <div
                key={idx}
                className="text-xs text-muted-foreground/70 bg-muted/30 rounded px-2 py-1.5 line-clamp-2"
                title={snippet}
              >
                "{snippet}"
              </div>
            ))}
          </div>
        )}
      </div>
    )
  }

  // For filter-based results with match context
  if (account.matchContext) {
    return (
      <span
        className="text-sm text-muted-foreground/80 line-clamp-1 max-w-[200px]"
        title={account.matchContext}
      >
        {account.matchContext}
      </span>
    )
  }

  // No match info
  return <span className="text-sm text-muted-foreground/50">-</span>
}

/**
 * Displays a table of account results from insights queries.
 * Supports clickable rows that navigate to account detail pages.
 * Follows accessibility requirements (WCAG 2.1 AA).
 */
export function AccountResultsTable({ accounts, totalCount, isLoading }: AccountResultsTableProps) {
  const rowAnimation = useStaggeredAnimation(100, 40, 'animate-fade-up')
  const tableRef = useRef<HTMLTableElement>(null)
  const focusedRowRef = useRef<number>(-1)

  // Handle row click navigation
  const handleRowClick = useCallback((account: InsightsAccount) => {
    const openInNewTab = (url: string) => {
      window.open(url, '_blank', 'noopener')
    }
    if (account.matchInteractionId && account.matchSourceType) {
      const modalType = getModalTypeForSource(account.matchSourceType)
      if (modalType) {
        const params = new URLSearchParams()
        params.set('modal', modalType)
        params.set('itemId', account.matchInteractionId)

        if (modalType === 'call' && account.matchStartMs != null) {
          params.set('highlightTimeMs', String(account.matchStartMs))
        } else if (modalType === 'email' && account.topSnippets?.[0]) {
          params.set('highlightText', account.topSnippets[0])
        } else if (modalType === 'call' && account.topSnippets?.[0]) {
          params.set('highlightText', account.topSnippets[0])
        }

        openInNewTab(`/accounts/${account.id}/overview?${params.toString()}`)
        return
      }
    }
    openInNewTab(`/accounts/${account.id}/overview`)
  }, [])

  // Handle keyboard navigation
  const handleKeyDown = useCallback((e: React.KeyboardEvent, account: InsightsAccount, index: number) => {
    const tbody = tableRef.current?.querySelector('tbody')
    const rows = tbody?.querySelectorAll('tr')

    switch (e.key) {
      case 'Enter':
      case ' ':
        e.preventDefault()
        handleRowClick(account)
        break
      case 'ArrowDown':
        e.preventDefault()
        if (rows && index < rows.length - 1) {
          (rows[index + 1] as HTMLElement).focus()
          focusedRowRef.current = index + 1
        }
        break
      case 'ArrowUp':
        e.preventDefault()
        if (rows && index > 0) {
          (rows[index - 1] as HTMLElement).focus()
          focusedRowRef.current = index - 1
        }
        break
    }
  }, [handleRowClick])

  const displayCount = totalCount ?? accounts.length

  // Return null if no accounts and not loading
  if (accounts.length === 0 && !isLoading) {
    return null
  }

  return (
    <div className="mt-3 glass-card rounded-xl overflow-hidden">
      {/* Header with count */}
      <div className="px-4 py-2.5 border-b border-border/30">
        {isLoading ? (
          <div className="h-4 w-28 bg-muted-foreground/20 rounded animate-pulse" />
        ) : (
          <p className="text-sm font-medium text-foreground/90">
            Found {displayCount} account{displayCount !== 1 ? 's' : ''}
          </p>
        )}
      </div>

      {/* Table */}
      <div className="overflow-x-auto">
        <table ref={tableRef} className="w-full">
          <thead>
            <tr className="border-b border-border/30">
              <th className="px-4 py-2.5 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground">
                Account
              </th>
              <th className="px-3 py-2.5 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden sm:table-cell">
                ARR
              </th>
              <th className="px-3 py-2.5 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground">
                Products Owned
              </th>
              <th className="px-3 py-2.5 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden md:table-cell">
                Renewal
              </th>
              <th className="px-3 py-2.5 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden lg:table-cell">
                Match
              </th>
              <th className="px-2 py-2.5 w-8"></th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border/20">
            {isLoading ? (
              <>
                <SkeletonRow />
                <SkeletonRow />
                <SkeletonRow />
              </>
            ) : accounts.map((account, index) => {
              const animProps = rowAnimation.getProps(index)
              const renewal = formatRenewalDate(account.renewalDate)

              return (
                <tr
                  key={account.id}
                  tabIndex={0}
                  role="button"
                  aria-label={`View ${account.name}`}
                  className={`table-row-hover cursor-pointer group focus:outline-none focus-visible:ring-2 focus-visible:ring-primary/50 focus-visible:ring-inset ${animProps.className}`}
                  style={animProps.style}
                  onClick={() => handleRowClick(account)}
                  onKeyDown={(e) => handleKeyDown(e, account, index)}
                >
                  {/* Account Name with Health Indicator */}
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-2.5">
                      <span
                        className={`h-2.5 w-2.5 rounded-full shrink-0 ${getHealthIndicatorClass(account.health)}`}
                        aria-hidden="true"
                      />
                      <span className="font-medium text-foreground/90 group-hover:text-foreground transition-colors truncate max-w-[200px]">
                        {account.name}
                      </span>
                    </div>
                  </td>

                  {/* ARR */}
                  <td className="px-3 py-3 hidden sm:table-cell">
                    <span className="text-sm text-muted-foreground">
                      {formatArr(account.arr)}
                    </span>
                  </td>

                  {/* Products Owned */}
                  <td className="px-3 py-3">
                    <span className="text-sm text-muted-foreground line-clamp-2">
                      {account.productsOwned && account.productsOwned.length > 0
                        ? account.productsOwned.join(', ')
                        : '-'}
                    </span>
                  </td>

                  {/* Renewal Date */}
                  <td className="px-3 py-3 hidden md:table-cell">
                    <span
                      className={`text-sm ${
                        renewal.isUrgent ? 'text-amber-400 font-medium' : 'text-muted-foreground'
                      }`}
                    >
                      {renewal.text}
                    </span>
                  </td>

                  {/* Match Context / Snippets */}
                  <td className="px-3 py-3 hidden lg:table-cell">
                    <MatchCell account={account} />
                  </td>

                  {/* Arrow */}
                  <td className="px-2 py-3">
                    <ArrowRight
                      className="h-4 w-4 text-muted-foreground opacity-0 -translate-x-1 transition-all group-hover:opacity-100 group-hover:translate-x-0 group-focus-visible:opacity-100 group-focus-visible:translate-x-0"
                      aria-hidden="true"
                    />
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
    </div>
  )
}
