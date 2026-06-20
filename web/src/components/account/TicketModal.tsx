import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Ticket,
  Clock,
  User,
  ExternalLink,
  Loader2,
  MessageSquare,
  Lock,
  AlertCircle,
  AlertTriangle,
  Activity,
  ChevronDown,
  ChevronRight,
  Tag,
  Paperclip,
  Download,
} from "lucide-react";
import { api } from "@/api/client";
import type { ZendeskTicket, ZendeskComment, SurfaceContext } from "@/api/types";
import { PinButton } from "./PinButton";
import { AskAIButton } from "./AskAIButton";
import { GoalLinkControl } from "./GoalLinkControl";

interface TicketModalProps {
  companyId?: string;
  ticket: ZendeskTicket | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isLoading?: boolean;
  isError?: boolean;
  /** Activity ID for pinning (when opened from activity timeline) */
  activityId?: string;
  /** Whether the activity is pinned */
  isPinned?: boolean;
  /** Comment ID to scroll to and highlight */
  highlightCommentId?: string;
  onAskAIAboutSurface?: (surface: SurfaceContext) => void;
}

// Map Zendesk status to badge style
const statusStyles: Record<string, string> = {
  new: "bg-blue-100 text-blue-800",
  open: "bg-yellow-100 text-yellow-800",
  pending: "bg-gray-100 text-gray-800",
  hold: "bg-gray-100 text-gray-800",
  solved: "bg-green-100 text-green-800",
  closed: "bg-gray-100 text-gray-600",
};

// Map Zendesk priority to badge style
const priorityStyles: Record<string, string> = {
  low: "bg-gray-100 text-gray-800",
  normal: "bg-blue-100 text-blue-800",
  high: "bg-orange-100 text-orange-800",
  urgent: "bg-red-100 text-red-800",
};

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

