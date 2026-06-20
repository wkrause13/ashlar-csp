import type { RenewalsPipeline as RenewalsPipelineType } from '@/api/types'
import { RefreshCw, Clock, ArrowUpRight, HelpCircle, BarChart3, MessageSquare } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { useAnimateOnce, useStaggeredAnimation } from '@/hooks/useAnimateOnce'

interface RenewalsPipelineProps {
  pipeline: RenewalsPipelineType
  sentimentPipeline: RenewalsPipelineType
}

function formatCurrency(value: number): string {
  if (value >= 1000000) {
    return `${(value / 1000000).toFixed(1)}M`
  }
  if (value >= 1000) {
    return `${(value / 1000).toFixed(0)}K`
  }
  return `${value.toFixed(0)}`
}

interface PipelineVisualizationProps {
  pipeline: RenewalsPipelineType
  title: string
  subtitle: string
  icon: React.ReactNode
  iconColorClass: string
  helpContent: React.ReactNode
  animationDelay: number
}

function PipelineVisualization({
  pipeline,
  title,
  subtitle,
  icon,
  iconColorClass,
  helpContent,
  animationDelay
}: PipelineVisualizationProps) {
  const navigate = useNavigate()
  const barAnimation = useStaggeredAnimation(animationDelay, 30, 'animate-fade-up')

  const periods = [
    { label: '30 Days', value: '30', data: pipeline.next30Days },
    { label: '60 Days', value: '60', data: pipeline.next60Days },
    { label: '90 Days', value: '90', data: pipeline.next90Days },
    { label: '120 Days', value: '120', data: pipeline.next120Days },
  ]

  const totalArr = periods.reduce((sum, p) => sum + p.data.totalArr, 0)
  const totalAccounts = periods.reduce((sum, p) => sum + p.data.accountCount, 0)

  const handleSegmentClick = (days: string, health: string) => {
    navigate(`/data/companies?renewal_days=${days}&health_status=${health}`)
  }

  return (
    <div className="space-y-4">
      {/* Section Header */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <div className={`flex h-6 w-6 items-center justify-center rounded-md ${iconColorClass}`}>
            {icon}
          </div>
          <div>
            <h4 className="text-sm font-medium">{title}</h4>
            <p className="text-[10px] text-muted-foreground">{subtitle}</p>
          </div>
        </div>
        <div className="flex items-center gap-1.5">
          <span className="text-xs text-muted-foreground">{totalAccounts} accounts</span>
          <span className="text-sm font-semibold">{formatCurrency(totalArr)}</span>
        </div>
      </div>

      {/* Visualization */}
      <TooltipProvider>
        <div className="grid grid-cols-4 gap-3">
          {periods.map((period, index) => {
            const { healthy, atRisk, needsAttention } = period.data.healthBreakdown
            const total = period.data.totalArr
            
            // Calculate percentages for bar segments
            const healthyPct = total > 0 ? (healthy.arr / total) * 100 : 0
            const attentionPct = total > 0 ? (needsAttention.arr / total) * 100 : 0
            const riskPct = total > 0 ? (atRisk.arr / total) * 100 : 0
            const animProps = barAnimation.getProps(index)

            return (
              <div
                key={period.label}
                className={`space-y-2 ${animProps.className}`}
                style={animProps.style}
              >
                {/* Header */}
                <div className="flex flex-col">
                  <span className="text-[10px] font-medium text-muted-foreground uppercase tracking-wider">{period.label}</span>
                  <span className="text-sm font-display font-semibold">{formatCurrency(total)}</span>
                </div>

                {/* Stacked Bar */}
                <div className="h-20 w-full rounded-md bg-secondary/30 flex flex-col-reverse overflow-hidden relative group">
                  {total === 0 && (
                     <div className="absolute inset-0 flex items-center justify-center text-[10px] text-muted-foreground/50">
                        -
                     </div>
                  )}
                  
                  {/* Healthy Segment */}
                  {healthy.arr > 0 && (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <div 
                          className="w-full bg-emerald-500/80 transition-all hover:bg-emerald-500 cursor-pointer"
                          style={{ height: `${healthyPct}%` }}
                          onClick={() => handleSegmentClick(period.value, 'healthy')}
                        />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p className="font-medium">Healthy</p>
                        <p className="text-xs text-muted-foreground">{formatCurrency(healthy.arr)} ({healthy.count} accounts)</p>
                      </TooltipContent>
                    </Tooltip>
                  )}

                  {/* Needs Attention Segment */}
                  {needsAttention.arr > 0 && (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <div 
                          className="w-full bg-amber-500/80 transition-all hover:bg-amber-500 cursor-pointer"
                          style={{ height: `${attentionPct}%` }}
                          onClick={() => handleSegmentClick(period.value, 'needs_attention')}
                        />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p className="font-medium text-amber-500">Needs Attention</p>
                        <p className="text-xs text-muted-foreground">{formatCurrency(needsAttention.arr)} ({needsAttention.count} accounts)</p>
                      </TooltipContent>
                    </Tooltip>
                  )}

                  {/* At Risk Segment */}
                  {atRisk.arr > 0 && (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <div 
                          className="w-full bg-red-500/80 transition-all hover:bg-red-500 cursor-pointer"
                          style={{ height: `${riskPct}%` }}
                          onClick={() => handleSegmentClick(period.value, 'at_risk')}
                        />
                      </TooltipTrigger>
                      <TooltipContent>
                        <p className="font-medium text-red-500">At Risk</p>
                        <p className="text-xs text-muted-foreground">{formatCurrency(atRisk.arr)} ({atRisk.count} accounts)</p>
                      </TooltipContent>
                    </Tooltip>
                  )}
                </div>

                {/* Risk Indicator (only if risk present) */}
                <div className="h-3 flex items-center gap-1">
                  {atRisk.count > 0 && (
                    <span className="text-[9px] text-red-400 font-medium flex items-center gap-1">
                      <span className="h-1 w-1 rounded-full bg-red-500 animate-pulse" />
                      {atRisk.count} Risk
                    </span>
                  )}
                </div>
              </div>
            )
          })}
        </div>

        {/* Help tooltip */}
        <div className="flex items-center justify-end pt-1">
          <Tooltip>
            <TooltipTrigger asChild>
              <button className="flex items-center gap-1 text-[10px] text-muted-foreground hover:text-foreground transition-colors">
                <HelpCircle className="h-3 w-3" />
                <span>Criteria</span>
              </button>
            </TooltipTrigger>
            <TooltipContent side="top" className="max-w-xs">
              {helpContent}
            </TooltipContent>
          </Tooltip>
        </div>
      </TooltipProvider>
    </div>
  )
}

export function RenewalsPipeline({ pipeline, sentimentPipeline }: RenewalsPipelineProps) {
  const cardAnimation = useAnimateOnce('animate-fade-up', 150)

  const periods = [
    { label: '30 Days', value: '30', data: pipeline.next30Days },
    { label: '60 Days', value: '60', data: pipeline.next60Days },
    { label: '90 Days', value: '90', data: pipeline.next90Days },
    { label: '120 Days', value: '120', data: pipeline.next120Days },
  ]

  const totalArr = periods.reduce((sum, p) => sum + p.data.totalArr, 0)
  const totalAccounts = periods.reduce((sum, p) => sum + p.data.accountCount, 0)

  if (totalAccounts === 0) {
    return (
      <div
        className={`glass-card rounded-xl ${cardAnimation.className}`}
        style={cardAnimation.style}
      >
        <div className="flex items-center gap-3 border-b border-border/50 px-5 py-4">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500/20 to-violet-600/10 ring-1 ring-violet-500/30">
            <RefreshCw className="h-4 w-4 text-violet-400" />
          </div>
          <h3 className="font-display font-semibold text-lg tracking-tight">Renewals Pipeline</h3>
        </div>
        <div className="p-5">
          <div className="py-8 text-center">
            <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-violet-500/10 ring-1 ring-violet-500/20 mb-3">
              <Clock className="h-5 w-5 text-violet-400/60" />
            </div>
            <p className="text-sm text-muted-foreground">No renewals in the next 120 days</p>
          </div>
        </div>
      </div>
    )
  }

  const csmHelpContent = (
    <div className="space-y-2 text-xs">
      <p className="font-medium text-foreground">CSM Health Score</p>
      <div className="space-y-1">
        <div className="flex gap-2">
          <div className="h-2 w-2 rounded-full bg-emerald-500 mt-1 shrink-0" />
          <span><span className="text-emerald-400">Healthy:</span> Score 4-5</span>
        </div>
        <div className="flex gap-2">
          <div className="h-2 w-2 rounded-full bg-amber-500 mt-1 shrink-0" />
          <span><span className="text-amber-400">Needs Attention:</span> Score 3</span>
        </div>
        <div className="flex gap-2">
          <div className="h-2 w-2 rounded-full bg-red-500 mt-1 shrink-0" />
          <span><span className="text-red-400">At Risk:</span> Score 1-2</span>
        </div>
      </div>
    </div>
  )

  const sentimentHelpContent = (
    <div className="space-y-2 text-xs">
      <p className="font-medium text-foreground">Sentiment Analysis</p>
      <div className="space-y-1">
        <div className="flex gap-2">
          <div className="h-2 w-2 rounded-full bg-emerald-500 mt-1 shrink-0" />
          <span><span className="text-emerald-400">Healthy:</span> Positive/neutral sentiment</span>
        </div>
        <div className="flex gap-2">
          <div className="h-2 w-2 rounded-full bg-amber-500 mt-1 shrink-0" />
          <span><span className="text-amber-400">Needs Attention:</span> Slightly negative trend</span>
        </div>
        <div className="flex gap-2">
          <div className="h-2 w-2 rounded-full bg-red-500 mt-1 shrink-0" />
          <span><span className="text-red-400">At Risk:</span> Strongly negative sentiment</span>
        </div>
      </div>
      <p className="text-muted-foreground/80 text-[10px] pt-1 border-t border-border/50">
        Based on 90-day weighted sentiment from calls, emails, and tickets.
      </p>
    </div>
  )

  return (
    <div
      className={`glass-card rounded-xl overflow-hidden ${cardAnimation.className}`}
      style={cardAnimation.style}
    >
      {/* Header */}
      <div className="flex items-center justify-between border-b border-border/50 px-5 py-4">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500/20 to-violet-600/10 ring-1 ring-violet-500/30">
            <RefreshCw className="h-4 w-4 text-violet-400" />
          </div>
          <div>
            <h3 className="font-display font-semibold text-lg tracking-tight">Renewals Pipeline</h3>
            <p className="text-xs text-muted-foreground">{totalAccounts} accounts renewing</p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <ArrowUpRight className="h-4 w-4 text-violet-400" />
          <span className="metric-value text-lg text-violet-300">{formatCurrency(totalArr)}</span>
        </div>
      </div>

      {/* Pipeline Visualizations */}
      <div className="p-5 space-y-6">
        {/* CSM Health Score Pipeline */}
        <PipelineVisualization
          pipeline={pipeline}
          title="By CSM Health Score"
          subtitle="Manual health assessments"
          icon={<BarChart3 className="h-3.5 w-3.5 text-blue-400" />}
          iconColorClass="bg-blue-500/20 ring-1 ring-blue-500/30"
          helpContent={csmHelpContent}
          animationDelay={200}
        />

        {/* Divider */}
        <div className="border-t border-border/30" />

        {/* Sentiment Pipeline */}
        <PipelineVisualization
          pipeline={sentimentPipeline}
          title="By Sentiment Analysis"
          subtitle="AI-powered sentiment from interactions"
          icon={<MessageSquare className="h-3.5 w-3.5 text-purple-400" />}
          iconColorClass="bg-purple-500/20 ring-1 ring-purple-500/30"
          helpContent={sentimentHelpContent}
          animationDelay={400}
        />

        {/* Legend */}
        <div className="flex items-center justify-end gap-4 pt-2 border-t border-border/30">
          <div className="flex items-center gap-2">
            <div className="h-2 w-2 rounded-full bg-emerald-500/80" />
            <span className="text-xs text-muted-foreground">Healthy</span>
          </div>
          <div className="flex items-center gap-2">
            <div className="h-2 w-2 rounded-full bg-amber-500/80" />
            <span className="text-xs text-muted-foreground">Needs Attention</span>
          </div>
          <div className="flex items-center gap-2">
            <div className="h-2 w-2 rounded-full bg-red-500/80" />
            <span className="text-xs text-muted-foreground">At Risk</span>
          </div>
        </div>

      </div>
    </div>
  )
}
