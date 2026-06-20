import { useMemo, useState } from "react"
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query"
import { AlertCircle, ChevronDown, ChevronRight, ExternalLink, Loader2, TrendingDown, X } from "lucide-react"
import { api } from "@/api/client"
import type { ChurnRiskInteraction } from "@/api/types"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"

const INTERVAL_OPTIONS = [
  { value: "24 hours", label: "24 hours" },
  { value: "48 hours", label: "48 hours" },
  { value: "7 days", label: "7 days" },
  { value: "14 days", label: "14 days" },
  { value: "30 days", label: "30 days" },
]

const THRESHOLD_OPTIONS = [
  { value: "0.8", label: "Critical", description: "Score >= 0.8" },
  { value: "0.6", label: "High+", description: "Score >= 0.6" },
  { value: "0.3", label: "Elevated+", description: "Score >= 0.3" },
]

const CHURN_SIGNAL_LABELS: Record<string, string> = {
  competitor_preference: "Competitor Preference",
  formal_evaluation: "Formal Evaluation",
  transition_planning: "Transition Planning",
  short_renewal: "Short Renewal",
  pricing_complaint: "Pricing Complaint",
}

interface ChurnCompanyGroup {
  companyId: string
  companyName: string
  interactions: ChurnRiskInteraction[]
  worstScore: number
  worstLabel: string
  allSignals: string[]
}

function groupByCompany(interactions: ChurnRiskInteraction[]): ChurnCompanyGroup[] {
  const map = new Map<string, ChurnCompanyGroup>()

  for (const interaction of interactions) {
    const key = interaction.company_id || "_unknown"
    let group = map.get(key)
    if (!group) {
      group = {
        companyId: interaction.company_id || "",
        companyName: interaction.company_name || "Unknown Account",
        interactions: [],
        worstScore: interaction.churn_risk_score,
        worstLabel: interaction.churn_risk_label,
        allSignals: [],
      }
      map.set(key, group)
    }
    group.interactions.push(interaction)
    if (interaction.churn_risk_score > group.worstScore) {
      group.worstScore = interaction.churn_risk_score
      group.worstLabel = interaction.churn_risk_label
    }
    for (const signal of interaction.churn_signals) {
      if (!group.allSignals.includes(signal)) {
        group.allSignals.push(signal)
      }
    }
  }

  // Sort groups by worst score descending (highest churn risk first)
  return Array.from(map.values()).sort((a, b) => b.worstScore - a.worstScore)
}

interface ChurnRiskInteractionsWidgetProps {
  sourceTypes: string[]
}

