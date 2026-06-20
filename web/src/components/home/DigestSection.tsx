import { useState } from "react";
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  ChevronDown,
  ChevronRight,
  Inbox,
  Loader2,
  RotateCcw,
  Sparkles,
  TriangleAlert,
} from "lucide-react";
import { api } from "@/api/client";
import type { DigestResponse, DigestSignalType } from "@/api/types";
import { useDashboardFilters } from "@/hooks/useDashboardFilters";
import { AccountSignalGroup } from "./AccountSignalGroup";

const INTERVALS = [
  { value: "24h", label: "Last 24h" },
  { value: "48h", label: "Last 48h" },
  { value: "7d", label: "Last 7 days" },
  { value: "14d", label: "Last 14 days" },
];

const THRESHOLDS = [
  { value: 0.8, label: "Critical only" },
  { value: 0.6, label: "High+" },
  { value: 0.3, label: "Elevated+" },
];

export function DigestSection() {
  const { viewId } = useDashboardFilters();
  const [interval, setInterval] = useState("7d");
  const [minScore, setMinScore] = useState(0.6);
  const [showAcked, setShowAcked] = useState(false);
  const queryClient = useQueryClient();

  // The same key (by value) is used by useQuery and the mutation cache ops.
  // TanStack matches cache entries by structural/deep equality, so optimistic
  // updates target the entry currently being displayed.
  const queryKey = ["digest", { interval, minScore, viewId }];

  const { data, isLoading } = useQuery({
    queryKey,
    queryFn: () =>
      api.getDigest({
        interval,
        minChurnScore: minScore,
        viewId: viewId ?? undefined,
      }),
    refetchInterval: 60000,
    placeholderData: keepPreviousData,
  });

  // Optimistic removal: take the signal matching (type, id) out of its account
  // card immediately, dropping any account whose signals become empty. Returns
  // the pre-mutation snapshot so onError can roll back.
  const removeSignalFromCache = async (type: DigestSignalType, id: string) => {
    await queryClient.cancelQueries({ queryKey });
    const previous = queryClient.getQueryData<DigestResponse>(queryKey);
    if (previous) {
      queryClient.setQueryData<DigestResponse>(queryKey, {
        ...previous,
        accounts: previous.accounts
          .map((a) => ({
            ...a,
            signals: a.signals.filter(
              (s) => !(s.type === type && s.id === id),
            ),
          }))
          .filter((a) => a.signals.length > 0),
      });
    }
    return { previous };
  };

  const ackMutation = useMutation({
    mutationFn: ({ type, id }: { type: DigestSignalType; id: string }) =>
      api.ackSignal(type, id),
    onMutate: ({ type, id }) => removeSignalFromCache(type, id),
    onError: (_err, _vars, context) => {
      if (context?.previous) {
        queryClient.setQueryData(queryKey, context.previous);
      }
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: ["digest"] }),
  });

  const unackMutation = useMutation({
    mutationFn: ({ type, id }: { type: DigestSignalType; id: string }) =>
      api.unackSignal(type, id),
    onSettled: () => queryClient.invalidateQueries({ queryKey: ["digest"] }),
  });

  // "Not applicable" applies to every signal type; the backend routes by type
  // (churn false-positive / escalation verdict / ticket dismissal). Share the
  // same optimistic removal + rollback as ack.
  const dismissMutation = useMutation({
    mutationFn: ({ type, id }: { type: DigestSignalType; id: string }) =>
      api.dismissSignal(type, id),
    onMutate: ({ type, id }) => removeSignalFromCache(type, id),
    onError: (_err, _vars, context) => {
      if (context?.previous) {
        queryClient.setQueryData(queryKey, context.previous);
      }
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: ["digest"] }),
  });

  const unackedCount =
    data?.accounts.reduce((n, a) => n + a.signals.length, 0) ?? 0;

  return (
    <section className="space-y-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500/20 to-blue-500/10 ring-1 ring-violet-500/30">
            <Inbox className="h-4 w-4 text-violet-400" />
          </div>
          <div>
            <h2 className="font-display text-lg font-semibold tracking-tight">
              What's new
            </h2>
            <p className="text-xs text-muted-foreground">
              {unackedCount} unacknowledged signal
              {unackedCount !== 1 ? "s" : ""}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <select
            value={minScore}
            onChange={(e) => setMinScore(Number(e.target.value))}
            aria-label="Severity threshold"
            className="rounded-md border border-border/50 bg-background px-2 py-1.5 text-xs"
          >
            {THRESHOLDS.map((t) => (
              <option key={t.value} value={t.value}>
                {t.label}
              </option>
            ))}
          </select>
          <select
            value={interval}
            onChange={(e) => setInterval(e.target.value)}
            aria-label="Time window"
            className="rounded-md border border-border/50 bg-background px-2 py-1.5 text-xs"
          >
            {INTERVALS.map((i) => (
              <option key={i.value} value={i.value}>
                {i.label}
              </option>
            ))}
          </select>
        </div>
      </div>

      {/* Source warnings */}
      {data?.warnings && data.warnings.length > 0 && (
        <div className="flex items-center gap-2 rounded-lg bg-amber-500/10 px-3 py-2 text-xs text-amber-300 ring-1 ring-amber-500/20">
          <TriangleAlert className="h-3.5 w-3.5 shrink-0" />
          {data.warnings.join("; ")}
        </div>
      )}

      {/* Cards */}
      {isLoading && !data ? (
        <div className="flex justify-center py-10">
          <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
        </div>
      ) : unackedCount === 0 ? (
        <div className="glass-card rounded-xl py-10 text-center">
          <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-emerald-500/10 ring-1 ring-emerald-500/20">
            <Sparkles className="h-5 w-5 text-emerald-400" />
          </div>
          <p className="text-sm text-muted-foreground">You're caught up</p>
          <p className="mt-1 text-xs text-muted-foreground/60">
            No unacknowledged signals in this window
          </p>
        </div>
      ) : (
        <div className="glass-card overflow-hidden rounded-xl">
          <div className="max-h-[450px] divide-y divide-border/50 overflow-y-auto overscroll-contain">
            {data?.accounts.map((account) => (
              <AccountSignalGroup
                key={account.companyId}
                account={account}
                onAck={(type, id) => ackMutation.mutate({ type, id })}
                onDismiss={(type, id) => dismissMutation.mutate({ type, id })}
              />
            ))}
          </div>
        </div>
      )}

      {/* Acknowledged history */}
      {data && data.acknowledged.length > 0 && (
        <div>
          <button
            type="button"
            onClick={() => setShowAcked((v) => !v)}
            className="flex items-center gap-1.5 text-xs text-muted-foreground transition-colors hover:text-foreground"
          >
            {showAcked ? (
              <ChevronDown className="h-3.5 w-3.5" />
            ) : (
              <ChevronRight className="h-3.5 w-3.5" />
            )}
            Acknowledged ({data.acknowledged.length})
          </button>
          {showAcked && (
            <div className="mt-2 space-y-1">
              {data.acknowledged.map((s) => (
                <div
                  key={`${s.type}:${s.id}`}
                  className="flex items-center justify-between gap-3 rounded-lg px-3 py-2 text-xs text-muted-foreground hover:bg-white/[0.02]"
                >
                  <span className="min-w-0 truncate">
                    <span className="font-medium text-foreground/70">
                      {s.companyName}
                    </span>{" "}
                    — {s.title}
                  </span>
                  <span className="flex shrink-0 items-center gap-2">
                    {s.disposition === "not_applicable" ? "dismissed" : "acked"}{" "}
                    by {s.ackedBy}
                    {s.ackedAt
                      ? `, ${new Date(s.ackedAt).toLocaleString()}`
                      : ""}
                    <button
                      type="button"
                      onClick={() =>
                        unackMutation.mutate({ type: s.type, id: s.id })
                      }
                      disabled={unackMutation.isPending}
                      aria-label="Undo acknowledge"
                      title="Undo"
                      className="rounded p-1 transition-colors hover:bg-white/5 hover:text-foreground"
                    >
                      <RotateCcw className="h-3 w-3" />
                    </button>
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </section>
  );
}
