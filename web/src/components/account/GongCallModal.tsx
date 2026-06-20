import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Phone,
  Clock,
  User,
  Users,
  ExternalLink,
  ArrowUpRight,
  ArrowDownLeft,
  Loader2,
  AlertCircle,
} from "lucide-react";
import { useState, useEffect } from "react";
import { useNavigate } from "react-router-dom";
import type { Activity, SurfaceContext } from "@/api/types";
import { PinButton } from "./PinButton";
import { AskAIButton } from "./AskAIButton";
import {
  ConversationSections,
  type ConversationOutlineItem,
  type ConversationTranscriptSegment,
} from "./ConversationSections";
import { GoalLinkControl } from "./GoalLinkControl";
import { buildGoalActivityLinkTarget } from "./goalLinkTarget";

interface GongCallModalProps {
  companyId?: string;
  activity: Activity | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isLoading?: boolean;
  isError?: boolean;
  /** Time in milliseconds to scroll to and highlight in transcript */
  highlightTimeMs?: number;
  /** Text to find and highlight in transcript (fallback) */
  highlightText?: string;
  onAskAIAboutSurface?: (surface: SurfaceContext) => void;
}

interface OutlineSection {
  section: string;
  startTime: number;
  duration: number;
}

interface Participant {
  id: string;
  name: string;
  emailAddress: string;
  affiliation: string;
  title?: string;
  speakerId?: string;
  endUserId?: string;
  endUserName?: string;
}

interface TranscriptSentence {
  start: number;
  end: number;
  text: string;
}

interface TranscriptSegment {
  speakerId: string;
  topic?: string;
  sentences: TranscriptSentence[];
}

