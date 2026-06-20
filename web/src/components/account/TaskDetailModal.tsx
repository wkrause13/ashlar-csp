import { useState, useEffect, useRef } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Dialog,
  DialogContent,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";
import {
  Clock,
  User,
  ExternalLink,
  Loader2,
  MessageSquare,
  Calendar,
  Tag,
  Trash2,
  Phone,
  Sparkles,
  Save,
  Check,
  ChevronsUpDown,
  Send,
  Flag,
  CircleDot,
} from "lucide-react";
import { api } from "@/api/client";
import type { Task, TaskComment, TaskStatus, TaskPriority } from "@/api/types";

interface TaskDetailModalProps {
  task: Task | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onTaskDeleted?: (taskId: string) => void;
  onTaskUpdated?: () => void;
  onOpenGongCall?: (activityId: string) => void;
}

// Status configuration - use __none__ for UI since Radix Select doesn't allow empty strings
const statusOptions: { value: string; label: string; icon: React.ReactNode }[] = [
  { value: "__none__", label: "Not Set", icon: <CircleDot className="h-3.5 w-3.5 text-muted-foreground" /> },
  { value: "in_progress", label: "In Progress", icon: <CircleDot className="h-3.5 w-3.5 text-blue-500" /> },
  { value: "blocked", label: "Blocked", icon: <CircleDot className="h-3.5 w-3.5 text-red-500" /> },
  { value: "completed", label: "Complete", icon: <Check className="h-3.5 w-3.5 text-green-500" /> },
];

// Priority configuration
const priorityOptions: { value: TaskPriority; label: string; color: string }[] = [
  { value: "low", label: "Low", color: "text-muted-foreground" },
  { value: "medium", label: "Medium", color: "text-blue-500" },
  { value: "high", label: "High", color: "text-orange-500" },
];

const priorityColors: Record<string, string> = {
  low: "bg-muted text-muted-foreground",
  medium: "bg-blue-500/10 text-blue-600 dark:text-blue-400",
  high: "bg-orange-500/10 text-orange-600 dark:text-orange-400",
};

const statusColors: Record<string, string> = {
  "": "bg-muted text-muted-foreground",
  "__none__": "bg-muted text-muted-foreground",
  in_progress: "bg-blue-500/10 text-blue-600 dark:text-blue-400",
  blocked: "bg-red-500/10 text-red-600 dark:text-red-400",
  completed: "bg-green-500/10 text-green-600 dark:text-green-400",
};

function formatRelativeTime(dateStr: string): string {
  const date = new Date(dateStr);
  const now = new Date();
  const diffMs = now.getTime() - date.getTime();
  const diffMins = Math.floor(diffMs / 60000);
  const diffHours = Math.floor(diffMs / 3600000);
  const diffDays = Math.floor(diffMs / 86400000);

  if (diffMins < 1) return "just now";
  if (diffMins < 60) return `${diffMins}m ago`;
  if (diffHours < 24) return `${diffHours}h ago`;
  if (diffDays < 7) return `${diffDays}d ago`;
  return date.toLocaleDateString();
}

function formatDateForInput(dateStr: string | null): string {
  if (!dateStr) return "";
  const date = new Date(dateStr);
  return date.toISOString().split("T")[0];
}

