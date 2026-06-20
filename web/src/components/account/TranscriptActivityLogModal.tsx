import { useMemo, useState } from "react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge } from "@/components/ui/badge";
import { AlertCircle, Clock, FileText, Loader2, Sparkles, User } from "lucide-react";
import type { ActivityLog, SurfaceContext } from "@/api/types";
import { PinButton } from "./PinButton";
import { AskAIButton } from "./AskAIButton";
import {
  ConversationSections,
  type ConversationOutlineItem,
  type ConversationSpeakerDisplay,
  type ConversationTranscriptSegment,
} from "./ConversationSections";

interface TranscriptActivityLogModalProps {
  log: ActivityLog | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onAskAIAboutSurface?: (surface: SurfaceContext) => void;
  activityId?: string;
  isPinned?: boolean;
  isLoading?: boolean;
}

function formatDateTime(timestamp: string) {
  return new Date(timestamp).toLocaleString(undefined, {
    weekday: "short",
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function formatMinutes(seconds: number) {
  const mins = Math.floor(seconds / 60);
  const secs = Math.floor(seconds % 60);
  return `${mins}:${secs.toString().padStart(2, "0")}`;
}

function normalizeTranscript(log: ActivityLog): {
  shortSummary: string | null;
  detailedSummary: string | null;
  callOutline: ConversationOutlineItem[];
  highlights: string[];
  actionItems: Array<string | { snippet?: string | null; description?: string | null; text?: string | null }>;
  transcript: ConversationTranscriptSegment[];
  processingState: string | null;
  lastProcessedAt: string | null;
  lastError: string | null;
} {
  const transcript = log.transcript;
  return {
    shortSummary: transcript?.shortSummary ?? null,
    detailedSummary: transcript?.detailedSummary ?? null,
    callOutline:
      transcript?.callOutline?.map((section) => ({
        section: section.section,
        startTime: section.startTime ?? null,
        duration: section.duration ?? null,
      })) || [],
    highlights: transcript?.highlights || [],
    actionItems: transcript?.actionItems || [],
    transcript:
      transcript?.parsedTranscript?.map((segment) => ({
        speakerId: segment.speakerId ?? null,
        speakerName: segment.speakerName ?? null,
        speakerLabel: segment.speakerLabel ?? null,
        speakerRole: segment.speakerRole ?? null,
        topic: segment.topic ?? null,
        sentences: segment.sentences.map((sentence) => ({
          start: sentence.start ?? undefined,
          end: sentence.end ?? undefined,
          text: sentence.text,
        })),
      })) || [],
    processingState: transcript?.processingState ?? null,
    lastProcessedAt: transcript?.lastProcessedAt ?? null,
    lastError: transcript?.lastError ?? null,
  };
}

export function TranscriptActivityLogModal({
  log,
  open,
  onOpenChange,
  onAskAIAboutSurface,
  activityId,
  isPinned,
  isLoading,
}: TranscriptActivityLogModalProps) {
  const [showDetailedSummary, setShowDetailedSummary] = useState(false);
  const [showTranscript, setShowTranscript] = useState(false);

  const transcriptData = useMemo(() => (log ? normalizeTranscript(log) : null), [log]);

  const getSpeakerDisplay = (segment: ConversationTranscriptSegment): ConversationSpeakerDisplay => {
    return {
      label:
        segment.speakerLabel ||
        segment.speakerName ||
        segment.speakerRole ||
        segment.speakerId ||
        "Speaker",
      badgeClassName: "bg-slate-100 text-slate-700",
    };
  };

  if (!log || isLoading) {
    if (!open) return null;
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-3xl max-h-[85vh] overflow-hidden flex flex-col" aria-describedby={undefined}>
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        </DialogContent>
      </Dialog>
    );
  }

  if (log.systemType !== "transcript") {
    return null;
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl max-h-[85vh] overflow-hidden flex flex-col">
        <DialogHeader>
          <div className="flex items-start gap-3">
            <div className="h-10 w-10 rounded-md bg-indigo-500 flex items-center justify-center shrink-0">
              <FileText className="h-5 w-5 text-white" />
            </div>
            <div className="flex-1 min-w-0">
              <DialogTitle className="text-lg font-semibold leading-tight">
                {log.subject || log.activityTypeName || "Transcript"}
              </DialogTitle>
              <div className="flex items-center gap-2 mt-1 flex-wrap">
                <Badge variant="secondary" className="text-xs">
                  Transcript
                </Badge>
                {log.activityTypeName && (
                  <Badge variant="outline" className="text-xs">
                    {log.activityTypeName}
                  </Badge>
                )}
                {transcriptData?.processingState && (
                  <Badge variant="outline" className="text-xs">
                    {transcriptData.processingState}
                  </Badge>
                )}
              </div>
            </div>
            <div className="flex items-center gap-2 shrink-0">
              {onAskAIAboutSurface && (
                <AskAIButton
                  surface={{
                    sourceType: "activity_log",
                    recordId: log.id,
                    title: log.subject || log.activityTypeName || "Transcript",
                  }}
                  onAskAI={(surface) => {
                    onOpenChange(false);
                    onAskAIAboutSurface(surface);
                  }}
                />
              )}
              {activityId && (
                <PinButton
                  activityId={activityId}
                  isPinned={isPinned ?? false}
                  size="icon"
                  variant="ghost"
                />
              )}
            </div>
          </div>
        </DialogHeader>

        <div className="flex-1 overflow-y-auto space-y-5 py-4">
          <div className="flex flex-wrap gap-6">
            <div className="flex items-start gap-3">
              <Clock className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div className="min-w-0">
                <p className="text-xs text-muted-foreground">Date & Time</p>
                <p className="text-sm font-medium">{formatDateTime(log.activityDate)}</p>
              </div>
            </div>

            {log.createdByName && (
              <div className="flex items-start gap-3">
                <User className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div className="min-w-0">
                  <p className="text-xs text-muted-foreground">Logged by</p>
                  <p className="text-sm font-medium">{log.createdByName}</p>
                  {log.createdByEmail && (
                    <p className="text-xs text-muted-foreground truncate">{log.createdByEmail}</p>
                  )}
                </div>
              </div>
            )}
          </div>

          {transcriptData?.lastProcessedAt && (
            <div className="rounded-lg border border-border/60 bg-muted/20 p-3 text-sm">
              <div className="flex items-center gap-2 text-muted-foreground">
                <Sparkles className="h-4 w-4" />
                <span>Processed {formatDateTime(transcriptData.lastProcessedAt)}</span>
              </div>
            </div>
          )}

          {transcriptData?.processingState && transcriptData.processingState !== "completed" && !transcriptData.lastError && (
            <div className="rounded-lg border border-border/60 bg-muted/20 p-3 text-sm text-muted-foreground">
              Transcript analysis is {transcriptData.processingState}. Summaries and outline will appear when processing completes.
            </div>
          )}

          {transcriptData?.lastError && (
            <div className="rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-700 dark:border-red-900/50 dark:bg-red-950/30 dark:text-red-200">
              <div className="flex items-center gap-2 font-medium">
                <AlertCircle className="h-4 w-4" />
                <span>Transcript processing error</span>
              </div>
              <p className="mt-1 text-sm">{transcriptData.lastError}</p>
            </div>
          )}

          <ConversationSections
            shortSummaryLabel="Short Summary"
            shortSummary={transcriptData?.shortSummary}
            detailedSummaryLabel="Detailed Summary"
            detailedSummary={transcriptData?.detailedSummary}
            showDetailedSummary={showDetailedSummary}
            onToggleDetailedSummary={() => setShowDetailedSummary((value) => !value)}
            callOutlineLabel="Call Outline"
            callOutline={transcriptData?.callOutline}
            highlightsLabel="Highlights"
            highlights={transcriptData?.highlights}
            actionItemsLabel="Action Items"
            actionItems={transcriptData?.actionItems}
            showTranscript={showTranscript}
            onToggleTranscript={() => setShowTranscript((value) => !value)}
            transcriptLabel="Transcript"
            transcript={transcriptData?.transcript}
            formatOutlineTime={formatMinutes}
            formatTranscriptTime={formatMinutes}
            getTranscriptSpeakerDisplay={getSpeakerDisplay}
          />
        </div>
      </DialogContent>
    </Dialog>
  );
}