export function ChurnRiskInteractionsWidget({
  sourceTypes,
}: ChurnRiskInteractionsWidgetProps) {
  const [interval, setInterval] = useState("7 days")
  const [minScore, setMinScore] = useState("0.6")
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set())
  const queryClient = useQueryClient()

  const { data, isLoading, error } = useQuery({
    queryKey: ["portfolioChurnRiskInteractions", sourceTypes, interval, minScore],
    queryFn: () =>
      api.getPortfolioChurnRiskInteractions({
        interval,
        source_types: sourceTypes.length > 0 ? sourceTypes : undefined,
        limit: 30,
        min_score: parseFloat(minScore),
      }),
  })

  const dismissMutation = useMutation({
    mutationFn: (interactionId: string) =>
      api.setChurnFalsePositive(interactionId, true),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["portfolioChurnRiskInteractions"] })
    },
  })

  const interactions = data?.interactions || []
  const groups = useMemo(() => groupByCompany(interactions), [interactions])
  const thresholdLabel = THRESHOLD_OPTIONS.find(t => t.value === minScore)?.label || "Critical"

  const toggleGroup = (companyId: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev)
      if (next.has(companyId)) {
        next.delete(companyId)
      } else {
        next.add(companyId)
      }
      return next
    })
  }

  return (
    <Card className="border-orange-500/30 bg-orange-500/5">
      <CardHeader>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <TrendingDown className="h-4 w-4 text-orange-500" />
            <CardTitle className="text-base">Churn Risk Interactions</CardTitle>
          </div>
          <div className="flex items-center gap-2">
            <Select value={minScore} onValueChange={setMinScore}>
              <SelectTrigger className="h-7 w-[100px] text-xs">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {THRESHOLD_OPTIONS.map((option) => (
                  <SelectItem key={option.value} value={option.value} className="text-xs">
                    {option.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select value={interval} onValueChange={setInterval}>
              <SelectTrigger className="h-7 w-[100px] text-xs">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {INTERVAL_OPTIONS.map((option) => (
                  <SelectItem key={option.value} value={option.value} className="text-xs">
                    {option.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        </div>
        <CardDescription>
          Past {interval} • {thresholdLabel} risk ({">="}{(parseFloat(minScore) * 100).toFixed(0)}%) • Gong, Gmail & Activity Logs
        </CardDescription>
      </CardHeader>
      <CardContent className="p-0">
        <div className="max-h-[500px] overflow-y-auto">
          {isLoading ? (
            <div className="flex items-center justify-center py-12">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : error ? (
            <div className="py-8 text-center text-sm text-orange-600">
              Failed to load churn risk interactions
            </div>
          ) : groups.length > 0 ? (
            groups.map((group) => {
              const isCollapsed = collapsed.has(group.companyId)
              return (
                <div key={group.companyId || "_unknown"}>
                  {/* Company group header */}
                  <button
                    type="button"
                    onClick={() => toggleGroup(group.companyId)}
                    className="w-full flex items-center gap-2 px-4 py-2.5 bg-muted/40 border-y border-border/50 hover:bg-muted/60 transition-colors cursor-pointer text-left"
                  >
                    {isCollapsed ? (
                      <ChevronRight className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                    ) : (
                      <ChevronDown className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                    )}
                    <span className="text-sm font-medium truncate">
                      {group.companyName}
                    </span>
                    <Badge
                      variant="outline"
                      className="text-[10px] h-4 ml-auto shrink-0 tabular-nums"
                    >
                      {group.interactions.length}
                    </Badge>
                    <span
                      className={`text-xs font-semibold tabular-nums shrink-0 ${
                        group.worstScore >= 0.8
                          ? "text-red-600"
                          : group.worstScore >= 0.6
                          ? "text-orange-600"
                          : "text-amber-600"
                      }`}
                    >
                      {(group.worstScore * 100).toFixed(0)}%
                    </span>
                    <span
                      className={`w-2 h-2 rounded-full shrink-0 ${
                        group.worstLabel === "critical"
                          ? "bg-red-500"
                          : group.worstLabel === "high"
                          ? "bg-orange-500"
                          : "bg-amber-500"
                      }`}
                    />
                  </button>
                  {/* Interactions within the group */}
                  {!isCollapsed && (
                    <div className="divide-y divide-border/50">
                      {group.interactions.map((interaction) => (
                        <ChurnInteractionRow
                          key={`${interaction.interaction_id}-${interaction.chunk_id}`}
                          interaction={interaction}
                          onDismiss={() => dismissMutation.mutate(interaction.interaction_id)}
                          isDismissing={dismissMutation.isPending}
                        />
                      ))}
                    </div>
                  )}
                </div>
              )
            })
          ) : (
            <div className="py-8 text-center text-sm text-muted-foreground">
              No churn risk interactions found in the past {interval}
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function ChurnInteractionRow({
  interaction,
  onDismiss,
  isDismissing,
}: {
  interaction: ChurnRiskInteraction
  onDismiss: () => void
  isDismissing: boolean
}) {
  return (
    <div className="px-4 py-3 hover:bg-muted/30 transition-colors group">
      <div className="flex items-start justify-between gap-4">
        <div className="space-y-1 flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <Badge
              variant="outline"
              className="text-[10px] h-4 font-normal uppercase tracking-wide"
            >
              {interaction.source_type.replace("_", " ")}
            </Badge>
            <span className="text-[10px] text-muted-foreground">
              {new Date(interaction.occurred_at).toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" })}
            </span>
          </div>
          <p className="text-sm font-medium line-clamp-2">
            {interaction.source_type === "gong_call"
              ? ((interaction.metadata?.title as string) || "Sales Call")
              : interaction.source_type === "gmail_email"
              ? ((interaction.metadata?.subject as string) || "Email")
              : interaction.source_type === "activity_log"
              ? ((interaction.metadata?.subject as string) || "Activity Log")
              : "Customer Interaction"}
          </p>
          {(interaction.churn_evidence_quote || interaction.quote) && (
            <div className="relative mt-2 pl-3 border-l-2 border-orange-200 dark:border-orange-900/50 italic text-muted-foreground text-xs py-1 line-clamp-3 break-words">
              "{interaction.churn_evidence_quote || interaction.quote}"
            </div>
          )}
          {interaction.competitors_mentioned.length > 0 && (
            <div className="flex items-center gap-1.5 flex-wrap mt-1.5">
              <span className="text-[10px] text-muted-foreground">Competitors:</span>
              {interaction.competitors_mentioned.map((competitor) => (
                <Badge
                  key={competitor}
                  variant="outline"
                  className="text-[10px] h-4 font-medium bg-purple-500/10 text-purple-600 border-purple-500/30"
                >
                  {competitor}
                </Badge>
              ))}
            </div>
          )}
          {interaction.churn_signals.length > 0 && (
            <div className="flex items-center gap-1.5 mt-1 flex-wrap">
              {interaction.churn_signals.map((signal) => (
                <Badge
                  key={signal}
                  variant="outline"
                  className="text-[10px] h-4 font-medium bg-red-500/10 text-red-600 border-red-500/30"
                >
                  <AlertCircle className="h-2.5 w-2.5 mr-1" />
                  {CHURN_SIGNAL_LABELS[signal] || signal.replace("_", " ")}
                </Badge>
              ))}
            </div>
          )}
        </div>
        <div className="flex flex-col items-end gap-2">
          <div
            className={`text-sm font-bold ${
              interaction.churn_risk_score >= 0.8
                ? "text-red-600"
                : interaction.churn_risk_score >= 0.6
                ? "text-orange-600"
                : "text-amber-600"
            }`}
          >
            {(interaction.churn_risk_score * 100).toFixed(0)}%
          </div>
          <Badge
            variant="outline"
            className={`text-[10px] h-4 font-medium ${
              interaction.churn_risk_label === "critical"
                ? "bg-red-500/10 text-red-600 border-red-500/30"
                : interaction.churn_risk_label === "high"
                ? "bg-orange-500/10 text-orange-600 border-orange-500/30"
                : "bg-amber-500/10 text-amber-600 border-amber-500/30"
            }`}
          >
            {interaction.churn_risk_label}
          </Badge>
          <div className="flex items-center gap-1">
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-6 w-6 opacity-0 group-hover:opacity-100 transition-opacity text-muted-foreground hover:text-destructive"
                  onClick={onDismiss}
                  disabled={isDismissing}
                >
                  <X className="h-3.5 w-3.5" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                <p>Mark as false positive</p>
              </TooltipContent>
            </Tooltip>
            <Button
              variant="ghost"
              size="icon"
              className="h-6 w-6 opacity-0 group-hover:opacity-100 transition-opacity"
              onClick={() => {
                if (!interaction.company_id) return

                const quote = interaction.churn_evidence_quote || interaction.quote
                let modalParams = ""

                if (interaction.source_type === "gong_call") {
                  modalParams = `?modal=call&itemId=${interaction.interaction_id}${interaction.start_ms ? `&highlightTimeMs=${interaction.start_ms}` : ""}`
                } else if (interaction.source_type === "gmail_email") {
                  modalParams = `?modal=email&itemId=${interaction.interaction_id}${quote ? `&highlightText=${encodeURIComponent(quote)}` : ""}`
                } else if (interaction.source_type === "activity_log") {
                  modalParams = `?modal=activity&itemId=${interaction.interaction_id}${quote ? `&highlightText=${encodeURIComponent(quote)}` : ""}`
                } else if (interaction.metadata?.url) {
                  window.open(interaction.metadata.url as string, "_blank")
                  return
                }

                if (modalParams) {
                  window.location.href = `/accounts/${interaction.company_id}/sentiment${modalParams}`
                }
              }}
            >
              <ExternalLink className="h-3.5 w-3.5" />
            </Button>
          </div>
        </div>
      </div>
    </div>
  )
}
