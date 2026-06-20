// Pure windowing math for the renewal timeline chart.
// The X-axis is a "day offset from today" domain where offsets may be NEGATIVE (past).
// Keeping this logic pure makes the (otherwise stateful) chart component testable.

export interface DayView {
  /** Day offset from today at the left edge of the visible window (may be negative). */
  start: number
  /** Day offset from today at the right edge of the visible window. */
  end: number
}

const MS_PER_DAY = 86400000

/** Whole calendar-day offset of an ISO `YYYY-MM-DD` date relative to `today`. */
export function isoToDayOffset(iso: string, today: Date): number {
  const parts = iso.split('-').map(Number)
  if (parts.length !== 3 || parts.some(Number.isNaN)) return 0
  const [y, m, d] = parts
  const target = Date.UTC(y, m - 1, d)
  const base = Date.UTC(today.getFullYear(), today.getMonth(), today.getDate())
  return Math.round((target - base) / MS_PER_DAY)
}

export interface InitialViewOpts {
  dateFrom?: string | null
  dateTo?: string | null
  today: Date
  defaultZoomDays?: number
}

/**
 * The initial visible window, derived from the selected renewal-date range.
 * - No range            -> [today, today + defaultZoom]   (forward default, unchanged)
 * - Range with end      -> [from, to]                      (window follows the range)
 * - Only a past start   -> [from, today]                  (look back from the start to now)
 * - Only a future start -> [from, from + defaultZoom]
 */
export function computeInitialView({
  dateFrom,
  dateTo,
  today,
  defaultZoomDays = 120,
}: InitialViewOpts): DayView {
  const rangeStart = dateFrom ? isoToDayOffset(dateFrom, today) : null
  const rangeEnd = dateTo ? isoToDayOffset(dateTo, today) : null

  const start = rangeStart ?? 0
  let end: number
  if (rangeEnd !== null) {
    end = rangeEnd
  } else if (rangeStart === null) {
    end = defaultZoomDays
  } else if (rangeStart < 0) {
    end = 0
  } else {
    end = rangeStart + defaultZoomDays
  }

  if (end <= start) end = start + defaultZoomDays
  return { start: Math.round(start), end: Math.round(end) }
}

/** The full pannable extent: the union of the current view, the data, and today. */
export function computeContentExtent(view: DayView, renewalDays: number[]): DayView {
  const minDay = renewalDays.length ? Math.min(...renewalDays) : 0
  const maxDay = renewalDays.length ? Math.max(...renewalDays) : 0
  return {
    start: Math.min(view.start, minDay, 0),
    end: Math.max(view.end, maxDay, 0),
  }
}

/** Convert a day offset to a 0-100 horizontal percentage within the view. */
export function dayToPosition(dayOffset: number, view: DayView): number {
  const span = view.end - view.start
  if (span <= 0) return 0
  return ((dayOffset - view.start) / span) * 100
}

export interface DayTick {
  dayOffset: number
  label: string
  position: number
  isToday: boolean
}

const DAY_TICK_CANDIDATES = [
  -365, -270, -180, -120, -90, -60, -30, 0, 30, 60, 90, 120, 180, 270, 365,
]

/** Day grid ticks that fall within the view (past ticks labelled "Nd ago"). */
export function buildDayTicks(view: DayView): DayTick[] {
  const span = view.end - view.start
  if (span <= 0) return []
  return DAY_TICK_CANDIDATES.filter(
    (d) => d >= view.start && d <= view.end,
  ).map((d) => ({
    dayOffset: d,
    label: d === 0 ? 'Today' : d > 0 ? `${d}d` : `${Math.abs(d)}d ago`,
    position: dayToPosition(d, view),
    isToday: d === 0,
  }))
}

/** Zoom the view around its center by `factor` (<1 zooms in), clamped to a span range. */
export function zoomView(
  view: DayView,
  factor: number,
  minSpan = 14,
  maxSpan = 1825,
): DayView {
  const span = view.end - view.start
  const center = (view.start + view.end) / 2
  const newSpan = Math.max(minSpan, Math.min(maxSpan, span * factor))
  return {
    start: Math.round(center - newSpan / 2),
    end: Math.round(center + newSpan / 2),
  }
}

/** Shift the view by `deltaDays`, keeping it within the content extent. */
export function panViewByDays(
  view: DayView,
  deltaDays: number,
  content: DayView,
): DayView {
  const span = view.end - view.start
  const minStart = content.start
  const maxStart = Math.max(content.start, content.end - span)
  const start = Math.min(maxStart, Math.max(minStart, view.start + deltaDays))
  return { start: Math.round(start), end: Math.round(start + span) }
}
