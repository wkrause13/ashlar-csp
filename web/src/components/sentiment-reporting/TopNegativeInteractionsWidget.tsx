import { useMemo, useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { AlertTriangle, ChevronDown, ChevronRight, ExternalLink, Loader2, X } from "lucide-react"
import { api } from "@/api/client"
import type { SentimentDriver } from "@/api/types"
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
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"

const INTERVAL_OPTIONS = [
  { value: "24 hours", label: "24 hours" },
  { value: "48 hours", label: "48 hours" },
  { value: "7 days", label: "7 days" },
  { value: "14 days", label: "14 days" },
  { value: "30 days", label: "30 days" },
]

interface CompanyGroup {
  companyId: string
  companyName: string
  interactions: SentimentDriver[]
  worstScore: number
  worstSeverity: string | undefined
}

function groupByCompany(interactions: SentimentDriver[]): CompanyGroup[] {
  const map = new Map<string, CompanyGroup>()

  for (const driver of interactions) {
    const key = driver.company_id || "_unknown"
    let group = map.get(key)
    if (!group) {
      group = {
        companyId: driver.company_id || "",
        companyName: driver.company_name || "Unknown Account",
        interactions: [],
        worstScore: driver.interaction_score,
        worstSeverity: driver.severity_label,
      }
      map.set(key, group)
    }
    group.interactions.push(driver)
    if (driver.interaction_score < group.worstScore) {
      group.worstScore = driver.interaction_score
    }
    if (
      driver.severity_label === "critical" ||
      (driver.severity_label === "high" && group.worstSeverity !== "critical")
    ) {
      group.worstSeverity = driver.severity_label
    }
  }

  // Sort groups by worst score ascending (most negative first)
  return Array.from(map.values()).sort((a, b) => a.worstScore - b.worstScore)
}

interface TopNegativeInteractionsWidgetProps {
  sourceTypes: string[]
}

export function TopNegativeInteractionsWidget({
  sourceTypes,
}: TopNegativeInteractionsWidgetProps) {
  const [interval, setInterval] = useState("7 days")
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set())

  const queryClient = useQueryClient()

  const { data, isLoading, error } = useQuery({
    queryKey: ["portfolioNegativeInteractions", sourceTypes, interval],
    queryFn: () =>
      api.getPortfolioNegativeInteractions({
        interval,
        source_types: sourceTypes.length > 0 ? sourceTypes : undefined,
        limit: 30,
      }),
  })

  const dismissMutation = useMutation({
    mutationFn: (interactionId: string) =>
      api.setSentimentFalsePositive(interactionId, true),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["portfolioNegativeInteractions"] })
    },
  })

  const interactions = data?.interactions || []
  const groups = useMemo(() => groupByCompany(interactions), [interactions])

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
    <Card className="border-rose-500/30 bg-rose-500/5">
      <CardHeader>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <AlertTriangle className="h-4 w-4 text-rose-500" />
            <CardTitle className="text-base">Top Negative Interactions</CardTitle>
          </div>
          <Select value={interval} onValueChange={setInterval}>
            <SelectTrigger className="h-7 w-[110px] text-xs">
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
        <CardDescription>
          Past {interval} • Sentiment ≤ -0.4, Severity ≥ 50%, Intensity ≥ 50% • Top 30
        </CardDescription>
      </CardHeader>
      <CardContent className="p-0">
        <div className="max-h-[500px] overflow-y-auto">
          {isLoading ? (
            <div className="flex items-center justify-center py-12">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : error ? (
            <div className="py-8 text-center text-sm text-rose-600">
              Failed to load negative interactions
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
                        group.worstScore <= -0.6
                          ? "text-rose-600"
                          : group.worstScore <= -0.3
                          ? "text-orange-600"
                          : "text-amber-600"
                      }`}
                    >
                      {group.worstScore.toFixed(2)}
                    </span>
                    {group.worstSeverity && (
                      <span
                        className={`w-2 h-2 rounded-full shrink-0 ${
                          group.worstSeverity === "critical"
                            ? "bg-red-500"
                            : group.worstSeverity === "high"
                            ? "bg-orange-500"
                            : "bg-amber-500"
                        }`}
                      />
                    )}
                  </button>
                  {/* Interactions within the group */}
                  {!isCollapsed && (
                    <div className="divide-y divide-border/50">
                      {group.interactions.map((driver) => (
                        <NegativeInteractionRow
                          key={driver.chunk_id}
                          driver={driver}
                          onDismiss={() => dismissMutation.mutate(driver.interaction_id)}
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
              No interactions meet the inclusion criteria in the past {interval}
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function NegativeInteractionRow({
  driver,
  onDismiss,
  isDismissing,
}: {
  driver: SentimentDriver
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
              {driver.source_type.replace("_", " ")}
            </Badge>
            <span className="text-[10px] text-muted-foreground">
              {new Date(driver.occurred_at).toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" })}
            </span>
          </div>
          <p className="text-sm font-medium line-clamp-2">
            {driver.ticket_subject
              ? driver.ticket_subject
              : driver.source_type === "gong_call"
              ? ((driver.metadata?.title as string) || "Sales Call")
              : driver.source_type === "gmail_email"
              ? ((driver.metadata?.subject as string) || "Email Interaction")
              : driver.source_type === "calendar_event"
              ? ((driver.metadata?.title as string) || "Meeting")
              : driver.source_type === "activity_log"
              ? "Activity Note"
              : "Customer Interaction"}
          </p>
          {driver.zendesk_ticket_id && (
            <span className="text-[10px] text-muted-foreground">
              Ticket #{driver.zendesk_ticket_id}
            </span>
          )}
          {(driver.comment_snippet || driver.quote) && (
            <div className="relative mt-2 pl-3 border-l-2 border-rose-200 dark:border-rose-900/50 italic text-muted-foreground text-xs py-1 line-clamp-3 break-all">
              "{driver.comment_snippet || driver.quote}"
            </div>
          )}
          {(driver.severity_label || driver.affect_label) && (
            <div className="flex items-center gap-1.5 mt-1.5 flex-wrap">
              {driver.severity_label && (
                <Badge
                  variant="outline"
                  className={`text-[10px] h-4 font-medium ${
                    driver.severity_label === "critical"
                      ? "bg-red-500/10 text-red-600 border-red-500/30"
                      : driver.severity_label === "high"
                      ? "bg-orange-500/10 text-orange-600 border-orange-500/30"
                      : driver.severity_label === "moderate"
                      ? "bg-amber-500/10 text-amber-600 border-amber-500/30"
                      : "bg-slate-500/10 text-slate-600 border-slate-500/30"
                  }`}
                >
                  {driver.severity_label}
                </Badge>
              )}
              {driver.affect_label && (
                <Badge
                  variant="outline"
                  className="text-[10px] h-4 font-medium bg-purple-500/10 text-purple-600 border-purple-500/30"
                >
                  {driver.affect_label}
                </Badge>
              )}
            </div>
          )}
        </div>
        <div className="flex flex-col items-end gap-2">
          <div
            className={`text-sm font-bold ${
              driver.interaction_score >= 0.3
                ? "text-emerald-600"
                : driver.interaction_score <= -0.3
                ? "text-rose-600"
                : "text-amber-600"
            }`}
          >
            {driver.interaction_score.toFixed(2)}
          </div>
          {driver.severity_score != null && driver.severity_score > 0.5 && (
            <div className="text-[10px] text-orange-600 font-medium">
              Sev: {(driver.severity_score * 100).toFixed(0)}%
            </div>
          )}
          <div className="flex items-center gap-1">
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="h-6 w-6 opacity-0 group-hover:opacity-100 transition-opacity text-muted-foreground hover:text-rose-600"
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
            </TooltipProvider>
            <Button
              variant="ghost"
              size="icon"
              className="h-6 w-6 opacity-0 group-hover:opacity-100 transition-opacity"
              onClick={() => {
                if (!driver.company_id) return

                const quote = driver.quote || driver.comment_snippet
                let modalParams = ""

                if (driver.source_type === "zendesk_ticket" || driver.source_type === "zendesk_comment") {
                  modalParams = `?modal=ticket&itemId=${driver.interaction_id}&commentId=${driver.source_record_id || ""}`
                } else if (driver.source_type === "gong_call") {
                  modalParams = `?modal=call&itemId=${driver.interaction_id}${driver.start_ms ? `&highlightTimeMs=${driver.start_ms}` : ""}`
                } else if (driver.source_type === "gmail_email") {
                  modalParams = `?modal=email&itemId=${driver.interaction_id}${quote ? `&highlightText=${encodeURIComponent(quote)}` : ""}`
                } else if (driver.source_type === "calendar_event") {
                  modalParams = `?modal=meeting&itemId=${driver.interaction_id}`
                } else if (driver.source_type === "activity_log") {
                  modalParams = `?modal=logged&itemId=${driver.source_record_id || driver.interaction_id}`
                } else if (driver.metadata?.url) {
                  window.open(driver.metadata.url as string, "_blank")
                  return
                }

                if (modalParams) {
                  window.location.href = `/accounts/${driver.company_id}/sentiment${modalParams}`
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
