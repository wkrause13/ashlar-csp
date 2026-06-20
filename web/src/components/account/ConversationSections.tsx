import { useMemo } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";
import { Brain, FileText, ListChecks, MessageSquare, Sparkles } from "lucide-react";

export interface ConversationOutlineItem {
  section: string;
  startTime?: number | null;
  duration?: number | null;
}

export interface ConversationTranscriptSentence {
  start?: number;
  end?: number;
  text: string;
}

export interface ConversationTranscriptSegment {
  speakerId?: string | null;
  speakerName?: string | null;
  speakerLabel?: string | null;
  speakerRole?: string | null;
  topic?: string | null;
  sentences: ConversationTranscriptSentence[];
}

export interface ConversationSpeakerDisplay {
  label: string;
  badgeClassName?: string;
}

type ConversationActionItem = string | {
  snippet?: string | null;
  description?: string | null;
  text?: string | null;
};

interface ConversationSectionsProps {
  shortSummaryLabel: string;
  shortSummary?: string | null;
  detailedSummaryLabel: string;
  detailedSummary?: string | null;
  showDetailedSummary: boolean;
  onToggleDetailedSummary: () => void;
  callOutlineLabel: string;
  callOutline?: ConversationOutlineItem[] | null;
  highlightsLabel: string;
  highlights?: string[] | null;
  actionItemsLabel: string;
  actionItems?: ConversationActionItem[] | null;
  showTranscript: boolean;
  onToggleTranscript: () => void;
  transcriptLabel: string;
  transcript?: ConversationTranscriptSegment[] | null;
  formatOutlineTime: (seconds: number) => string;
  formatTranscriptTime: (time: number) => string;
  getTranscriptSpeakerDisplay?: (segment: ConversationTranscriptSegment, index: number) => ConversationSpeakerDisplay;
  transcriptSegmentIdPrefix?: string;
  highlightedTranscriptSegmentIndex?: number;
}

function normalizeText(value: unknown): string {
  return typeof value === "string" ? value.trim() : "";
}

function getActionItemText(item: ConversationActionItem): string {
  if (typeof item === "string") {
    return item.trim();
  }

  return (
    normalizeText(item.snippet) ||
    normalizeText(item.description) ||
    normalizeText(item.text)
  );
}

