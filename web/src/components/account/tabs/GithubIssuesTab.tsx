import { useMemo, useState, useCallback, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  CircleDot,
  CheckCircle,
  Loader2,
  ExternalLink,
} from "lucide-react";
import { useAccountContext } from "../AccountLayout";
import { api } from "@/api/client";
import type { GithubIssue } from "@/api/types";
import { Button } from "@/components/ui/button";
import { GithubIssueModal } from "../GithubIssueModal";
import { useModalDeepLink } from "@/hooks/useModalDeepLink";

function formatAge(dateStr: string): string {
  const date = new Date(dateStr);
  const now = new Date();
  const diffDays = Math.floor((now.getTime() - date.getTime()) / 86400000);

  if (diffDays === 0) return "Today";
  if (diffDays === 1) return "1 day ago";
  if (diffDays < 7) return `${diffDays} days ago`;
  if (diffDays < 30) return `${Math.floor(diffDays / 7)} weeks ago`;
  return `${Math.floor(diffDays / 30)} months ago`;
}

// Helper to check if issue has "Priority Issue" set to true/yes
function isPriorityIssue(issue: GithubIssue): boolean {
  const field = issue.customFields?.priority_issue;
  if (!field) return false;

  // Handle boolean value
  if (typeof field.value === "boolean") {
    return field.value;
  }

  // Handle enum with name (e.g., "Yes"/"No")
  if (typeof field.value === "object" && field.value !== null) {
    const obj = field.value as { name?: string };
    const name = obj.name?.toLowerCase() || "";
    return name === "yes" || name === "true";
  }

  // Handle string value
  if (typeof field.value === "string") {
    const lower = field.value.toLowerCase();
    return lower === "yes" || lower === "true";
  }

  return false;
}

