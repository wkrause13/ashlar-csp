import { useState, useRef, useEffect, useMemo, useCallback } from 'react'
import { cn } from '@/lib/utils'
import type { RenewalListItem } from '@/api/types'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { Button } from '@/components/ui/button'
import { ZoomIn, ZoomOut, RotateCcw, GripHorizontal } from 'lucide-react'
import {
  type DayView,
  computeInitialView,
  computeContentExtent,
  dayToPosition,
  buildDayTicks,
  zoomView,
  panViewByDays,
} from './RenewalTimeline.logic'

interface RenewalTimelineProps {
  renewals: RenewalListItem[]
  onAccountClick?: (renewal: RenewalListItem) => void
  /** Selected renewal-date range (YYYY-MM-DD). Drives the chart's visible window. */
  dateFrom?: string
  dateTo?: string
}

const DEFAULT_ZOOM_DAYS = 120
const MIN_SPAN = 14
const MAX_SPAN = 1825
const ZOOM_FACTOR = 0.6

// Health score color palette (1-5 scale, null = gray)
type HealthColors = { bg: string; border: string; text: string; glow: string; ring: string }

const HEALTH_COLORS: Record<number | 'unknown', HealthColors> = {
  1: { // Very Bad
    bg: 'bg-red-500/20',
    border: 'border-red-500',
    text: 'text-red-600',
    glow: 'shadow-red-500/40',
    ring: 'focus:ring-red-500',
  },
  2: { // Bad
    bg: 'bg-orange-500/20',
    border: 'border-orange-500',
    text: 'text-orange-600',
    glow: 'shadow-orange-500/30',
    ring: 'focus:ring-orange-500',
  },
  3: { // Neutral
    bg: 'bg-yellow-500/20',
    border: 'border-yellow-500',
    text: 'text-yellow-600',
    glow: 'shadow-yellow-500/25',
    ring: 'focus:ring-yellow-500',
  },
  4: { // Good
    bg: 'bg-green-500/20',
    border: 'border-green-500',
    text: 'text-green-600',
    glow: 'shadow-green-500/20',
    ring: 'focus:ring-green-500',
  },
  5: { // Very Good
    bg: 'bg-emerald-500/20',
    border: 'border-emerald-500',
    text: 'text-emerald-600',
    glow: 'shadow-emerald-500/20',
    ring: 'focus:ring-emerald-500',
  },
  unknown: { // No health score
    bg: 'bg-muted',
    border: 'border-muted-foreground/50',
    text: 'text-muted-foreground',
    glow: 'shadow-muted-foreground/15',
    ring: 'focus:ring-muted-foreground',
  },
}

function getHealthColors(score: number | null): HealthColors {
  if (score === null || score < 1 || score > 5) return HEALTH_COLORS.unknown
  return HEALTH_COLORS[score]
}

function formatCurrencyCompact(value: number): string {
  if (value >= 1000000) return `$${(value / 1000000).toFixed(1)}M`
  if (value >= 1000) return `$${(value / 1000).toFixed(0)}K`
  return `$${value.toFixed(0)}`
}