export function ConversationSections({
  shortSummaryLabel,
  shortSummary,
  detailedSummaryLabel,
  detailedSummary,
  showDetailedSummary,
  onToggleDetailedSummary,
  callOutlineLabel,
  callOutline,
  highlightsLabel,
  highlights,
  actionItemsLabel,
  actionItems,
  showTranscript,
  onToggleTranscript,
  transcriptLabel,
  transcript,
  formatOutlineTime,
  formatTranscriptTime,
  getTranscriptSpeakerDisplay,
  transcriptSegmentIdPrefix = "transcript-segment",
  highlightedTranscriptSegmentIndex = -1,
}: ConversationSectionsProps) {
  const visibleHighlights = useMemo(
    () => (highlights || []).map((highlight) => normalizeText(highlight)).filter(Boolean),
    [highlights]
  );

  const visibleActionItems = useMemo(
    () => (actionItems || []).map((item) => getActionItemText(item)).filter(Boolean),
    [actionItems]
  );

  const visibleOutline = useMemo(
    () =>
      (callOutline || []).filter(
        (section): section is ConversationOutlineItem => typeof section === "object" && !!section
      ),
    [callOutline]
  );

  const visibleTranscript = useMemo(
    () => (transcript || []).filter((segment) => segment.sentences.length > 0),
    [transcript]
  );

  return (
    <div className="space-y-5">
      {shortSummary && (
        <div className="bg-gradient-to-r from-purple-50 to-blue-50 dark:from-purple-950/30 dark:to-blue-950/30 rounded-lg p-4">
          <div className="flex items-center gap-2 mb-2">
            <Sparkles className="h-4 w-4 text-purple-600 dark:text-purple-400" />
            <p className="text-sm font-medium text-purple-900 dark:text-purple-100">
              {shortSummaryLabel}
            </p>
          </div>
          <p className="text-sm text-foreground leading-relaxed">
            {shortSummary}
          </p>
        </div>
      )}

      {detailedSummary && (
        <div>
          <div className="flex items-center justify-between mb-3">
            <div className="flex items-center gap-2">
              <Brain className="h-4 w-4 text-muted-foreground" />
              <p className="text-sm font-medium">{detailedSummaryLabel}</p>
            </div>
            <Button variant="ghost" size="sm" onClick={onToggleDetailedSummary}>
              {showDetailedSummary ? "Hide" : "Show"} Summary
            </Button>
          </div>
          {showDetailedSummary && (
            <div className="bg-muted/30 rounded-lg p-4">
              <MarkdownRenderer variant="compact">{detailedSummary}</MarkdownRenderer>
            </div>
          )}
        </div>
      )}

      {visibleOutline.length > 0 && (
        <div>
          <div className="flex items-center gap-2 mb-3">
            <FileText className="h-4 w-4 text-muted-foreground" />
            <p className="text-sm font-medium">{callOutlineLabel}</p>
          </div>
          <div className="space-y-1">
            {visibleOutline.map((section, index) => (
              <div
                key={`${section.section}-${index}`}
                className="flex items-center gap-3 py-1.5 px-2 rounded hover:bg-muted/50 text-sm"
              >
                <span className="text-xs text-muted-foreground font-mono w-12 shrink-0">
                  {section.startTime != null ? formatOutlineTime(section.startTime) : "--:--"}
                </span>
                <span className="flex-1">{section.section}</span>
                {section.duration != null && (
                  <span className="text-xs text-muted-foreground">
                    {Math.round(section.duration / 60)}m
                  </span>
                )}
              </div>
            ))}
          </div>
        </div>
      )}

      {visibleHighlights.length > 0 && (
        <div>
          <div className="flex items-center gap-2 mb-3">
            <Sparkles className="h-4 w-4 text-muted-foreground" />
            <p className="text-sm font-medium">{highlightsLabel}</p>
          </div>
          <ul className="space-y-2">
            {visibleHighlights.map((highlight, index) => (
              <li key={`${highlight}-${index}`} className="flex items-start gap-2 text-sm">
                <span className="text-purple-600 mt-1">•</span>
                <span>{highlight}</span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {visibleActionItems.length > 0 && (
        <div>
          <div className="flex items-center gap-2 mb-3">
            <ListChecks className="h-4 w-4 text-muted-foreground" />
            <p className="text-sm font-medium">{actionItemsLabel}</p>
          </div>
          <ul className="space-y-2">
            {visibleActionItems.map((item, index) => (
              <li key={`${item}-${index}`} className="flex items-start gap-2 text-sm">
                <input
                  type="checkbox"
                  className="mt-1 h-4 w-4 rounded border-gray-300"
                  disabled
                />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {visibleTranscript.length > 0 && (
        <div>
          <div className="flex items-center justify-between gap-3 mb-3">
            <div className="flex items-center gap-2">
              <MessageSquare className="h-4 w-4 text-muted-foreground" />
              <p className="text-sm font-medium">{transcriptLabel}</p>
            </div>
            <Button variant="ghost" size="sm" onClick={onToggleTranscript}>
              {showTranscript ? "Hide" : "Show"} Transcript
            </Button>
          </div>
          {showTranscript && (
            <div className="space-y-4 max-h-96 overflow-y-auto rounded-lg border bg-muted/30 p-4">
              {visibleTranscript.map((segment, index) => {
                const firstSentence = segment.sentences[0];
                const speaker = getTranscriptSpeakerDisplay?.(segment, index) ?? {
                  label:
                    segment.speakerLabel ||
                    segment.speakerName ||
                    segment.speakerRole ||
                    segment.speakerId ||
                    "Speaker",
                  badgeClassName: "bg-muted text-muted-foreground",
                };
                const timestamp = firstSentence?.start != null ? formatTranscriptTime(firstSentence.start) : "";

                return (
                  <div
                    key={`${speaker.label}-${index}`}
                    id={`${transcriptSegmentIdPrefix}-${index}`}
                    className={`-m-2 space-y-2 rounded-lg p-2 scroll-mt-20 transition-all duration-500 ${
                      index === highlightedTranscriptSegmentIndex
                        ? "border-2 border-rose-500/50 bg-rose-500/15 ring-2 ring-rose-500/20"
                        : ""
                    }`}
                  >
                    <div className="flex items-center gap-2 flex-wrap">
                      <Badge variant="secondary" className={`text-xs ${speaker.badgeClassName || ""}`}>
                        {speaker.label}
                      </Badge>
                      {segment.topic && (
                        <Badge variant="outline" className="text-xs">
                          {segment.topic}
                        </Badge>
                      )}
                      {timestamp && (
                        <span className="text-xs text-muted-foreground font-mono">
                          {timestamp}
                        </span>
                      )}
                    </div>
                    <p className="text-sm text-foreground leading-relaxed pl-1">
                      {segment.sentences.map((sentence) => sentence.text).join(" ")}
                    </p>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
