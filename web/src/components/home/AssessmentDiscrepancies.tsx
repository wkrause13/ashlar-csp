import { useState } from 'react'
import type { HealthMismatch } from '@/api/types'
import { AlertTriangle, ChevronRight, Filter } from 'lucide-react'
import { Link } from 'react-router-dom'
import { useAnimateOnce } from '@/hooks/useAnimateOnce'
import { Switch } from '@/components/ui/switch'
import { Label } from '@/components/ui/label'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"

interface AssessmentDiscrepanciesProps {
  healthMismatches: HealthMismatch[]
  allMismatches?: HealthMismatch[] // Optional: all mismatches including non-renewals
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

function StatusBadge({ status, score, sentiment }: { status: string; score?: number | null; sentiment?: number }) {
  const colors = {
    'at_risk': 'bg-red-500/20 text-red-400 ring-red-500/30',
    'needs_attention': 'bg-amber-500/20 text-amber-400 ring-amber-500/30',
    'healthy': 'bg-emerald-500/20 text-emerald-400 ring-emerald-500/30',
  }

  const labels = {
    'at_risk': 'At Risk',
    'needs_attention': 'Attention',
    'healthy': 'Healthy',
  }

  const colorClass = colors[status as keyof typeof colors] || colors.healthy
  const label = labels[status as keyof typeof labels] || status

  return (
    <span className={`inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-[10px] font-medium ring-1 ${colorClass}`}>
      {label}
      {score !== undefined && score !== null && <span className="opacity-70">({score})</span>}
      {sentiment !== undefined && <span className="opacity-70">({sentiment > 0 ? '+' : ''}{sentiment.toFixed(2)})</span>}
    </span>
  )
}

export function AssessmentDiscrepancies({ healthMismatches, allMismatches }: AssessmentDiscrepanciesProps) {
  const [showAllAccounts, setShowAllAccounts] = useState(false)
  const cardAnimation = useAnimateOnce('animate-fade-up', 300)

  // Use all mismatches if showing all accounts and data is available
  const mismatches = showAllAccounts && allMismatches ? allMismatches : healthMismatches

  if (mismatches.length === 0 && healthMismatches.length === 0) {
    return null
  }

  // Calculate total ARR at risk from discrepancies
  const totalDiscrepancyArr = mismatches.reduce((sum, m) => sum + m.arr, 0)

  // Count by type
  const csmHigherCount = mismatches.filter(m =>
    (m.csmStatus === 'healthy' || m.csmStatus === 'needs_attention') && m.sentimentStatus === 'at_risk'
  ).length
  const sentimentHigherCount = mismatches.filter(m =>
    m.csmStatus === 'at_risk' && (m.sentimentStatus === 'healthy' || m.sentimentStatus === 'needs_attention')
  ).length

  return (
    <div
      className={`glass-card rounded-xl overflow-hidden ${cardAnimation.className}`}
      style={cardAnimation.style}
    >
      {/* Header */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between border-b border-border/50 px-5 py-4">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-orange-500/25 to-orange-600/10 ring-1 ring-orange-500/30">
            <AlertTriangle className="h-4 w-4 text-orange-400" />
          </div>
          <div>
            <h3 className="font-display font-semibold text-lg tracking-tight">Assessment Discrepancies</h3>
            <p className="text-xs text-muted-foreground">
              {mismatches.length} accounts where CSM health and sentiment disagree
            </p>
          </div>
        </div>

        <div className="flex items-center gap-4">
          {/* Toggle for renewals only vs all */}
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <div className="flex items-center gap-2">
                  <Filter className="h-3.5 w-3.5 text-muted-foreground" />
                  <Label htmlFor="show-all" className="text-xs text-muted-foreground cursor-pointer">
                    Renewals only
                  </Label>
                  <Switch
                    id="show-all"
                    checked={showAllAccounts}
                    onCheckedChange={setShowAllAccounts}
                    disabled={!allMismatches}
                    className="data-[state=checked]:bg-orange-500"
                  />
                  <Label htmlFor="show-all" className="text-xs text-muted-foreground cursor-pointer">
                    All accounts
                  </Label>
                </div>
              </TooltipTrigger>
              <TooltipContent side="bottom">
                <p className="text-xs">
                  {allMismatches
                    ? "Toggle between renewal accounts and all accounts with discrepancies"
                    : "All accounts data not yet available"}
                </p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>

          {/* ARR summary */}
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-orange-500/10 ring-1 ring-orange-500/20">
            <span className="text-sm font-medium text-orange-300">
              {formatCurrency(totalDiscrepancyArr)} ARR
            </span>
          </div>
        </div>
      </div>

      {/* Summary stats */}
      <div className="flex items-center gap-4 px-5 py-3 border-b border-border/30 bg-muted/20">
        <div className="flex items-center gap-2">
          <span className="h-2 w-2 rounded-full bg-amber-500" />
          <span className="text-xs text-muted-foreground">
            <span className="font-medium text-foreground">{csmHigherCount}</span> CSM optimistic
          </span>
        </div>
        <div className="flex items-center gap-2">
          <span className="h-2 w-2 rounded-full bg-blue-500" />
          <span className="text-xs text-muted-foreground">
            <span className="font-medium text-foreground">{sentimentHigherCount}</span> Sentiment optimistic
          </span>
        </div>
      </div>

      {/* Accounts list */}
      <div className="divide-y divide-border/20 max-h-[400px] overflow-y-auto overscroll-contain">
        {mismatches.map((mismatch) => (
          <Link
            key={mismatch.id}
            to={`/accounts/${mismatch.id}`}
            className="flex items-center justify-between p-4 hover:bg-muted/30 transition-colors duration-150 group"
          >
            <div className="flex items-center gap-3 min-w-0">
              <div className="min-w-0">
                <div className="text-sm font-medium truncate max-w-[180px]">
                  {mismatch.name}
                </div>
                <div className="text-[11px] text-muted-foreground">
                  {mismatch.nextRenewal
                    ? `Renews ${new Date(mismatch.nextRenewal).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })}`
                    : 'No upcoming renewal'}
                </div>
              </div>
            </div>

            <div className="flex items-center gap-4 shrink-0">
              {/* CSM Status */}
              <div className="text-right">
                <div className="text-[10px] text-muted-foreground mb-0.5">CSM Score</div>
                <StatusBadge status={mismatch.csmStatus} score={mismatch.csmHealthScore} />
              </div>

              {/* Mismatch indicator */}
              <div className="text-muted-foreground/40 text-lg font-light">≠</div>

              {/* Sentiment Status */}
              <div className="text-right">
                <div className="text-[10px] text-muted-foreground mb-0.5">Sentiment</div>
                <StatusBadge status={mismatch.sentimentStatus} sentiment={mismatch.avgSentiment} />
              </div>

              {/* ARR */}
              <div className="w-16 text-right">
                <div className="text-xs font-mono font-medium text-muted-foreground">
                  {formatCurrency(mismatch.arr)}
                </div>
              </div>

              {/* Arrow */}
              <ChevronRight className="h-4 w-4 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity duration-150" />
            </div>
          </Link>
        ))}

        {mismatches.length === 0 && (
          <div className="py-8 text-center">
            <p className="text-sm text-muted-foreground">
              No discrepancies found {showAllAccounts ? '' : 'for upcoming renewals'}
            </p>
          </div>
        )}
      </div>
    </div>
  )
}
