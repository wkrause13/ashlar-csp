import { useState } from 'react'
import { useQuery, keepPreviousData, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { api } from '@/api/client'
import { useDashboardFilters } from '@/hooks/useDashboardFilters'
import { InlineFilterBar } from '@/components/dashboard/InlineFilterBar'
import { DashboardEmptyState } from '@/components/dashboard/DashboardEmptyState'
import { InsightsChat } from '@/components/insights/InsightsChat'
import { Lightbulb, Building2, AlertTriangle, RefreshCw } from 'lucide-react'
import { cn } from '@/lib/utils'

function formatCurrency(value: number): string {
  if (value >= 1000000) {
    return `$${(value / 1000000).toFixed(1)}M`
  }
  if (value >= 1000) {
    return `$${(value / 1000).toFixed(0)}K`
  }
  return `$${value.toFixed(0)}`
}

export function InsightsPage() {
  // Get filter state from URL
  const { viewId, days, start, end, getFilterDescription, clearAllFilters } = useDashboardFilters()
  const queryClient = useQueryClient()
  const [isFullScreen, setIsFullScreen] = useState(false)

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
      <div className="flex h-[80vh] items-center justify-center">
        <div className="flex flex-col items-center gap-4">
          {/* Animated loading spinner */}
          <div className="relative h-12 w-12">
            <div className="absolute inset-0 rounded-full border-2 border-violet-500/20" />
            <div className="absolute inset-0 rounded-full border-2 border-transparent border-t-violet-500 animate-spin" />
            <div className="absolute inset-2 rounded-full border-2 border-transparent border-t-violet-400/60 animate-spin" style={{ animationDuration: '1.5s', animationDirection: 'reverse' }} />
          </div>
          <p className="text-sm text-muted-foreground animate-pulse">Loading insights...</p>
        </div>
      </div>
    )
  }

  // Determine degraded state (Story 4.3 AC#7)
  // If dashboard fails but we don't want to block the chat, show degraded mode
  const isDegradedMode = error && !dashboard

  // Detect if dashboard is empty due to filters
  const hasFilters = !!viewId || !!days || !!start || !!end
  const isEmptyDashboard = !isDegradedMode && dashboard?.portfolioSummary?.totalAccounts === 0
  const showEmptyState = hasFilters && isEmptyDashboard

  // Use a safe summary object for degraded mode
  const summary = isDegradedMode
    ? { totalAccounts: 0, totalArr: 0, healthyCount: 0, healthyArr: 0, needsAttentionCount: 0, needsAttentionArr: 0, atRiskCount: 0, atRiskArr: 0 }
    : dashboard?.portfolioSummary ?? { totalAccounts: 0, totalArr: 0, healthyCount: 0, healthyArr: 0, needsAttentionCount: 0, needsAttentionArr: 0, atRiskCount: 0, atRiskArr: 0 }

  // Retry handler for degraded mode
  const handleRetryDashboard = () => {
    queryClient.invalidateQueries({ queryKey: ['csmDashboard'] })
  }

  return (
    <div className="flex flex-col h-[calc(100vh-4rem)]">
      {/* Compact header bar - portfolio stats and filters in one line */}
      <div className="flex items-center justify-between gap-4 py-3 px-1 shrink-0 border-b border-border/30">
        {/* Left: Title and stats */}
        <div className="flex items-center gap-4">
          <div className="flex items-center gap-2">
            <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 ring-1 ring-violet-400/30 shadow-lg shadow-violet-500/20">
              <Lightbulb className="h-4 w-4 text-white" />
            </div>
            <h1 className="text-lg font-display font-semibold tracking-tight">AI Insights</h1>
          </div>

          {/* Portfolio Stats - compact inline */}
          {!isDegradedMode && !showEmptyState && (
            <>
              <div className="h-5 w-px bg-border/40" />
              <div className="flex items-center gap-3 text-sm">
                <Link
                  to="/data/companies"
                  className="flex items-center gap-1.5 hover:opacity-80 transition-opacity"
                >
                  <Building2 className="h-3.5 w-3.5 text-violet-400" />
                  <span className="font-semibold">{summary.totalAccounts.toLocaleString()}</span>
                  <span className="text-muted-foreground text-xs">accounts</span>
                  <span className="text-muted-foreground/60 text-xs">({formatCurrency(summary.totalArr)})</span>
                </Link>
                <div className="flex items-center gap-2">
                  <div className="flex items-center gap-1">
                    <div className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                    <span className="text-emerald-400 font-medium text-xs">{summary.healthyCount}</span>
                  </div>
                  <div className="flex items-center gap-1">
                    <div className="h-1.5 w-1.5 rounded-full bg-amber-500" />
                    <span className="text-amber-400 font-medium text-xs">{summary.needsAttentionCount}</span>
                  </div>
                  <div className="flex items-center gap-1">
                    <div className="h-1.5 w-1.5 rounded-full bg-red-500" />
                    <span className="text-red-400 font-medium text-xs">{summary.atRiskCount}</span>
                  </div>
                </div>
              </div>
            </>
          )}
        </div>

        {/* Right: Filter controls */}
        <InlineFilterBar isFetching={isFetching} />
      </div>

      {/* Empty state: show when filters applied AND no results */}
      {showEmptyState ? (
        <div className="flex-1 flex items-center justify-center">
          <DashboardEmptyState
            filterDescription={getFilterDescription()}
            onClearFilters={clearAllFilters}
          />
        </div>
      ) : (
        <div className="flex-1 min-h-0 pt-4">
          {/* Degraded mode warning - compact banner */}
          {isDegradedMode && (
            <div className="mx-1 mb-3 flex items-center gap-3 rounded-lg border border-amber-500/20 bg-amber-500/5 px-4 py-2">
              <AlertTriangle className="h-4 w-4 text-amber-400 shrink-0" />
              <p className="text-sm text-amber-400/80 flex-1">
                Portfolio data unavailable. AI chat still works.
              </p>
              <button
                onClick={handleRetryDashboard}
                className="flex items-center gap-1.5 rounded-md border border-border/50 bg-secondary/50 px-2 py-1 text-xs text-muted-foreground hover:bg-secondary/80 hover:text-foreground transition-colors"
              >
                <RefreshCw className="h-3 w-3" />
                Retry
              </button>
            </div>
          )}

          {/* AI Insights Chat - takes remaining space */}
          <div
            className={cn(
              "glass-card rounded-xl overflow-hidden transition-all duration-300 ease-out h-full mx-1",
              isFullScreen && "fixed inset-4 z-50 shadow-2xl"
            )}
          >
            <InsightsChat
              portfolioCount={summary.totalAccounts}
              isFullScreen={isFullScreen}
              onToggleFullScreen={() => setIsFullScreen(!isFullScreen)}
              viewId={viewId ?? undefined}
              days={days ?? undefined}
              start={start ?? undefined}
              end={end ?? undefined}
            />
          </div>

          {/* Fullscreen backdrop */}
          {isFullScreen && (
            <div
              className="fixed inset-0 z-40 bg-background/80 backdrop-blur-sm"
              onClick={() => setIsFullScreen(false)}
            />
          )}
        </div>
      )}

      {/* Decorative background elements */}
      <div className="fixed inset-0 -z-10 overflow-hidden pointer-events-none">
        <div className="absolute -top-1/4 -right-1/4 h-1/2 w-1/2 rounded-full bg-violet-500/3 blur-3xl" />
        <div className="absolute -bottom-1/4 -left-1/4 h-1/2 w-1/2 rounded-full bg-blue-500/3 blur-3xl" />
      </div>
    </div>
  )
}