export function GongCallModal({
  companyId,
  activity,
  open,
  onOpenChange,
  isLoading,
  isError,
  highlightTimeMs,
  highlightText,
  onAskAIAboutSurface,
}: GongCallModalProps) {
  // All hooks must be called before any conditional returns
  const [showDetailedSummary, setShowDetailedSummary] = useState(false);
  const [showTranscript, setShowTranscript] = useState(!!highlightTimeMs || !!highlightText);
  const navigate = useNavigate();
  const goalLinkTarget = buildGoalActivityLinkTarget(activity);

  // Extract metadata safely (may be undefined if activity is null)
  const metadata = (activity?.metadata ?? {}) as {
    gongCallId?: string;
    duration?: string;
    durationSec?: number;
    direction?: string;
    scope?: string;
    url?: string;
    highlights?: string[];
    outline?: OutlineSection[];
    actionItems?: { snippet: string; speakerId: string }[];
    parties?: Participant[];
    transcript?: TranscriptSegment[];
    aiSummary?: string;
  };

  // Find the transcript segment index - prefer timestamp matching, fall back to text
  const highlightSegmentIndex = (() => {
    if (!metadata.transcript) return -1;

    // Primary: time-based matching (most reliable)
    if (highlightTimeMs != null) {
      const timeMatchIndex = metadata.transcript.findIndex((segment) => {
        const firstSentence = segment.sentences[0];
        const lastSentence = segment.sentences[segment.sentences.length - 1];
        if (!firstSentence || !lastSentence) return false;
        // Both highlightTimeMs and transcript times are in milliseconds
        return highlightTimeMs >= firstSentence.start && highlightTimeMs <= lastSentence.end;
      });
      if (timeMatchIndex >= 0) return timeMatchIndex;
    }

    // Fallback: fuzzy text matching
    if (highlightText) {
      // Normalize the search text - lowercase and remove extra whitespace
      const searchText = highlightText.toLowerCase().trim();

      // Extract key words for fuzzy matching when exact match fails
      const keyWords = searchText
        .split(/\s+/)
        .filter(w => w.length > 3)  // Words longer than 3 chars
        .slice(0, 10);  // First 10 meaningful words

      // Try exact substring match first
      const textMatchIndex = metadata.transcript.findIndex((segment) => {
        const segmentText = segment.sentences.map(s => s.text).join(" ").toLowerCase();
        const searchPrefix = searchText.slice(0, 50);
        return segmentText.includes(searchPrefix);
      });

      if (textMatchIndex >= 0) {
        return textMatchIndex;
      }

      // Fuzzy match: find segment with most key word matches (counting occurrences)
      let bestMatch = -1;
      let bestScore = 0;

      metadata.transcript.forEach((segment, index) => {
        const segmentText = segment.sentences.map(s => s.text).join(" ").toLowerCase();
        let score = 0;
        keyWords.forEach(word => {
          // Count occurrences of this word in the segment
          const count = (segmentText.match(new RegExp(word, 'g')) || []).length;
          score += count;
        });
        if (score > bestScore) {
          bestScore = score;
          bestMatch = index;
        }
      });

      if (bestMatch >= 0 && bestScore >= 1) {
        return bestMatch;
      }
    }

    return -1;
  })();

  // Scroll to highlighted segment when transcript is shown
  useEffect(() => {
    if (showTranscript && highlightSegmentIndex >= 0) {
      const timer = setTimeout(() => {
        const element = document.getElementById(`transcript-segment-${highlightSegmentIndex}`);
        if (element) {
          element.scrollIntoView({ behavior: "smooth", block: "center" });
        }
      }, 100);
      return () => clearTimeout(timer);
    }
  }, [showTranscript, highlightSegmentIndex]);

  // Re-open transcript when highlight changes
  useEffect(() => {
    if (highlightTimeMs != null || highlightText) {
      setShowTranscript(true);
    }
  }, [highlightTimeMs, highlightText]);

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
              Call Not Found
            </DialogTitle>
            <p className="text-sm text-muted-foreground">
              This call recording could not be loaded. It may have been deleted or moved.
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
  if (!activity || isLoading) {
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-4xl max-h-[90vh] overflow-hidden flex flex-col">
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        </DialogContent>
      </Dialog>
    );
  }

  if (activity.type !== "call") {
    return null;
  }

  const handleParticipantClick = (endUserId: string) => {
    onOpenChange(false); // Close the modal
    navigate(`/contacts/${endUserId}`);
  };

  const formatDateTime = (timestamp: string) => {
    const date = new Date(timestamp);
    return date.toLocaleString(undefined, {
      weekday: "short",
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  };

  const formatDuration = (seconds: number | undefined) => {
    if (!seconds) return "Unknown";
    const hours = Math.floor(seconds / 3600);
    const mins = Math.floor((seconds % 3600) / 60);
    const secs = seconds % 60;

    if (hours > 0) {
      return `${hours}h ${mins}m`;
    }
    if (mins > 0) {
      return `${mins}m ${secs}s`;
    }
    return `${secs}s`;
  };

  // Outline sections use seconds (from Gong extensive API)
  const formatOutlineTime = (seconds: number) => {
    const mins = Math.floor(seconds / 60);
    const secs = Math.floor(seconds % 60);
    return `${mins}:${secs.toString().padStart(2, "0")}`;
  };

  // Transcript sentences use milliseconds (from Gong transcript API)
  const formatTranscriptTime = (ms: number) => {
    const totalSeconds = Math.floor(ms / 1000);
    const mins = Math.floor(totalSeconds / 60);
    const secs = totalSeconds % 60;
    return `${mins}:${secs.toString().padStart(2, "0")}`;
  };

  const getDirectionIcon = () => {
    switch (metadata.direction?.toLowerCase()) {
      case "outbound":
        return <ArrowUpRight className="h-3 w-3" />;
      case "inbound":
        return <ArrowDownLeft className="h-3 w-3" />;
      default:
        return null;
    }
  };

  const getDirectionLabel = () => {
    switch (metadata.direction?.toLowerCase()) {
      case "outbound":
        return "Outbound";
      case "inbound":
        return "Inbound";
      case "conference":
        return "Conference";
      default:
        return metadata.direction || "Call";
    }
  };

  const getScopeLabel = () => {
    switch (metadata.scope?.toLowerCase()) {
      case "external":
        return "External";
      case "internal":
        return "Internal";
      default:
        return null;
    }
  };

  // Parse participants from metadata if available
  const participants: Participant[] = metadata.parties || [];
  const internalParticipants = participants.filter(p => p.affiliation === "Internal");
  const externalParticipants = participants.filter(p => p.affiliation !== "Internal");

  // Create a map of speakerId to participant for transcript display
  const speakerMap = new Map<string, Participant>();
  participants.forEach(p => {
    if (p.speakerId) {
      speakerMap.set(p.speakerId, p);
    }
  });

  const getSpeakerName = (speakerId: string): string => {
    const participant = speakerMap.get(speakerId);
    if (participant) {
      return participant.name || participant.emailAddress || "Unknown";
    }
    return "Speaker";
  };

  const getSpeakerColor = (speakerId: string): string => {
    const participant = speakerMap.get(speakerId);
    if (participant?.affiliation === "Internal") {
      return "bg-blue-100 text-blue-700";
    }
    return "bg-green-100 text-green-700";
  };

  const transcriptSegments: ConversationTranscriptSegment[] = (metadata.transcript || []).map((segment) => ({
    speakerId: segment.speakerId,
    topic: segment.topic,
    sentences: segment.sentences.map((sentence) => ({
      start: sentence.start,
      end: sentence.end,
      text: sentence.text,
    })),
  }));

  const outlineSections: ConversationOutlineItem[] = (metadata.outline || []).map((section) => ({
    section: section.section,
    startTime: section.startTime,
    duration: section.duration,
  }));


  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-3xl max-h-[85vh] overflow-hidden flex flex-col">
        <DialogHeader>
          <div className="flex items-start gap-3">
            <div className="h-10 w-10 rounded-full bg-purple-100 flex items-center justify-center shrink-0">
              <Phone className="h-5 w-5 text-purple-600" />
            </div>
            <div className="flex-1 min-w-0">
              <DialogTitle className="text-lg font-semibold leading-tight">
                {activity.title}
              </DialogTitle>
              <div className="flex items-center gap-2 mt-1 flex-wrap">
                <Badge variant="secondary" className="text-xs flex items-center gap-1">
                  {getDirectionIcon()}
                  {getDirectionLabel()}
                </Badge>
                {getScopeLabel() && (
                  <Badge variant="outline" className="text-xs">
                    {getScopeLabel()}
                  </Badge>
                )}
                <span className="text-xs text-muted-foreground">
                  {formatDuration(metadata.durationSec)}
                </span>
              </div>
            </div>
            <div className="flex items-center gap-2 shrink-0">
              {companyId && goalLinkTarget && (
                <GoalLinkControl companyId={companyId} target={goalLinkTarget} />
              )}
              <PinButton 
                activityId={activity.id} 
                isPinned={activity.pinned} 
                size="icon"
                variant="ghost"
              />
              {onAskAIAboutSurface && (
              <AskAIButton surface={{ sourceType: "gong_call", recordId: activity.id, title: activity.title }} onAskAI={(s) => { onOpenChange(false); onAskAIAboutSurface(s); }} />
            )}
              {metadata.url && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => window.open(metadata.url, "_blank")}
                >
                  <ExternalLink className="h-4 w-4 mr-1" />
                  Gong
                </Button>
              )}
            </div>
          </div>
        </DialogHeader>

        <div className="flex-1 overflow-y-auto space-y-5 py-4">
          {/* Date/Time and Host */}
          <div className="flex flex-wrap gap-6">
            <div className="flex items-start gap-3">
              <Clock className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div className="min-w-0">
                <p className="text-xs text-muted-foreground">Date & Time</p>
                <p className="text-sm font-medium">{formatDateTime(activity.timestamp)}</p>
              </div>
            </div>

            {activity.userName && (
              <div className="flex items-start gap-3">
                <User className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div className="min-w-0">
                  <p className="text-xs text-muted-foreground">Host</p>
                  <p className="text-sm font-medium">{activity.userName}</p>
                </div>
              </div>
            )}
          </div>

          {/* Participants */}
          {participants.length > 0 && (
            <div>
              <div className="flex items-center gap-2 mb-3">
                <Users className="h-4 w-4 text-muted-foreground" />
                <p className="text-sm font-medium">Participants ({participants.length})</p>
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                {/* Internal participants */}
                {internalParticipants.length > 0 && (
                  <div className="space-y-2">
                    <p className="text-xs text-muted-foreground uppercase tracking-wider">Internal</p>
                    {internalParticipants.map((p) => (
                      <div key={p.id} className="flex items-center gap-2 text-sm">
                        <div className="h-6 w-6 rounded-full bg-blue-100 flex items-center justify-center text-xs font-medium text-blue-700">
                          {p.name?.charAt(0) || "?"}
                        </div>
                        <span>{p.name || p.emailAddress}</span>
                      </div>
                    ))}
                  </div>
                )}

                {/* External participants */}
                {externalParticipants.length > 0 && (
                  <div className="space-y-2">
                    <p className="text-xs text-muted-foreground uppercase tracking-wider">External</p>
                    {externalParticipants.map((p) => (
                      <div key={p.id} className="flex items-center gap-2 text-sm">
                        <div className="h-6 w-6 rounded-full bg-green-100 flex items-center justify-center text-xs font-medium text-green-700">
                          {p.name?.charAt(0) || "?"}
                        </div>
                        <div className="min-w-0">
                          <span
                            onClick={p.endUserId ? () => handleParticipantClick(p.endUserId!) : undefined}
                            className={`block truncate ${p.endUserId ? "hover:text-primary hover:underline cursor-pointer" : ""}`}
                          >
                            {p.name || p.emailAddress}
                          </span>
                          {p.title && (
                            <span className="text-xs text-muted-foreground">{p.title}</span>
                          )}
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </div>
          )}

          <ConversationSections
            shortSummaryLabel="AI Summary"
            shortSummary={activity.description}
            detailedSummaryLabel="Detailed Summary"
            detailedSummary={metadata.aiSummary}
            showDetailedSummary={showDetailedSummary}
            onToggleDetailedSummary={() => setShowDetailedSummary((value) => !value)}
            callOutlineLabel="Call Outline"
            callOutline={outlineSections}
            highlightsLabel="Highlights"
            highlights={metadata.highlights}
            actionItemsLabel="Action Items"
            actionItems={metadata.actionItems}
            showTranscript={showTranscript}
            onToggleTranscript={() => setShowTranscript((value) => !value)}
            transcriptLabel="Transcript"
            transcript={transcriptSegments}
            formatOutlineTime={formatOutlineTime}
            formatTranscriptTime={formatTranscriptTime}
            highlightedTranscriptSegmentIndex={highlightSegmentIndex}
            getTranscriptSpeakerDisplay={(segment) => ({
              label: segment.speakerId ? getSpeakerName(segment.speakerId) : segment.speakerLabel || segment.speakerName || "Speaker",
              badgeClassName: segment.speakerId ? getSpeakerColor(segment.speakerId) : "bg-muted text-muted-foreground",
            })}
          />
        </div>
      </DialogContent>
    </Dialog>
  );
}
