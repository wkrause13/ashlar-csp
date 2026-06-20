import { useQuery } from "@tanstack/react-query";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Clock,
  User,
  ExternalLink,
  CheckCircle,
  Circle,
  Calendar,
  Tag,
  FileText,
  Link as LinkIcon,
  MessageSquare,
  Loader2,
} from "lucide-react";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";
import { api } from "@/api/client";
import type { GithubIssue, CustomFieldValue, GithubIssueComment, SurfaceContext } from "@/api/types";
import { AskAIButton } from "./AskAIButton";

interface GithubIssueModalProps {
  issue: GithubIssue | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onAskAIAboutSurface?: (surface: SurfaceContext) => void;
}

function formatDate(dateStr: string): string {
  return new Date(dateStr).toLocaleString(undefined, {
    weekday: "short",
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function formatShortDate(dateStr: string): string {
  return new Date(dateStr).toLocaleDateString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
}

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

function CommentItem({ comment }: { comment: GithubIssueComment }) {
  return (
    <div className="p-4 rounded-lg bg-muted/30 border border-border">
      <div className="flex items-start gap-3">
        <div className="h-8 w-8 rounded-full bg-primary/10 flex items-center justify-center shrink-0">
          <User className="h-4 w-4 text-primary" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="font-medium text-sm text-foreground">
              {comment.authorName || "Unknown"}
            </span>
            <span className="text-xs text-muted-foreground">
              {formatRelativeTime(comment.createdAt)}
            </span>
          </div>
          <div className="mt-2">
            {comment.htmlText ? (
              <div
                className="prose prose-sm max-w-none prose-neutral prose-p:text-foreground/90 prose-strong:text-foreground prose-headings:text-foreground"
                dangerouslySetInnerHTML={{ __html: comment.htmlText }}
              />
            ) : comment.text ? (
              <pre className="text-sm whitespace-pre-wrap font-sans text-foreground/90">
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

// Get status badge styling based on status value
function getStatusBadgeClass(status: string): string {
  const statusLower = status.toLowerCase();

  if (statusLower.includes("done") || statusLower.includes("closed") || statusLower.includes("complete")) {
    return "bg-green-100 text-green-800";
  }
  if (statusLower.includes("progress") || statusLower.includes("working")) {
    return "bg-yellow-100 text-yellow-800";
  }
  if (statusLower.includes("blocked") || statusLower.includes("hold")) {
    return "bg-red-100 text-red-800";
  }
  if (statusLower.includes("review") || statusLower.includes("waiting")) {
    return "bg-purple-100 text-purple-800";
  }
  return "bg-blue-100 text-blue-800";
}

// Get priority badge styling
function getPriorityBadgeClass(priority: string): string {
  const priorityLower = priority.toLowerCase();

  if (priorityLower.includes("p0") || priorityLower.includes("critical") || priorityLower.includes("urgent")) {
    return "bg-red-100 text-red-800";
  }
  if (priorityLower.includes("p1") || priorityLower.includes("high")) {
    return "bg-orange-100 text-orange-800";
  }
  if (priorityLower.includes("p2") || priorityLower.includes("medium")) {
    return "bg-yellow-100 text-yellow-800";
  }
  if (priorityLower.includes("p3") || priorityLower.includes("low")) {
    return "bg-gray-100 text-gray-800";
  }
  return "bg-gray-100 text-gray-600";
}

// Helper to extract display value from a field
function getFieldDisplayValue(field: CustomFieldValue): string | null {
  if (typeof field.value === "object" && field.value !== null) {
    const obj = field.value as { name?: string };
    return obj.name || field.display_value || null;
  }
  if (typeof field.value === "string") {
    return field.value;
  }
  return field.display_value || null;
}

// Render a custom field value based on its type
function renderCustomFieldValue(field: CustomFieldValue, fieldKey?: string): React.ReactNode {
  if (field.value === null || field.value === undefined || field.value === "") {
    return <span className="text-muted-foreground italic">Not set</span>;
  }

  // Handle status field with colored badge
  if (fieldKey === "status") {
    const displayValue = getFieldDisplayValue(field);
    if (displayValue) {
      return (
        <Badge className={getStatusBadgeClass(displayValue)}>
          {displayValue}
        </Badge>
      );
    }
  }

  // Handle prioritization field with colored badge
  if (fieldKey === "prioritization") {
    const displayValue = getFieldDisplayValue(field);
    if (displayValue) {
      return (
        <Badge className={getPriorityBadgeClass(displayValue)}>
          {displayValue}
        </Badge>
      );
    }
  }

  // Handle multi_enum (array of objects)
  if (Array.isArray(field.value)) {
    const items = field.value as Array<{ name?: string; gid?: string }>;
    if (items.length === 0) {
      return <span className="text-muted-foreground italic">Not set</span>;
    }
    return (
      <div className="flex flex-wrap gap-1">
        {items.map((item, idx) => (
          <Badge key={item.gid || idx} variant="outline" className="text-xs">
            {item.name || "Unknown"}
          </Badge>
        ))}
      </div>
    );
  }

  // Handle enum (object with name)
  if (typeof field.value === "object" && field.value !== null) {
    const obj = field.value as { name?: string };
    return obj.name || field.display_value || "Unknown";
  }

  // Handle links
  if (typeof field.value === "string" && field.value.startsWith("http")) {
    return (
      <a
        href={field.value}
        target="_blank"
        rel="noopener noreferrer"
        className="text-primary hover:underline flex items-center gap-1"
      >
        <LinkIcon className="h-3 w-3" />
        {field.value.length > 50 ? field.value.substring(0, 50) + "..." : field.value}
      </a>
    );
  }

  // Handle markdown content (like AI summaries)
  if (fieldKey === "summary_(ai)" && typeof field.value === "string") {
    return (
      <div className="bg-muted/30 p-3 rounded max-h-48 overflow-y-auto">
        <MarkdownRenderer variant="compact">{field.value}</MarkdownRenderer>
      </div>
    );
  }

  // Handle long text
  if (typeof field.value === "string" && field.value.length > 100) {
    return (
      <div className="text-sm whitespace-pre-wrap bg-muted/50 p-2 rounded max-h-32 overflow-y-auto">
        {field.value}
      </div>
    );
  }

  // Default: render as string
  return String(field.display_value || field.value);
}

// Fields to display prominently (in order)
const prominentFields = [
  "summary_(ai)",
  "status",
  "prioritization",
  "issue_type",
  "product",
  "gh_link",
  "cse",
  "blocking_customer",
  "business_impact_analysis",
  "target_releases",
];

// Fields to hide (internal/system fields)
const hiddenFields = ["customers", "days_opened"];

export function GithubIssueModal({ issue, open, onOpenChange, onAskAIAboutSurface }: GithubIssueModalProps) {
  // Fetch comments from Asana
  const { data: comments = [], isLoading: commentsLoading } = useQuery({
    queryKey: ["githubIssueComments", issue?.id],
    queryFn: () => (issue?.id ? api.getGithubIssueComments(issue.id) : Promise.resolve([])),
    enabled: !!issue?.id && open,
  });

  if (!issue) {
    return null;
  }

  const handleOpenInAsana = () => {
    if (issue.asanaGid) {
      window.open(`https://app.asana.com/0/0/${issue.asanaGid}`, "_blank");
    }
  };


  // Get GitHub link from custom fields
  const ghLink = issue.customFields?.gh_link?.value as string | undefined;
  const handleOpenInGithub = () => {
    if (ghLink) {
      window.open(ghLink, "_blank");
    }
  };

  // Separate prominent and other custom fields
  const customFieldEntries = Object.entries(issue.customFields || {});
  const prominentFieldsData = prominentFields
    .map((key) => {
      const entry = customFieldEntries.find(([k]) => k === key);
      return entry ? { key: entry[0], field: entry[1] } : null;
    })
    .filter((f): f is { key: string; field: CustomFieldValue } => f !== null);

  const otherFields = customFieldEntries
    .filter(([key]) => !prominentFields.includes(key) && !hiddenFields.includes(key))
    .filter(([, field]) => field.value !== null && field.value !== undefined && field.value !== "")
    .map(([key, field]) => ({ key, field }));

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl max-h-[85vh] overflow-hidden flex flex-col">
        <DialogHeader>
          <div className="flex items-start gap-3">
            <div
              className={`h-10 w-10 rounded-full flex items-center justify-center shrink-0 ${
                issue.completed ? "bg-green-100" : "bg-blue-100"
              }`}
            >
              {issue.completed ? (
                <CheckCircle className="h-5 w-5 text-green-600" />
              ) : (
                <Circle className="h-5 w-5 text-blue-600" />
              )}
            </div>
            <div className="flex-1 min-w-0">
              <DialogTitle
                className={`text-lg font-semibold leading-tight ${
                  issue.completed ? "line-through text-muted-foreground" : ""
                }`}
              >
                {issue.title}
              </DialogTitle>
              <div className="flex items-center gap-2 mt-1 flex-wrap">
                <Badge
                  className={
                    issue.completed
                      ? "bg-green-100 text-green-800"
                      : "bg-blue-100 text-blue-800"
                  }
                >
                  {issue.completed ? "Closed" : "Open"}
                </Badge>
                {issue.customFields?.prioritization && (
                  <Badge variant="outline">
                    {(issue.customFields.prioritization.value as string) ||
                      issue.customFields.prioritization.display_value}
                  </Badge>
                )}
                {issue.customFields?.issue_type && (
                  <Badge variant="secondary">
                    {(issue.customFields.issue_type.value as string) ||
                      issue.customFields.issue_type.display_value}
                  </Badge>
                )}
              </div>
            </div>
            <div className="flex gap-2 shrink-0">
              {onAskAIAboutSurface && (
                <AskAIButton surface={{ sourceType: "github_issue", recordId: issue.id, title: issue.title }} onAskAI={(s) => { onOpenChange(false); onAskAIAboutSurface(s); }} />
              )}
              {ghLink && (
                <Button variant="outline" size="sm" onClick={handleOpenInGithub}>
                  <ExternalLink className="h-4 w-4 mr-1" />
                  GitHub
                </Button>
              )}
              <Button variant="outline" size="sm" onClick={handleOpenInAsana}>
                <ExternalLink className="h-4 w-4 mr-1" />
                Asana
              </Button>
            </div>
          </div>
        </DialogHeader>

        {/* Issue metadata */}
        <div className="space-y-3 py-4 border-b">
          {issue.assigneeName && (
            <div className="flex items-start gap-3">
              <User className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div className="min-w-0">
                <p className="text-xs text-muted-foreground">Assignee</p>
                <p className="text-sm">{issue.assigneeName}</p>
              </div>
            </div>
          )}

          {issue.dueDate && (
            <div className="flex items-start gap-3">
              <Calendar className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div>
                <p className="text-xs text-muted-foreground">Due Date</p>
                <p className="text-sm">{formatShortDate(issue.dueDate)}</p>
              </div>
            </div>
          )}

          {issue.asanaCreatedAt && (
            <div className="flex items-start gap-3">
              <Clock className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div>
                <p className="text-xs text-muted-foreground">Created</p>
                <p className="text-sm">{formatDate(issue.asanaCreatedAt)}</p>
              </div>
            </div>
          )}

          {issue.tags && issue.tags.length > 0 && (
            <div className="flex items-start gap-3">
              <Tag className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div>
                <p className="text-xs text-muted-foreground">Tags</p>
                <div className="flex flex-wrap gap-1 mt-1">
                  {issue.tags.map((tag) => (
                    <Badge key={tag} variant="outline" className="text-xs">
                      {tag}
                    </Badge>
                  ))}
                </div>
              </div>
            </div>
          )}
        </div>

        {/* Scrollable content area */}
        <div className="flex-1 overflow-y-auto min-h-0">
          {/* Details section - at the top */}
          <div className="py-4 border-b">
            <h3 className="font-medium text-sm mb-4">Details</h3>

            {/* Prominent fields */}
            <div className="grid grid-cols-2 gap-4">
              {prominentFieldsData.map(({ key, field }) => (
                <div key={key} className={`space-y-1 ${key === "summary_(ai)" ? "col-span-2" : ""}`}>
                  <p className="text-xs text-muted-foreground capitalize">
                    {field.name || key.replace(/_/g, " ")}
                  </p>
                  <div className="text-sm">{renderCustomFieldValue(field, key)}</div>
                </div>
              ))}
            </div>
          </div>

          {/* Description */}
          {issue.description && (
            <div className="py-4 border-b">
              <div className="flex items-center gap-2 mb-2">
                <FileText className="h-4 w-4 text-muted-foreground" />
                <h3 className="font-medium text-sm">Description</h3>
              </div>
              <div className="text-sm whitespace-pre-wrap bg-muted/30 p-3 rounded">
                {issue.description}
              </div>
            </div>
          )}

          {/* Additional fields - at the bottom */}
          {otherFields.length > 0 && (
            <div className="py-4 border-b">
              <h4 className="font-medium text-xs text-muted-foreground mb-3 uppercase tracking-wide">
                Additional Fields
              </h4>
              <div className="grid grid-cols-2 gap-4">
                {otherFields.map(({ key, field }) => (
                  <div key={key} className="space-y-1">
                    <p className="text-xs text-muted-foreground capitalize">
                      {field.name || key.replace(/_/g, " ")}
                    </p>
                    <div className="text-sm">{renderCustomFieldValue(field, key)}</div>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* Comments section */}
          <div className="py-4">
            <div className="flex items-center gap-2 mb-4">
              <MessageSquare className="h-4 w-4 text-muted-foreground" />
              <h3 className="font-medium text-sm">
                Comments ({comments.length})
              </h3>
            </div>

            {commentsLoading ? (
              <div className="flex items-center justify-center py-8">
                <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
              </div>
            ) : comments.length === 0 ? (
              <p className="text-sm text-muted-foreground text-center py-8">
                No comments found
              </p>
            ) : (
              <div className="space-y-4">
                {comments.map((comment) => (
                  <CommentItem key={comment.id} comment={comment} />
                ))}
              </div>
            )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
