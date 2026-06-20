import { useQuery, keepPreviousData } from '@tanstack/react-query'
import { api } from '@/api/client'
import { useDashboardFilters } from '@/hooks/useDashboardFilters'
import { InlineFilterBar } from '@/components/dashboard/InlineFilterBar'
import { DashboardEmptyState } from '@/components/dashboard/DashboardEmptyState'
import { PortfolioHealthBanner } from '@/components/home/PortfolioHealthBanner'
import { UpcomingSection } from '@/components/home/ActionRequiredSection'
import { AtRiskAccountsTable } from '@/components/home/AtRiskAccountsTable'
import { RenewalsPipeline } from '@/components/home/RenewalsPipeline'
import { AssessmentDiscrepancies } from '@/components/home/AssessmentDiscrepancies'
import { DigestSection } from '@/components/home/DigestSection'

export function HomePage() {
  // Get filter state from URL
  const { viewId, days, start, end, getFilterDescription, clearAllFilters } = useDashboardFilters()

  const { data: dashboard, isLoading, isFetching, error } = useQuery({
    queryKey: ['csmDashboard', { viewId, days, start, end }],
    queryFn: () =>
      api.getCsmDashboard({
        viewId: viewId ?? undefined,
        days: days ?? undefined,
        start: start ?? undefined,
        end: end ?? undefined,
      }),
    refetchInterval: 60000,
    placeholderData: keepPreviousData,
  })

  // Only show loading spinner on initial load, not during background refetches
  if (isLoading && !dashboard) {
    return (
      <div className="flex h-[60vh] items-center justify-center">
        <div className="flex flex-col items-center gap-4">
          {/* Animated loading spinner */}
          <div className="relative h-12 w-12">
            <div className="absolute inset-0 rounded-full border-2 border-violet-500/20" />
            <div className="absolute inset-0 rounded-full border-2 border-transparent border-t-violet-500 animate-spin" />
            <div className="absolute inset-2 rounded-full border-2 border-transparent border-t-violet-400/60 animate-spin" style={{ animationDuration: '1.5s', animationDirection: 'reverse' }} />
          </div>
          <p className="text-sm text-muted-foreground animate-pulse">Loading your portfolio...</p>
        </div>
      </div>
    )
  }

  if (error || !dashboard) {
    return (
      <div className="flex h-[60vh] items-center justify-center">
        <div className="text-center glass-card rounded-xl p-8 max-w-md">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-red-500/10 ring-1 ring-red-500/20 mb-4">
            <svg className="h-5 w-5 text-red-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
            </svg>
          </div>
          <h3 className="font-display font-semibold text-lg text-red-400 mb-2">
            Failed to load dashboard
          </h3>
          <p className="text-sm text-muted-foreground">
            {error instanceof Error ? error.message : 'An unknown error occurred'}
          </p>
        </div>
      </div>
    )
  }

  // Detect if dashboard is empty due to filters (Story 3.3)
  // Only show empty state when:
  // 1. Filters ARE applied (hasFilters === true)
  // 2. AND result is empty (isEmptyDashboard === true)
  const hasFilters = !!viewId || !!days || !!start || !!end
  const isEmptyDashboard = dashboard.portfolioSummary?.totalAccounts === 0
  const showEmptyState = hasFilters && isEmptyDashboard

  return (
    <div className="space-y-8 pb-8">
      {/* Inline Filter Bar */}
      <InlineFilterBar isFetching={isFetching} />

      {/* Empty state: show when filters applied AND no results */}
      {showEmptyState ? (
        <DashboardEmptyState
          filterDescription={getFilterDescription()}
          onClearFilters={clearAllFilters}
        />
      ) : (
        <>
          {/* Compact portfolio strip */}
          <PortfolioHealthBanner summary={dashboard.portfolioSummary} compact />

          {/* What's new — the digest owns the page */}
          <DigestSection />

          {/* Below the fold: condensed dashboard */}
          <div className="grid gap-6 lg:grid-cols-2">
            <UpcomingSection actionItems={dashboard.actionItems} />
            <RenewalsPipeline
              pipeline={dashboard.renewalsPipeline}
              sentimentPipeline={dashboard.sentimentRenewalsPipeline}
            />
          </div>

          {/* Assessment Discrepancies - Where CSM and Sentiment disagree */}
          {dashboard.healthMismatches && dashboard.healthMismatches.length > 0 && (
            <AssessmentDiscrepancies
              healthMismatches={dashboard.healthMismatches}
              allMismatches={dashboard.allMismatches}
            />
          )}

          {/* At-Risk Accounts Table */}
          <AtRiskAccountsTable accounts={dashboard.atRiskAccounts} />
        </>
      )}

      {/* Decorative background elements */}
      <div className="fixed inset-0 -z-10 overflow-hidden pointer-events-none">
        <div className="absolute -top-1/4 -right-1/4 h-1/2 w-1/2 rounded-full bg-violet-500/3 blur-3xl" />
        <div className="absolute -bottom-1/4 -left-1/4 h-1/2 w-1/2 rounded-full bg-blue-500/3 blur-3xl" />
      </div>
    </div>
  )
}