export function GithubIssuesTab() {
  const { company, askAIAboutSurface } = useAccountContext();
  const [statusFilter, setStatusFilter] = useState<string>("open");
  const [priorityFilter, setPriorityFilter] = useState<string>("prioritized");
  const [selectedIssue, setSelectedIssue] = useState<GithubIssue | null>(null);

  // Deep link modal state
  const { modalType, itemId, openModal, closeModal, isOpen } = useModalDeepLink();

  const handleIssueClick = useCallback(
    (issue: GithubIssue) => {
      setSelectedIssue(issue);
      openModal("github-issue", issue.id);
    },
    [openModal]
  );

  // Fetch GitHub issues from API
  const { data: issues = [], isLoading } = useQuery({
    queryKey: ["companyGithubIssues", company.id],
    queryFn: () => api.getCompanyGithubIssues(company.id),
  });

  // Handle deep link - find and select issue when URL has modal params
  useEffect(() => {
    if (modalType === "github-issue" && itemId && issues.length > 0) {
      const issue = issues.find((i) => i.id === itemId);
      if (issue) setSelectedIssue(issue);
    }
  }, [modalType, itemId, issues]);

  // Helper to get priority sort order (lower = higher priority)
  const getPrioritySortOrder = (issue: GithubIssue): number => {
    const field = issue.customFields?.prioritization;
    if (!field) return 999;

    let value: string | null = null;
    if (typeof field.value === "object" && field.value !== null) {
      value = (field.value as { name?: string }).name || null;
    } else if (typeof field.value === "string") {
      value = field.value;
    }

    if (!value) return 999;
    const lower = value.toLowerCase();

    if (lower.includes("p0") || lower.includes("critical") || lower.includes("urgent")) return 0;
    if (lower.includes("p1") || lower.includes("high")) return 1;
    if (lower.includes("p2") || lower.includes("medium")) return 2;
    if (lower.includes("p3") || lower.includes("low")) return 3;
    return 4;
  };

  // Filter and sort issues by status and priority
  const filteredIssues = useMemo(() => {
    let result = issues;

    // Filter by status
    if (statusFilter === "open") {
      result = result.filter((i) => !i.completed);
    } else if (statusFilter === "closed") {
      result = result.filter((i) => i.completed);
    }

    // Filter by Priority Issue
    if (priorityFilter === "prioritized") {
      result = result.filter((i) => isPriorityIssue(i));
    } else if (priorityFilter === "unprioritized") {
      result = result.filter((i) => !isPriorityIssue(i));
    }

    // Sort by priority (P0 first, then P1, etc.)
    return [...result].sort((a, b) => getPrioritySortOrder(a) - getPrioritySortOrder(b));
  }, [issues, statusFilter, priorityFilter]);

  // Stats
  const openIssues = issues.filter((i) => !i.completed);
  const closedIssues = issues.filter((i) => i.completed);

  return (
    <div className="space-y-6">
      {/* Stats cards */}
      <div className="grid gap-4 md:grid-cols-3">
        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <CircleDot className="h-3.5 w-3.5" />
              Open Issues
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">
              {isLoading ? "-" : openIssues.length}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <CheckCircle className="h-3.5 w-3.5 text-green-600" />
              Closed
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">
              {isLoading ? "-" : closedIssues.length}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              Total Issues
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">
              {isLoading ? "-" : issues.length}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Issues table */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="text-base">GitHub Issues</CardTitle>
              <CardDescription>
                {isLoading
                  ? "Loading..."
                  : `${filteredIssues.length} issue${filteredIssues.length !== 1 ? "s" : ""}`}
              </CardDescription>
            </div>
            <div className="flex items-center gap-2">
              <Select value={priorityFilter} onValueChange={setPriorityFilter}>
                <SelectTrigger className="w-36">
                  <SelectValue placeholder="Priority Issue" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="prioritized">Priority Issue</SelectItem>
                  <SelectItem value="unprioritized">Not Priority</SelectItem>
                  <SelectItem value="all">All Issues</SelectItem>
                </SelectContent>
              </Select>
              <Select value={statusFilter} onValueChange={setStatusFilter}>
                <SelectTrigger className="w-28">
                  <SelectValue placeholder="Status" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="open">Open</SelectItem>
                  <SelectItem value="closed">Closed</SelectItem>
                  <SelectItem value="all">All</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {isLoading ? (
            <div className="flex items-center justify-center py-8">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Issue</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Priority</TableHead>
                  <TableHead>Created</TableHead>
                  <TableHead className="w-20">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filteredIssues.map((issue) => (
                  <IssueRow
                    key={issue.id}
                    issue={issue}
                    onClick={handleIssueClick}
                  />
                ))}
                {filteredIssues.length === 0 && (
                  <TableRow>
                    <TableCell
                      colSpan={5}
                      className="text-center text-muted-foreground py-8"
                    >
                      No GitHub issues found for this customer
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <GithubIssueModal
        issue={selectedIssue}
        open={isOpen("github-issue")}
        onOpenChange={(open) => !open && closeModal()}
        onAskAIAboutSurface={askAIAboutSurface}
      />
    </div>
  );
}

interface IssueRowProps {
  issue: GithubIssue;
  onClick: (issue: GithubIssue) => void;
}

// Helper to get custom field display value
function getCustomFieldValue(issue: GithubIssue, fieldKey: string): string | null {
  const field = issue.customFields?.[fieldKey];
  if (!field) return null;

  // Handle enum fields (object with name)
  if (typeof field.value === "object" && field.value !== null) {
    const obj = field.value as { name?: string };
    return obj.name || field.display_value || null;
  }

  // Handle string values
  if (typeof field.value === "string") {
    return field.value;
  }

  return field.display_value || null;
}

// Get status badge styling based on status value
function getStatusConfig(status: string | null) {
  const statusLower = status?.toLowerCase() || "";

  if (statusLower.includes("done") || statusLower.includes("closed") || statusLower.includes("complete")) {
    return { className: "bg-green-100 text-green-800" };
  }
  if (statusLower.includes("progress") || statusLower.includes("working")) {
    return { className: "bg-yellow-100 text-yellow-800" };
  }
  if (statusLower.includes("blocked") || statusLower.includes("hold")) {
    return { className: "bg-red-100 text-red-800" };
  }
  if (statusLower.includes("review") || statusLower.includes("waiting")) {
    return { className: "bg-purple-100 text-purple-800" };
  }
  // Default for open/new/etc
  return { className: "bg-blue-100 text-blue-800" };
}

// Get priority badge styling
function getPriorityConfig(priority: string | null) {
  const priorityLower = priority?.toLowerCase() || "";

  if (priorityLower.includes("p0") || priorityLower.includes("critical") || priorityLower.includes("urgent")) {
    return { className: "bg-red-100 text-red-800" };
  }
  if (priorityLower.includes("p1") || priorityLower.includes("high")) {
    return { className: "bg-orange-100 text-orange-800" };
  }
  if (priorityLower.includes("p2") || priorityLower.includes("medium")) {
    return { className: "bg-yellow-100 text-yellow-800" };
  }
  if (priorityLower.includes("p3") || priorityLower.includes("low")) {
    return { className: "bg-gray-100 text-gray-800" };
  }
  return { className: "bg-gray-100 text-gray-600" };
}

function IssueRow({ issue, onClick }: IssueRowProps) {
  const handleOpenInAsana = (e: React.MouseEvent) => {
    e.stopPropagation();
    if (issue.asanaGid) {
      window.open(`https://app.asana.com/0/0/${issue.asanaGid}`, "_blank");
    }
  };

  const handleRowClick = () => {
    onClick(issue);
  };

  // Get status from custom field
  const statusValue = getCustomFieldValue(issue, "status");
  const statusConfig = getStatusConfig(statusValue);

  // Get prioritization from custom field
  const priorityValue = getCustomFieldValue(issue, "prioritization");
  const priorityConfig = getPriorityConfig(priorityValue);

  return (
    <TableRow
      className="cursor-pointer hover:bg-muted/50"
      onClick={handleRowClick}
    >
      <TableCell>
        <div>
          <span
            className={`font-medium ${issue.completed ? "line-through text-muted-foreground" : ""}`}
          >
            {issue.title}
          </span>
          {issue.description && (
            <p className="text-xs text-muted-foreground truncate max-w-md">
              {issue.description}
            </p>
          )}
          {issue.tags && issue.tags.length > 0 && (
            <div className="flex gap-1 mt-1">
              {issue.tags.slice(0, 3).map((tag) => (
                <Badge key={tag} variant="outline" className="text-xs">
                  {tag}
                </Badge>
              ))}
              {issue.tags.length > 3 && (
                <Badge variant="outline" className="text-xs">
                  +{issue.tags.length - 3}
                </Badge>
              )}
            </div>
          )}
        </div>
      </TableCell>
      <TableCell>
        {statusValue ? (
          <Badge className={statusConfig.className}>
            {statusValue}
          </Badge>
        ) : (
          <span className="text-muted-foreground">-</span>
        )}
      </TableCell>
      <TableCell>
        {priorityValue ? (
          <Badge className={priorityConfig.className}>
            {priorityValue}
          </Badge>
        ) : (
          <span className="text-muted-foreground">-</span>
        )}
      </TableCell>
      <TableCell className="text-muted-foreground">
        {issue.asanaCreatedAt ? formatAge(issue.asanaCreatedAt) : "-"}
      </TableCell>
      <TableCell>
        <Button
          variant="ghost"
          size="icon"
          className="h-8 w-8"
          onClick={handleOpenInAsana}
          disabled={!issue.asanaGid}
          title="Open in Asana"
        >
          <ExternalLink className="h-4 w-4" />
        </Button>
      </TableCell>
    </TableRow>
  );
}
