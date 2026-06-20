// web/src/pages/tasks.tsx
import { useState, useEffect } from "react";
import { useSearchParams, Link, useNavigate } from "react-router-dom";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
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
  Plus,
  Search,
  List,
  Calendar,
  Building2,
  ChevronDown,
  ChevronRight,
  Loader2,
  AlertCircle,
  Phone,
  X,
  User,
} from "lucide-react";
import { cn } from "@/lib/utils";
import { CreateTaskModal } from "@/components/account/CreateTaskModal";
import { TaskDetailModal } from "@/components/account/TaskDetailModal";
import { TaskFilterDropdown } from "@/components/tasks/TaskFilterDropdown";
import { useAuth } from "@/context/AuthContext";
import { useModalDeepLink } from "@/hooks/useModalDeepLink";
import type {
  TaskListItem,
  TaskListParams,
  TaskStatusFilter,
  TaskViewMode,
  TaskPriority,
  Task,
  TaskFilterAssignee,
  TaskFilterCompany,
} from "@/api/types";

const priorityColors: Record<string, string> = {
  low: "bg-gray-100 text-gray-800 dark:bg-gray-800 dark:text-gray-300",
  medium: "bg-blue-100 text-blue-800 dark:bg-blue-900 dark:text-blue-300",
  high: "bg-orange-100 text-orange-800 dark:bg-orange-900 dark:text-orange-300",
};

const healthColors: Record<string, string> = {
  healthy: "text-green-600",
  needs_attention: "text-yellow-600",
  at_risk: "text-red-600",
};

const healthIcons: Record<string, string> = {
  healthy: "🟢",
  needs_attention: "🟡",
  at_risk: "🔴",
};

function formatDueDate(dateStr: string | null): { text: string; isOverdue: boolean } {
  if (!dateStr) return { text: "No due date", isOverdue: false };
  const date = new Date(dateStr);
  const now = new Date();
  const today = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
  const dueDay = Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate());
  const diffDays = Math.floor((dueDay - today) / 86400000);

  if (diffDays < 0) return { text: `${Math.abs(diffDays)}d overdue`, isOverdue: true };
  if (diffDays === 0) return { text: "Today", isOverdue: false };
  if (diffDays === 1) return { text: "Tomorrow", isOverdue: false };
  if (diffDays < 7) return { text: `${diffDays}d`, isOverdue: false };
  return { text: date.toLocaleDateString("en-US", { month: "short", day: "numeric" }), isOverdue: false };
}

function groupTasksByTime(tasks: TaskListItem[]) {
  const now = new Date();
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const weekFromNow = new Date(today.getTime() + 7 * 86400000);

  const groups: Record<string, TaskListItem[]> = {
    overdue: [],
    today: [],
    thisWeek: [],
    later: [],
    noDueDate: [],
  };

  for (const task of tasks) {
    if (!task.dueDate) {
      groups.noDueDate.push(task);
    } else {
      const dueDate = new Date(task.dueDate);
      const dueDay = new Date(dueDate.getFullYear(), dueDate.getMonth(), dueDate.getDate());

      if (dueDay < today && task.status !== "complete") {
        groups.overdue.push(task);
      } else if (dueDay.getTime() === today.getTime()) {
        groups.today.push(task);
      } else if (dueDay <= weekFromNow) {
        groups.thisWeek.push(task);
      } else {
        groups.later.push(task);
      }
    }
  }

  return groups;
}

function groupTasksByAccount(tasks: TaskListItem[]) {
  const groups: Record<string, { name: string; health: string | null; tasks: TaskListItem[] }> = {};
  const noAccountKey = "__no_account__";

  for (const task of tasks) {
    // Handle tasks with multiple accounts or no accounts
    const taskAccounts = task.accounts || [];

    if (taskAccounts.length === 0) {
      // Task has no accounts
      if (!groups[noAccountKey]) {
        groups[noAccountKey] = {
          name: "No Account",
          health: null,
          tasks: [],
        };
      }
      groups[noAccountKey].tasks.push(task);
    } else {
      // Add task to each of its accounts
      for (const account of taskAccounts) {
        if (!groups[account.id]) {
          groups[account.id] = {
            name: account.name || "Unknown Account",
            health: null, // We don't have health in TaskAccountInfo
            tasks: [],
          };
        }
        groups[account.id].tasks.push(task);
      }
    }
  }

  return Object.entries(groups).sort((a, b) => {
    // Put "No Account" at the end
    if (a[0] === noAccountKey) return 1;
    if (b[0] === noAccountKey) return -1;
    return a[1].name.localeCompare(b[1].name);
  });
}

