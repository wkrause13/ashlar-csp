import { useState, useEffect } from "react";
import { useSearchParams, Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  Heart,
  AlertTriangle,
  CheckCircle,
  Phone,
  Mail,
  Calendar,
  Ticket,
  Plus,
  ChevronDown,
  ChevronRight,
  Loader2,
  DollarSign,
  Repeat,
  Target,
  Trash2,
  Pencil,
  FileText,
} from "lucide-react";
import { useAccountContext } from "../AccountLayout";
import { api } from "@/api/client";
import { EmailModal } from "../EmailModal";
import { CalendarEventModal } from "../CalendarEventModal";
import { TicketModal } from "../TicketModal";
import { GongCallModal } from "../GongCallModal";
import { TranscriptActivityLogModal } from "../TranscriptActivityLogModal";
import { SentimentTrendCard } from "../SentimentTrendCard";
import { LoggedActivityModal } from "../LoggedActivityModal";
import { CreateTaskModal } from "../CreateTaskModal";
import { CreateGoalModal } from "../CreateGoalModal";
import { AgentBadge } from "../AgentBadge";
import { TaskDetailModal } from "../TaskDetailModal";
import { GithubIssueModal } from "../GithubIssueModal";
import { ActivityWidget } from "../activity";
import { useModalDeepLink } from "@/hooks/useModalDeepLink";
import { cn } from "@/lib/utils";
import type {
  Activity,
  Task,
  ZendeskTicket,
  ActivityLog,
  GithubIssue,
  Goal,
  GoalActivity,
  GoalStatus,
} from "@/api/types";
import type { ExtendedActivity } from "@/api/types";

const priorityColors: Record<string, string> = {
  low: "bg-gray-100 text-gray-800",
  medium: "bg-blue-100 text-blue-800",
  high: "bg-orange-100 text-orange-800",
  urgent: "bg-red-100 text-red-800",
};

const goalStatusOptions: { value: GoalStatus; label: string; color: string }[] =
  [
    { value: "on_track", label: "On Track", color: "bg-emerald-500" },
    { value: "at_risk", label: "At Risk", color: "bg-amber-500" },
    { value: "off_track", label: "Off Track", color: "bg-rose-500" },
    { value: "complete", label: "Complete", color: "bg-slate-400" },
  ];

const evidenceStrengthLabels: Record<string, string> = {
  low: "Low confidence",
  medium: "Medium confidence",
  high: "High confidence",
};

function formatEvidenceStrength(strength?: string | null): string {
  return (
    evidenceStrengthLabels[strength ?? "medium"] ??
    evidenceStrengthLabels.medium
  );
}

const priorityLabels: Record<string, string> = {
  low: "Low priority",
  medium: "Medium priority",
  high: "High priority",
};

function formatGoalPriority(priority?: string | null): string {
  return priorityLabels[priority ?? "medium"] ?? priorityLabels.medium;
}

function formatCurrency(value: number | null): string {
  if (value === null || value === undefined) return "-";
  if (value >= 1000000) {
    return `$${(value / 1000000).toFixed(1)}M`;
  }
  if (value >= 1000) {
    return `$${(value / 1000).toFixed(0)}K`;
  }
  return `$${value.toFixed(0)}`;
}

function formatDueDate(dateStr: string | null): {
  text: string;
  isOverdue: boolean;
} {
  if (!dateStr) return { text: "No due date", isOverdue: false };
  const date = new Date(dateStr);
  const now = new Date();
  const today = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
  const dueDay = Date.UTC(
    date.getUTCFullYear(),
    date.getUTCMonth(),
    date.getUTCDate(),
  );
  const diffDays = Math.floor((dueDay - today) / 86400000);

  if (diffDays < 0)
    return { text: `${Math.abs(diffDays)}d overdue`, isOverdue: true };
  if (diffDays === 0) return { text: "Due today", isOverdue: false };
  if (diffDays === 1) return { text: "Due tomorrow", isOverdue: false };
  if (diffDays < 7) return { text: `Due in ${diffDays}d`, isOverdue: false };
  return { text: date.toLocaleDateString(), isOverdue: false };
}

function formatLastTouch(dateStr: string): { value: string; label: string } {
  const date = new Date(dateStr);
  const now = new Date();
  const diffMs = now.getTime() - date.getTime();
  const diffDays = Math.floor(diffMs / 86400000);
  const diffWeeks = Math.floor(diffDays / 7);
  const diffMonths = Math.floor(diffDays / 30);

  if (diffDays === 0) {
    return { value: "Today", label: "Last activity" };
  }
  if (diffDays === 1) {
    return { value: "Yesterday", label: "Last activity" };
  }
  if (diffDays < 7) {
    return { value: `${diffDays}d ago`, label: "Last activity" };
  }
  if (diffWeeks < 4) {
    return { value: `${diffWeeks}w ago`, label: "Last activity" };
  }
  if (diffMonths < 12) {
    return { value: `${diffMonths}mo ago`, label: "Last activity" };
  }
  return {
    value: `${Math.floor(diffMonths / 12)}y ago`,
    label: "Last activity",
  };
}