function formatDateShort(dateStr: string): string {
  const date = new Date(dateStr)
  return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

function formatDays(days: number): string {
  if (days < 0) return `${Math.abs(days)}d ago`
  return `${days}d`
}

interface TimelineMarker {
  renewal: RenewalListItem
  position: number // 0-100 percentage (x-axis: days)
  yPosition: number // 0-100 percentage (y-axis: ARR, inverted so high ARR is at top)
  dayOffset: number
}

// Marker size (uniform since Y-axis communicates ARR)
const MARKER_SIZE = 14

export function RenewalTimeline({ renewals, onAccountClick, dateFrom, dateTo }: RenewalTimelineProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const trackRef = useRef<HTMLDivElement>(null)

  const today = useMemo(() => new Date(), [])

  // Visible window in day-offsets-from-today (negatives = past). Follows the date range.
  const [view, setView] = useState<DayView>(() =>
    computeInitialView({ dateFrom, dateTo, today, defaultZoomDays: DEFAULT_ZOOM_DAYS }),
  )
  const [liveDragPx, setLiveDragPx] = useState(0)
  const [isDragging, setIsDragging] = useState(false)
  const [hoveredId, setHoveredId] = useState<string | null>(null)

  const dragStartXRef = useRef(0)
  const viewRef = useRef(view)
  viewRef.current = view

  const renewalDays = useMemo(() => renewals.map((r) => r.daysUntilRenewal), [renewals])
  const content = useMemo(() => computeContentExtent(view, renewalDays), [view, renewalDays])
  const contentRef = useRef(content)
  contentRef.current = content

  const span = view.end - view.start

  // Reset the window whenever the selected date range changes.
  useEffect(() => {
    setView(computeInitialView({ dateFrom, dateTo, today, defaultZoomDays: DEFAULT_ZOOM_DAYS }))
    setLiveDragPx(0)
  }, [dateFrom, dateTo, today])

  // ARR range for Y-axis positioning, based on what's currently in the visible window.
  const { minArr, maxArr } = useMemo(() => {
    const inView = renewals.filter(
      (r) => r.daysUntilRenewal >= view.start && r.daysUntilRenewal <= view.end,
    )
    const arrs = inView.map((r) => r.closedWonArr).filter((a) => a > 0)
    if (arrs.length === 0) {
      const allArrs = renewals.map((r) => r.closedWonArr).filter((a) => a > 0)
      if (allArrs.length === 0) return { minArr: 0, maxArr: 1 }
      return { minArr: Math.min(...allArrs), maxArr: Math.max(...allArrs) }
    }
    return { minArr: Math.min(...arrs), maxArr: Math.max(...arrs) }
  }, [renewals, view])

  // Markers positioned within the view (with a little overscan so panning reveals neighbors).
  const markers: TimelineMarker[] = useMemo(() => {
    const arrRange = maxArr - minArr
    const overscan = span * 0.3
    return renewals
      .filter(
        (r) =>
          r.daysUntilRenewal >= view.start - overscan &&
          r.daysUntilRenewal <= view.end + overscan,
      )
      .map((renewal) => {
        const arrScale = arrRange > 0 ? (renewal.closedWonArr - minArr) / arrRange : 0.5
        return {
          renewal,
          position: dayToPosition(renewal.daysUntilRenewal, view),
          yPosition: (1 - arrScale) * 100,
          dayOffset: renewal.daysUntilRenewal,
        }
      })
      .sort((a, b) => a.dayOffset - b.dayOffset)
  }, [renewals, view, span, minArr, maxArr])

  // Axis ticks + month grid lines spanning the (possibly negative) window.
  const dayTicks = useMemo(() => buildDayTicks(view), [view])

  const monthTicks = useMemo(() => {
    if (span <= 0) return [] as { label: string; position: number }[]
    const base = new Date(today.getFullYear(), today.getMonth(), today.getDate())
    const firstDay = new Date(base)
    firstDay.setDate(base.getDate() + view.start)
    let cur = new Date(firstDay.getFullYear(), firstDay.getMonth(), 1)
    const ticks: { label: string; position: number }[] = []
    for (let i = 0; i < 72; i++) {
      const dayOffset = Math.round((cur.getTime() - base.getTime()) / 86400000)
      if (dayOffset > view.end) break
      if (dayOffset >= view.start) {
        const showYear = cur.getMonth() === 0
        ticks.push({
          label: cur.toLocaleDateString('en-US', showYear ? { month: 'short', year: '2-digit' } : { month: 'short' }),
          position: dayToPosition(dayOffset, view),
        })
      }
      cur = new Date(cur.getFullYear(), cur.getMonth() + 1, 1)
    }
    return ticks
  }, [view, span, today])

  // Zone / today-line geometry (clamped to the visible window).
  const clamp01 = (v: number) => Math.max(0, Math.min(100, v))
  const todayPos = dayToPosition(0, view)
  const todayVisible = view.start <= 0 && view.end >= 0
  const pastLeft = 0
  const pastRight = clamp01(todayPos)
  const urgentLeft = clamp01(dayToPosition(0, view))
  const urgentRight = clamp01(dayToPosition(30, view))
  const apprLeft = clamp01(dayToPosition(30, view))
  const apprRight = clamp01(dayToPosition(90, view))

  // Pan handlers (drag translates live in px; committed to day-units on release).
  const handleMouseDown = useCallback((e: React.MouseEvent) => {
    if (!trackRef.current) return
    setIsDragging(true)
    dragStartXRef.current = e.clientX
    setLiveDragPx(0)
    e.preventDefault()
  }, [])

  useEffect(() => {
    if (!isDragging) return

    const handleMove = (e: MouseEvent) => {
      setLiveDragPx(e.clientX - dragStartXRef.current)
    }
    const handleUp = (e: MouseEvent) => {
      const trackWidth = trackRef.current?.offsetWidth ?? 1
      const deltaPx = e.clientX - dragStartXRef.current
      const curView = viewRef.current
      const curSpan = curView.end - curView.start
      const deltaDays = -(deltaPx / trackWidth) * curSpan
      setView(panViewByDays(curView, deltaDays, contentRef.current))
      setLiveDragPx(0)
      setIsDragging(false)
    }

    window.addEventListener('mousemove', handleMove)
    window.addEventListener('mouseup', handleUp)
    return () => {
      window.removeEventListener('mousemove', handleMove)
      window.removeEventListener('mouseup', handleUp)
    }
  }, [isDragging])

  const handleReset = () =>
    setView(computeInitialView({ dateFrom, dateTo, today, defaultZoomDays: DEFAULT_ZOOM_DAYS }))
  const handleZoomIn = () => setView((v) => zoomView(v, ZOOM_FACTOR, MIN_SPAN, MAX_SPAN))
  const handleZoomOut = () => setView((v) => zoomView(v, 1 / ZOOM_FACTOR, MIN_SPAN, MAX_SPAN))

  // Group overlapping markers into clusters (checking both X and Y proximity).
  const clusters = useMemo(() => {
    const X_THRESHOLD = 5
    const Y_THRESHOLD = 12
    const grouped: TimelineMarker[][] = []
    markers.forEach((marker) => {
      const existingCluster = grouped.find((cluster) =>
        cluster.some(
          (m) =>
            Math.abs(m.position - marker.position) < X_THRESHOLD &&
            Math.abs(m.yPosition - marker.yPosition) < Y_THRESHOLD,
        ),
      )
      if (existingCluster) existingCluster.push(marker)
      else grouped.push([marker])
    })
    return grouped
  }, [markers])

  if (renewals.length === 0) return null

  const dragTransform = liveDragPx !== 0 ? `translateX(${liveDragPx}px)` : undefined

  return (
    <div
      ref={containerRef}
      className="relative rounded-lg border border-border bg-card backdrop-blur-sm"
      style={{
        backgroundImage: `
          linear-gradient(90deg, var(--color-border) 1px, transparent 1px),
          linear-gradient(var(--color-border) 1px, transparent 1px)
        `,
        backgroundSize: '24px 24px',
        backgroundPosition: '-1px -1px',
      }}
    >
      {/* Header */}
      <div className="flex items-center justify-between px-4 py-3 border-b border-border bg-muted/30">
        <div className="flex items-center gap-3">
          <div className="flex items-center gap-1.5">
            <div className="w-2 h-2 rounded-full bg-emerald-500 animate-pulse" />
            <span className="text-xs font-medium text-foreground uppercase tracking-wider">
              Renewal Timeline
            </span>
          </div>
          <div className="h-4 w-px bg-border" />
          <span className="text-xs text-muted-foreground font-mono">
            {span}d view
          </span>
        </div>

        {/* Controls */}
        <div className="flex items-center gap-1">
          <Button
            variant="ghost"
            size="sm"
            onClick={handleZoomIn}
            disabled={span <= MIN_SPAN}
            className="h-7 w-7 p-0 text-muted-foreground hover:text-foreground hover:bg-muted"
          >
            <ZoomIn className="h-3.5 w-3.5" />
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={handleZoomOut}
            disabled={span >= MAX_SPAN}
            className="h-7 w-7 p-0 text-muted-foreground hover:text-foreground hover:bg-muted"
          >
            <ZoomOut className="h-3.5 w-3.5" />
          </Button>
          <div className="h-4 w-px bg-border mx-1" />
          <Button
            variant="ghost"
            size="sm"
            onClick={handleReset}
            className="h-7 w-7 p-0 text-muted-foreground hover:text-foreground hover:bg-muted"
          >
            <RotateCcw className="h-3.5 w-3.5" />
          </Button>
        </div>
      </div>

      {/* Timeline Track */}
      <div className="flex mx-4 mt-4 mb-4">
        {/* Y-axis label */}
        <div className="flex flex-col justify-between items-end pr-2 py-2 text-[9px] font-mono text-muted-foreground w-12 flex-shrink-0 pt-12">
          <span>{formatCurrencyCompact(maxArr)}</span>
          <span className="text-muted-foreground/70 -rotate-90 origin-center whitespace-nowrap">ARR</span>
          <span>{formatCurrencyCompact(minArr)}</span>
        </div>

        {/* Chart area wrapper - allows tooltip overflow */}
        <div className="relative flex-1 pt-10">
          {/* Chart area - clips horizontal pan but not tooltips above */}
          <div
            ref={trackRef}
            className={cn(
              "relative h-44 border-l border-b border-border overflow-x-clip overflow-y-visible",
              isDragging ? "cursor-grabbing" : "cursor-grab"
            )}
            onMouseDown={handleMouseDown}
          >
            {/* Pan indicator */}
            <div className="absolute left-0 top-0 bottom-0 w-8 bg-gradient-to-r from-card to-transparent z-20 pointer-events-none flex items-center justify-center">
              <GripHorizontal className="h-4 w-4 text-muted-foreground/60" />
            </div>

            {/* Everything positioned by view coordinates; live drag shifts the whole layer */}
            <div
              className="absolute inset-0"
              style={{ transform: dragTransform, transition: isDragging ? 'none' : 'transform 100ms' }}
            >
              {/* Past shading (left of today) */}
              {pastRight > 0 && (
                <div
                  className="absolute top-0 bottom-0"
                  style={{
                    left: `${pastLeft}%`,
                    width: `${pastRight - pastLeft}%`,
                    background: 'linear-gradient(to right, color-mix(in srgb, var(--color-muted-foreground) 10%, transparent), color-mix(in srgb, var(--color-muted-foreground) 4%, transparent))',
                  }}
                />
              )}

              {/* Urgent zone (0-30 days) */}
              {urgentRight > urgentLeft && (
                <div
                  className="absolute top-0 bottom-0"
                  style={{
                    left: `${urgentLeft}%`,
                    width: `${urgentRight - urgentLeft}%`,
                    background: 'linear-gradient(to right, color-mix(in srgb, var(--color-risk-critical) 15%, transparent), color-mix(in srgb, var(--color-risk-critical) 5%, transparent), transparent)',
                  }}
                />
              )}
              {/* Approaching zone (30-90 days) */}
              {apprRight > apprLeft && (
                <div
                  className="absolute top-0 bottom-0"
                  style={{
                    left: `${apprLeft}%`,
                    width: `${apprRight - apprLeft}%`,
                    background: 'linear-gradient(to right, color-mix(in srgb, var(--color-risk-warning) 12%, transparent), color-mix(in srgb, var(--color-risk-warning) 4%, transparent), transparent)',
                  }}
                />
              )}

              {/* Today line */}
              {todayVisible && (
                <div
                  className="absolute top-0 bottom-0 w-px bg-gradient-to-b from-emerald-400 via-emerald-500 to-emerald-400/30"
                  style={{ left: `${todayPos}%` }}
                >
                  <div className="absolute -top-1 left-1/2 -translate-x-1/2 w-2 h-2 rounded-full bg-emerald-400 shadow-lg shadow-emerald-400/50" />
                </div>
              )}

              {/* Month grid lines */}
              {monthTicks.map((marker, i) => (
                <div
                  key={`m-${i}`}
                  className="absolute top-0 bottom-0 w-px bg-border/50"
                  style={{ left: `${marker.position}%` }}
                />
              ))}

              {/* Renewal markers */}
              {clusters.map((cluster, clusterIdx) => {
                const avgPosition = cluster.reduce((sum, m) => sum + m.position, 0) / cluster.length
                const totalClusterArr = cluster.reduce((sum, m) => sum + m.renewal.closedWonArr, 0)
                const arrRange = maxArr - minArr
                const clusterArrScale = arrRange > 0 ? (totalClusterArr - minArr) / arrRange : 0.5
                const clusterYPosition = Math.max(0, Math.min(100, (1 - clusterArrScale) * 100))

                if (cluster.length === 1) {
                  const { renewal, yPosition } = cluster[0]
                  const colors = getHealthColors(renewal.csmHealthScore)
                  const isHovered = hoveredId === renewal.id
                  const churned = renewal.isExCustomer

                  return (
                    <Tooltip key={renewal.id}>
                      <TooltipTrigger asChild>
                        <button
                          onClick={() => onAccountClick?.(renewal)}
                          onMouseEnter={() => setHoveredId(renewal.id)}
                          onMouseLeave={() => setHoveredId(null)}
                          className={cn(
                            "absolute -translate-x-1/2 -translate-y-1/2 transition-all duration-200 group",
                            "focus:outline-none focus:ring-2 focus:ring-offset-2 focus:ring-offset-card",
                            colors.ring
                          )}
                          style={{
                            left: `${avgPosition}%`,
                            top: `${Math.max(10, Math.min(90, yPosition))}%`,
                            zIndex: isHovered ? 50 : 10,
                          }}
                        >
                          {/* Marker dot */}
                          <div
                            className={cn(
                              "rounded-full border-2 transition-all duration-200 flex items-center justify-center",
                              colors.bg,
                              colors.border,
                              churned && "border-dashed ring-1 ring-slate-400/60",
                              isHovered && `shadow-lg ${colors.glow}`
                            )}
                            style={{
                              width: isHovered ? MARKER_SIZE * 1.4 : MARKER_SIZE,
                              height: isHovered ? MARKER_SIZE * 1.4 : MARKER_SIZE,
                            }}
                          >
                            {churned && (
                              <span className="text-slate-500 dark:text-slate-400 leading-none font-bold" style={{ fontSize: MARKER_SIZE * 0.7 }}>
                                ×
                              </span>
                            )}
                          </div>

                          {/* Label */}
                          {isHovered && (
                            <div
                              className={cn(
                                "absolute whitespace-nowrap px-2 py-1.5 rounded-lg shadow-xl bg-popover border border-border",
                                avgPosition < 15 ? "left-0" : avgPosition > 85 ? "right-0" : "left-1/2 -translate-x-1/2"
                              )}
                              style={{
                                ...(yPosition > 50
                                  ? { bottom: MARKER_SIZE + 4 }
                                  : { top: MARKER_SIZE + 4 }),
                                zIndex: 9999,
                              }}
                            >
                              <div className={cn("text-xs font-medium truncate max-w-[140px]", colors.text)}>
                                {renewal.name}
                              </div>
                              <div className="text-[10px] text-muted-foreground font-mono">
                                {formatCurrencyCompact(renewal.closedWonArr)} · {formatDays(renewal.daysUntilRenewal)}
                                {churned && ' · Churned'}
                              </div>
                            </div>
                          )}
                        </button>
                      </TooltipTrigger>
                      <TooltipContent
                        side="top"
                        className="bg-popover border-border text-popover-foreground"
                        hidden={isHovered}
                      >
                        <div className="font-medium">
                          {renewal.name}
                          {churned && <span className="ml-1 text-[10px] uppercase tracking-wide text-slate-500">churned</span>}
                        </div>
                        <div className="text-xs text-muted-foreground">
                          {formatCurrencyCompact(renewal.closedWonArr)} · {formatDateShort(renewal.nextRenewalDate)}
                        </div>
                      </TooltipContent>
                    </Tooltip>
                  )
                }

                // Cluster rendering
                const totalArr = cluster.reduce((sum, m) => sum + m.renewal.closedWonArr, 0)
                const healthScores = cluster.map((m) => m.renewal.csmHealthScore).filter((s): s is number => s !== null)
                const worstHealthScore = healthScores.length > 0 ? Math.min(...healthScores) : null
                const colors = getHealthColors(worstHealthScore)
                const isHovered = hoveredId === `cluster-${clusterIdx}`
                const hasChurned = cluster.some((m) => m.renewal.isExCustomer)
                const clusterSize = MARKER_SIZE + 10

                return (
                  <Tooltip key={`cluster-${clusterIdx}`}>
                    <TooltipTrigger asChild>
                      <div
                        onMouseEnter={() => setHoveredId(`cluster-${clusterIdx}`)}
                        onMouseLeave={() => setHoveredId(null)}
                        className="absolute -translate-x-1/2 -translate-y-1/2 transition-all duration-200 group cursor-pointer"
                        style={{
                          left: `${avgPosition}%`,
                          top: `${Math.max(10, Math.min(90, clusterYPosition))}%`,
                          zIndex: isHovered ? 50 : 10,
                        }}
                      >
                        {/* Stacked marker */}
                        <div
                          className={cn(
                            "relative rounded-full border-2 flex items-center justify-center transition-all duration-200",
                            colors.bg,
                            colors.border,
                            hasChurned && "border-dashed ring-1 ring-slate-400/60",
                            isHovered && `shadow-lg ${colors.glow}`
                          )}
                          style={{
                            width: isHovered ? clusterSize * 1.3 : clusterSize,
                            height: isHovered ? clusterSize * 1.3 : clusterSize,
                          }}
                        >
                          <span className={cn("text-[10px] font-bold", colors.text)}>
                            {cluster.length}
                          </span>
                        </div>

                        {/* Expanded cluster on hover */}
                        {isHovered && (
                          <div
                            className={cn(
                              "absolute rounded-lg shadow-xl bg-popover border border-border min-w-[180px]",
                              avgPosition < 15 ? "left-0" : avgPosition > 85 ? "right-0" : "left-1/2 -translate-x-1/2"
                            )}
                            style={{
                              ...(clusterYPosition > 50
                                ? { bottom: clusterSize + 8 }
                                : { top: clusterSize + 8 }),
                              zIndex: 9999,
                            }}
                          >
                            <div className="p-2 border-b border-border">
                              <div className={cn("text-xs font-medium", colors.text)}>
                                {cluster.length} renewals
                              </div>
                              <div className="text-[10px] text-muted-foreground font-mono">
                                {formatCurrencyCompact(totalArr)} total
                              </div>
                            </div>
                            <div className="max-h-32 overflow-y-auto">
                              {cluster.map(({ renewal }) => (
                                <button
                                  key={renewal.id}
                                  onClick={(e) => {
                                    e.stopPropagation()
                                    onAccountClick?.(renewal)
                                  }}
                                  className="w-full px-2 py-1.5 text-left hover:bg-muted transition-colors cursor-pointer"
                                >
                                  <div className="text-xs text-foreground truncate max-w-[160px] flex items-center gap-1">
                                    {renewal.isExCustomer && <span className="text-slate-500 font-bold">×</span>}
                                    {renewal.name}
                                  </div>
                                  <div className="text-[10px] text-muted-foreground font-mono">
                                    {formatCurrencyCompact(renewal.closedWonArr)} · {formatDays(renewal.daysUntilRenewal)}
                                  </div>
                                </button>
                              ))}
                            </div>
                          </div>
                        )}
                      </div>
                    </TooltipTrigger>
                    <TooltipContent
                      side="top"
                      className="bg-popover border-border text-popover-foreground"
                      hidden={isHovered}
                    >
                      <div className="font-medium">{cluster.length} renewals</div>
                      <div className="text-xs text-muted-foreground">
                        {formatCurrencyCompact(totalArr)} total ARR
                      </div>
                    </TooltipContent>
                  </Tooltip>
                )
              })}
            </div>
          </div>
        </div>
      </div>

      {/* Bottom axis */}
      <div className="flex mx-4 mb-3">
        <div className="w-12 flex-shrink-0" /> {/* Spacer for Y-axis */}
        <div className="relative h-8 flex-1 overflow-x-clip">
          <div
            className="absolute inset-0"
            style={{ transform: dragTransform, transition: isDragging ? 'none' : 'transform 100ms' }}
          >
            {dayTicks.map((marker, i) => (
              <div
                key={`d-${i}`}
                className="absolute top-0 -translate-x-1/2"
                style={{ left: `${marker.position}%` }}
              >
                <div className={cn(
                  "w-px h-2",
                  marker.isToday ? "bg-emerald-500" : "bg-muted-foreground/50"
                )} />
                <div className={cn(
                  "text-[10px] font-mono mt-1 whitespace-nowrap",
                  marker.isToday ? "text-emerald-600" : "text-muted-foreground"
                )}>
                  {marker.label}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* Legend */}
      <div className="flex items-center justify-center gap-4 px-4 py-2.5 border-t border-border bg-card flex-wrap">
        <span className="text-[10px] text-muted-foreground uppercase tracking-wide font-semibold">Health:</span>
        <div className="flex items-center gap-1.5">
          <div className="w-3 h-3 rounded-full bg-red-500 border-2 border-red-600" />
          <span className="text-[10px] text-muted-foreground font-medium">1</span>
        </div>
        <div className="flex items-center gap-1.5">
          <div className="w-3 h-3 rounded-full bg-orange-500 border-2 border-orange-600" />
          <span className="text-[10px] text-muted-foreground font-medium">2</span>
        </div>
        <div className="flex items-center gap-1.5">
          <div className="w-3 h-3 rounded-full bg-yellow-500 border-2 border-yellow-600" />
          <span className="text-[10px] text-muted-foreground font-medium">3</span>
        </div>
        <div className="flex items-center gap-1.5">
          <div className="w-3 h-3 rounded-full bg-green-500 border-2 border-green-600" />
          <span className="text-[10px] text-muted-foreground font-medium">4</span>
        </div>
        <div className="flex items-center gap-1.5">
          <div className="w-3 h-3 rounded-full bg-emerald-500 border-2 border-emerald-600" />
          <span className="text-[10px] text-muted-foreground font-medium">5</span>
        </div>
        <div className="flex items-center gap-1.5">
          <div className="w-3 h-3 rounded-full bg-muted border-2 border-muted-foreground/50" />
          <span className="text-[10px] text-muted-foreground font-medium">N/A</span>
        </div>
        <div className="h-3 w-px bg-border" />
        <div className="flex items-center gap-1.5">
          <div className="w-3 h-3 rounded-full border-2 border-dashed border-slate-400 flex items-center justify-center">
            <span className="text-slate-500 text-[8px] font-bold leading-none">×</span>
          </div>
          <span className="text-[10px] text-muted-foreground font-medium">Churned</span>
        </div>
        <div className="h-3 w-px bg-border" />
        <div className="flex items-center gap-1.5">
          <span className="text-[10px] text-muted-foreground uppercase tracking-wide font-medium">X: Days</span>
        </div>
        <div className="flex items-center gap-1.5">
          <span className="text-[10px] text-muted-foreground uppercase tracking-wide font-medium">Y: ARR</span>
        </div>
      </div>
    </div>
  )
}
