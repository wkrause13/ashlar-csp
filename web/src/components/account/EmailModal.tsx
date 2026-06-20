import { useEffect, useMemo } from "react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Mail, Loader2, AlertCircle } from "lucide-react";
import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { cn } from "@/lib/utils";
import type { Activity, SurfaceContext } from "@/api/types";
import { api } from "@/api/client";
import { PinButton } from "./PinButton";
import { AskAIButton } from "./AskAIButton";
import { GoalLinkControl } from "./GoalLinkControl";
import { buildGoalActivityLinkTarget } from "./goalLinkTarget";

interface Participant {
  email: string;
  name?: string;
  participantType: "from" | "to" | "cc" | "bcc";
  endUserId?: string;
  endUserName?: string;
}

interface EmailMetadata {
  thread_id?: string;
  threadId?: string;
  bodyText?: string;
  bodyHtml?: string;
  participants?: Participant[];
}

interface EmailModalProps {
  companyId?: string;
  activity: Activity | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isLoading?: boolean;
  isError?: boolean;
  /** Text to find and highlight in the email thread (scrolls to most recent match) */
  highlightText?: string;
  onAskAIAboutSurface?: (surface: SurfaceContext) => void;
}

export function EmailModal({ companyId, activity, open, onOpenChange, isLoading, isError, highlightText, onAskAIAboutSurface }: EmailModalProps) {
  const navigate = useNavigate();

  const meta = activity?.metadata as EmailMetadata | undefined;
  const threadId = meta?.thread_id || meta?.threadId;
  const goalLinkTarget = buildGoalActivityLinkTarget(activity);

  // Fetch full thread if it's a Gmail email
  const { data: threadEmails, isLoading: isLoadingThread } = useQuery({
    queryKey: ["gmailThread", threadId],
    queryFn: () => api.getGmailThread(threadId!),
    enabled: !!threadId && open,
  });

  // Find the email index to highlight - prefer the most recent match (last in array)
  const highlightEmailIndex = useMemo(() => {
    if (!highlightText) return -1;

    const emails = threadEmails && threadEmails.length > 0 ? threadEmails : (activity ? [activity] : []);
    const searchText = highlightText.toLowerCase().trim().slice(0, 50);

    // Search from end to find most recent match
    for (let i = emails.length - 1; i >= 0; i--) {
      const emailMeta = emails[i].metadata as EmailMetadata | undefined;
      const bodyText = (emailMeta?.bodyText || "").toLowerCase();
      const bodyHtml = (emailMeta?.bodyHtml || "").toLowerCase();

      if (bodyText.includes(searchText) || bodyHtml.includes(searchText)) {
        return i;
      }
    }
    return -1;
  }, [highlightText, threadEmails, activity]);

  // Scroll to highlighted email when thread loads
  useEffect(() => {
    if (highlightEmailIndex >= 0 && !isLoadingThread) {
      const timer = setTimeout(() => {
        const element = document.getElementById(`email-message-${highlightEmailIndex}`);
        if (element) {
          element.scrollIntoView({ behavior: "smooth", block: "center" });
        }
      }, 100);
      return () => clearTimeout(timer);
    }
  }, [highlightEmailIndex, isLoadingThread]);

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
              Email Not Found
            </DialogTitle>
            <p className="text-sm text-muted-foreground">
              This email could not be loaded. It may have been deleted or moved.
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

  // Show loading state when modal should be open but data is not yet available
  if (!activity || isLoading || (!!threadId && isLoadingThread)) {
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-3xl max-h-[80vh] overflow-hidden flex flex-col">
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        </DialogContent>
      </Dialog>
    );
  }

  if (activity.type !== "email" && activity.type !== "gmail_email") {
    return null;
  }

  const handleParticipantClick = (endUserId: string) => {
    onOpenChange(false); // Close the modal
    navigate(`/contacts/${endUserId}`);
  };

  const formatDate = (timestamp: string) => {
    return new Date(timestamp).toLocaleString(undefined, {
      weekday: "short",
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  };

  const renderParticipant = (p: Participant, index: number) => {
    const displayName = p.name || p.endUserName || p.email;
    return (
      <span
        key={`${p.email}-${index}`}
        onClick={p.endUserId ? () => handleParticipantClick(p.endUserId!) : undefined}
        className={`${p.endUserId ? "hover:text-primary hover:underline cursor-pointer" : ""}`}
      >
        {displayName}
      </span>
    );
  };

  const renderParticipantList = (parts: Participant[]) => {
    if (parts.length === 0) return null;
    return parts.map((p, index) => (
      <span key={`${p.email}-${index}`}>
        {index > 0 && ", "}
        {renderParticipant(p, index)}
      </span>
    ));
  };

  const renderEmailBody = (metadata: EmailMetadata) => {
    if (metadata.bodyHtml) {
      return (
        <div className="bg-white rounded-md p-4 border dark:border-neutral-700">
          <div
            className="prose prose-sm max-w-none text-black [&_*]:text-black"
            dangerouslySetInnerHTML={{ __html: metadata.bodyHtml }}
          />
        </div>
      );
    } else if (metadata.bodyText) {
      return (
        <div className="bg-white rounded-md p-4 border dark:border-neutral-700">
          <pre className="text-sm text-black whitespace-pre-wrap font-sans">
            {metadata.bodyText}
          </pre>
        </div>
      );
    }
    return (
      <p className="text-sm text-muted-foreground italic">
        No email content available
      </p>
    );
  };

  // Render a single email in the thread
  const renderThreadEmail = (email: Activity, index: number, isHighlighted: boolean) => {
    const emailMeta = email.metadata as EmailMetadata;
    const participants = emailMeta.participants || [];
    const fromParticipants = participants.filter((p) => p.participantType === "from");
    const toParticipants = participants.filter((p) => p.participantType === "to");

    return (
      <div
        key={email.id}
        id={`email-message-${index}`}
        className={cn(
          "py-6 px-3 -mx-3 rounded-lg transition-all duration-500",
          index > 0 && "border-t",
          isHighlighted && "bg-rose-500/15 border-2 border-rose-500/50 ring-2 ring-rose-500/20"
        )}
      >
        <div className="flex justify-between items-start mb-4">
          <div className="space-y-1">
            <div className="flex items-center gap-2">
              <span className="text-sm font-semibold">
                {renderParticipantList(fromParticipants)}
              </span>
              <span className="text-xs text-muted-foreground">
                {formatDate(email.timestamp)}
              </span>
            </div>
            <div className="text-xs text-muted-foreground">
              To: {renderParticipantList(toParticipants)}
            </div>
          </div>
        </div>
        {renderEmailBody(emailMeta)}
      </div>
    );
  };


  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-4xl max-h-[90vh] overflow-hidden flex flex-col">
        <DialogHeader className="pb-4 border-b">
          <div className="flex items-start gap-3">
            <div className="h-10 w-10 rounded-full bg-blue-100 flex items-center justify-center shrink-0">
              <Mail className="h-5 w-5 text-blue-600" />
            </div>
            <div className="flex-1 min-w-0">
              <DialogTitle className="text-lg font-semibold leading-tight">
                {activity.title}
              </DialogTitle>
              <div className="flex items-center gap-2 mt-1">
                <Badge variant="secondary" className="text-xs">
                  {threadEmails && threadEmails.length > 1 ? `Thread (${threadEmails.length} messages)` : "Email"}
                </Badge>
              </div>
            </div>
            <div className="flex items-center gap-2 shrink-0">
            {companyId && goalLinkTarget && (
              <GoalLinkControl companyId={companyId} target={goalLinkTarget} />
            )}
            {onAskAIAboutSurface && (
              <AskAIButton surface={{ sourceType: "gmail_email", recordId: activity.id, title: activity.title }} onAskAI={(s) => { onOpenChange(false); onAskAIAboutSurface(s); }} />
            )}
            <PinButton 
              activityId={activity.id} 
              isPinned={activity.pinned} 
              size="icon"
              variant="ghost"
            />
            </div>
          </div>
        </DialogHeader>

        <div className="flex-1 overflow-y-auto px-1">
          {threadEmails && threadEmails.length > 0 ? (
            <div className="space-y-0">
              {threadEmails.map((email, idx) => renderThreadEmail(email, idx, idx === highlightEmailIndex))}
            </div>
          ) : (
            renderThreadEmail(activity, 0, highlightEmailIndex === 0)
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