function formatFileSize(bytes: number): string {
  if (bytes === 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  const size = bytes / Math.pow(1024, i);
  return `${size < 10 ? size.toFixed(1) : Math.round(size)} ${units[i]}`;
}

function CommentItem({ comment, isHighlighted }: { comment: ZendeskComment; isHighlighted?: boolean }) {
  const isInternal = !comment.isPublic;

  return (
    <div
      id={`comment-${comment.id}`}
      className={`p-4 rounded-lg transition-all duration-500 ${
        isHighlighted
          ? "bg-rose-500/15 border-2 border-rose-500/50 ring-2 ring-rose-500/20 dark:bg-rose-500/20"
          : isInternal
          ? "bg-amber-500/10 border border-amber-500/30 dark:bg-amber-500/15 dark:border-amber-500/25"
          : "bg-muted/30 border border-border"
      }`}
    >
      <div className="flex items-start gap-3">
        <div className="h-8 w-8 rounded-full bg-primary/10 flex items-center justify-center shrink-0">
          <User className="h-4 w-4 text-primary" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="font-medium text-sm text-foreground">
              {comment.authorName || comment.authorEmail || "Unknown"}
            </span>
            <span className="text-xs text-muted-foreground">
              {formatRelativeTime(comment.createdAt)}
            </span>
            {isInternal && (
              <Badge
                variant="outline"
                className="text-xs bg-amber-500/20 text-amber-700 dark:text-amber-400 border-amber-500/40"
              >
                <Lock className="h-3 w-3 mr-1" />
                Internal
              </Badge>
            )}
          </div>
          {comment.authorEmail && comment.authorName && (
            <p className="text-xs text-muted-foreground">{comment.authorEmail}</p>
          )}
          <div className="mt-2">
            {comment.htmlBody ? (
              <div
                className="prose prose-sm max-w-none prose-neutral prose-p:text-foreground/90 prose-strong:text-foreground prose-headings:text-foreground"
                dangerouslySetInnerHTML={{ __html: comment.htmlBody }}
              />
            ) : comment.body ? (
              <pre className="text-sm whitespace-pre-wrap font-sans text-foreground/90">
                {comment.body}
              </pre>
            ) : (
              <p className="text-sm text-muted-foreground italic">
                No content
              </p>
            )}
          </div>
          {comment.attachments && comment.attachments.length > 0 && (
            <div className="mt-3 space-y-1.5">
              {comment.attachments.map((att) => (
                <a
                  key={att.id}
                  href={api.getZendeskAttachmentUrl(att.id)}
                  download={att.fileName}
                  className="flex items-center gap-2 px-3 py-1.5 rounded-md border border-border bg-muted/40 hover:bg-muted/70 transition-colors text-sm group"
                >
                  <Paperclip className="h-3.5 w-3.5 text-muted-foreground shrink-0" />
                  <span className="truncate text-foreground/80 group-hover:text-foreground">
                    {att.fileName}
                  </span>
                  <span className="text-xs text-muted-foreground whitespace-nowrap">
                    {formatFileSize(att.sizeBytes)}
                  </span>
                  <Download className="h-3.5 w-3.5 text-muted-foreground ml-auto shrink-0 opacity-0 group-hover:opacity-100 transition-opacity" />
                </a>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

export function TicketModal({ companyId, ticket, open, onOpenChange, isLoading: externalLoading, isError, activityId, isPinned, highlightCommentId, onAskAIAboutSurface }: TicketModalProps) {
  // Tags collapsed by default
  const [tagsExpanded, setTagsExpanded] = useState(false);

  // Use the Zendesk ticket ID for fetching comments (not the internal activity ID)
  const ticketIdForComments = ticket?.ticketId || ticket?.id;

  const { data: comments = [], isLoading: commentsLoading } = useQuery({
    queryKey: ["ticketComments", ticketIdForComments],
    queryFn: () => (ticketIdForComments ? api.getTicketComments(ticketIdForComments) : Promise.resolve([])),
    enabled: !!ticketIdForComments && open,
  });

  // Fetch AI-generated sentiment analysis for this ticket
  const { data: sentiment } = useQuery({
    queryKey: ["ticketSentiment", ticketIdForComments],
    queryFn: () => (ticketIdForComments ? api.getTicketSentiment(ticketIdForComments) : Promise.resolve(null)),
    enabled: !!ticketIdForComments && open,
  });

  // Scroll to highlighted comment when comments load
  useEffect(() => {
    if (highlightCommentId && comments.length > 0 && !commentsLoading) {
      // Small delay to ensure DOM is rendered
      const timer = setTimeout(() => {
        const element = document.getElementById(`comment-${highlightCommentId}`);
        if (element) {
          element.scrollIntoView({ behavior: "smooth", block: "center" });
        }
      }, 100);
      return () => clearTimeout(timer);
    }
  }, [highlightCommentId, comments, commentsLoading]);

  // Show error state when fetching the activity failed
  if (isError) {
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-md">
          <div className="flex flex-col items-center justify-center py-8 text-center">
            <div className="h-12 w-12 rounded-full bg-red-100 flex items-center justify-center mb-4">
              <AlertCircle className="h-6 w-6 text-red-600" />
            </div>
            <DialogTitle className="text-lg font-semibold mb-2">
              Activity Not Found
            </DialogTitle>
            <p className="text-sm text-muted-foreground">
              This activity could not be loaded. It may have been deleted or moved.
            </p>
            <Button
              variant="outline"
              className="mt-4"
              onClick={() => onOpenChange(false)}
            >
              Close
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    );
  }

  // Show loading state when modal should be open but ticket data is not yet available
  if (!ticket || externalLoading) {
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-3xl max-h-[85vh] overflow-hidden flex flex-col">
          <DialogTitle className="sr-only">Loading ticket</DialogTitle>
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        </DialogContent>
      </Dialog>
    );
  }


  const handleOpenInZendesk = () => {
    if (ticket.url) {
      window.open(ticket.url, "_blank");
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl max-h-[85vh] overflow-hidden flex flex-col">
        {/* On mobile: everything scrolls. On desktop: header fixed, content scrolls */}
        <div className="flex-1 overflow-y-auto md:contents">
          <DialogHeader className="md:shrink-0">
            <div className="flex items-start gap-3">
              <div className="h-10 w-10 rounded-full bg-purple-100 flex items-center justify-center shrink-0">
                <Ticket className="h-5 w-5 text-purple-600" />
              </div>
              <div className="flex-1 min-w-0">
                <DialogTitle className="text-lg font-semibold leading-tight">
                  {ticket.subject}
                </DialogTitle>
                <div className="flex items-center gap-2 mt-1 flex-wrap">
                  <Badge className={statusStyles[ticket.status] || "bg-gray-100"}>
                    {ticket.status}
                  </Badge>
                  {ticket.priority && (
                    <Badge className={priorityStyles[ticket.priority] || "bg-gray-100"}>
                      {ticket.priority}
                    </Badge>
                  )}
                  {/* AI-generated severity badge */}
                  {sentiment?.max_severity_label && (
                    <Badge
                      className={`gap-1 ${
                        sentiment.max_severity_label === "critical"
                          ? "bg-red-100 text-red-800"
                          : sentiment.max_severity_label === "high"
                          ? "bg-orange-100 text-orange-800"
                          : sentiment.max_severity_label === "moderate"
                          ? "bg-amber-100 text-amber-800"
                          : "bg-slate-100 text-slate-800"
                      }`}
                    >
                      <AlertTriangle className="h-3 w-3" />
                      AI: {sentiment.max_severity_label}
                    </Badge>
                  )}
                  {/* AI-generated affect badge */}
                  {sentiment?.max_affect_label && (
                    <Badge className="bg-purple-100 text-purple-800">
                      <Activity className="h-3 w-3 mr-1" />
                      {sentiment.max_affect_label}
                    </Badge>
                  )}
                  <span className="text-xs text-muted-foreground">
                    #{ticket.ticketId}
                  </span>
                </div>
              </div>
              <div className="flex items-center gap-2 shrink-0">
                {companyId && ticket && (
                  <GoalLinkControl
                    companyId={companyId}
                    target={{ sourceType: "zendesk_ticket", sourceRecordId: ticket.id }}
                  />
                )}
                {onAskAIAboutSurface && (
                <AskAIButton surface={{ sourceType: "zendesk_ticket", recordId: ticket.id, title: ticket.subject }} onAskAI={(s) => { onOpenChange(false); onAskAIAboutSurface(s); }} />
              )}
                {activityId && (
                  <PinButton
                    activityId={activityId}
                    isPinned={isPinned ?? false}
                    size="icon"
                    variant="ghost"
                  />
                )}
                {ticket.url && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={handleOpenInZendesk}
                  >
                    <ExternalLink className="h-4 w-4 mr-1" />
                    Zendesk
                  </Button>
                )}
              </div>
            </div>
          </DialogHeader>
          {/* Ticket metadata */}
          <div className="space-y-3 py-4 border-b">
            {/* Requester & Assignee row */}
            <div className="grid grid-cols-2 gap-4">
              <div className="flex items-start gap-2">
                <User className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div className="min-w-0">
                  <p className="text-xs text-muted-foreground">Requester</p>
                  <p className="text-sm truncate">
                    {ticket.requesterName || "—"}
                    {ticket.requesterEmail && (
                      <span className="text-muted-foreground ml-1">
                        ({ticket.requesterEmail})
                      </span>
                    )}
                  </p>
                </div>
              </div>
              <div className="flex items-start gap-2">
                <User className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div className="min-w-0">
                  <p className="text-xs text-muted-foreground">Assignee</p>
                  <p className="text-sm truncate">{ticket.assigneeName || "Unassigned"}</p>
                </div>
              </div>
            </div>

            {/* Created & Updated row */}
            <div className="grid grid-cols-2 gap-4">
              <div className="flex items-start gap-2">
                <Clock className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div>
                  <p className="text-xs text-muted-foreground">Created</p>
                  <p className="text-sm">{formatDate(ticket.createdAt)}</p>
                </div>
              </div>
              <div className="flex items-start gap-2">
                <Clock className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div>
                  <p className="text-xs text-muted-foreground">Updated</p>
                  <p className="text-sm">
                    {comments.length > 0
                      ? formatDate(comments[comments.length - 1].createdAt)
                      : formatDate(ticket.updatedAt)}
                  </p>
                </div>
              </div>
            </div>

            {ticket.tags && ticket.tags.length > 0 && (
              <div className="flex items-start gap-3">
                <Tag className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div className="flex-1">
                  <button
                    onClick={() => setTagsExpanded(!tagsExpanded)}
                    className="flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground transition-colors"
                  >
                    {tagsExpanded ? (
                      <ChevronDown className="h-3 w-3" />
                    ) : (
                      <ChevronRight className="h-3 w-3" />
                    )}
                    Tags ({ticket.tags.length})
                  </button>
                  {tagsExpanded && (
                    <div className="flex flex-wrap gap-1 mt-1">
                      {ticket.tags.map((tag) => (
                        <Badge key={tag} variant="outline" className="text-xs">
                          {tag}
                        </Badge>
                      ))}
                    </div>
                  )}
                </div>
              </div>
            )}

            {/* AI Sentiment Analysis Summary */}
            {sentiment && sentiment.customer_comment_count > 0 && (
              <div className="flex items-start gap-3 pt-2 border-t mt-2">
                <Activity className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div className="flex-1">
                  <p className="text-xs text-muted-foreground mb-1.5">AI Sentiment Analysis</p>
                  <div className="flex flex-wrap gap-3 text-sm">
                    <div>
                      <span className="text-muted-foreground">Avg: </span>
                      <span className={
                        sentiment.customer_sentiment_avg >= 0.2 ? "text-emerald-600 font-medium" :
                        sentiment.customer_sentiment_avg <= -0.2 ? "text-rose-600 font-medium" :
                        "text-amber-600 font-medium"
                      }>
                        {sentiment.customer_sentiment_avg.toFixed(2)}
                      </span>
                    </div>
                    <div>
                      <span className="text-muted-foreground">Min: </span>
                      <span className={
                        sentiment.customer_sentiment_min <= -0.3 ? "text-rose-600 font-medium" : ""
                      }>
                        {sentiment.customer_sentiment_min.toFixed(2)}
                      </span>
                    </div>
                    {sentiment.negative_comment_count > 0 && (
                      <div>
                        <span className="text-rose-600 font-medium">
                          {sentiment.negative_comment_count} negative
                        </span>
                      </div>
                    )}
                    {sentiment.high_severity_count > 0 && (
                      <div>
                        <span className="text-orange-600 font-medium">
                          {sentiment.high_severity_count} high severity
                        </span>
                      </div>
                    )}
                  </div>
                </div>
              </div>
            )}
          </div>

          {/* Comments thread */}
          <div className="py-4 md:flex-1 md:overflow-y-auto md:min-h-0">
          <div className="flex items-center gap-2 mb-4">
            <MessageSquare className="h-4 w-4 text-muted-foreground" />
            <h3 className="font-medium text-sm">
              Conversation ({comments.length})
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
                <CommentItem
                  key={comment.id}
                  comment={comment}
                  isHighlighted={comment.id === highlightCommentId}
                />
              ))}
            </div>
          )}
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
