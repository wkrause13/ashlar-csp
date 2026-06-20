import { useState, useMemo } from "react";
import { cn } from "@/lib/utils";
import {
  Zap,
  AlertTriangle,
  Target,
  Flame,
  Radio,
  ChevronDown,
} from "lucide-react";

/* ── Types ────────────────────────────────────────────────── */

export type SignalKind = "mql" | "needs-activity" | "signal";

export interface SignalRow {
  id: string;
  day: string | null;
  title: string;
  context: string;
  fitLabel: string;
  intentLabel: string;
  kind: SignalKind;
}

interface IntelligenceFeedProps {
  signals: SignalRow[];
  /** Restrict to specific signal kinds. Omit to show all. */
  kinds?: SignalKind[];
  title: string;
  subtitle?: string;
  icon?: React.ReactNode;
  maxItems?: number;
  emptyMessage?: string;
  isLoading?: boolean;
}

/* ── Helpers ──────────────────────────────────────────────── */

function relativeTime(day: string | null): string {
  if (!day) return "—";
  const date = new Date(day);
  if (isNaN(date.getTime())) return "—";
  const diffMs = Date.now() - date.getTime();
  const days = Math.floor(diffMs / 86_400_000);
  if (days < 0) return "upcoming";
  if (days === 0) return "today";
  if (days === 1) return "1d ago";
  if (days < 7) return `${days}d ago`;
  if (days < 30) return `${Math.floor(days / 7)}w ago`;
  if (days < 365) return `${Math.floor(days / 30)}mo ago`;
  return `${Math.floor(days / 365)}y ago`;
}

const SIGNAL_STYLES = {
  mql: {
    dot: "bg-rose-500 shadow-[0_0_6px_rgba(244,63,94,0.4)]",
    badge:
      "border-rose-500/25 bg-rose-500/8 text-rose-600 dark:text-rose-400",
    label: "MQL",
    Icon: Target,
  },
  "needs-activity": {
    dot: "bg-amber-500 shadow-[0_0_6px_rgba(245,158,11,0.4)]",
    badge:
      "border-amber-500/25 bg-amber-500/8 text-amber-600 dark:text-amber-400",
    label: "Needs Activity",
    Icon: AlertTriangle,
  },
  signal: {
    dot: "bg-sky-500 shadow-[0_0_6px_rgba(14,165,233,0.35)]",
    badge:
      "border-sky-500/25 bg-sky-500/8 text-sky-600 dark:text-sky-400",
    label: "Signal",
    Icon: Radio,
  },
} as const;

/* ── Component ────────────────────────────────────────────── */

