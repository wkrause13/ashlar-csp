import { useNavigate } from 'react-router-dom'
import type { DashboardAtRiskAccount } from '@/api/types'
import { AlertTriangle, ArrowRight, Clock, Calendar, TrendingDown, Info } from 'lucide-react'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { useAnimateOnce, useStaggeredAnimation } from '@/hooks/useAnimateOnce'

interface AtRiskAccountsTableProps {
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

function formatLastTouch(dateStr: string | null): { text: string; isStale: boolean } {
  if (!dateStr) return { text: 'Never', isStale: true }

  const date = new Date(dateStr)
  const now = new Date()
  const diffMs = now.getTime() - date.getTime()
  const diffDays = Math.floor(diffMs / 86400000)

  if (diffDays === 0) return { text: 'Today', isStale: false }
  if (diffDays === 1) return { text: '1d ago', isStale: false }
  if (diffDays < 14) return { text: `${diffDays}d ago`, isStale: false }
  if (diffDays < 30) return { text: `${Math.floor(diffDays / 7)}w ago`, isStale: false }
  if (diffDays < 45) return { text: `${Math.floor(diffDays / 7)}w ago`, isStale: true }
  return { text: `${Math.floor(diffDays / 30)}mo ago`, isStale: true }
}

function formatRenewalDate(dateStr: string | null): { text: string; isUrgent: boolean } {
  if (!dateStr) return { text: '-', isUrgent: false }

  const date = new Date(dateStr)
  const now = new Date()
  const diffMs = date.getTime() - now.getTime()
  const diffDays = Math.ceil(diffMs / 86400000)

  if (diffDays <= 0) return { text: 'Past due', isUrgent: true }
  if (diffDays <= 30) return { text: `${diffDays}d`, isUrgent: true }
  if (diffDays <= 60) return { text: `${diffDays}d`, isUrgent: false }
  return { text: date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' }), isUrgent: false }
}

export function AtRiskAccountsTable({ accounts }: AtRiskAccountsTableProps) {
  const navigate = useNavigate()
  const cardAnimation = useAnimateOnce('animate-fade-up', 250)
  const rowAnimation = useStaggeredAnimation(300, 50, 'animate-fade-up')

  if (accounts.length === 0) {
    return null
  }

  // Calculate total ARR at risk
  const totalArrAtRisk = accounts.reduce((sum, acc) => sum + acc.arr, 0)

  return (
    <div
      className={`glass-card rounded-xl overflow-hidden ${cardAnimation.className}`}
      style={cardAnimation.style}
    >
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between border-b border-border/50 px-5 py-4">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-red-500/25 to-red-600/10 ring-1 ring-red-500/30">
            <TrendingDown className="h-4 w-4 text-red-400" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h3 className="font-display font-semibold text-lg tracking-tight">Accounts Needing Attention</h3>
              <TooltipProvider>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Info className="h-4 w-4 text-muted-foreground cursor-help hover:text-foreground transition-colors" />
                  </TooltipTrigger>
                  <TooltipContent className="max-w-xs p-3 bg-popover/95 backdrop-blur-sm border-border/50 shadow-xl z-[100]">
                    <div className="space-y-2">
                      <p className="font-medium text-sm">Inclusion Criteria</p>
                      <p className="text-xs text-muted-foreground leading-relaxed">
                        Accounts appear here if they meet any of the following:
                      </p>
                      <ul className="text-xs text-muted-foreground list-disc list-inside space-y-1">
                        <li>CSM Health Score of 3 or less</li>
                        <li>Negative average sentiment</li>
                        <li>Significant declining sentiment trend</li>
                        <li>Churn flag, critical tickets, or stalled production</li>
                      </ul>
                    </div>
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            </div>
            <p className="text-xs text-muted-foreground">
              {accounts.length} accounts with risk signals
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-red-500/10 ring-1 ring-red-500/20">
          <AlertTriangle className="h-3.5 w-3.5 text-red-400" />
          <span className="text-sm font-medium text-red-300">
            {formatCurrency(totalArrAtRisk)} ARR at risk
          </span>
        </div>
      </div>

      {/* Table */}
      <div className="overflow-x-auto">
        <table className="w-full">
          <thead>
            <tr className="border-b border-border/30">
              <th className="px-5 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground">
                Account
              </th>
              <th className="px-4 py-3 text-right text-xs font-medium uppercase tracking-wider text-muted-foreground">
                ARR
              </th>
              <th className="px-4 py-3 text-center text-xs font-medium uppercase tracking-wider text-muted-foreground hidden sm:table-cell">
                <div className="flex items-center justify-center gap-1">
                  <TrendingDown className="h-3 w-3" />
                  Sentiment
                </div>
              </th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden md:table-cell">
                Risk Signals
              </th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden lg:table-cell">
                <div className="flex items-center gap-1">
                  <Clock className="h-3 w-3" />
                  Last Touch
                </div>
              </th>
              <th className="px-4 py-3 text-left text-xs font-medium uppercase tracking-wider text-muted-foreground hidden xl:table-cell">
                <div className="flex items-center gap-1">
                  <Calendar className="h-3 w-3" />
                  Renewal
                </div>
              </th>
              <th className="px-4 py-3 w-10"></th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border/20">
            {accounts.map((account, index) => {
              const lastTouch = formatLastTouch(account.lastTouch)
              const renewal = formatRenewalDate(account.nextRenewal)
              const animProps = rowAnimation.getProps(index)

              return (
                <tr
                  key={account.id}
                  className={`table-row-hover cursor-pointer group ${animProps.className}`}
                  style={animProps.style}
                  onClick={() => navigate(`/accounts/${account.id}`)}
                >
                  <td className="px-5 py-3.5">
                    <div className="flex items-center gap-3">
                      <span
                        className={`h-2.5 w-2.5 rounded-full shrink-0 ${
                          account.healthStatus === 'at_risk'
                            ? 'indicator-critical'
                            : 'indicator-warning'
                        }`}
                      />
                      <span className="font-medium text-foreground/90 group-hover:text-foreground transition-colors">
                        {account.name}
                      </span>
                    </div>
                  </td>
                  <td className="px-4 py-3.5 text-right">
                    <span className="font-mono text-sm font-medium text-foreground/80">
                      {formatCurrency(account.arr)}
                    </span>
                  </td>
                  <td className="px-4 py-3.5 text-center hidden sm:table-cell">
                    {account.avgSentiment !== undefined ? (
                      <div className="flex flex-col items-center gap-0.5">
                        <span
                          className={`text-sm font-mono font-medium ${
                            account.avgSentiment <= -0.3
                              ? 'text-red-400'
                              : account.avgSentiment <= 0
                              ? 'text-amber-400'
                              : 'text-emerald-400'
                          }`}
                        >
                          {account.avgSentiment > 0 ? '+' : ''}{account.avgSentiment.toFixed(2)}
                        </span>
                        {/* Sentiment bar visualization */}
                        <div className="w-12 h-1.5 bg-secondary/50 rounded-full overflow-hidden">
                          <div
                            className={`h-full rounded-full ${
                              account.avgSentiment <= -0.3
                                ? 'bg-red-500'
                                : account.avgSentiment <= 0
                                ? 'bg-amber-500'
                                : 'bg-emerald-500'
                            }`}
                            style={{
                              width: `${Math.min(Math.abs(account.avgSentiment) * 100, 100)}%`,
                            }}
                          />
                        </div>
                      </div>
                    ) : (
                      <span className="text-xs text-muted-foreground/50">—</span>
                    )}
                  </td>
                  <td className="px-4 py-3.5 hidden md:table-cell">
                    <div className="flex flex-wrap gap-1.5">
                      {account.riskSignals.slice(0, 2).map((signal, idx) => {
                        const isCritical = signal.includes('Churn') || signal.includes('Critical')
                        return (
                          <span
                            key={idx}
                            className={`inline-flex items-center px-2 py-0.5 rounded-md text-xs font-medium ring-1 ${
                              isCritical
                                ? 'bg-red-500/10 text-red-400 ring-red-500/25'
                                : 'bg-amber-500/10 text-amber-400 ring-amber-500/25'
                            }`}
                          >
                            {signal}
                          </span>
                        )
                      })}
                      {account.riskSignals.length > 2 && (
                        <span className="inline-flex items-center px-2 py-0.5 rounded-md text-xs font-medium bg-secondary/50 text-muted-foreground ring-1 ring-border/50">
                          +{account.riskSignals.length - 2}
                        </span>
                      )}
                    </div>
                  </td>
                  <td className="px-4 py-3.5 hidden lg:table-cell">
                    <span
                      className={`text-sm ${
                        lastTouch.isStale ? 'text-red-400' : 'text-muted-foreground'
                      }`}
                    >
                      {lastTouch.text}
                    </span>
                  </td>
                  <td className="px-4 py-3.5 hidden xl:table-cell">
                    <span
                      className={`text-sm ${
                        renewal.isUrgent ? 'text-amber-400 font-medium' : 'text-muted-foreground'
                      }`}
                    >
                      {renewal.text}
                    </span>
                  </td>
                  <td className="px-4 py-3.5">
                    <ArrowRight className="h-4 w-4 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity duration-150" />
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
