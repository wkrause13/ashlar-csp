import { useNavigate } from 'react-router-dom'
import type { ActionItems } from '@/api/types'
import {
  Calendar,
  Clock,
  CalendarDays,
  ArrowRight,
  Sparkles,
} from 'lucide-react'
import { useAnimateOnce, useStaggeredAnimation } from '@/hooks/useAnimateOnce'
import { useDashboardFilters } from '@/hooks/useDashboardFilters'

interface UpcomingSectionProps {
  actionItems: ActionItems
}

function formatMeetingTime(startTime: string): string {
  const date = new Date(startTime)
  const now = new Date()
  const isToday = date.toDateString() === now.toDateString()
  const tomorrow = new Date(now)
  tomorrow.setDate(tomorrow.getDate() + 1)
  const isTomorrow = date.toDateString() === tomorrow.toDateString()

  const timeStr = date.toLocaleTimeString('en-US', {
    hour: 'numeric',
    minute: '2-digit',
  })

  if (isToday) return `Today ${timeStr}`
  if (isTomorrow) return `Tomorrow ${timeStr}`
  return `${date.toLocaleDateString('en-US', { weekday: 'short' })} ${timeStr}`
}

// Renamed component - exported under both names for compatibility
export function ActionRequiredSection({ actionItems }: UpcomingSectionProps) {
  const navigate = useNavigate()
  const { viewId } = useDashboardFilters()
  const cardAnimation = useAnimateOnce('animate-fade-up', 100)
  const eventsAnimation = useStaggeredAnimation(300, 50, 'animate-slide-in')

  // Build URL for renewals link - combines cohort filter with 30-day renewal filter
  const renewalsUrl = viewId
    ? `/data/companies?renewal_days=30&view=${viewId}`
    : '/data/companies?renewal_days=30'

  const thisWeekCount = actionItems.thisWeek.renewalsInWindow

  // Filter to upcoming week and sort chronologically
  const oneWeekFromNow = new Date()
  oneWeekFromNow.setDate(oneWeekFromNow.getDate() + 7)

  const upcomingWeekMeetings = actionItems.upcoming.scheduledMeetings
    .filter(meeting => {
      const meetingDate = new Date(meeting.startTime)
      return meetingDate <= oneWeekFromNow
    })
    .sort((a, b) => new Date(a.startTime).getTime() - new Date(b.startTime).getTime())

  const eventsCount = upcomingWeekMeetings.length

  const totalCount = thisWeekCount + eventsCount

  return (
    <div
      className={`glass-card rounded-xl overflow-hidden ${cardAnimation.className}`}
      style={cardAnimation.style}
    >
      {/* Header */}
      <div className="flex items-center justify-between border-b border-border/50 px-5 py-4">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-blue-500/20 to-purple-500/10 ring-1 ring-blue-500/30">
            <Calendar className="h-4 w-4 text-blue-400" />
          </div>
          <div>
            <h3 className="font-display font-semibold text-lg tracking-tight">Upcoming</h3>
            {totalCount > 0 && (
              <p className="text-xs text-muted-foreground">{totalCount} items coming up</p>
            )}
          </div>
        </div>
      </div>

      <div className="p-5 space-y-5">
        {/* This Week Section */}
        {thisWeekCount > 0 && (
          <div className="space-y-2">
            <div className="flex items-center gap-2 mb-3">
              <Clock className="h-3.5 w-3.5 text-amber-400" />
              <span className="text-xs font-medium uppercase tracking-wider text-amber-400">
                This Week
              </span>
              <div className="flex-1 h-px bg-gradient-to-r from-amber-500/30 to-transparent" />
            </div>

            <div className="space-y-1">
              {actionItems.thisWeek.renewalsInWindow > 0 && (
                <button
                  onClick={() => navigate(renewalsUrl)}
                  className="group flex w-full items-center justify-between gap-3 rounded-lg px-3 py-2.5 bg-amber-500/5 hover:bg-amber-500/10 transition-colors duration-150 text-left"
                >
                  <div className="flex items-center gap-3">
                    <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-amber-500/10 ring-1 ring-amber-500/20">
                      <CalendarDays className="h-3.5 w-3.5 text-amber-400/80" />
                    </div>
                    <span className="text-sm text-amber-300/80">
                      <span className="font-medium">{actionItems.thisWeek.renewalsInWindow}</span> renewal{actionItems.thisWeek.renewalsInWindow !== 1 ? 's' : ''} in next 30 days
                    </span>
                  </div>
                  <ArrowRight className="h-4 w-4 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity duration-150" />
                </button>
              )}
            </div>
          </div>
        )}

        {/* Events Section */}
        {eventsCount > 0 && (
          <div className="space-y-2">
            <div className="flex items-center gap-2 mb-3">
              <CalendarDays className="h-3.5 w-3.5 text-blue-400" />
              <span className="text-xs font-medium uppercase tracking-wider text-blue-400">
                Events
              </span>
              <span className="text-xs text-muted-foreground">({eventsCount} this week)</span>
              <div className="flex-1 h-px bg-gradient-to-r from-blue-500/30 to-transparent" />
            </div>

            <div className="space-y-1 max-h-[280px] overflow-y-auto overscroll-contain pr-1">
              {upcomingWeekMeetings.map((meeting, index) => {
                const animProps = eventsAnimation.getProps(index)
                return (
                <button
                  key={meeting.id}
                  onClick={() => navigate(`/accounts/${meeting.companyId}`)}
                  className={`group flex w-full items-center justify-between gap-3 rounded-lg px-3 py-2.5 text-left hover:bg-blue-500/10 transition-colors duration-150 ${animProps.className}`}
                  style={animProps.style}
                >
                  <div className="flex min-w-0 flex-1 items-center gap-3">
                    <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md bg-blue-500/10 ring-1 ring-blue-500/20">
                      <CalendarDays className="h-3.5 w-3.5 text-blue-400/80" />
                    </div>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-medium text-foreground/90 group-hover:text-foreground">
                        {meeting.title}
                      </p>
                      <p className="text-xs text-muted-foreground truncate">
                        {meeting.companyName}
                      </p>
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-3">
                    <span className="text-xs text-muted-foreground whitespace-nowrap">
                      {formatMeetingTime(meeting.startTime)}
                    </span>
                    <ArrowRight className="h-4 w-4 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity duration-150" />
                  </div>
                </button>
              )})}
            </div>
          </div>
        )}

        {/* Empty State */}
        {totalCount === 0 && (
          <div className="py-8 text-center">
            <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-blue-500/10 ring-1 ring-blue-500/20 mb-3">
              <Sparkles className="h-5 w-5 text-blue-400" />
            </div>
            <p className="text-sm text-muted-foreground">No upcoming items</p>
            <p className="text-xs text-muted-foreground/60 mt-1">Your schedule is clear</p>
          </div>
        )}
      </div>
    </div>
  )
}

// Alias for backwards compatibility
export { ActionRequiredSection as UpcomingSection }