function CommentItem({ comment, index }: { comment: TaskComment; index: number }) {
  return (
    <div
      className="p-4 rounded-xl bg-muted/30 border border-border/50 animate-fade-up"
      style={{ animationDelay: `${index * 50}ms` }}
    >
      <div className="flex items-start gap-3">
        <div className="h-9 w-9 rounded-full bg-gradient-to-br from-primary/20 to-primary/5 flex items-center justify-center shrink-0 ring-1 ring-primary/10">
          <User className="h-4 w-4 text-primary" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="font-medium text-sm">
              {comment.authorName || "Unknown"}
            </span>
            <span className="text-xs text-muted-foreground">
              {formatRelativeTime(comment.createdAt)}
            </span>
          </div>
          <div className="mt-2">
            {comment.htmlText ? (
              <div
                className="prose prose-sm max-w-none dark:prose-invert"
                dangerouslySetInnerHTML={{ __html: comment.htmlText }}
              />
            ) : comment.text ? (
              <pre className="text-sm whitespace-pre-wrap font-sans leading-relaxed text-foreground/90">
                {comment.text}
              </pre>
            ) : (
              <p className="text-sm text-muted-foreground italic">
                No content
              </p>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

export function TaskDetailModal({ task, open, onOpenChange, onTaskDeleted, onTaskUpdated, onOpenGongCall }: TaskDetailModalProps) {
  const queryClient = useQueryClient();
  const [isDeleting, setIsDeleting] = useState(false);
  const [isLoadingGongCall, setIsLoadingGongCall] = useState(false);

  // Title textarea ref for auto-resize
  const titleRef = useRef<HTMLTextAreaElement>(null);

  // Editable fields
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [status, setStatus] = useState<TaskStatus>("");
  const [priority, setPriority] = useState<TaskPriority>("medium");
  const [dueDate, setDueDate] = useState("");
  const [hasChanges, setHasChanges] = useState(false);

  // Assignee fields
  const [assigneeId, setAssigneeId] = useState<string | null>(null);
  const [externalAssignee, setExternalAssignee] = useState("");
  const [useExternalAssignee, setUseExternalAssignee] = useState(false);
  const [assigneeSearchOpen, setAssigneeSearchOpen] = useState(false);
  const [selectedGoalId, setSelectedGoalId] = useState<string | null>(null);

  // Initialize form when task changes
  useEffect(() => {
    if (task) {
      setTitle(task.title || "");
      setDescription(task.description || "");
      setStatus(task.status);
      setPriority(task.priority);
      setDueDate(formatDateForInput(task.dueDate));
      // Initialize assignee fields
      setAssigneeId(task.assigneeId || null);
      setExternalAssignee(task.externalAssignee || "");
      setUseExternalAssignee(!!task.externalAssignee && !task.assigneeId);
      setSelectedGoalId(task.goalId || null);
      setHasChanges(false);
    }
  }, [task]);

  // Auto-resize title textarea when title changes or modal opens
  useEffect(() => {
    if (titleRef.current && open) {
      titleRef.current.style.height = "auto";
      titleRef.current.style.height = `${titleRef.current.scrollHeight}px`;
    }
  }, [title, open]);

  const { data: taskDetail, isLoading } = useQuery({
    queryKey: ["task", task?.id],
    queryFn: () => (task ? api.getTask(task.id) : Promise.resolve(null)),
    enabled: !!task && open,
  });

  // Fetch active users for assignee picker
  const { data: usersData } = useQuery({
    queryKey: ["active-users-for-task"],
    queryFn: () => api.getActiveUsers(),
    enabled: open,
  });

  const eligibleGoalAccountId =
    taskDetail?.accounts.length === 1 ? taskDetail.accounts[0].id : null;
  const { data: goalsData = [], isLoading: isLoadingGoals } = useQuery({
    queryKey: ["companyGoals", eligibleGoalAccountId],
    queryFn: () => api.listCompanyGoals(eligibleGoalAccountId!),
    enabled: open && !!eligibleGoalAccountId,
  });

  useEffect(() => {
    if (taskDetail) {
      setSelectedGoalId(taskDetail.goalId);
    }
  }, [taskDetail]);

  // Track changes
  useEffect(() => {
    if (task) {
      const assigneeChanged =
        assigneeId !== (task.assigneeId || null) ||
        externalAssignee !== (task.externalAssignee || "");
      const goalChanged =
        selectedGoalId !== (taskDetail?.goalId ?? task.goalId ?? null);
      const changed =
        title !== (task.title || "") ||
        description !== (task.description || "") ||
        status !== task.status ||
        priority !== task.priority ||
        dueDate !== formatDateForInput(task.dueDate) ||
        assigneeChanged ||
        goalChanged;
      setHasChanges(changed);
    }
  }, [task, taskDetail, title, description, status, priority, dueDate, assigneeId, externalAssignee, selectedGoalId]);

  const users = usersData || [];
  const selectedAssignee = users.find((u) => u.id === assigneeId);

  const updateMutation = useMutation({
    mutationFn: (updates: {
      title?: string;
      description?: string;
      status?: string;
      priority?: string;
      dueDate?: string;
      assigneeId?: string;
      externalAssignee?: string;
      goalId?: string;
    }) => api.updateTask(task!.id, updates),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["tasks"] });
      queryClient.invalidateQueries({ queryKey: ["task", task?.id] });
      queryClient.invalidateQueries({ queryKey: ["companyTasks"] });
      queryClient.invalidateQueries({ queryKey: ["companyGoals", task?.companyId] });
      setHasChanges(false);
      onTaskUpdated?.();
    },
  });

  // Comment creation
  const [newCommentText, setNewCommentText] = useState("");
  const createCommentMutation = useMutation({
    mutationFn: (text: string) => api.createTaskComment(task!.id, text),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["task", task?.id] });
      setNewCommentText("");
    },
  });

  const handleAddComment = () => {
    const text = newCommentText.trim();
    if (text) {
      createCommentMutation.mutate(text);
    }
  };

  if (!task) {
    return null;
  }

  const comments = taskDetail?.comments || [];

  // Check for Gong AI tags
  const isGongAI = task.tags?.includes("gong-ai");
  const isExternal = task.tags?.includes("external");
  const isInternal = task.tags?.includes("internal");

  const handleOpenInAsana = () => {
    if (task.asanaGid) {
      window.open(`https://app.asana.com/0/0/${task.asanaGid}`, "_blank");
    }
  };

  // Handle clicking the "From Gong" badge to open the source Gong call
  const handleOpenGongCall = async () => {
    if (!task.sourceId || !onOpenGongCall) return;

    // sourceId format is "gong_call_id:index" - extract the gong_call_id
    const gongCallId = task.sourceId.split(":")[0];
    if (!gongCallId) return;

    setIsLoadingGongCall(true);
    try {
      const gongCall = await api.getGongCallByGongId(gongCallId);
      // Close this modal and open the Gong call modal
      onOpenChange(false);
      onOpenGongCall(gongCall.id);
    } catch (err) {
      console.error("Failed to look up Gong call:", err);
    } finally {
      setIsLoadingGongCall(false);
    }
  };

  const handleSave = () => {
    const updates: {
      title?: string;
      description?: string;
      status?: string;
      priority?: string;
      dueDate?: string;
      assigneeId?: string;
      externalAssignee?: string;
      goalId?: string;
    } = {};

    if (title !== task.title) updates.title = title;
    if (description !== (task.description || "")) updates.description = description;
    if (status !== task.status) updates.status = status;
    if (priority !== task.priority) updates.priority = priority;
    if (dueDate !== formatDateForInput(task.dueDate)) updates.dueDate = dueDate || undefined;

    // Handle assignee changes
    if (assigneeId !== (task.assigneeId || null)) {
      updates.assigneeId = assigneeId || "__clear__";
    }
    if (externalAssignee !== (task.externalAssignee || "")) {
      updates.externalAssignee = externalAssignee || "__clear__";
    }
    if (selectedGoalId !== (taskDetail?.goalId ?? task.goalId ?? null)) {
      updates.goalId = selectedGoalId || "__clear__";
    }

    if (Object.keys(updates).length > 0) {
      updateMutation.mutate(updates);
    }
  };

  const handleDelete = async () => {
    setIsDeleting(true);
    try {
      await api.deleteTask(task.id);
      onOpenChange(false);
      onTaskDeleted?.(task.id);
    } catch (error) {
      console.error("Failed to delete task:", error);
    } finally {
      setIsDeleting(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] flex flex-col p-0 gap-0 overflow-hidden">
        <DialogTitle className="sr-only">Edit Task</DialogTitle>

        {/* Hero Title Section */}
        <div className="relative px-8 pt-8 pb-6 bg-gradient-to-b from-muted/50 to-transparent">
          {/* Source badges - top right */}
          <div className="absolute top-4 right-4 flex items-center gap-2">
            {isGongAI && (
              <Badge
                className="gap-1.5 bg-purple-500/10 text-purple-600 dark:text-purple-400 border-purple-500/20"
              >
                <Sparkles className="h-3 w-3" />
                Gong AI
              </Badge>
            )}
            {isExternal && (
              <Badge variant="outline" className="border-amber-500/30 text-amber-600 dark:text-amber-400 bg-amber-500/5">
                External
              </Badge>
            )}
            {isInternal && !isExternal && isGongAI && (
              <Badge variant="outline" className="border-blue-500/30 text-blue-600 dark:text-blue-400 bg-blue-500/5">
                Internal
              </Badge>
            )}
          </div>

          {/* Task Title - Hero Element */}
          <div className="pr-24">
            <Textarea
              ref={titleRef}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              className="w-full text-[1.75rem] font-display font-semibold tracking-tight border-none shadow-none p-0 min-h-[42px] resize-none focus-visible:ring-0 focus-visible:ring-offset-0 bg-transparent placeholder:text-muted-foreground/50 leading-tight"
              placeholder="Task title..."
              rows={1}
            />
          </div>

          {/* Quick metadata row */}
          <div className="flex items-center gap-3 mt-4 text-sm text-muted-foreground">
            <div className="flex items-center gap-1.5">
              <Clock className="h-3.5 w-3.5" />
              <span>Created {formatRelativeTime(task.createdAt)}</span>
            </div>
            {task.source === "gong" && task.sourceId && onOpenGongCall && (
              <button
                onClick={handleOpenGongCall}
                className="flex items-center gap-1.5 text-purple-600 dark:text-purple-400 hover:underline transition-colors"
                disabled={isLoadingGongCall}
              >
                {isLoadingGongCall ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <Phone className="h-3.5 w-3.5" />
                )}
                <span>View Gong call</span>
              </button>
            )}
          </div>
        </div>

        {/* Scrollable content area */}
        <div className="flex-1 overflow-y-auto min-h-0 px-8">
          {/* Status, Priority, Due Date - Compact Row */}
          <div className="py-5 border-b border-border/50">
            <div className="grid grid-cols-3 gap-4">
              {/* Status */}
              <div className="space-y-2">
                <Label className="text-xs uppercase tracking-wider text-muted-foreground font-medium">Status</Label>
                <Select value={status || "__none__"} onValueChange={(v) => setStatus((v === "__none__" ? "" : v) as TaskStatus)}>
                  <SelectTrigger className={cn("h-9", statusColors[status || "__none__"])}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {statusOptions.map((opt) => (
                      <SelectItem key={opt.value} value={opt.value}>
                        <span className="flex items-center gap-2">
                          {opt.icon}
                          {opt.label}
                        </span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              {/* Priority */}
              <div className="space-y-2">
                <Label className="text-xs uppercase tracking-wider text-muted-foreground font-medium">Priority</Label>
                <Select value={priority} onValueChange={(v) => setPriority(v as TaskPriority)}>
                  <SelectTrigger className={cn("h-9", priorityColors[priority])}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {priorityOptions.map((opt) => (
                      <SelectItem key={opt.value} value={opt.value}>
                        <span className="flex items-center gap-2">
                          <Flag className={cn("h-3.5 w-3.5", opt.color)} />
                          {opt.label}
                        </span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              {/* Due Date */}
              <div className="space-y-2">
                <Label className="text-xs uppercase tracking-wider text-muted-foreground font-medium">Due Date</Label>
                <div className="relative">
                  <Calendar className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground pointer-events-none" />
                  <Input
                    type="date"
                    value={dueDate}
                    onChange={(e) => setDueDate(e.target.value)}
                    className="h-9 pl-9"
                  />
                </div>
              </div>
            </div>
          </div>

          {/* Description - Full Width with Generous Space */}
          <div className="py-6 border-b border-border/50">
            <Label className="text-xs uppercase tracking-wider text-muted-foreground font-medium mb-3 block">
              Description
            </Label>
            <Textarea
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Add a detailed description..."
              className="min-h-[120px] resize-none text-[15px] leading-relaxed bg-muted/30 border-border/50 focus:bg-background transition-colors"
            />
          </div>

          {/* Assignee Section */}
          <div className="py-6 border-b border-border/50">
            <div className="flex items-center justify-between mb-3">
              <Label className="text-xs uppercase tracking-wider text-muted-foreground font-medium">
                Assignee
              </Label>
              <div className="flex items-center gap-2 text-xs">
                <span className={cn("transition-colors", !useExternalAssignee ? "text-foreground font-medium" : "text-muted-foreground")}>Team</span>
                <Switch
                  checked={useExternalAssignee}
                  onCheckedChange={(checked) => {
                    setUseExternalAssignee(checked);
                    if (checked) {
                      setAssigneeId(null);
                    } else {
                      setExternalAssignee("");
                    }
                  }}
                  className="scale-90"
                />
                <span className={cn("transition-colors", useExternalAssignee ? "text-foreground font-medium" : "text-muted-foreground")}>External</span>
              </div>
            </div>

            {!useExternalAssignee ? (
              <Popover open={assigneeSearchOpen} onOpenChange={setAssigneeSearchOpen}>
                <PopoverTrigger asChild>
                  <Button
                    variant="outline"
                    role="combobox"
                    aria-expanded={assigneeSearchOpen}
                    className="w-full justify-between h-10 bg-muted/30 border-border/50 hover:bg-muted/50"
                  >
                    <span className="flex items-center gap-2">
                      <div className="h-6 w-6 rounded-full bg-primary/10 flex items-center justify-center">
                        <User className="h-3.5 w-3.5 text-primary" />
                      </div>
                      <span className={cn(!selectedAssignee && !task?.assigneeName && "text-muted-foreground")}>
                        {selectedAssignee?.name || task?.assigneeName || "Select assignee..."}
                      </span>
                    </span>
                    <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
                  </Button>
                </PopoverTrigger>
                <PopoverContent className="w-[400px] p-0">
                  <Command>
                    <CommandInput placeholder="Search team members..." />
                    <CommandList>
                      <CommandEmpty>No team member found.</CommandEmpty>
                      <CommandGroup>
                        {/* Option to clear selection */}
                        <CommandItem
                          value="__none__"
                          onSelect={() => {
                            setAssigneeId(null);
                            setAssigneeSearchOpen(false);
                          }}
                        >
                          <Check
                            className={cn(
                              "mr-2 h-4 w-4",
                              !assigneeId ? "opacity-100" : "opacity-0"
                            )}
                          />
                          <span className="text-muted-foreground">No assignee</span>
                        </CommandItem>
                        {users.map((user) => (
                          <CommandItem
                            key={user.id}
                            value={user.name || user.email}
                            onSelect={() => {
                              setAssigneeId(user.id);
                              setAssigneeSearchOpen(false);
                            }}
                          >
                            <Check
                              className={cn(
                                "mr-2 h-4 w-4",
                                assigneeId === user.id ? "opacity-100" : "opacity-0"
                              )}
                            />
                            <div className="flex flex-col">
                              <span>{user.name}</span>
                              <span className="text-xs text-muted-foreground">{user.email}</span>
                            </div>
                          </CommandItem>
                        ))}
                      </CommandGroup>
                    </CommandList>
                  </Command>
                </PopoverContent>
              </Popover>
            ) : (
              <Input
                placeholder="Enter external assignee name or email"
                value={externalAssignee}
                onChange={(e) => setExternalAssignee(e.target.value)}
                className="h-10 bg-muted/30 border-border/50"
              />
            )}
          </div>

          <div className="py-6 border-b border-border/50">
            <Label className="text-xs uppercase tracking-wider text-muted-foreground font-medium mb-3 block">
              Goal
            </Label>
            {!taskDetail && isLoading ? (
              <p className="text-sm text-muted-foreground">Loading goal options...</p>
            ) : eligibleGoalAccountId ? (
              <div className="space-y-2">
                <Select
                  value={selectedGoalId ?? "__none__"}
                  onValueChange={(value) => setSelectedGoalId(value === "__none__" ? null : value)}
                  disabled={isLoadingGoals}
                >
                  <SelectTrigger aria-label="Goal" className="h-10 bg-muted/30 border-border/50">
                    <SelectValue placeholder={isLoadingGoals ? "Loading goals..." : "Select goal"} />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="__none__">No goal</SelectItem>
                    {goalsData.map((goal) => (
                      <SelectItem key={goal.id} value={goal.id}>
                        {goal.title}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <p className="text-xs text-muted-foreground">
                  Link this task to a goal for {taskDetail?.accounts[0]?.name || "this account"}.
                </p>
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">
                Goal linking is unavailable for tasks linked to multiple accounts.
              </p>
            )}
          </div>

          {/* Tags */}
          {task.tags && task.tags.length > 0 && (
            <div className="py-5 border-b border-border/50">
              <Label className="text-xs uppercase tracking-wider text-muted-foreground font-medium mb-3 block">
                Tags
              </Label>
              <div className="flex flex-wrap gap-2">
                {task.tags.map((tag) => {
                  if (tag === "gong-ai" || tag === "external" || tag === "internal") {
                    return null; // Already shown in header
                  }
                  return (
                    <Badge key={tag} variant="outline" className="text-xs">
                      <Tag className="h-3 w-3 mr-1" />
                      {tag}
                    </Badge>
                  );
                })}
              </div>
            </div>
          )}

          {/* Comments section */}
          <div className="py-6">
            <div className="flex items-center gap-2 mb-4">
              <MessageSquare className="h-4 w-4 text-muted-foreground" />
              <span className="text-xs uppercase tracking-wider text-muted-foreground font-medium">
                Comments
              </span>
              <span className="text-xs text-muted-foreground">({comments.length})</span>
            </div>

            {isLoading ? (
              <div className="flex items-center justify-center py-8">
                <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
              </div>
            ) : comments.length === 0 ? (
              <div className="text-center py-8 text-muted-foreground">
                <MessageSquare className="h-8 w-8 mx-auto mb-2 opacity-30" />
                <p className="text-sm">No comments yet</p>
              </div>
            ) : (
              <div className="space-y-3 max-h-[280px] overflow-y-auto pr-1">
                {comments.map((comment, index) => (
                  <CommentItem key={comment.id} comment={comment} index={index} />
                ))}
              </div>
            )}
          </div>
        </div>

        {/* Fixed Footer - Actions + Comment Input */}
        <div className="shrink-0 border-t border-border/50 bg-muted/30 px-8 py-5">
          {/* Comment Input */}
          <div className="flex gap-3 mb-4">
            <Textarea
              placeholder="Add a comment..."
              value={newCommentText}
              onChange={(e) => setNewCommentText(e.target.value)}
              rows={2}
              className="flex-1 resize-none min-h-[60px] bg-background"
              onKeyDown={(e) => {
                if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
                  e.preventDefault();
                  handleAddComment();
                }
              }}
            />
            <Button
              size="icon"
              onClick={handleAddComment}
              disabled={!newCommentText.trim() || createCommentMutation.isPending}
              className="h-[60px] w-[60px] shrink-0"
            >
              {createCommentMutation.isPending ? (
                <Loader2 className="h-5 w-5 animate-spin" />
              ) : (
                <Send className="h-5 w-5" />
              )}
            </Button>
          </div>
          <p className="text-xs text-muted-foreground mb-4">
            Press <kbd className="px-1.5 py-0.5 bg-muted rounded text-[10px] font-mono">⌘</kbd> + <kbd className="px-1.5 py-0.5 bg-muted rounded text-[10px] font-mono">Enter</kbd> to send
          </p>

          {/* Action Buttons */}
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              {task.asanaGid && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={handleOpenInAsana}
                  className="gap-2"
                >
                  <ExternalLink className="h-4 w-4" />
                  Asana
                </Button>
              )}
              <AlertDialog>
                <AlertDialogTrigger asChild>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="text-destructive hover:text-destructive hover:bg-destructive/10 gap-2"
                    disabled={isDeleting}
                  >
                    {isDeleting ? (
                      <Loader2 className="h-4 w-4 animate-spin" />
                    ) : (
                      <Trash2 className="h-4 w-4" />
                    )}
                    Delete
                  </Button>
                </AlertDialogTrigger>
                <AlertDialogContent>
                  <AlertDialogHeader>
                    <AlertDialogTitle>Delete Task</AlertDialogTitle>
                    <AlertDialogDescription>
                      Are you sure you want to delete this task? This action cannot be undone.
                      {task.asanaGid && " The task will also be deleted from Asana."}
                    </AlertDialogDescription>
                  </AlertDialogHeader>
                  <AlertDialogFooter>
                    <AlertDialogCancel>Cancel</AlertDialogCancel>
                    <AlertDialogAction
                      onClick={handleDelete}
                      className="bg-destructive hover:bg-destructive/90"
                    >
                      Delete
                    </AlertDialogAction>
                  </AlertDialogFooter>
                </AlertDialogContent>
              </AlertDialog>
            </div>

            {hasChanges && (
              <Button
                onClick={handleSave}
                disabled={updateMutation.isPending}
                className="gap-2 min-w-[100px]"
              >
                {updateMutation.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <>
                    <Save className="h-4 w-4" />
                    Save Changes
                  </>
                )}
              </Button>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
