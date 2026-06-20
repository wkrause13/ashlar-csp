import { memo } from "react";
import { formatDistanceToNow } from "date-fns";
import {
  HelpCircle,
  MessageSquare,
  Phone,
  Video,
  Mail,
  Calendar,
  Users,
  FileText,
  ClipboardList,
  Target,
  Handshake,
  Presentation,
  Coffee,
  Repeat,
  type LucideIcon,
} from "lucide-react";
import { cn } from "@/lib/utils";
import type { ExtendedActivity } from "@/api/types";
import { ACTIVITY_COLORS, PINNED_COLOR, ICON_SIZE } from "./constants";

// Default color for unknown activity types
const DEFAULT_ACTIVITY_COLOR = {
  bg: "bg-gray-500/15",
  text: "text-gray-600 dark:text-gray-400",
  border: "border-gray-500/30",
  icon: HelpCircle,
};

// Icon mapping for activity log types (same as LoggedActivityModal)
const ACTIVITY_LOG_ICON_MAP: Record<string, LucideIcon> = {
  "message-square": MessageSquare,
  phone: Phone,
  video: Video,
  mail: Mail,
  calendar: Calendar,
  users: Users,
  "file-text": FileText,
  "clipboard-list": ClipboardList,
  target: Target,
  handshake: Handshake,
  presentation: Presentation,
  coffee: Coffee,
};

// Color mapping for activity log types
const ACTIVITY_LOG_COLOR_MAP: Record<string, { bg: string; text: string }> = {
  blue: { bg: "bg-blue-500/15", text: "text-blue-600 dark:text-blue-400" },
  green: { bg: "bg-green-500/15", text: "text-green-600 dark:text-green-400" },
  purple: { bg: "bg-purple-500/15", text: "text-purple-600 dark:text-purple-400" },
  orange: { bg: "bg-orange-500/15", text: "text-orange-600 dark:text-orange-400" },
  red: { bg: "bg-red-500/15", text: "text-red-600 dark:text-red-400" },
  yellow: { bg: "bg-yellow-500/15", text: "text-yellow-600 dark:text-yellow-400" },
  pink: { bg: "bg-pink-500/15", text: "text-pink-600 dark:text-pink-400" },
  teal: { bg: "bg-teal-500/15", text: "text-teal-600 dark:text-teal-400" },
  indigo: { bg: "bg-indigo-500/15", text: "text-indigo-600 dark:text-indigo-400" },
  gray: { bg: "bg-gray-500/15", text: "text-gray-600 dark:text-gray-400" },
};

// Get custom icon and colors for activity_log type
function getActivityLogStyle(metadata: Record<string, unknown> | undefined) {
  const iconName = metadata?.activity_type_icon as string | undefined;
  const colorName = metadata?.activity_type_color as string | undefined;
  
  const icon = iconName ? ACTIVITY_LOG_ICON_MAP[iconName] : undefined;
  const colors = colorName ? ACTIVITY_LOG_COLOR_MAP[colorName] : undefined;
  
  return {
    icon: icon || FileText,
    bg: colors?.bg || "bg-amber-500/15",
    text: colors?.text || "text-amber-600 dark:text-amber-400",
  };
}

interface TimelineItemProps {
  activity: ExtendedActivity;
  onClick: (activity: ExtendedActivity) => void;
}