export function TasksPage() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const { user } = useAuth();

  // Parse URL params
  const status = (searchParams.get("status") as TaskStatusFilter) || "all";
  const priority = (searchParams.get("priority") as TaskPriority | "all") || "all";
  const accounts = searchParams.get("accounts")?.split(",").filter(Boolean) || [];
  const assigneeFilterParam = searchParams.get("assignee") || "";
  const companyFilter = searchParams.get("company") || "";
  const searchQuery = searchParams.get("q") || "";
  const viewMode = (searchParams.get("view") as TaskViewMode) || "flat";

  // Deep linking for modals
  const { itemId, openModal, closeModal, isOpen } = useModalDeepLink();

  // Local state
  const [searchInput, setSearchInput] = useState(searchQuery);
  const [selectedTask, setSelectedTask] = useState<Task | null>(null);
  const [expandedGroups, setExpandedGroups] = useState<Set<string>>(new Set(["overdue", "today", "thisWeek"]));

  // Fetch task from deep link URL param
  const { data: deepLinkedTask } = useQuery({
    queryKey: ["task", itemId],
    queryFn: () => api.getTask(itemId!),
    enabled: !!itemId && isOpen("task"),
  });

  // When deep-linked task loads, set it as selected
  useEffect(() => {
    if (deepLinkedTask && isOpen("task")) {
      setSelectedTask(deepLinkedTask);
    }
  }, [deepLinkedTask, isOpen]);

  // Update URL params
  const updateParams = (updates: Partial<Omit<TaskListParams, 'scope'> & { view?: TaskViewMode }>) => {
    const newParams = new URLSearchParams(searchParams);
    Object.entries(updates).forEach(([key, value]) => {
      if (value === undefined || value === "" || value === "all" || (Array.isArray(value) && value.length === 0)) {
        newParams.delete(key);
      } else if (Array.isArray(value)) {
        newParams.set(key, value.join(","));
      } else {
        newParams.set(key, String(value));
      }
    });
    setSearchParams(newParams);
  };

  // Debounced search
  const handleSearchChange = (value: string) => {
    setSearchInput(value);
    const timeout = setTimeout(() => {
      updateParams({ q: value });
    }, 300);
    return () => clearTimeout(timeout);
  };

  // Fetch filter options
  const { data: filterOptions } = useQuery({
    queryKey: ["tasks-filter-options"],
    queryFn: () => api.getTasksFilterOptions(),
  });

  // Find current user's ID from filter options to use as default assignee
  const currentUserAssignee = filterOptions?.assignees.find(
    (a) => a.email === user?.email
  );

  // Default to current user if no assignee specified in URL
  // Use "__all__" to explicitly show all assignees (vs empty which defaults to current user)
  const assigneeFilter = assigneeFilterParam === "__all__"
    ? ""
    : (assigneeFilterParam || currentUserAssignee?.id || "");

  // Fetch tasks
  const { data, isLoading, error } = useQuery({
    queryKey: ["tasks", { status, priority, accounts, assignee: assigneeFilter || undefined, company: companyFilter || undefined, q: searchQuery || undefined }],
    queryFn: () => api.getTasks({ status, priority, accounts, assignee: assigneeFilter || undefined, company: companyFilter || undefined, q: searchQuery || undefined, limit: 200 }),
    enabled: !!filterOptions, // Wait for filter options to load to get default assignee
  });

  // Update task mutation
  const updateMutation = useMutation({
    mutationFn: ({ id, updates }: { id: string; updates: { status?: string; priority?: string; dueDate?: string } }) =>
      api.updateTask(id, updates),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["tasks"] });
    },
  });

  // Handle task click
  const handleTaskClick = async (task: TaskListItem) => {
    const fullTask = await api.getTask(task.id);
    setSelectedTask(fullTask);
    openModal("task", { id: task.id });
  };

  // Handle status toggle
  const handleToggleStatus = (task: TaskListItem) => {
    const newStatus = task.status === "complete" ? "" : "complete";
    updateMutation.mutate({ id: task.id, updates: { status: newStatus } });
  };

  // Handle inline priority change
  const handlePriorityChange = (task: TaskListItem, newPriority: string) => {
    updateMutation.mutate({ id: task.id, updates: { priority: newPriority } });
  };

  // Handle inline status change
  const handleStatusChange = (task: TaskListItem, newStatus: string) => {
    updateMutation.mutate({ id: task.id, updates: { status: newStatus } });
  };

  // Toggle group expansion
  const toggleGroup = (group: string) => {
    setExpandedGroups((prev) => {
      const next = new Set(prev);
      if (next.has(group)) {
        next.delete(group);
      } else {
        next.add(group);
      }
      return next;
    });
  };

  // Check if any filters are active (excluding the default assignee filter)
  // "__all__" means "show all" which is an active filter (different from default "my tasks")
  const hasActiveFilters = status !== "all" || priority !== "all" || accounts.length > 0 || (assigneeFilterParam && assigneeFilterParam !== currentUserAssignee?.id && assigneeFilterParam !== "__all__") || assigneeFilterParam === "__all__" || companyFilter || searchQuery;

  // Clear all filters (resets to default which is current user's tasks)
  const clearFilters = () => {
    setSearchInput("");
    setSearchParams(new URLSearchParams({ view: viewMode }));
  };

  const tasks = data?.tasks || [];
  const stats = data?.stats || { overdue: 0, dueToday: 0, open: 0 };

  return (
    <div className="flex flex-col h-full">
      {/* Header */}
      <div className="flex items-center justify-between p-4 border-b">
        <h1 className="text-2xl font-bold">Tasks</h1>
        <Button onClick={() => openModal("create-task")}>
          <Plus className="h-4 w-4 mr-2" />
          Create Task
        </Button>
      </div>

      {/* Stats Bar */}
      <div className="flex items-center gap-4 px-4 py-2 border-b bg-muted/30">
        <button
          onClick={() => updateParams({ status: "overdue" })}
          className={cn(
            "text-sm font-medium transition-colors",
            status === "overdue" ? "text-red-600" : "text-muted-foreground hover:text-foreground"
          )}
        >
          Overdue ({stats.overdue})
        </button>
        <span className="text-muted-foreground">·</span>
        <button
          onClick={() => updateParams({ status: status === "all" ? "open" : "all" })}
          className={cn(
            "text-sm font-medium transition-colors",
            status === "open" ? "text-primary" : "text-muted-foreground hover:text-foreground"
          )}
        >
          Due Today ({stats.dueToday})
        </button>
        <span className="text-muted-foreground">·</span>
        <span className="text-sm text-muted-foreground">Open ({stats.open})</span>
      </div>

      {/* Filter Bar */}
      <div className="flex items-center gap-3 p-4 border-b flex-wrap">
        {/* Status */}
        <Select value={status} onValueChange={(v) => updateParams({ status: v as TaskStatusFilter })}>
          <SelectTrigger className="w-[120px]">
            <SelectValue placeholder="Status" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Status</SelectItem>
            <SelectItem value="open">Open</SelectItem>
            <SelectItem value="in_progress">In Progress</SelectItem>
            <SelectItem value="blocked">Blocked</SelectItem>
            <SelectItem value="complete">Complete</SelectItem>
            <SelectItem value="overdue">Overdue</SelectItem>
          </SelectContent>
        </Select>

        {/* Priority */}
        <Select value={priority} onValueChange={(v) => updateParams({ priority: v as TaskPriority | "all" })}>
          <SelectTrigger className="w-[120px]">
            <SelectValue placeholder="Priority" />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">All Priority</SelectItem>
            <SelectItem value="high">High</SelectItem>
            <SelectItem value="medium">Medium</SelectItem>
            <SelectItem value="low">Low</SelectItem>
          </SelectContent>
        </Select>

        {/* Assignee Filter */}
        <TaskFilterDropdown<TaskFilterAssignee>
          options={filterOptions?.assignees || []}
          value={assigneeFilterParam === "__all__" ? "__all__" : (assigneeFilter || null)}
          onValueChange={(v) => updateParams({ assignee: v || undefined })}
          placeholder="All Assignees"
          emptyText="No assignees found"
          searchPlaceholder="Search assignees..."
          className="w-[180px]"
          specialOptions={[{ id: "__unassigned__", label: "Unassigned" }]}
          allValue="__all__"
          renderOption={(assignee) => (
            <div className="flex items-center gap-2">
              <User className="h-3 w-3 text-muted-foreground" />
              <span className="truncate">{assignee.name}</span>
            </div>
          )}
        />

        {/* Company Filter */}
        <TaskFilterDropdown<TaskFilterCompany>
          options={filterOptions?.companies || []}
          value={companyFilter || null}
          onValueChange={(v) => updateParams({ company: v || undefined })}
          placeholder="All Accounts"
          emptyText="No accounts found"
          searchPlaceholder="Search accounts..."
          className="w-[200px]"
          specialOptions={[
            { id: "__my_accounts__", label: "My Accounts" },
            { id: "__no_account__", label: "No Account" },
          ]}
          renderOption={(company) => (
            <div className="flex items-center gap-2">
              <Building2 className="h-3 w-3 text-muted-foreground" />
              <span className="truncate">{company.name}</span>
            </div>
          )}
        />

        {/* Search */}
        <div className="relative flex-1 min-w-[200px] max-w-[300px]">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
          <Input
            placeholder="Search tasks..."
            value={searchInput}
            onChange={(e) => handleSearchChange(e.target.value)}
            className="pl-9 pr-8"
          />
          {searchInput && (
            <button
              onClick={() => handleSearchChange("")}
              className="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
            >
              <X className="h-4 w-4" />
            </button>
          )}
        </div>

        {/* Clear Filters */}
        {hasActiveFilters && (
          <Button variant="ghost" size="sm" onClick={clearFilters}>
            Clear filters
          </Button>
        )}

        {/* Spacer */}
        <div className="flex-1" />

        {/* View Mode Toggle */}
        <div className="flex items-center border rounded-md">
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  onClick={() => updateParams({ view: "flat" })}
                  className={cn(
                    "p-2 transition-colors",
                    viewMode === "flat" ? "bg-muted" : "hover:bg-muted/50"
                  )}
                >
                  <List className="h-4 w-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent>Flat list</TooltipContent>
            </Tooltip>
          </TooltipProvider>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  onClick={() => updateParams({ view: "time" })}
                  className={cn(
                    "p-2 transition-colors",
                    viewMode === "time" ? "bg-muted" : "hover:bg-muted/50"
                  )}
                >
                  <Calendar className="h-4 w-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent>Group by time</TooltipContent>
            </Tooltip>
          </TooltipProvider>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <button
                  onClick={() => updateParams({ view: "account" })}
                  className={cn(
                    "p-2 transition-colors",
                    viewMode === "account" ? "bg-muted" : "hover:bg-muted/50"
                  )}
                >
                  <Building2 className="h-4 w-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent>Group by account</TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
      </div>

      {/* Content */}
      <div className="flex-1 overflow-auto p-4">
        {isLoading ? (
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        ) : error ? (
          <div className="flex flex-col items-center justify-center py-12 text-muted-foreground">
            <AlertCircle className="h-8 w-8 mb-2" />
            <p>Failed to load tasks</p>
          </div>
        ) : tasks.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-12 text-muted-foreground">
            <p className="text-lg font-medium mb-2">No tasks found</p>
            {hasActiveFilters ? (
              <div className="flex gap-2">
                <Button variant="outline" size="sm" onClick={clearFilters}>
                  Clear filters
                </Button>
              </div>
            ) : (
              <Button onClick={() => openModal("create-task")}>
                <Plus className="h-4 w-4 mr-2" />
                Create your first task
              </Button>
            )}
          </div>
        ) : viewMode === "flat" ? (
          <FlatTaskList
            tasks={tasks}
            onTaskClick={handleTaskClick}
            onToggleStatus={handleToggleStatus}
            onPriorityChange={handlePriorityChange}
            onStatusChange={handleStatusChange}
          />
        ) : viewMode === "time" ? (
          <TimeGroupedTaskList
            tasks={tasks}
            expandedGroups={expandedGroups}
            onToggleGroup={toggleGroup}
            onTaskClick={handleTaskClick}
            onToggleStatus={handleToggleStatus}
            onPriorityChange={handlePriorityChange}
            onStatusChange={handleStatusChange}
          />
        ) : (
          <AccountGroupedTaskList
            tasks={tasks}
            expandedGroups={expandedGroups}
            onToggleGroup={toggleGroup}
            onTaskClick={handleTaskClick}
            onToggleStatus={handleToggleStatus}
            onPriorityChange={handlePriorityChange}
            onStatusChange={handleStatusChange}
          />
        )}
      </div>

      {/* Modals */}
      <CreateTaskModal
        open={isOpen("create-task")}
        onOpenChange={(open) => { if (!open) closeModal(); }}
        onTaskCreated={() => {
          closeModal();
          queryClient.invalidateQueries({ queryKey: ["tasks"] });
        }}
        showAccountPicker
      />

      <TaskDetailModal
        task={selectedTask}
        open={isOpen("task")}
        onOpenChange={(open) => {
          if (!open) {
            closeModal();
            setSelectedTask(null);
          }
        }}
        onTaskDeleted={() => {
          closeModal();
          setSelectedTask(null);
          queryClient.invalidateQueries({ queryKey: ["tasks"] });
        }}
        onOpenGongCall={async (activityId) => {
          // Navigate to the account page with the Gong call modal open
          if (selectedTask?.companyId) {
            closeModal();
            setSelectedTask(null);
            navigate(`/accounts/${selectedTask.companyId}/overview?modal=call&itemId=${activityId}`);
          }
        }}
      />
    </div>
  );
}

