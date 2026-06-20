import type { PortfolioSummary } from '@/api/types'
import { TrendingUp, Briefcase } from 'lucide-react'
import { useAnimateOnce, useStaggeredAnimation } from '@/hooks/useAnimateOnce'

interface PortfolioHealthBannerProps {
  summary: PortfolioSummary
  onFilterChange?: (filter: 'all' | 'at_risk' | 'needs_attention' | 'healthy') => void
  activeFilter?: 'all' | 'at_risk' | 'needs_attention' | 'healthy'
  /** Render a slim, single-row summary (for the digest homepage) instead of the full banner. */
  compact?: boolean
}

function formatCurrency(value: number): string {
  if (value >= 1000000) {
    return `$${(value / 1000000).toFixed(1)}M`
  }
  if (value >= 1000) {
    return `$${(value / 1000).toFixed(0)}K`
  }
  return `$${value.toFixed(0)}`
}

export function PortfolioHealthBanner({
  summary,
  onFilterChange,
  activeFilter = 'all',
  compact = false
}: PortfolioHealthBannerProps) {
  const bannerAnimation = useAnimateOnce('animate-fade-up', 0)
  const segmentAnimation = useStaggeredAnimation(150, 100, 'animate-fade-up')

  const segments = [
    {
      key: 'at_risk' as const,
      label: 'At Risk',
      count: summary.atRiskCount,
      arr: summary.atRiskArr,
      indicatorClass: 'indicator-critical',
      cardClass: 'risk-card-critical',
      textClass: 'text-red-400',
      accentClass: 'text-red-300',
    },
    {
      key: 'needs_attention' as const,
      label: 'Needs Attention',
      count: summary.needsAttentionCount,
      arr: summary.needsAttentionArr,
      indicatorClass: 'indicator-warning',
      cardClass: 'risk-card-warning',
      textClass: 'text-amber-400',
      accentClass: 'text-amber-300',
    },
    {
      key: 'healthy' as const,
      label: 'Healthy',
      count: summary.healthyCount,
      arr: summary.healthyArr,
      indicatorClass: 'indicator-healthy',
      cardClass: 'risk-card-healthy',
      textClass: 'text-emerald-400',
      accentClass: 'text-emerald-300',
    },
  ]

  const totalAccounts = summary.totalAccounts
  const getPercentage = (count: number) =>
    totalAccounts > 0 ? Math.round((count / totalAccounts) * 100) : 0

  if (compact) {
    return (
      <div
        className={`glass-card flex flex-wrap items-center gap-x-6 gap-y-2 rounded-xl px-5 py-3 ${bannerAnimation.className}`}
        style={bannerAnimation.style}
      >
        {/* Portfolio totals */}
        <div className="flex items-center gap-2">
          <Briefcase className="h-4 w-4 text-violet-400" />
          <span className="font-display text-sm font-semibold tracking-tight">
            {summary.totalAccounts} Accounts
          </span>
        </div>
        <div className="flex items-center gap-2">
          <TrendingUp className="h-4 w-4 text-violet-400" />
          <span className="font-display text-sm font-semibold gradient-text">
            {formatCurrency(summary.totalArr)}
          </span>
          <span className="text-xs text-muted-foreground">ARR</span>
        </div>

        {/* Health chips */}
        <div className="ml-auto flex flex-wrap items-center gap-2">
          {segments.map((segment) => (
            <span
              key={segment.key}
              className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium ${segment.cardClass} ${segment.textClass}`}
            >
              <span className={`h-2 w-2 rounded-full ${segment.indicatorClass}`} />
              {segment.count} {segment.label}
            </span>
          ))}
        </div>
      </div>
    )
  }

  return (
    <div className={`glass-card rounded-xl p-6 ${bannerAnimation.className}`} style={bannerAnimation.style}>
      {/* Header with Portfolio Summary */}
      <div className="flex flex-col gap-6 lg:flex-row lg:items-start lg:justify-between">
        {/* Left: Portfolio Overview */}
        <div className="space-y-4">
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500/20 to-violet-600/10 ring-1 ring-violet-500/30">
              <Briefcase className="h-5 w-5 text-violet-400" />
            </div>
            <div>
              <p className="text-sm text-muted-foreground font-medium tracking-wide uppercase">My Portfolio</p>
              <h3 className="text-2xl font-display font-semibold tracking-tight">{summary.totalAccounts} Accounts</h3>
            </div>
          </div>

          {/* Total ARR - Large emphasis */}
          <div className="flex items-baseline gap-3">
            <div className="flex items-center gap-2">
              <TrendingUp className="h-4 w-4 text-violet-400" />
              <span className="text-sm text-muted-foreground">Total ARR</span>
            </div>
            <span className="metric-value text-4xl gradient-text">{formatCurrency(summary.totalArr)}</span>
          </div>

          {/* Visual distribution bar */}
          <div className="w-full max-w-md">
            <div className="flex h-2.5 overflow-hidden rounded-full bg-secondary/50">
              {segments.map((segment) => {
                const percentage = getPercentage(segment.count)
                if (percentage === 0) return null
                return (
                  <div
                    key={segment.key}
                    className={`h-full ${
                      segment.key === 'at_risk' ? 'bg-red-500' :
                      segment.key === 'needs_attention' ? 'bg-amber-500' :
                      'bg-emerald-500'
                    }`}
                    style={{ width: `${percentage}%` }}
                  />
                )
              })}
            </div>
            <div className="mt-1.5 flex justify-between text-xs text-muted-foreground">
              <span>{getPercentage(summary.atRiskCount)}% at risk</span>
              <span>{getPercentage(summary.healthyCount)}% healthy</span>
            </div>
          </div>
        </div>

        {/* Right: Health Segment Cards */}
        <div className="flex flex-wrap gap-3 lg:gap-4">
          {segments.map((segment, index) => {
            const animProps = segmentAnimation.getProps(index)
            return (
            <button
              key={segment.key}
              onClick={() => onFilterChange?.(activeFilter === segment.key ? 'all' : segment.key)}
              className={`
                group relative flex flex-col items-start gap-2 rounded-xl p-4
                ${segment.cardClass}
                hover-lift
                ${activeFilter === segment.key
                  ? 'ring-2 ring-offset-2 ring-offset-background ring-violet-500/50'
                  : ''}
                ${animProps.className}
              `}
              style={{
                ...animProps.style,
                minWidth: '160px'
              }}
            >
              {/* Indicator dot with glow */}
              <div className="flex items-center gap-2">
                <span className={`h-2.5 w-2.5 rounded-full ${segment.indicatorClass}`} />
                <span className={`text-xs font-medium uppercase tracking-wider ${segment.textClass}`}>
                  {segment.label}
                </span>
              </div>

              {/* Metrics */}
              <div className="space-y-0.5">
                <p className={`metric-value text-2xl ${segment.accentClass}`}>
                  {segment.count}
                </p>
                <p className="text-sm text-muted-foreground">
                  {formatCurrency(segment.arr)} ARR
                </p>
              </div>

              {/* Percentage indicator */}
              <div className="absolute bottom-3 right-3">
                <span className={`text-lg font-display font-medium ${segment.textClass} opacity-40`}>
                  {getPercentage(segment.count)}%
                </span>
              </div>
            </button>
          )})}
        </div>
      </div>
    </div>
  )
}