export function IntelligenceFeed({
  signals,
  kinds,
  title,
  subtitle,
  icon,
  maxItems = 10,
  emptyMessage,
  isLoading,
}: IntelligenceFeedProps) {
  const [expandedId, setExpandedId] = useState<string | null>(null);

  const rows = useMemo(() => {
    if (!kinds) return signals;
    const allowed = new Set(kinds);
    return signals.filter((s) => allowed.has(s.kind));
  }, [signals, kinds]);

  /* ── Loading skeleton ─────────────────────────────────── */
  if (isLoading) {
    return (
      <div className="rounded-lg border bg-card">
        <div className="flex items-center gap-2 border-b px-5 py-3.5">
          <div className="h-3.5 w-28 animate-pulse rounded bg-muted" />
        </div>
        <div className="p-5 space-y-4">
          {[1, 2, 3, 4].map((i) => (
            <div key={i} className="flex gap-3">
              <div className="h-3 w-3 shrink-0 animate-pulse rounded-full bg-muted" />
              <div className="flex-1 space-y-1.5">
                <div className="h-3.5 w-3/4 animate-pulse rounded bg-muted" />
                <div className="h-2.5 w-1/3 animate-pulse rounded bg-muted" />
              </div>
            </div>
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className="rounded-lg border bg-card">
      {/* ── Header ──────────────────────────────────────── */}
      <div className="flex items-center justify-between border-b px-5 py-3.5">
        <div className="flex items-center gap-2">
          {icon ?? <Zap className="h-4 w-4 text-muted-foreground" />}
          <h3 className="text-[13px] font-semibold uppercase tracking-widest text-muted-foreground">
            {title}
          </h3>
          {rows.length > 0 && (
            <span className="inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-foreground/8 px-1.5 text-[10px] font-semibold tabular-nums text-muted-foreground">
              {rows.length}
            </span>
          )}
        </div>
        {subtitle && (
          <span className="text-[11px] text-muted-foreground">{subtitle}</span>
        )}
      </div>

      {/* ── Feed body ───────────────────────────────────── */}
      <div className="px-5 py-4">
        {rows.length > 0 ? (
          <div className="relative pl-5">
            {/* Timeline spine */}
            <div
              aria-hidden
              className="absolute left-[4.5px] top-1 bottom-1 w-px bg-border"
            />

            <ul className="space-y-0">
              {rows.slice(0, maxItems).map((row) => {
                const style = SIGNAL_STYLES[row.kind];
                const Icon = style.Icon;
                const isExpanded = expandedId === row.id;
                const hasMore = row.context.length > row.title.length + 10;

                return (
                  <li key={row.id} className="relative">
                    {/* Timeline dot */}
                    <div
                      aria-hidden
                      className={cn(
                        "absolute -left-5 top-[14px] h-[9px] w-[9px] rounded-full ring-2 ring-card",
                        style.dot,
                      )}
                    />

                    <button
                      type="button"
                      onClick={() =>
                        hasMore
                          ? setExpandedId(isExpanded ? null : row.id)
                          : undefined
                      }
                      className={cn(
                        "group w-full rounded-md px-3 py-2.5 text-left transition-colors",
                        hasMore && "cursor-pointer hover:bg-muted/50",
                        !hasMore && "cursor-default",
                        isExpanded && "bg-muted/40",
                      )}
                    >
                      <div className="flex items-start justify-between gap-3">
                        <div className="min-w-0 flex-1">
                          {/* Title */}
                          <p className="text-[13px] font-medium leading-snug text-foreground">
                            {row.title}
                          </p>

                          {/* Badges */}
                          <div className="mt-1.5 flex flex-wrap items-center gap-1">
                            <span
                              className={cn(
                                "inline-flex items-center gap-1 rounded-md border px-1.5 py-px text-[10px] font-semibold leading-none",
                                style.badge,
                              )}
                            >
                              <Icon className="h-2.5 w-2.5" />
                              {style.label}
                            </span>
                            {row.fitLabel && (
                              <span className="inline-flex items-center gap-0.5 rounded-md border border-emerald-500/25 bg-emerald-500/8 px-1.5 py-px text-[10px] font-semibold leading-none text-emerald-600 dark:text-emerald-400">
                                <Flame className="h-2.5 w-2.5" />
                                {row.fitLabel}
                              </span>
                            )}
                            {row.intentLabel && (
                              <span className="inline-flex items-center rounded-md border border-violet-500/25 bg-violet-500/8 px-1.5 py-px text-[10px] font-semibold leading-none text-violet-600 dark:text-violet-400">
                                {row.intentLabel}
                              </span>
                            )}
                          </div>

                          {/* Expanded context */}
                          {isExpanded && hasMore && (
                            <p className="mt-2.5 text-[12px] leading-relaxed text-muted-foreground whitespace-pre-wrap">
                              {row.context}
                            </p>
                          )}
                        </div>

                        {/* Time + expand hint */}
                        <div className="flex shrink-0 flex-col items-end gap-1 pt-0.5">
                          <span
                            className="text-[10px] font-medium tabular-nums text-muted-foreground"
                            title={
                              row.day
                                ? new Date(row.day).toLocaleDateString(
                                    undefined,
                                    {
                                      year: "numeric",
                                      month: "short",
                                      day: "numeric",
                                    },
                                  )
                                : undefined
                            }
                          >
                            {relativeTime(row.day)}
                          </span>
                          {hasMore && (
                            <ChevronDown
                              className={cn(
                                "h-3 w-3 text-muted-foreground/40 transition-transform duration-150",
                                isExpanded && "rotate-180",
                                !isExpanded &&
                                  "opacity-0 group-hover:opacity-100",
                              )}
                            />
                          )}
                        </div>
                      </div>
                    </button>
                  </li>
                );
              })}
            </ul>
          </div>
        ) : (
          /* ── Empty state ────────────────────────────── */
          <div className="flex flex-col items-center justify-center py-10 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-full bg-muted/50">
              <Radio className="h-5 w-5 text-muted-foreground/40" />
            </div>
            <p className="mt-3 text-sm font-medium text-muted-foreground/70">
              {emptyMessage ?? "No signals yet"}
            </p>
            <p className="mt-0.5 text-[11px] text-muted-foreground/50">
              Signals appear here as upstream data syncs complete.
            </p>
          </div>
        )}
      </div>
    </div>
  );
}