export const TimelineItem = memo(({ activity, onClick }: TimelineItemProps) => {
  // For activity_log type, use the custom icon and color from the activity type
  const isActivityLog = activity.type === "activity_log";
  const activityLogStyle = isActivityLog 
    ? getActivityLogStyle(activity.metadata as Record<string, unknown> | undefined) 
    : null;

  const metadata = (activity.metadata as Record<string, unknown> | undefined) ?? undefined;
  const isRenewalUpdate = isActivityLog && metadata?.system_type === "renewal_update";
  const editedAtStr = isRenewalUpdate ? (metadata?.edited_at as string | undefined) : undefined;
  
  const colors = activity.pinned 
    ? PINNED_COLOR 
    : isActivityLog && activityLogStyle
      ? { ...ACTIVITY_COLORS.activity_log, bg: activityLogStyle.bg, text: activityLogStyle.text, icon: activityLogStyle.icon }
      : (ACTIVITY_COLORS[activity.type] ?? DEFAULT_ACTIVITY_COLOR);
  const Icon = isActivityLog && activityLogStyle ? activityLogStyle.icon : colors.icon;
  
  const occurredAt = new Date(activity.occurredAt);
  const lastActivityAt = new Date(activity.lastActivityAt);
  const isUpdated = lastActivityAt.getTime() > occurredAt.getTime() + 5000; // 5s buffer for small differences
  const editedAt = editedAtStr ? new Date(editedAtStr) : null;
  const isEdited = Boolean(editedAt && editedAt.getTime() > occurredAt.getTime() + 5000);

  return (
    <button
      onClick={() => onClick(activity)}
      data-interaction-id={activity.id}
      className={cn(
        "w-full text-left group relative",
        "hover:bg-accent transition-colors rounded-lg",
        "focus:outline-none focus:ring-2 focus:ring-ring focus:ring-inset"
      )}
    >
      <div className="flex gap-3 px-4 py-3">
        {/* Icon */}
        <div
          className={cn(
            "flex-shrink-0 flex items-center justify-center",
            "w-8 h-8 rounded-full",
            colors.bg,
            colors.text
          )}
          style={{ width: ICON_SIZE, height: ICON_SIZE }}
        >
          <Icon className="w-4 h-4" />
        </div>

        {/* Content */}
        <div className="flex-1 min-w-0">
          {/* Title */}
          <p className="font-medium text-foreground truncate">{activity.title}</p>

          {/* Recurrence cadence */}
          {activity.isRecurring && activity.recurrenceCadence && (
            <p className="text-xs text-purple-600 dark:text-purple-400 flex items-center gap-1">
              <Repeat className="w-3 h-3" />
              {activity.recurrenceCadence}
            </p>
          )}

          {/* Description */}
          {activity.description && (
            <p className="text-sm text-muted-foreground truncate">{activity.description}</p>
          )}

          {/* Metadata row */}
          <div className="flex items-start justify-between gap-4 mt-1 text-xs text-muted-foreground">
            {/* Timestamps - stacked when updated */}
            <div className="flex-shrink-0">
              {isRenewalUpdate && isEdited && editedAt ? (
                <div className="flex flex-col">
                  <span className="text-primary/80 font-medium">
                    Edited {formatDistanceToNow(editedAt, { addSuffix: true })}
                  </span>
                  <span className="text-muted-foreground/70">
                    Created {formatDistanceToNow(occurredAt, { addSuffix: true })}
                  </span>
                </div>
              ) : isUpdated ? (
                <div className="flex flex-col">
                  <span className="text-primary/80 font-medium">
                    Updated {formatDistanceToNow(lastActivityAt, { addSuffix: true })}
                  </span>
                  <span className="text-muted-foreground/70">
                    Created {formatDistanceToNow(occurredAt, { addSuffix: true })}
                  </span>
                </div>
              ) : (
                <span>Created {formatDistanceToNow(occurredAt, { addSuffix: true })}</span>
              )}
            </div>

            {/* Participants and badges */}
            <div className="flex items-center gap-2 min-w-0">
              {activity.contactName && (
                <span className="truncate max-w-[150px]">{activity.contactName}</span>
              )}

              {activity.contactName && activity.userName && <span>•</span>}

              {activity.userName && (
                <span className="truncate max-w-[150px]">{activity.userName}</span>
              )}

              {activity.type === 'gmail_email' && (
                <>
                  {(activity.contactName || activity.userName) && <span>•</span>}
                  <span className="text-blue-500 font-medium">Thread</span>
                </>
              )}

              {activity.pinned && (
                <>
                  {(activity.contactName || activity.userName || activity.type === 'gmail_email') && <span>•</span>}
                  <span className="text-amber-500 font-medium">Pinned</span>
                </>
              )}
            </div>
          </div>
        </div>
      </div>
    </button>
  );
});

TimelineItem.displayName = "TimelineItem";
