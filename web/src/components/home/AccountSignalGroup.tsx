import { useNavigate } from "react-router-dom";
import {
  Flame,
  AlertTriangle,
  LifeBuoy,
  Check,
  ThumbsDown,
  ExternalLink,
  ChevronRight,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type {
  DigestAccount,
  DigestSignal,
  DigestSignalType,
  DigestSeverity,
} from "@/api/types";
import { cn } from "@/lib/utils";

interface Props {
  account: DigestAccount;
  onAck: (type: DigestSignalType, id: string) => void;
  onDismiss: (type: DigestSignalType, id: string) => void;
}

// Tooltip for the "not applicable" (👎) action. A churn/escalation signal is an
// AI inference that can be a false positive; a support ticket is real, so its
// dismissal is a permanent hide rather than a false-positive judgement.
const DISMISS_LABELS: Record<DigestSignalType, string> = {
  churn_interaction: "Mark as false positive",
  escalation: "Mark as false positive",
  support_ticket: "Dismiss — won't show again",
};

interface SeverityStyle {
  dot: string;
  icon: string;
}

const SEVERITY_STYLES: Record<DigestSeverity, SeverityStyle> = {
  critical: { dot: "bg-red-500", icon: "text-red-400" },
  high: { dot: "bg-amber-500", icon: "text-amber-400" },
  elevated: { dot: "bg-yellow-500", icon: "text-yellow-400" },
};

const TYPE_ICONS: Record<DigestSignalType, LucideIcon> = {
  churn_interaction: Flame,
  escalation: AlertTriangle,
  support_ticket: LifeBuoy,
};

function formatRelativeTime(dateStr: string): string {
  const then = new Date(dateStr).getTime();
  if (Number.isNaN(then)) return "";
  const diffMs = Date.now() - then;
  if (diffMs < 0) return "just now";
  const diffSec = Math.floor(diffMs / 1000);

  if (diffSec < 60) return "just now";
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr}h ago`;
  const diffDay = Math.floor(diffHr / 24);
  if (diffDay < 7) return `${diffDay}d ago`;
  const diffWk = Math.floor(diffDay / 7);
  if (diffWk < 5) return `${diffWk}w ago`;
  const diffMo = Math.floor(diffDay / 30);
  return `${diffMo}mo ago`;
}

export function AccountSignalGroup({ account, onAck, onDismiss }: Props) {
  const navigate = useNavigate();
  const worst = SEVERITY_STYLES[account.worstSeverity] ?? SEVERITY_STYLES.elevated;

  const openSignal = (signal: DigestSignal) => {
    if (signal.type === "support_ticket" && signal.link) {
      window.open(signal.link, "_blank", "noopener,noreferrer");
      return;
    }
    if (signal.type === "churn_interaction") {
      navigate(`/accounts/${signal.companyId}/sentiment`);
      return;
    }
    // escalation (and any ticket without a link) -> overview
    navigate(`/accounts/${signal.companyId}/overview`);
  };

  return (
    <div>
      {/* Account group header — a compact, clickable section label */}
      <button
        type="button"
        onClick={() => navigate(`/accounts/${account.companyId}/overview`)}
        className="group/acct flex w-full items-center gap-2.5 bg-white/[0.015] px-4 py-2 text-left transition-colors hover:bg-muted/20"
      >
        <span
          className={cn("h-2 w-2 shrink-0 rounded-full", worst.dot)}
          aria-hidden="true"
        />
        <h3 className="flex-1 truncate font-display text-xs font-semibold uppercase tracking-wider text-foreground/80 group-hover/acct:text-foreground">
          {account.companyName}
        </h3>
        <span className="shrink-0 text-[11px] font-medium tabular-nums text-muted-foreground">
          {account.signals.length}
        </span>
        <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground/40 transition-all group-hover/acct:translate-x-0.5 group-hover/acct:text-muted-foreground" />
      </button>

      {/* Signals — indented under the company name, one tight row each */}
      {account.signals.map((signal) => {
        const sev = SEVERITY_STYLES[signal.severity] ?? SEVERITY_STYLES.elevated;
        const Icon = TYPE_ICONS[signal.type] ?? AlertTriangle;
        const hasTicketLink = signal.type === "support_ticket" && !!signal.link;

        return (
          <div
            key={`${signal.type}:${signal.id}`}
            className="group/sig flex items-start gap-2.5 py-2 pl-9 pr-4 transition-colors hover:bg-muted/20"
          >
            {/* Type icon — bare, tinted by severity */}
            <Icon
              className={cn("mt-0.5 h-4 w-4 shrink-0", sev.icon)}
              aria-hidden="true"
            />

            {/* Body (clickable) */}
            <button
              type="button"
              onClick={() => openSignal(signal)}
              className="min-w-0 flex-1 text-left"
            >
              <div className="flex items-center gap-1.5">
                <span className="truncate text-sm font-medium text-foreground/90 group-hover/sig:text-foreground">
                  {signal.title}
                </span>
                {hasTicketLink && (
                  <ExternalLink className="h-3 w-3 shrink-0 text-muted-foreground" />
                )}
              </div>
              {signal.evidence && (
                <p className="mt-0.5 truncate text-xs italic text-muted-foreground">
                  &ldquo;{signal.evidence}&rdquo;
                </p>
              )}
            </button>

            {/* Right rail: relative time, swapped for actions on hover/focus */}
            <div className="relative ml-1 flex w-16 shrink-0 justify-end pt-0.5">
              <span className="text-[11px] text-muted-foreground/70 transition-opacity group-hover/sig:opacity-0">
                {formatRelativeTime(signal.occurredAt)}
              </span>
              <div className="absolute right-0 top-0 flex items-center gap-1 opacity-0 transition-opacity duration-150 group-hover/sig:opacity-100 focus-within:opacity-100">
                <button
                  type="button"
                  aria-label="Not applicable"
                  title={DISMISS_LABELS[signal.type]}
                  onClick={() => onDismiss(signal.type, signal.id)}
                  className="flex h-6 w-6 items-center justify-center rounded-md text-muted-foreground ring-1 ring-border/40 transition-colors hover:bg-muted/40 hover:text-foreground"
                >
                  <ThumbsDown className="h-3.5 w-3.5" />
                </button>
                <button
                  type="button"
                  aria-label="Acknowledge"
                  title="Acknowledge"
                  onClick={() => onAck(signal.type, signal.id)}
                  className="flex h-6 w-6 items-center justify-center rounded-md text-emerald-400 ring-1 ring-emerald-500/30 transition-colors hover:bg-emerald-500/10"
                >
                  <Check className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          </div>
        );
      })}
    </div>
  );
}
