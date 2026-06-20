import {
  Phone,
  Mail,
  Calendar,
  Ticket,
  FileText,
  MessageSquare,
  Rocket,
  Pin,
  Github,
} from "lucide-react";
import type { ActivityType, ActivityColor, DatePreset, SortBy } from "@/api/types";

// Layout constants
export const TIMELINE_X = 24; // px from left edge
export const ICON_SIZE = 32; // px
export const ITEM_GAP_Y = 16; // px
export const SCROLL_TRIGGER_OFFSET = 200; // px from bottom
export const DEFAULT_LIMIT = 20;
export const MAX_RENDERED_BEFORE_VIRTUAL = 200;

// Type priority for relevance sorting (server must match)
export const TYPE_PRIORITY: Record<ActivityType, number> = {
  // Legacy types
  meeting: 1,
  call: 2,
  email: 3,
  ticket: 4,
  slack: 5,
  note: 6,
  deploy: 7,
  // Backend source types
  calendar_event: 1,
  gong_call: 2,
  gmail_email: 3,
  zendesk_ticket: 4,
  zendesk_comment: 5,
  activity_log: 6,
  github_issue: 7,
};

// Color mapping for activity types
// Using opacity variants that work in both light and dark mode
export const ACTIVITY_COLORS: Record<ActivityType, ActivityColor> = {
  // Legacy types
  call: {
    bg: "bg-green-500/15",
    text: "text-green-600 dark:text-green-400",
    border: "border-green-500/30",
    icon: Phone,
  },
  email: {
    bg: "bg-blue-500/15",
    text: "text-blue-600 dark:text-blue-400",
    border: "border-blue-500/30",
    icon: Mail,
  },
  meeting: {
    bg: "bg-purple-500/15",
    text: "text-purple-600 dark:text-purple-400",
    border: "border-purple-500/30",
    icon: Calendar,
  },
  ticket: {
    bg: "bg-red-500/15",
    text: "text-red-600 dark:text-red-400",
    border: "border-red-500/30",
    icon: Ticket,
  },
  note: {
    bg: "bg-amber-500/15",
    text: "text-amber-600 dark:text-amber-400",
    border: "border-amber-500/30",
    icon: FileText,
  },
  slack: {
    bg: "bg-pink-500/15",
    text: "text-pink-600 dark:text-pink-400",
    border: "border-pink-500/30",
    icon: MessageSquare,
  },
  deploy: {
    bg: "bg-gray-500/15",
    text: "text-gray-600 dark:text-gray-400",
    border: "border-gray-500/30",
    icon: Rocket,
  },
  // Backend source types
  gong_call: {
    bg: "bg-green-500/15",
    text: "text-green-600 dark:text-green-400",
    border: "border-green-500/30",
    icon: Phone,
  },
  gmail_email: {
    bg: "bg-blue-500/15",
    text: "text-blue-600 dark:text-blue-400",
    border: "border-blue-500/30",
    icon: Mail,
  },
  calendar_event: {
    bg: "bg-purple-500/15",
    text: "text-purple-600 dark:text-purple-400",
    border: "border-purple-500/30",
    icon: Calendar,
  },
  zendesk_ticket: {
    bg: "bg-red-500/15",
    text: "text-red-600 dark:text-red-400",
    border: "border-red-500/30",
    icon: Ticket,
  },
  zendesk_comment: {
    bg: "bg-red-500/15",
    text: "text-red-600 dark:text-red-400",
    border: "border-red-500/30",
    icon: Ticket,
  },
  activity_log: {
    bg: "bg-amber-500/15",
    text: "text-amber-600 dark:text-amber-400",
    border: "border-amber-500/30",
    icon: FileText,
  },
  github_issue: {
    bg: "bg-gray-500/15",
    text: "text-gray-600 dark:text-gray-400",
    border: "border-gray-500/30",
    icon: Github,
  },
};

// Pinned activity color
export const PINNED_COLOR: ActivityColor = {
  bg: "bg-amber-500/20",
  text: "text-amber-600 dark:text-amber-400",
  border: "border-amber-500/40",
  icon: Pin,
};

// Date preset labels
export const DATE_PRESET_LABELS: Record<DatePreset, string> = {
  all: "All Time",
  today: "Today",
  "this-week": "This Week",
  "this-month": "This Month",
  "last-30-days": "Last 30 Days",
  "last-90-days": "Last 90 Days",
  custom: "Custom",
};

// Sort option labels
export const SORT_OPTIONS: Array<{ value: SortBy; label: string }> = [
  { value: "updated", label: "Updated" },
  { value: "created", label: "Created" },
  { value: "relevant", label: "Pinned" },
];

// Activity type labels (for display)
export const ACTIVITY_TYPE_LABELS: Record<ActivityType, string> = {
  // Legacy types (kept for backwards compatibility)
  call: "Calls",
  email: "Emails",
  meeting: "Meetings",
  ticket: "Tickets",
  note: "Notes",
  slack: "Slack",
  deploy: "Deploys",
  // Backend source types
  gong_call: "Calls",
  gmail_email: "Emails",
  calendar_event: "Meetings",
  zendesk_ticket: "Tickets",
  zendesk_comment: "Ticket Comments",
  activity_log: "Logged Activities",
  github_issue: "GitHub Issues",
};

// Types that appear in the filter dropdown (only backend source types)
export const FILTERABLE_ACTIVITY_TYPES: Array<{ type: ActivityType; label: string }> = [
  { type: "gong_call", label: "Calls" },
  { type: "gmail_email", label: "Emails" },
  { type: "calendar_event", label: "Meetings" },
  { type: "zendesk_ticket", label: "Tickets" },
  { type: "github_issue", label: "GitHub Issues" },
  { type: "activity_log", label: "Logged Activities" },
];
