import type { DashboardAtRiskAccount } from '@/api/types'
import { Flame, ArrowRight, AlertOctagon, TrendingDown, Zap } from 'lucide-react'
import { Link } from 'react-router-dom'
import { useAnimateOnce, useStaggeredAnimation } from '@/hooks/useAnimateOnce'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"

interface HighImpactAlertsProps {
  accounts: DashboardAtRiskAccount[]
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

function getSentimentLevel(sentiment: number): {
  label: string
  color: string
  bgColor: string
  priority: 'critical' | 'high' | 'moderate'
} {
  if (sentiment <= -0.5) {
    return {
      label: 'Critical',
      color: 'text-red-400',
      bgColor: 'bg-red-500/15 ring-red-500/30',
      priority: 'critical'
    }
  }
  if (sentiment <= -0.3) {
    return {
      label: 'High',
      color: 'text-orange-400',
      bgColor: 'bg-orange-500/15 ring-orange-500/30',
      priority: 'high'
    }
  }
  return {
    label: 'Moderate',
    color: 'text-amber-400',
    bgColor: 'bg-amber-500/15 ring-amber-500/30',
    priority: 'moderate'
  }
}

export function HighImpactAlerts({ accounts }: HighImpactAlertsProps) {
  const cardAnimation = useAnimateOnce('animate-fade-up', 50)
  const alertAnimation = useStaggeredAnimation(100, 50, 'animate-slide-in')

  // Filter to accounts with negative sentiment and sort by severity
  const highImpactAccounts = accounts
    .filter(a => a.avgSentiment !== undefined && a.avgSentiment <= -0.2)
    .sort((a, b) => (a.avgSentiment ?? 0) - (b.avgSentiment ?? 0))
    .slice(0, 5)

  // Calculate total ARR at high risk
  const totalHighRiskArr = highImpactAccounts.reduce((sum, a) => sum + a.arr, 0)

  // Count by priority
  const criticalCount = highImpactAccounts.filter(a => (a.avgSentiment ?? 0) <= -0.5).length
  const highCount = highImpactAccounts.filter(a => {
    const s = a.avgSentiment ?? 0
    return s > -0.5 && s <= -0.3
  }).length

  if (highImpactAccounts.length === 0) {
    return null
  }

  return (
    <div
      className={`glass-card rounded-xl overflow-hidden ${cardAnimation.className}`}
      style={cardAnimation.style}
    >
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between border-b border-border/50 px-5 py-4">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-red-500/25 to-orange-500/15 ring-1 ring-red-500/40">
            <Flame className="h-4 w-4 text-red-400" />
          </div>
          <div>
            <h3 className="font-display font-semibold text-lg tracking-tight">High-Impact Alerts</h3>
            <p className="text-xs text-muted-foreground">
              {highImpactAccounts.length} accounts with severe negative sentiment
            </p>
          </div>
        </div>

        <div className="flex items-center gap-3">
          {/* Priority breakdown */}
          <div className="flex items-center gap-2 text-xs">
            {criticalCount > 0 && (
              <span className="flex items-center gap-1 px-2 py-1 rounded-md bg-red-500/10 text-red-400 ring-1 ring-red-500/25">
                <AlertOctagon className="h-3 w-3" />
                {criticalCount} Critical
              </span>
            )}
            {highCount > 0 && (
              <span className="flex items-center gap-1 px-2 py-1 rounded-md bg-orange-500/10 text-orange-400 ring-1 ring-orange-500/25">
                <Zap className="h-3 w-3" />
                {highCount} High
              </span>
            )}
          </div>

          {/* ARR at risk */}
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-red-500/10 ring-1 ring-red-500/20">
                  <TrendingDown className="h-3.5 w-3.5 text-red-400" />
                  <span className="text-sm font-medium text-red-300">
                    {formatCurrency(totalHighRiskArr)} at risk
                  </span>
                </div>
              </TooltipTrigger>
              <TooltipContent side="bottom">
                <p className="text-xs">Total ARR from accounts with severe negative sentiment</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
      </div>

      {/* Alerts list */}
      <div className="divide-y divide-border/20">
        {highImpactAccounts.map((account, index) => {
          const sentiment = account.avgSentiment ?? 0
          const level = getSentimentLevel(sentiment)
          const animProps = alertAnimation.getProps(index)

          return (
            <Link
              key={account.id}
              to={`/accounts/${account.id}`}
              className={`flex items-center gap-4 p-4 hover:bg-muted/30 transition-colors group ${animProps.className}`}
              style={animProps.style}
            >
              {/* Priority indicator */}
              <div className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-lg ring-1 ${level.bgColor}`}>
                {level.priority === 'critical' ? (
                  <AlertOctagon className={`h-4 w-4 ${level.color}`} />
                ) : level.priority === 'high' ? (
                  <Zap className={`h-4 w-4 ${level.color}`} />
                ) : (
                  <TrendingDown className={`h-4 w-4 ${level.color}`} />
                )}
              </div>

              {/* Account info */}
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2">
                  <span className="font-medium text-foreground/90 group-hover:text-foreground truncate">
                    {account.name}
                  </span>
                  <span className={`px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase tracking-wide ring-1 ${level.bgColor} ${level.color}`}>
                    {level.label}
                  </span>
                </div>
                <div className="flex items-center gap-3 mt-0.5">
                  <span className="text-xs text-muted-foreground">
                    {formatCurrency(account.arr)} ARR
                  </span>
                  {account.churn && (
                    <span className="text-xs text-red-400 font-medium">
                      Churn flagged
                    </span>
                  )}
                  {account.nextRenewal && (
                    <span className="text-xs text-muted-foreground">
                      Renews {new Date(account.nextRenewal).toLocaleDateString('en-US', { month: 'short', day: 'numeric' })}
                    </span>
                  )}
                </div>
              </div>

              {/* Sentiment score */}
              <div className="flex items-center gap-3 shrink-0">
                <div className="text-right">
                  <div className={`text-lg font-mono font-bold ${level.color}`}>
                    {sentiment.toFixed(2)}
                  </div>
                  <div className="text-[10px] text-muted-foreground">sentiment</div>
                </div>
                <ArrowRight className="h-4 w-4 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity duration-150" />
              </div>
            </Link>
          )
        })}
      </div>

      {/* Footer */}
      <div className="px-5 py-3 border-t border-border/30 bg-muted/10">
        <p className="text-[10px] text-muted-foreground">
          Based on 90-day weighted sentiment analysis from calls, emails, and support tickets.
          Accounts with sentiment below -0.2 require immediate attention.
        </p>
      </div>
    </div>
  )
}
