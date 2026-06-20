import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Clock,
  User,
  Calendar,
  CheckCircle,
  Circle,
  Play,
  X,
  AlertTriangle,
} from "lucide-react";
import type { Task, TaskStatus, TaskPriority } from "@/api/types";

const statusConfig: Record<
  TaskStatus,
  { label: string; icon: React.ElementType; className: string }
> = {
  "": {
    label: "Not Set",
    icon: Circle,
    className: "bg-gray-100 text-gray-800",
  },
  in_progress: {
    label: "In Progress",
    icon: Play,
    className: "bg-blue-100 text-blue-800",
  },
  blocked: {
    label: "Blocked",
    icon: X,
    className: "bg-red-100 text-red-800",
  },
  complete: {
    label: "Complete",
    icon: CheckCircle,
    className: "bg-green-100 text-green-800",
  },
};

const priorityConfig: Record<TaskPriority, { label: string; className: string }> = {
  low: { label: "Low", className: "bg-gray-100 text-gray-800" },
  medium: { label: "Medium", className: "bg-blue-100 text-blue-800" },
  high: { label: "High", className: "bg-orange-100 text-orange-800" },
};

function formatDueDate(dateStr: string | null): { text: string; isOverdue: boolean } {
  if (!dateStr) return { text: "No due date", isOverdue: false };
  const date = new Date(dateStr);
  const now = new Date();
  const today = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
  const dueDay = Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate());
  const diffDays = Math.floor((dueDay - today) / 86400000);

  if (diffDays < 0)
    return { text: `${Math.abs(diffDays)} days overdue`, isOverdue: true };
  if (diffDays === 0) return { text: "Due today", isOverdue: false };
  if (diffDays === 1) return { text: "Due tomorrow", isOverdue: false };
  return { text: date.toLocaleDateString(), isOverdue: false };
}

interface TaskDetailProps {
  task: Task;
}

export function TaskDetail({ task }: TaskDetailProps) {
  const statusCfg = statusConfig[task.status];
  const priorityCfg = priorityConfig[task.priority];
  const StatusIcon = statusCfg.icon;
  const { text: dueText, isOverdue } = formatDueDate(task.dueDate);

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-start gap-3">
        <Checkbox
          checked={task.status === "complete"}
          className="mt-1"
          onCheckedChange={() => {}}
        />
        <div className="flex-1">
          <h3
            className={`font-semibold text-lg ${task.status === "complete" ? "line-through text-muted-foreground" : ""}`}
          >
            {task.title}
          </h3>
          <div className="flex items-center gap-2 mt-2">
            <Badge className={`gap-1 ${statusCfg.className}`}>
              <StatusIcon className="h-3 w-3" />
              {statusCfg.label}
            </Badge>
            <Badge className={priorityCfg.className}>{priorityCfg.label}</Badge>
          </div>
        </div>
      </div>

      {/* Quick Actions */}
      {task.status !== "complete" && (
        <div className="flex gap-2">
          <Button variant="default" size="sm">
            <CheckCircle className="h-4 w-4 mr-2" />
            Mark Complete
          </Button>
          <Button variant="outline" size="sm">
            <Clock className="h-4 w-4 mr-2" />
            Snooze
          </Button>
        </div>
      )}

      {/* Description */}
      {task.description && (
        <div className="space-y-2">
          <h4 className="text-sm font-medium text-muted-foreground">
            Description
          </h4>
          <p className="text-sm">{task.description}</p>
        </div>
      )}

      {/* Details */}
      <div className="space-y-4">
        <h4 className="text-sm font-medium text-muted-foreground">Details</h4>

        <div className="flex items-start gap-3">
          <Calendar className="h-4 w-4 text-muted-foreground mt-0.5" />
          <div>
            <p className="text-xs text-muted-foreground">Due Date</p>
            <p
              className={`text-sm ${isOverdue ? "text-red-600 font-medium" : ""}`}
            >
              {isOverdue && <AlertTriangle className="h-3 w-3 inline mr-1" />}
              {dueText}
            </p>
          </div>
        </div>

        {task.assigneeName && (
          <div className="flex items-start gap-3">
            <User className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Assignee</p>
              <p className="text-sm">{task.assigneeName}</p>
            </div>
          </div>
        )}

        {task.externalAssignee && (
          <div className="flex items-start gap-3">
            <User className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">External Assignee</p>
              <p className="text-sm">{task.externalAssignee}</p>
            </div>
          </div>
        )}
      </div>

      {/* Metadata */}
      <div className="pt-4 border-t space-y-2">
        <p className="text-xs text-muted-foreground">
          Created: {new Date(task.createdAt).toLocaleDateString()}
        </p>
        <p className="text-xs text-muted-foreground">
          Updated: {new Date(task.updatedAt).toLocaleDateString()}
        </p>
      </div>
    </div>
  );
}