// Flat List Component
function FlatTaskList({
  tasks,
  onTaskClick,
  onToggleStatus,
  onPriorityChange,
  onStatusChange,
}: {
  tasks: TaskListItem[];
  onTaskClick: (task: TaskListItem) => void;
  onToggleStatus: (task: TaskListItem) => void;
  onPriorityChange: (task: TaskListItem, priority: string) => void;
  onStatusChange: (task: TaskListItem, status: string) => void;
}) {
  return (
    <div className="border rounded-lg overflow-hidden">
      <table className="w-full">
        <thead className="bg-muted/50">
          <tr>
            <th className="w-10 p-3"></th>
            <th className="text-left p-3 font-medium text-sm">Task</th>
            <th className="text-left p-3 font-medium text-sm w-[200px]">Accounts</th>
            <th className="text-left p-3 font-medium text-sm w-[140px]">Assignee</th>
            <th className="text-left p-3 font-medium text-sm w-[100px]">Due</th>
            <th className="text-left p-3 font-medium text-sm w-[100px]">Priority</th>
            <th className="text-left p-3 font-medium text-sm w-[110px]">Status</th>
          </tr>
        </thead>
        <tbody>
          {tasks.map((task) => (
            <TaskRow
              key={task.id}
              task={task}
              onTaskClick={onTaskClick}
              onToggleStatus={onToggleStatus}
              onPriorityChange={onPriorityChange}
              onStatusChange={onStatusChange}
              showAccount
            />
          ))}
        </tbody>
      </table>
    </div>
  );
}

