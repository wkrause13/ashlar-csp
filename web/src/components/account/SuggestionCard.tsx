import { Sparkles, Check, Pencil, X, Loader2 } from "lucide-react";
import { format } from "date-fns";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { EnvironmentSuggestion } from "@/api/types";

// ---------------------------------------------------------------------------
// Helper: snake_case key -> Title Case label
// ---------------------------------------------------------------------------
function snakeToTitleCase(key: string): string {
  return key
    .split("_")
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(" ");
}

// ---------------------------------------------------------------------------
// Helper: render proposedData as a human-readable key-value list
// ---------------------------------------------------------------------------
function formatProposedData(data: Record<string, unknown>): [string, string][] {
  const pairs: [string, string][] = [];
  for (const [key, value] of Object.entries(data)) {
    if (value === null || value === undefined) continue;

    const label = snakeToTitleCase(key);

    if (Array.isArray(value)) {
      pairs.push([label, value.join(", ")]);
    } else if (typeof value === "boolean") {
      pairs.push([label, value ? "Yes" : "No"]);
    } else {
      pairs.push([label, String(value)]);
    }
  }
  return pairs;
}

// ---------------------------------------------------------------------------
// Helper: source type -> readable label
// ---------------------------------------------------------------------------
function formatSourceType(sourceType: string): string {
  const map: Record<string, string> = {
    gong_call: "Gong call",
    gmail_email: "Email",
    zendesk_ticket: "Zendesk ticket",
    calendar_event: "Calendar event",
  };
  return map[sourceType] ?? sourceType.charAt(0).toUpperCase() + sourceType.slice(1);
}

// ---------------------------------------------------------------------------
// Helper: suggestion type -> readable label
// ---------------------------------------------------------------------------
function formatSuggestionType(suggestionType: string): string {
  const map: Record<string, string> = {
    create_environment: "New Environment",
    update_environment: "Environment Update",
    create_product: "New Product",
    update_product: "Product Update",
    create_cluster: "New Cluster",
    update_cluster: "Cluster Update",
    create_team: "New Team",
    update_team: "Team Update",
    add_team_member: "New Team Member",
    remove_team_member: "Remove Team Member",
    link_team_environment: "Link Team to Environment",
    unlink_team_environment: "Unlink Team from Environment",
  };
  return map[suggestionType] ?? snakeToTitleCase(suggestionType);
}

// ---------------------------------------------------------------------------
// Confidence badge
// ---------------------------------------------------------------------------
function ConfidenceBadge({ confidence }: { confidence: number }) {
  if (confidence >= 0.8) {
    return (
      <Badge className="bg-green-100 text-green-800 border-transparent text-[10px] px-1.5 py-0">
        High confidence
      </Badge>
    );
  }
  if (confidence >= 0.5) {
    return (
      <Badge className="bg-amber-100 text-amber-800 border-transparent text-[10px] px-1.5 py-0">
        Medium confidence
      </Badge>
    );
  }
  return (
    <Badge className="bg-gray-100 text-gray-600 border-transparent text-[10px] px-1.5 py-0">
      Low confidence
    </Badge>
  );
}

// ---------------------------------------------------------------------------
// Props
// ---------------------------------------------------------------------------
interface SuggestionCardProps {
  suggestion: EnvironmentSuggestion;
  onApprove: (id: string) => void;
  onApproveAndEdit?: (id: string, data: Record<string, unknown>) => void;
  onDismiss: (id: string) => void;
  isApproving?: boolean;
  isDismissing?: boolean;
}

// ---------------------------------------------------------------------------
// Component
// ---------------------------------------------------------------------------
export function SuggestionCard({
  suggestion,
  onApprove,
  onApproveAndEdit,
  onDismiss,
  isApproving = false,
  isDismissing = false,
}: SuggestionCardProps) {
  const proposedPairs = formatProposedData(suggestion.proposedData);
  const isActionPending = isApproving || isDismissing;

  // Format source info line (e.g. "From Gong call on Jan 15, 2026")
  let sourceInfo: string | null = null;
  if (suggestion.sourceType) {
    const sourceLabel = formatSourceType(suggestion.sourceType);
    try {
      const dateStr = format(new Date(suggestion.createdAt), "MMM d, yyyy");
      sourceInfo = `From ${sourceLabel} on ${dateStr}`;
    } catch {
      sourceInfo = `From ${sourceLabel}`;
    }
  }

  return (
    <div
      className={cn(
        "border-l-2 border-amber-500 bg-amber-50/50 dark:bg-amber-950/10",
        "rounded-lg p-4 space-y-3"
      )}
    >
      {/* Header: icon + type badge + confidence */}
      <div className="flex items-start justify-between gap-2">
        <div className="flex items-center gap-2">
          <Sparkles className="h-4 w-4 text-amber-500 flex-shrink-0" />
          <span className="text-xs font-medium text-amber-700 dark:text-amber-400">
            {formatSuggestionType(suggestion.suggestionType)}
          </span>
          <ConfidenceBadge confidence={suggestion.confidence} />
        </div>
      </div>

      {/* Reasoning */}
      <p className="text-sm text-foreground">{suggestion.reasoning}</p>

      {/* Proposed data key-value pairs */}
      {proposedPairs.length > 0 && (
        <div className="rounded-md bg-white/60 dark:bg-white/5 border border-amber-200/50 dark:border-amber-800/30 p-3">
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
            {proposedPairs.map(([label, value]) => (
              <div key={label} className="contents">
                <dt className="text-muted-foreground font-medium text-xs">{label}</dt>
                <dd className="text-foreground text-xs">{value}</dd>
              </div>
            ))}
          </dl>
        </div>
      )}

      {/* Source info line */}
      {sourceInfo && (
        <p className="text-xs text-muted-foreground">{sourceInfo}</p>
      )}

      {/* Action buttons */}
      <div className="flex items-center gap-2 pt-1">
        <Button
          variant="outline"
          size="sm"
          className="h-7 px-2.5 text-xs border-green-300 text-green-700 hover:bg-green-50 hover:text-green-800 dark:border-green-700 dark:text-green-400 dark:hover:bg-green-950/30"
          disabled={isActionPending}
          onClick={() => onApprove(suggestion.id)}
        >
          {isApproving ? (
            <Loader2 className="h-3.5 w-3.5 animate-spin mr-1" />
          ) : (
            <Check className="h-3.5 w-3.5 mr-1" />
          )}
          Approve
        </Button>

        {onApproveAndEdit && (
          <Button
            variant="outline"
            size="sm"
            className="h-7 px-2.5 text-xs"
            disabled={isActionPending}
            onClick={() => onApproveAndEdit(suggestion.id, suggestion.proposedData)}
          >
            <Pencil className="h-3.5 w-3.5 mr-1" />
            Edit & Approve
          </Button>
        )}

        <Button
          variant="ghost"
          size="sm"
          className="h-7 px-2.5 text-xs text-muted-foreground"
          disabled={isActionPending}
          onClick={() => onDismiss(suggestion.id)}
        >
          {isDismissing ? (
            <Loader2 className="h-3.5 w-3.5 animate-spin mr-1" />
          ) : (
            <X className="h-3.5 w-3.5 mr-1" />
          )}
          Dismiss
        </Button>
      </div>
    </div>
  );
}