function formatGoalTargetDate(dateStr: string | null): string {
  if (!dateStr) return "No target date";
  return new Date(`${dateStr}T00:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
  });
}

function formatGoalActivityDate(dateStr: string | null | undefined): string {
  if (!dateStr) return "—";
  const parsed = new Date(dateStr);
  if (Number.isNaN(parsed.getTime()) || parsed.getUTCFullYear() < 1970) {
    return "—";
  }
  return parsed.toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

function getGoalStatusOption(status: GoalStatus) {
  return (
    goalStatusOptions.find((option) => option.value === status) ??
    goalStatusOptions[0]
  );
}

function getGoalActivityMeta(sourceType: string): {
  label: string;
  icon: typeof Mail;
  iconClassName: string;
} {
  switch (sourceType) {
    case "gmail_email":
      return {
        label: "Email Thread",
        icon: Mail,
        iconClassName:
          "bg-blue-100 text-blue-600 dark:bg-blue-950/40 dark:text-blue-300",
      };
    case "calendar_event":
      return {
        label: "Meeting",
        icon: Calendar,
        iconClassName:
          "bg-emerald-100 text-emerald-600 dark:bg-emerald-950/40 dark:text-emerald-300",
      };
    case "gong_call":
      return {
        label: "Gong Call",
        icon: Phone,
        iconClassName:
          "bg-purple-100 text-purple-600 dark:bg-purple-950/40 dark:text-purple-300",
      };
    case "zendesk_ticket":
      return {
        label: "Support Ticket",
        icon: Ticket,
        iconClassName:
          "bg-amber-100 text-amber-700 dark:bg-amber-950/40 dark:text-amber-300",
      };
    default:
      return {
        label: "Logged Activity",
        icon: FileText,
        iconClassName:
          "bg-slate-100 text-slate-600 dark:bg-slate-950/40 dark:text-slate-300",
      };
  }
}

const convertActivityToTicket = (activity: Activity): ZendeskTicket => {
  const metadata = activity.metadata as {
    ticketId?: string;
    ticket_id?: string;
    status?: string;
    priority?: string;
    url?: string;
    assignee?: string;
    tags?: string[];
  };
  return {
    id: activity.sourceRecordId || activity.id,
    ticketId: metadata.ticketId || metadata.ticket_id || "",
    subject: activity.title,
    description: activity.description,
    status: metadata.status || "open",
    priority: (metadata.priority as any) || null,
    requesterEmail: null,
    requesterName: activity.contactName || null,
    assigneeName: metadata.assignee || null,
    organizationName: null,
    url: metadata.url || null,
    tags: metadata.tags || [],
    createdAt: activity.timestamp,
    updatedAt: activity.timestamp,
  };
};

const convertActivityToGithubIssue = (activity: Activity): GithubIssue => {
  const metadata = activity.metadata as {
    asana_gid?: string;
    completed?: boolean;
    due_on?: string;
    tags?: string[];
    custom_fields?: Record<string, unknown>;
  };
  return {
    id: activity.id,
    asanaGid: metadata.asana_gid || "",
    title: activity.title,
    description: activity.description || null,
    completed: metadata.completed || false,
    completedAt: null,
    dueDate: metadata.due_on || null,
    asanaCreatedAt: activity.timestamp,
    asanaModifiedAt: activity.timestamp,
    assigneeName: activity.contactName || null,
    companyId: null,
    companyName: null,
    tags: metadata.tags || [],
    customFields: (metadata.custom_fields || {}) as Record<
      string,
      import("@/api/types").CustomFieldValue
    >,
    createdAt: activity.timestamp,
    updatedAt: activity.timestamp,
  };
};

// CSM Health Score labels and colors
const CSM_HEALTH_LABELS: Record<
  number,
  { label: string; color: string; bgColor: string }
> = {
  1: { label: "Very Bad", color: "text-red-700", bgColor: "bg-red-100" },
  2: { label: "Bad", color: "text-orange-700", bgColor: "bg-orange-100" },
  3: { label: "Neutral", color: "text-yellow-700", bgColor: "bg-yellow-100" },
  4: { label: "Good", color: "text-green-600", bgColor: "bg-green-100" },
  5: {
    label: "Very Good",
    color: "text-emerald-700",
    bgColor: "bg-emerald-100",
  },
};

function CSMHealthScoreCard() {
  const { company } = useAccountContext();
  const queryClient = useQueryClient();
  const [isEditing, setIsEditing] = useState(false);
  const [selectedScore, setSelectedScore] = useState<number | null>(
    company.csmHealthScore,
  );
  const [isSaving, setIsSaving] = useState(false);

  const currentScore = company.csmHealthScore;
  const scoreInfo = currentScore ? CSM_HEALTH_LABELS[currentScore] : null;

  const handleSave = async (score: number) => {
    setIsSaving(true);
    try {
      await api.updateCompany(company.id, { csmHealthScore: score });
      queryClient.invalidateQueries({ queryKey: ["company", company.id] });
      setSelectedScore(score);
      setIsEditing(false);
    } catch (error) {
      console.error("Failed to update CSM Health Score:", error);
    } finally {
      setIsSaving(false);
    }
  };

  return (
    <Card className="relative group">
      <CardHeader className="pb-2">
        <CardDescription className="flex items-center gap-1">
          <Heart className="h-3.5 w-3.5" />
          CSM Health Score
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isEditing ? (
          <div className="space-y-2">
            <div className="flex gap-1">
              {[1, 2, 3, 4, 5].map((score) => {
                const info = CSM_HEALTH_LABELS[score];
                return (
                  <TooltipProvider key={score}>
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <button
                          onClick={() => handleSave(score)}
                          disabled={isSaving}
                          className={`w-8 h-8 rounded-full flex items-center justify-center text-sm font-bold transition-all ${
                            selectedScore === score
                              ? `${info.bgColor} ${info.color} ring-2 ring-offset-1 ring-current`
                              : "bg-muted text-muted-foreground hover:bg-muted/80"
                          }`}
                        >
                          {score}
                        </button>
                      </TooltipTrigger>
                      <TooltipContent>
                        <p>{info.label}</p>
                      </TooltipContent>
                    </Tooltip>
                  </TooltipProvider>
                );
              })}
            </div>
            <Button
              variant="ghost"
              size="sm"
              className="text-xs h-6 px-2"
              onClick={() => setIsEditing(false)}
            >
              Cancel
            </Button>
          </div>
        ) : (
          <div className="cursor-pointer" onClick={() => setIsEditing(true)}>
            {currentScore && scoreInfo ? (
              <>
                <div className={`text-2xl font-bold ${scoreInfo.color}`}>
                  {currentScore}
                </div>
                <p className={`text-xs ${scoreInfo.color}`}>
                  {scoreInfo.label}
                </p>
              </>
            ) : (
              <>
                <div className="text-2xl font-bold text-muted-foreground">
                  -
                </div>
                <p className="text-xs text-muted-foreground">
                  Click to set score
                </p>
              </>
            )}
          </div>
        )}
      </CardContent>
    </Card>
  );
}

export function OverviewTab() {
  const { company, askAIAboutSurface } = useAccountContext();
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();
  const highlightId = searchParams.get("highlight");

  // Clear highlight param after it's been used
  useEffect(() => {
    if (highlightId) {
      const timer = setTimeout(() => {
        searchParams.delete("highlight");
        setSearchParams(searchParams, { replace: true });
      }, 3000);
      return () => clearTimeout(timer);
    }
  }, [highlightId, searchParams, setSearchParams]);

  // Deep link modal state
  const {
    modalType,
    itemId,
    commentId,
    highlightText,
    openModal,
    closeModal,
    isOpen,
  } = useModalDeepLink();
  const [selectedEmail, setSelectedEmail] = useState<Activity | null>(null);
  const [selectedEvent, setSelectedEvent] = useState<Activity | null>(null);
  const [selectedTicket, setSelectedTicket] = useState<ZendeskTicket | null>(
    null,
  );
  const [selectedTicketActivity, setSelectedTicketActivity] =
    useState<Activity | null>(null);
  const [selectedCall, setSelectedCall] = useState<Activity | null>(null);
  const [selectedLoggedActivity, setSelectedLoggedActivity] =
    useState<ActivityLog | null>(null);
  const [selectedLoggedActivityData, setSelectedLoggedActivityData] =
    useState<Activity | null>(null);
  const [selectedGithubIssue, setSelectedGithubIssue] =
    useState<GithubIssue | null>(null);
  const [isCreateTaskOpen, setIsCreateTaskOpen] = useState(false);
  const [isCreateGoalOpen, setIsCreateGoalOpen] = useState(false);
  const [initialTaskGoalId, setInitialTaskGoalId] = useState<string | null>(
    null,
  );
  const [expandedGoals, setExpandedGoals] = useState<Set<string>>(new Set());
  const [showCompletedGoals, setShowCompletedGoals] = useState(false);
  const [editingGoal, setEditingGoal] = useState<Goal | null>(null);
  const [showAIGenerated, setShowAIGenerated] = useState(false);
  const [showExternal, setShowExternal] = useState(false);

  // Query for deep-linked activity (only runs when itemId is present and not a logged activity)
  const {
    data: deepLinkedActivity,
    isLoading: isDeepLinkLoading,
    isError: isDeepLinkError,
  } = useQuery({
    queryKey: ["activity", company.id, itemId],
    queryFn: () => api.getActivityById(company.id, itemId!),
    enabled: !!itemId && !!modalType && modalType !== "logged",
    retry: 1,
  });

  // Query for deep-linked activity log (only runs when modalType is "logged")
  const { data: deepLinkedActivityLog, isLoading: isDeepLinkLogLoading } =
    useQuery({
      queryKey: ["activityLog", company.id, itemId],
      queryFn: () => api.getActivityLog(company.id, itemId!),
      enabled: !!itemId && modalType === "logged",
      retry: 1,
    });

  const activeLoggedActivity =
    selectedLoggedActivityData?.id === itemId
      ? selectedLoggedActivity
      : (deepLinkedActivityLog ?? null);
  const isTranscriptLoggedActivity =
    activeLoggedActivity?.systemType === "transcript";

  // Query for deep-linked task (only runs when modalType is "task")
  const { data: deepLinkedTask } = useQuery({
    queryKey: ["task", itemId],
    queryFn: () => api.getTask(itemId!),
    enabled: !!itemId && modalType === "task",
    retry: 1,
  });

  // Process deep link params and open appropriate modal
  useEffect(() => {
    if (!modalType || !itemId) {
      return;
    }

    // Wait for activity data if it's being fetched (except for logged activities and tasks which have their own queries)
    if (
      modalType !== "create-task" &&
      modalType !== "logged" &&
      modalType !== "task" &&
      !deepLinkedActivity
    ) {
      return;
    }

    // For logged activities, wait for the activity log data
    if (modalType === "logged" && !deepLinkedActivityLog) {
      return;
    }

    // Open the appropriate modal based on type
    switch (modalType) {
      case "email":
        if (deepLinkedActivity) {
          setSelectedEmail(deepLinkedActivity);
        }
        break;
      case "meeting":
        if (deepLinkedActivity) {
          setSelectedEvent(deepLinkedActivity);
        }
        break;
      case "call":
        if (deepLinkedActivity) {
          setSelectedCall(deepLinkedActivity);
        }
        break;
      case "ticket":
        if (deepLinkedActivity) {
          setSelectedTicket(convertActivityToTicket(deepLinkedActivity));
          setSelectedTicketActivity(deepLinkedActivity);
        }
        break;
      case "github-issue":
        if (deepLinkedActivity) {
          setSelectedGithubIssue(
            convertActivityToGithubIssue(deepLinkedActivity),
          );
        }
        break;
      case "logged":
        if (deepLinkedActivityLog) {
          setSelectedLoggedActivity(deepLinkedActivityLog);
        }
        break;
      case "create-task":
        setIsCreateTaskOpen(true);
        break;
      default:
        break;
    }
  }, [modalType, itemId, deepLinkedActivity, deepLinkedActivityLog]);

  // Handle activity click - opens modal with deep link
  const handleActivityClick = async (activity: ExtendedActivity) => {
    // Handle logged activities (if logData is already populated)
    if (activity.isLogged && activity.logData) {
      setSelectedLoggedActivity(activity.logData);
      setSelectedLoggedActivityData(activity);
      openModal("logged", activity.id);
      return;
    }

    // Handle both legacy types and backend source types
    switch (activity.type) {
      case "email":
      case "gmail_email":
        setSelectedEmail(activity);
        openModal("email", activity.id);
        break;
      case "meeting":
      case "calendar_event":
        setSelectedEvent(activity);
        openModal("meeting", activity.id);
        break;
      case "call":
      case "gong_call":
        setSelectedCall(activity);
        openModal("call", activity.id);
        break;
      case "ticket":
      case "zendesk_ticket":
      case "zendesk_comment":
        setSelectedTicket(convertActivityToTicket(activity));
        setSelectedTicketActivity(activity);
        openModal("ticket", activity.id);
        break;
      case "github_issue":
        setSelectedGithubIssue(convertActivityToGithubIssue(activity));
        openModal("github-issue", activity.id);
        break;
      case "activity_log":
        // Fetch the full activity log data from the API
        try {
          const logData = await api.getActivityLog(company.id, activity.id);
          setSelectedLoggedActivity(logData);
          setSelectedLoggedActivityData(activity);
          openModal("logged", activity.id);
        } catch (error) {
          console.error("Failed to fetch activity log:", error);
        }
        break;
    }
  };

  // Handle task click - opens task detail modal with deep link
  const handleTaskClick = (task: Task) => {
    openModal("task", { id: task.id });
  };

  // Handle task status toggle
  const handleToggleTaskStatus = async (task: Task) => {
    const newStatus = task.status === "complete" ? "" : "complete";
    try {
      await api.updateTask(task.id, { status: newStatus });
      invalidateOverviewGoalData();
      queryClient.invalidateQueries({ queryKey: ["task", task.id] });
    } catch (error) {
      console.error("Failed to update task:", error);
    }
  };

  // Handle task deleted
  const handleTaskDeleted = () => {
    invalidateOverviewGoalData();
  };

  const handleCloseLoggedActivity = () => {
    setSelectedLoggedActivity(null);
    setSelectedLoggedActivityData(null);
    closeModal();
  };

  // Fetch real tasks from API
  const { data: tasks = [], isLoading: isLoadingTasks } = useQuery({
    queryKey: ["companyTasks", company.id],
    queryFn: () => api.getCompanyTasks(company.id),
  });

  const { data: goals = [], isLoading: isLoadingGoals } = useQuery({
    queryKey: ["companyGoals", company.id],
    queryFn: () => api.listCompanyGoals(company.id),
  });

  const invalidateOverviewGoalData = () => {
    queryClient.invalidateQueries({ queryKey: ["companyGoals", company.id] });
    queryClient.invalidateQueries({ queryKey: ["companyTasks", company.id] });
  };

  const updateGoalMutation = useMutation({
    mutationFn: ({ goalId, status }: { goalId: string; status: GoalStatus }) =>
      api.updateGoal(goalId, { status }),
    onSuccess: invalidateOverviewGoalData,
  });

  const deleteGoalMutation = useMutation({
    mutationFn: (goalId: string) => api.deleteGoal(goalId),
    onSuccess: invalidateOverviewGoalData,
  });

  // Fetch real tickets from API
  const { data: tickets = [] } = useQuery({
    queryKey: ["companyTickets", company.id],
    queryFn: () => api.getCompanyTickets(company.id, 50, 0, "all"),
  });

  // Fetch upcoming calendar events
  const { data: calendarEventsData } = useQuery({
    queryKey: ["companyCalendarEvents", company.id],
    queryFn: () =>
      api.getCompanyActivities(company.id, {
        types: "calendar_event",
        dateFrom: new Date().toISOString(),
        limit: 10,
      }),
  });

  // Fetch most recent activity for "Last Touch" (past activities only)
  const { data: lastTouchData } = useQuery({
    queryKey: ["companyLastTouch", company.id],
    queryFn: () =>
      api.getCompanyActivities(company.id, {
        dateTo: new Date().toISOString(),
        sortBy: "updated" as const,
        limit: 1,
      }),
  });

  // Filter to only upcoming events (occurredAt in the future) and sort chronologically
  const upcomingCalendarEvents = (calendarEventsData?.activities || [])
    .filter((event) => {
      const occurredAt = new Date(event.occurredAt);
      return occurredAt > new Date();
    })
    .sort(
      (a, b) =>
        new Date(a.occurredAt).getTime() - new Date(b.occurredAt).getTime(),
    );

  // Task stats - open tasks are those not marked complete
  const standalonePendingTasks = tasks.filter(
    (t) => t.goalId == null && t.status !== "complete",
  );
  const pendingTasks = standalonePendingTasks.filter(
    (t) => t.status !== "complete",
  );
  const overdueTasks = pendingTasks.filter((t) => {
    if (!t.dueDate) return false;
    return new Date(t.dueDate) < new Date();
  });
  const upcomingTasks = pendingTasks.filter((t) => {
    if (!t.dueDate) return true;
    const dueDate = new Date(t.dueDate);
    const now = new Date();
    const weekFromNow = new Date(now.getTime() + 7 * 86400000);
    return dueDate >= now && dueDate <= weekFromNow;
  });
  const laterTasks = pendingTasks.filter((t) => {
    if (!t.dueDate) return false;
    const dueDate = new Date(t.dueDate);
    const now = new Date();
    const weekFromNow = new Date(now.getTime() + 7 * 86400000);
    return dueDate > weekFromNow;
  });

  // Filter tasks by AI-generated and External tags (both hidden by default)
  const taskMatchesFilters = (task: Task) => {
    const isGongAI = task.tags?.includes("gong-ai");
    const isExternal = task.tags?.includes("external");
    if (isGongAI && !showAIGenerated) return false;
    if (isExternal && !showExternal) return false;
    return true;
  };

  const filteredOverdueTasks = overdueTasks.filter(taskMatchesFilters);
  const filteredUpcomingTasks = upcomingTasks.filter(taskMatchesFilters);
  const filteredLaterTasks = laterTasks.filter(taskMatchesFilters);
  const filteredPendingTasks = pendingTasks.filter(taskMatchesFilters);

  // Ticket stats (Zendesk statuses: new, open, pending, hold = open; solved, closed = closed)
  const openTickets = tickets.filter(
    (t) =>
      t.status === "new" ||
      t.status === "open" ||
      t.status === "pending" ||
      t.status === "hold",
  );
  // Zendesk priority: low, normal, high, urgent - treat "urgent" as critical
  const criticalTickets = openTickets.filter((t) => t.priority === "urgent");
  const completedGoals = goals.filter((goal) => goal.status === "complete");
  const visibleGoals = showCompletedGoals
    ? goals
    : goals.filter((goal) => goal.status !== "complete");

  const toggleGoalExpanded = (goalId: string) => {
    setExpandedGoals((prev) => {
      const next = new Set(prev);
      if (next.has(goalId)) {
        next.delete(goalId);
      } else {
        next.add(goalId);
      }
      return next;
    });
  };

  const handleGoalStatusChange = (goalId: string, status: GoalStatus) => {
    updateGoalMutation.mutate({ goalId, status });
  };

  const handleGoalDelete = (goalId: string) => {
    deleteGoalMutation.mutate(goalId);
  };

  const handleGoalActivityClick = async (activity: GoalActivity) => {
    const sourceRecordId = activity.sourceRecordId ?? activity.id;
    if (!sourceRecordId) {
      return;
    }

    try {
      switch (activity.sourceType) {
        case "activity_log": {
          const logData = await api.getActivityLog(company.id, sourceRecordId);
          setSelectedLoggedActivity(logData);
          setSelectedLoggedActivityData(null);
          openModal("logged", sourceRecordId);
          return;
        }
        case "gmail_email": {
          const emailActivity = await api.getActivityById(
            company.id,
            sourceRecordId,
          );
          setSelectedEmail(emailActivity);
          openModal("email", sourceRecordId);
          return;
        }
        case "calendar_event": {
          const eventActivity = await api.getActivityById(
            company.id,
            sourceRecordId,
          );
          setSelectedEvent(eventActivity);
          openModal("meeting", sourceRecordId);
          return;
        }
        case "gong_call": {
          const callActivity = await api.getActivityById(
            company.id,
            sourceRecordId,
          );
          setSelectedCall(callActivity);
          openModal("call", sourceRecordId);
          return;
        }
        case "zendesk_ticket": {
          const ticketActivity = await api.getActivityById(
            company.id,
            sourceRecordId,
          );
          setSelectedTicket(convertActivityToTicket(ticketActivity));
          setSelectedTicketActivity(ticketActivity);
          openModal("ticket", sourceRecordId);
          return;
        }
        case "github_issue": {
          // github_issues are not in the interactions table, so we fetch
          // the GithubIssue shape directly rather than going through the
          // interaction-wrapper flow used by the other source types.
          const issue = await api.getGithubIssue(sourceRecordId);
          setSelectedGithubIssue(issue);
          openModal("github-issue", sourceRecordId);
          return;
        }
        default:
          return;
      }
    } catch (error) {
      console.error("Failed to fetch goal-linked activity:", error);
    }
  };

  const handleCreateTask = (goalId?: string) => {
    setInitialTaskGoalId(goalId ?? null);
    setIsCreateTaskOpen(true);
  };

  return (
    <div className="space-y-6">
      {/* Insight Cards Row */}
      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
        {/* ARR */}
        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <DollarSign className="h-3.5 w-3.5" />
              ARR
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">
              {formatCurrency(company.closedWonArr)}
            </div>
            <p className="text-xs text-muted-foreground">
              Annual Recurring Revenue
            </p>
          </CardContent>
        </Card>

        {/* Support Summary */}
        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <Ticket className="h-3.5 w-3.5" />
              Support
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{openTickets.length}</div>
            <div className="flex items-center gap-2 text-xs">
              {criticalTickets.length > 0 && (
                <span className="text-red-600 flex items-center gap-1">
                  <AlertTriangle className="h-3 w-3" />
                  {criticalTickets.length} critical
                </span>
              )}
              {criticalTickets.length === 0 && (
                <span className="text-green-600 flex items-center gap-1">
                  <CheckCircle className="h-3 w-3" />
                  No critical issues
                </span>
              )}
            </div>
          </CardContent>
        </Card>

        {/* Last Touch */}
        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <Calendar className="h-3.5 w-3.5" />
              Last Touch
            </CardDescription>
          </CardHeader>
          <CardContent>
            {lastTouchData?.activities?.[0] ? (
              <>
                <div className="text-2xl font-bold">
                  {
                    formatLastTouch(lastTouchData.activities[0].lastActivityAt)
                      .value
                  }
                </div>
                <p
                  className="text-xs text-muted-foreground truncate"
                  title={lastTouchData.activities[0].title}
                >
                  {lastTouchData.activities[0].title}
                </p>
              </>
            ) : (
              <>
                <div className="text-2xl font-bold text-muted-foreground">
                  -
                </div>
                <p className="text-xs text-muted-foreground truncate">
                  No recent activity
                </p>
              </>
            )}
          </CardContent>
        </Card>

        {/* CSM Health Score */}
        <CSMHealthScoreCard />

        {/* AI Sentiment - Double width */}
        <div className="xl:col-span-2">
          <SentimentTrendCard companyId={company.id} />
        </div>
      </div>

      {/* Two-column layout: Planned/Next + Activity Feed */}
      <div className="grid gap-6 lg:grid-cols-2">
        {/* Left: Planned / Next */}
        <Card>
          <CardHeader>
            <div>
              <CardTitle className="text-base">Planned / Next</CardTitle>
              <CardDescription>Upcoming tasks and meetings</CardDescription>
            </div>
          </CardHeader>
          <CardContent className="space-y-3">
            {isLoadingTasks ? (
              <div className="flex items-center justify-center py-8">
                <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
              </div>
            ) : (
              <>
                <div className="space-y-2">
                  <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                    Upcoming Meetings
                  </p>
                  {upcomingCalendarEvents.length > 0 ? (
                    upcomingCalendarEvents.slice(0, 5).map((event) => {
                      const eventDate = new Date(event.occurredAt);
                      const today = new Date();
                      const tomorrow = new Date(today);
                      tomorrow.setDate(tomorrow.getDate() + 1);
                      const isToday =
                        eventDate.toDateString() === today.toDateString();
                      const isTomorrow =
                        eventDate.toDateString() === tomorrow.toDateString();
                      let dateLabel: string;
                      if (isToday) {
                        dateLabel = `Today at ${eventDate.toLocaleTimeString("en-US", { hour: "numeric", minute: "2-digit" })}`;
                      } else if (isTomorrow) {
                        dateLabel = `Tomorrow at ${eventDate.toLocaleTimeString("en-US", { hour: "numeric", minute: "2-digit" })}`;
                      } else {
                        dateLabel = eventDate.toLocaleDateString("en-US", {
                          weekday: "short",
                          month: "short",
                          day: "numeric",
                          hour: "numeric",
                          minute: "2-digit",
                        });
                      }
                      return (
                        <button
                          key={event.id}
                          onClick={() =>
                            handleActivityClick(event as ExtendedActivity)
                          }
                          className="w-full flex items-center gap-3 p-2 rounded-lg hover:bg-accent text-left transition-colors"
                        >
                          <div className="flex-shrink-0 h-8 w-8 rounded-full bg-purple-100 dark:bg-purple-900/30 flex items-center justify-center">
                            <Calendar className="h-4 w-4 text-purple-600 dark:text-purple-400" />
                          </div>
                          <div className="flex-1 min-w-0">
                            <p className="text-sm font-medium truncate">
                              {event.title}
                            </p>
                            <div className="flex items-center gap-2 text-xs text-muted-foreground">
                              <span>{dateLabel}</span>
                              {event.isRecurring && (
                                <span className="flex items-center gap-1 text-purple-600 dark:text-purple-400">
                                  <Repeat className="h-3 w-3" />
                                  {event.recurrenceCadence}
                                </span>
                              )}
                            </div>
                          </div>
                        </button>
                      );
                    })
                  ) : (
                    <p className="text-sm text-muted-foreground py-2">
                      No upcoming meetings
                    </p>
                  )}
                </div>

                <div className="space-y-3 border-t border-border/50 pt-3">
                  <div className="flex items-center justify-between gap-2">
                    <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                      Goals
                    </p>
                    <div className="flex items-center gap-2">
                      {completedGoals.length > 0 && (
                        <Button
                          variant="ghost"
                          size="sm"
                          className="h-7 px-2 text-xs"
                          onClick={() => setShowCompletedGoals((prev) => !prev)}
                        >
                          {showCompletedGoals
                            ? "Hide Completed"
                            : "Show Completed"}
                        </Button>
                      )}
                      <Button
                        variant="outline"
                        size="sm"
                        className="h-7 px-2 text-xs"
                        onClick={() => setIsCreateGoalOpen(true)}
                      >
                        <Plus className="mr-1 h-3.5 w-3.5" />
                        Add Goal
                      </Button>
                    </div>
                  </div>

                  {isLoadingGoals ? (
                    <div className="flex items-center justify-center py-6">
                      <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                    </div>
                  ) : visibleGoals.length > 0 ? (
                    <div className="space-y-2">
                      {visibleGoals.map((goal) => (
                        <GoalItem
                          key={goal.id}
                          goal={goal}
                          expanded={expandedGoals.has(goal.id)}
                          isUpdating={updateGoalMutation.isPending}
                          isDeleting={deleteGoalMutation.isPending}
                          onToggleExpanded={() => toggleGoalExpanded(goal.id)}
                          onStatusChange={(status) =>
                            handleGoalStatusChange(goal.id, status)
                          }
                          onAddTask={() => handleCreateTask(goal.id)}
                          onEdit={() => setEditingGoal(goal)}
                          onDelete={() => handleGoalDelete(goal.id)}
                          onActivityClick={(activity) =>
                            handleGoalActivityClick(activity)
                          }
                          onTaskClick={handleTaskClick}
                          onTaskToggleStatus={handleToggleTaskStatus}
                        />
                      ))}
                    </div>
                  ) : (
                    <p className="text-sm text-muted-foreground py-2">
                      No active goals yet
                    </p>
                  )}
                </div>

                <div className="space-y-3 border-t border-border/50 pt-3">
                  <div className="flex items-center justify-between gap-2">
                    <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                      Upcoming Tasks
                    </p>
                    <div className="flex items-center gap-2">
                      <div className="flex items-center gap-1">
                        <button
                          onClick={() => setShowAIGenerated((prev) => !prev)}
                          className={cn(
                            "inline-flex items-center gap-0.5 rounded-full border px-2 py-0.5 text-[10px] font-medium transition-colors cursor-pointer",
                            showAIGenerated
                              ? "border-transparent bg-purple-100 text-purple-700"
                              : "border-border bg-muted text-muted-foreground opacity-60 line-through"
                          )}
                          title={showAIGenerated ? "Hide AI-generated tasks" : "Show AI-generated tasks"}
                        >
                          <Phone className="h-2.5 w-2.5" />
                          AI
                        </button>
                        <button
                          onClick={() => setShowExternal((prev) => !prev)}
                          className={cn(
                            "inline-flex items-center rounded-full border px-2 py-0.5 text-[10px] font-medium transition-colors cursor-pointer",
                            showExternal
                              ? "border-amber-300 text-amber-700 bg-amber-50"
                              : "border-border bg-muted text-muted-foreground opacity-60 line-through"
                          )}
                          title={showExternal ? "Hide external tasks" : "Show external tasks"}
                        >
                          External
                        </button>
                      </div>
                      <Button
                        variant="outline"
                        size="sm"
                        className="h-7 px-2 text-xs"
                        onClick={() => handleCreateTask()}
                      >
                        <Plus className="mr-1 h-3.5 w-3.5" />
                        Create Task
                      </Button>
                    </div>
                  </div>

                  {filteredOverdueTasks.length > 0 && (
                    <div className="space-y-2">
                      <p className="text-xs font-medium text-red-600 uppercase tracking-wider">
                        Overdue
                      </p>
                      {filteredOverdueTasks.map((task) => (
                        <TaskItem
                          key={task.id}
                          task={task}
                          onClick={() => handleTaskClick(task)}
                          onToggleStatus={() => handleToggleTaskStatus(task)}
                        />
                      ))}
                    </div>
                  )}

                  {filteredUpcomingTasks.length > 0 && (
                    <div className="space-y-2">
                      <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                        Due This Week
                      </p>
                      {filteredUpcomingTasks.slice(0, 5).map((task) => (
                        <TaskItem
                          key={task.id}
                          task={task}
                          onClick={() => handleTaskClick(task)}
                          onToggleStatus={() => handleToggleTaskStatus(task)}
                        />
                      ))}
                    </div>
                  )}

                  {filteredLaterTasks.length > 0 && (
                    <div className="space-y-2">
                      <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                        Later
                      </p>
                      {filteredLaterTasks.slice(0, 3).map((task) => (
                        <TaskItem
                          key={task.id}
                          task={task}
                          onClick={() => handleTaskClick(task)}
                          onToggleStatus={() => handleToggleTaskStatus(task)}
                        />
                      ))}
                    </div>
                  )}

                  {filteredPendingTasks.length === 0 && (
                    <p className="text-sm text-muted-foreground py-2">
                      No standalone tasks scheduled
                    </p>
                  )}
                </div>

                {filteredPendingTasks.length > 5 && (
                  <Button variant="ghost" className="w-full text-xs" asChild>
                    <Link to={`/tasks?accounts=${company.id}&assignee=__all__`}>
                      View all {pendingTasks.length} tasks
                      <ChevronRight className="h-4 w-4 ml-1" />
                    </Link>
                  </Button>
                )}
              </>
            )}
          </CardContent>
        </Card>

        {/* Right: Activity Widget */}
        <div className="h-[600px] border rounded-lg overflow-hidden">
          <ActivityWidget
            companyId={company.id}
            onActivityClick={handleActivityClick}
            highlightId={highlightId}
          />
        </div>
      </div>

      <EmailModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        activity={selectedEmail}
        open={isOpen("email")}
        onOpenChange={(open) => !open && closeModal()}
        highlightText={highlightText ?? undefined}
      />

      <CalendarEventModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        activity={selectedEvent}
        open={isOpen("meeting")}
        onOpenChange={(open) => !open && closeModal()}
      />

      <TicketModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        ticket={selectedTicket}
        open={isOpen("ticket")}
        onOpenChange={(open) => !open && closeModal()}
        activityId={selectedTicketActivity?.id}
        isPinned={selectedTicketActivity?.pinned}
        highlightCommentId={commentId ?? undefined}
        isLoading={isOpen("ticket") && !selectedTicket && isDeepLinkLoading}
        isError={isOpen("ticket") && !selectedTicket && isDeepLinkError}
      />

      <GongCallModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        activity={selectedCall}
        open={isOpen("call")}
        onOpenChange={(open) => !open && closeModal()}
        highlightText={highlightText ?? undefined}
      />

      <TranscriptActivityLogModal
        onAskAIAboutSurface={askAIAboutSurface}
        log={isTranscriptLoggedActivity ? activeLoggedActivity : null}
        open={
          isOpen("logged") &&
          (isTranscriptLoggedActivity ||
            (!activeLoggedActivity && isDeepLinkLogLoading))
        }
        onOpenChange={(open) => !open && handleCloseLoggedActivity()}
        activityId={selectedLoggedActivityData?.id}
        isPinned={selectedLoggedActivityData?.pinned}
        isLoading={
          isOpen("logged") && !activeLoggedActivity && isDeepLinkLogLoading
        }
      />

      <LoggedActivityModal
        onAskAIAboutSurface={askAIAboutSurface}
        log={!isTranscriptLoggedActivity ? activeLoggedActivity : null}
        open={
          isOpen("logged") &&
          !!activeLoggedActivity &&
          !isTranscriptLoggedActivity
        }
        onOpenChange={(open) => !open && handleCloseLoggedActivity()}
        onDeleted={invalidateOverviewGoalData}
        onUpdated={invalidateOverviewGoalData}
        activityId={selectedLoggedActivityData?.id}
        isPinned={selectedLoggedActivityData?.pinned}
        isLoading={
          isOpen("logged") && !activeLoggedActivity && isDeepLinkLogLoading
        }
      />

      <GithubIssueModal
        onAskAIAboutSurface={askAIAboutSurface}
        issue={selectedGithubIssue}
        open={isOpen("github-issue")}
        onOpenChange={(open) => !open && closeModal()}
      />

      <CreateTaskModal
        companyId={company.id}
        initialGoalId={initialTaskGoalId}
        open={isCreateTaskOpen}
        onOpenChange={(open) => {
          setIsCreateTaskOpen(open);
          if (!open) {
            setInitialTaskGoalId(null);
          }
        }}
        onTaskCreated={() => {
          setInitialTaskGoalId(null);
          setIsCreateTaskOpen(false);
          invalidateOverviewGoalData();
        }}
      />

      <CreateGoalModal
        companyId={company.id}
        open={isCreateGoalOpen}
        onOpenChange={setIsCreateGoalOpen}
        onGoalCreated={() => {
          setIsCreateGoalOpen(false);
          invalidateOverviewGoalData();
        }}
      />

      {editingGoal && (
        <CreateGoalModal
          key={editingGoal.id}
          companyId={company.id}
          goal={editingGoal}
          open
          onOpenChange={(open) => {
            if (!open) {
              setEditingGoal(null);
            }
          }}
          onGoalUpdated={() => {
            setEditingGoal(null);
            invalidateOverviewGoalData();
          }}
        />
      )}

      <TaskDetailModal
        task={deepLinkedTask ?? null}
        open={isOpen("task")}
        onOpenChange={(open) => !open && closeModal()}
        onTaskDeleted={handleTaskDeleted}
        onTaskUpdated={invalidateOverviewGoalData}
        onOpenGongCall={async (activityId) => {
          // Fetch the activity to populate the modal
          try {
            const activity = await api.getActivityById(company.id, activityId);
            setSelectedCall(activity);
            openModal("call", activityId);
          } catch (err) {
            console.error("Failed to open Gong call:", err);
          }
        }}
      />
    </div>
  );
}

function GoalItem({
  goal,
  expanded,
  isUpdating,
  isDeleting,
  onToggleExpanded,
  onStatusChange,
  onAddTask,
  onEdit,
  onDelete,
  onActivityClick,
  onTaskClick,
  onTaskToggleStatus,
}: {
  goal: Goal;
  expanded: boolean;
  isUpdating: boolean;
  isDeleting: boolean;
  onToggleExpanded: () => void;
  onStatusChange: (status: GoalStatus) => void;
  onAddTask: () => void;
  onEdit: () => void;
  onDelete: () => void;
  onActivityClick: (activity: GoalActivity) => void;
  onTaskClick: (task: Task) => void;
  onTaskToggleStatus: (task: Task) => void;
}) {
  const statusOption = getGoalStatusOption(goal.status);

  return (
    <div className="rounded-lg border border-border/60 bg-muted/20">
      <div className="flex items-start gap-3 p-3">
        <button
          type="button"
          onClick={onToggleExpanded}
          className="mt-0.5 flex h-6 w-6 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
          aria-label={expanded ? "Collapse goal" : "Expand goal"}
        >
          {expanded ? (
            <ChevronDown className="h-4 w-4" />
          ) : (
            <ChevronRight className="h-4 w-4" />
          )}
        </button>

        <div className="flex-1 min-w-0 space-y-3">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span
                  className={cn("h-2.5 w-2.5 rounded-full", statusOption.color)}
                />
                <Tooltip>
                  <TooltipTrigger asChild>
                    <p className="text-sm font-medium truncate">{goal.title}</p>
                  </TooltipTrigger>
                  <TooltipContent className="max-w-md">
                    {goal.title}
                  </TooltipContent>
                </Tooltip>
                <AgentBadge
                  createdByAgent={goal.createdByAgent}
                  lastEditedByAgent={goal.lastEditedByAgent}
                />
              </div>
              <div className="mt-1 flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
                <span className="flex items-center gap-1">
                  <Target className="h-3.5 w-3.5" />
                  {formatGoalTargetDate(goal.targetDate)}
                </span>
                <span>
                  {goal.tasks.length} linked task
                  {goal.tasks.length === 1 ? "" : "s"}
                </span>
                <span>
                  {goal.activities.length} linked activit
                  {goal.activities.length === 1 ? "y" : "ies"}
                </span>
              </div>
            </div>

            <div className="flex items-center gap-2">
              <Select
                value={goal.status}
                onValueChange={(value) => onStatusChange(value as GoalStatus)}
                disabled={isUpdating}
              >
                <SelectTrigger className="h-8 w-[130px] text-xs">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {goalStatusOptions.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {option.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>

              <Button
                variant="outline"
                size="sm"
                className="h-8 text-xs"
                onClick={onAddTask}
              >
                <Plus className="mr-1 h-3.5 w-3.5" />
                Add Task
              </Button>
            </div>
          </div>

          {expanded && (
            <div className="space-y-3 border-t border-border/50 pt-3">
              {goal.description && (
                <p className="text-sm text-muted-foreground">
                  {goal.description}
                </p>
              )}

              {(goal.goalStatement ||
                goal.whyThisMatters ||
                goal.evidenceSummary ||
                (goal.successIndicators?.length ?? 0) > 0) && (
                <div className="space-y-3 rounded-md border border-border/50 bg-background/60 p-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                      Goal Evidence
                    </p>
                    <Badge variant="outline" className="text-[11px]">
                      {formatGoalPriority(goal.priority)}
                    </Badge>
                  </div>

                  {goal.goalStatement && (
                    <div className="space-y-1">
                      <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                        Goal Statement
                      </p>
                      <p className="text-sm">{goal.goalStatement}</p>
                    </div>
                  )}

                  {goal.whyThisMatters && (
                    <div className="space-y-1">
                      <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                        Why This Matters
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {goal.whyThisMatters}
                      </p>
                    </div>
                  )}

                  {goal.evidenceSummary && (
                    <div className="space-y-1">
                      <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                        Evidence Summary
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {goal.evidenceSummary}
                      </p>
                    </div>
                  )}

                  {(goal.successIndicators?.length ?? 0) > 0 && (
                    <div className="space-y-2">
                      <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                        Success Indicators
                      </p>
                      <ul className="space-y-1">
                        {goal.successIndicators?.map((indicator) => (
                          <li
                            key={indicator}
                            className="flex items-start gap-2 text-sm"
                          >
                            <CheckCircle className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-600" />
                            <span>{indicator}</span>
                          </li>
                        ))}
                      </ul>
                    </div>
                  )}
                </div>
              )}

              {goal.tasks.length > 0 ? (
                <div className="space-y-1">
                  {goal.tasks.map((task) => (
                    <div
                      key={task.id}
                      className="rounded-md bg-background/80 p-1"
                    >
                      <TaskItem
                        task={task}
                        onClick={() => onTaskClick(task)}
                        onToggleStatus={() => onTaskToggleStatus(task)}
                      />
                    </div>
                  ))}
                </div>
              ) : (
                <p className="text-sm text-muted-foreground">
                  No tasks linked to this goal yet.
                </p>
              )}

              <div className="space-y-2">
                <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                  Linked Activity
                </p>
                {goal.activities.length > 0 ? (
                  <div className="space-y-1">
                    {goal.activities.map((activity) => (
                      <GoalActivityItem
                        key={`${activity.sourceType}-${activity.id}`}
                        activity={activity}
                        onClick={() => onActivityClick(activity)}
                      />
                    ))}
                  </div>
                ) : (
                  <p className="text-sm text-muted-foreground">
                    No activity linked to this goal yet.
                  </p>
                )}
              </div>

              <div className="flex items-center justify-end gap-1">
                <Button
                  variant="ghost"
                  size="sm"
                  className="h-8 text-xs"
                  onClick={onEdit}
                >
                  <Pencil className="mr-1 h-3.5 w-3.5" />
                  Edit Goal
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  className="h-8 text-xs text-destructive hover:text-destructive"
                  onClick={onDelete}
                  disabled={isDeleting}
                >
                  <Trash2 className="mr-1 h-3.5 w-3.5" />
                  Delete Goal
                </Button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function GoalActivityItem({
  activity,
  onClick,
}: {
  activity: GoalActivity;
  onClick: () => void;
}) {
  const meta = getGoalActivityMeta(activity.sourceType);
  const Icon = meta.icon;

  return (
    <button
      type="button"
      onClick={onClick}
      className="w-full rounded-md bg-background/80 px-3 py-2 text-left hover:bg-muted/70"
    >
      <div className="flex items-start gap-3">
        <div
          className={cn(
            "mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-full",
            meta.iconClassName,
          )}
        >
          <Icon className="h-4 w-4" />
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <p className="text-sm font-medium truncate">
                {activity.title || activity.activityTypeName || "Activity"}
              </p>
              <p className="mt-0.5 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                {meta.label}
              </p>
            </div>
            <span className="shrink-0 text-xs text-muted-foreground">
              {formatGoalActivityDate(activity.activityDate)}
            </span>
          </div>
          {activity.preview && (
            <p className="mt-1 text-xs text-muted-foreground line-clamp-2">
              {activity.preview}
            </p>
          )}
          {activity.rationale && (
            <div className="mt-2 rounded-md border border-border/50 bg-muted/40 px-2 py-1.5">
              <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-1.5">
                  <p className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                    Attribution rationale
                  </p>
                  <AgentBadge
                    createdByAgent={activity.createdByAgent}
                    lastEditedByAgent={activity.lastEditedByAgent}
                  />
                </div>
                <span className="text-[11px] text-muted-foreground">
                  {formatEvidenceStrength(activity.evidenceStrength)}
                </span>
              </div>
              <p className="text-xs text-muted-foreground">
                {activity.rationale}
              </p>
            </div>
          )}
        </div>
      </div>
    </button>
  );
}

function TaskItem({
  task,
  onClick,
  onToggleStatus,
}: {
  task: Task;
  onClick: () => void;
  onToggleStatus: () => void;
}) {
  const { text: dueText, isOverdue } = formatDueDate(task.dueDate);

  // Check for Gong AI tags
  const isGongAI = task.tags?.includes("gong-ai");
  const isExternal = task.tags?.includes("external");

  return (
    <div
      className="flex items-start gap-3 p-2 rounded-md hover:bg-muted/50 group cursor-pointer"
      onClick={onClick}
    >
      <input
        type="checkbox"
        className="mt-1 h-4 w-4 rounded border-gray-300 cursor-pointer"
        checked={task.status === "complete"}
        onClick={(e) => e.stopPropagation()}
        onChange={onToggleStatus}
      />
      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-2">
          <p
            className={`text-sm font-medium truncate ${
              task.status === "complete"
                ? "line-through text-muted-foreground"
                : ""
            }`}
          >
            {task.title}
          </p>
          {isGongAI && (
            <TooltipProvider>
              <Tooltip>
                <TooltipTrigger asChild>
                  <Badge className="text-[10px] px-1.5 py-0 bg-purple-100 text-purple-700 hover:bg-purple-100 flex items-center gap-0.5">
                    <Phone className="h-2.5 w-2.5" />
                    AI
                  </Badge>
                </TooltipTrigger>
                <TooltipContent>
                  <p>Auto-generated from Gong call</p>
                </TooltipContent>
              </Tooltip>
            </TooltipProvider>
          )}
          {isExternal && (
            <Badge
              variant="outline"
              className="text-[10px] px-1.5 py-0 border-amber-300 text-amber-700 bg-amber-50"
            >
              External
            </Badge>
          )}
        </div>
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          <span className={isOverdue ? "text-red-600 font-medium" : ""}>
            {dueText}
          </span>
          {task.assigneeName && (
            <>
              <span>·</span>
              <span>{task.assigneeName}</span>
            </>
          )}
        </div>
      </div>
      <Badge className={`text-xs ${priorityColors[task.priority]}`}>
        {task.priority}
      </Badge>
    </div>
  );
}