// Time Grouped List Component
function TimeGroupedTaskList({
  tasks,
  expandedGroups,
  onToggleGroup,
  onTaskClick,
  onToggleStatus,
  onPriorityChange,
  onStatusChange,
}: {
  tasks: TaskListItem[];
  expandedGroups: Set<string>;
  onToggleGroup: (group: string) => void;
  onTaskClick: (task: TaskListItem) => void;
  onToggleStatus: (task: TaskListItem) => void;
  onPriorityChange: (task: TaskListItem, priority: string) => void;
  onStatusChange: (task: TaskListItem, status: string) => void;
}) {
  const groups = groupTasksByTime(tasks);
  const groupConfig = [
    { key: "overdue", label: "Overdue", className: "bg-red-50 dark:bg-red-950/30 text-red-700 dark:text-red-400" },
    { key: "today", label: "Due Today", className: "" },
    { key: "thisWeek", label: "Due This Week", className: "" },
    { key: "later", label: "Due Later", className: "" },
    { key: "noDueDate", label: "No Due Date", className: "" },
  ];

  return (
    <div className="space-y-4">
      {groupConfig.map(({ key, label, className }) => {
        const groupTasks = groups[key as keyof typeof groups];
        if (groupTasks.length === 0) return null;

        const isExpanded = expandedGroups.has(key);

        return (
          <div key={key} className="border rounded-lg overflow-hidden">
            <button
              onClick={() => onToggleGroup(key)}
              className={cn(
                "w-full flex items-center justify-between p-3 font-medium text-sm hover:bg-muted/50 transition-colors",
                className
              )}
            >
              <span className="flex items-center gap-2">
                {isExpanded ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
                {label} ({groupTasks.length})
              </span>
            </button>
            {isExpanded && (
              <table className="w-full">
                <tbody>
                  {groupTasks.map((task) => (
                    <TaskRow
                      key={task.id}
                      task={task}
                      onTaskClick={onTaskClick}
                      onToggleStatus={onToggleStatus}
                      onPriorityChange={onPriorityChange}
                      onStatusChange={onStatusChange}
                      showAccount
                    />
                  ))}
                </tbody>
              </table>
            )}
          </div>
        );
      })}
    </div>
  );
}

// Account Grouped List Component
function AccountGroupedTaskList({
  tasks,
  expandedGroups,
  onToggleGroup,
  onTaskClick,
  onToggleStatus,
  onPriorityChange,
  onStatusChange,
}: {
  tasks: TaskListItem[];
  expandedGroups: Set<string>;
  onToggleGroup: (group: string) => void;
  onTaskClick: (task: TaskListItem) => void;
  onToggleStatus: (task: TaskListItem) => void;
  onPriorityChange: (task: TaskListItem, priority: string) => void;
  onStatusChange: (task: TaskListItem, status: string) => void;
}) {
  const groups = groupTasksByAccount(tasks);

  return (
    <div className="space-y-4">
      {groups.map(([companyId, group]) => {
        const isExpanded = expandedGroups.has(companyId);

        return (
          <div key={companyId} className="border rounded-lg overflow-hidden">
            <button
              onClick={() => onToggleGroup(companyId)}
              className="w-full flex items-center justify-between p-3 font-medium text-sm hover:bg-muted/50 transition-colors"
            >
              <span className="flex items-center gap-2">
                {isExpanded ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
                <Link
                  to={`/accounts/${companyId}/overview`}
                  onClick={(e) => e.stopPropagation()}
                  className="hover:underline"
                >
                  {group.name}
                </Link>
                {group.health && (
                  <span className={healthColors[group.health]}>
                    {healthIcons[group.health]}
                  </span>
                )}
              </span>
              <span className="text-muted-foreground">{group.tasks.length} tasks</span>
            </button>
            {isExpanded && (
              <table className="w-full">
                <tbody>
                  {group.tasks.map((task) => (
                    <TaskRow
                      key={task.id}
                      task={task}
                      onTaskClick={onTaskClick}
                      onToggleStatus={onToggleStatus}
                      onPriorityChange={onPriorityChange}
                      onStatusChange={onStatusChange}
                      showAccount={false}
                    />
                  ))}
                </tbody>
              </table>
            )}
          </div>
        );
      })}
    </div>
  );
}

// Task Row Component
function TaskRow({
  task,
  onTaskClick,
  onToggleStatus,
  onPriorityChange,
  onStatusChange,
  showAccount,
}: {
  task: TaskListItem;
  onTaskClick: (task: TaskListItem) => void;
  onToggleStatus: (task: TaskListItem) => void;
  onPriorityChange: (task: TaskListItem, priority: string) => void;
  onStatusChange: (task: TaskListItem, status: string) => void;
  showAccount: boolean;
}) {
  const { text: dueText, isOverdue } = formatDueDate(task.dueDate);
  const isGongAI = task.tags?.includes("gong-ai");
  const taskAccounts = task.accounts || [];
  const assigneeName = task.assigneeName || task.externalAssignee;

  return (
    <tr className="border-t hover:bg-muted/30 transition-colors">
      <td className="p-3">
        <input
          type="checkbox"
          checked={task.status === "complete"}
          onChange={() => onToggleStatus(task)}
          className="h-4 w-4 rounded border-gray-300 cursor-pointer"
        />
      </td>
      <td className="p-3">
        <button
          onClick={() => onTaskClick(task)}
          className="text-left hover:underline"
        >
          <span className={cn(task.status === "complete" && "line-through text-muted-foreground")}>
            {task.title}
          </span>
        </button>
        {isGongAI && (
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Badge className="ml-2 text-[10px] px-1.5 py-0 bg-purple-100 text-purple-700 hover:bg-purple-100">
                  <Phone className="h-2.5 w-2.5 mr-0.5" />
                  AI
                </Badge>
              </TooltipTrigger>
              <TooltipContent>Auto-generated from Gong call</TooltipContent>
            </Tooltip>
          </TooltipProvider>
        )}
      </td>
      {showAccount && (
        <td className="p-3">
          {taskAccounts.length === 0 ? (
            <span className="text-sm text-muted-foreground">—</span>
          ) : taskAccounts.length === 1 ? (
            <Link
              to={`/accounts/${taskAccounts[0].id}/overview`}
              className="text-sm text-muted-foreground hover:text-foreground hover:underline"
            >
              {taskAccounts[0].name || "Unknown"}
            </Link>
          ) : (
            <div className="flex items-center gap-1 flex-wrap">
              <Link
                to={`/accounts/${taskAccounts[0].id}/overview`}
                className="text-sm text-muted-foreground hover:text-foreground hover:underline"
              >
                {taskAccounts[0].name || "Unknown"}
              </Link>
              <TooltipProvider>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Badge variant="secondary" className="text-[10px] px-1.5 py-0">
                      +{taskAccounts.length - 1}
                    </Badge>
                  </TooltipTrigger>
                  <TooltipContent>
                    <div className="space-y-1">
                      {taskAccounts.slice(1).map((a) => (
                        <div key={a.id}>{a.name}</div>
                      ))}
                    </div>
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            </div>
          )}
        </td>
      )}
      <td className="p-3">
        {assigneeName ? (
          <span className="text-sm text-muted-foreground flex items-center gap-1">
            <User className="h-3 w-3" />
            {assigneeName}
          </span>
        ) : (
          <span className="text-sm text-muted-foreground">—</span>
        )}
      </td>
      <td className="p-3">
        <span className={cn("text-sm", isOverdue && "text-red-600 font-medium")}>
          {dueText}
        </span>
      </td>
      <td className="p-3">
        <Select value={task.priority} onValueChange={(v) => onPriorityChange(task, v)}>
          <SelectTrigger className={cn("h-7 text-xs w-[90px]", priorityColors[task.priority])}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="low">Low</SelectItem>
            <SelectItem value="medium">Medium</SelectItem>
            <SelectItem value="high">High</SelectItem>
          </SelectContent>
        </Select>
      </td>
      <td className="p-3">
        <Select value={task.status || "__none__"} onValueChange={(v) => onStatusChange(task, v === "__none__" ? "" : v)}>
          <SelectTrigger className="h-7 text-xs w-[115px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="__none__">Not Set</SelectItem>
            <SelectItem value="in_progress">In Progress</SelectItem>
            <SelectItem value="blocked">Blocked</SelectItem>
            <SelectItem value="complete">Complete</SelectItem>
          </SelectContent>
        </Select>
      </td>
    </tr>
  );
}
