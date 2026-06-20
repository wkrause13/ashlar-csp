import { useState, useMemo, type FormEvent, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowRight, Check, Loader2, Sparkles } from "lucide-react";
import { api } from "@/api/client";
import type { Goal, GoalStatus } from "@/api/types";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";

type StatusTone = "healthy" | "warning" | "critical" | "neutral";

interface CreateGoalModalProps {
  companyId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onGoalCreated?: (goal: Goal) => void;
  /**
   * When provided, the modal operates in edit mode: fields are pre-populated
   * from this goal and submitting calls `api.updateGoal` instead of
   * `api.createGoal`. The parent is expected to remount the modal (e.g. via
   * `key={goal.id}`) when switching between goals so state initializers re-run.
   */
  goal?: Goal;
  onGoalUpdated?: (goal: Goal) => void;
}

const goalStatusOptions: {
  value: GoalStatus;
  label: string;
  tone: StatusTone;
}[] = [
  { value: "on_track", label: "On track", tone: "healthy" },
  { value: "at_risk", label: "At risk", tone: "warning" },
  { value: "off_track", label: "Off track", tone: "critical" },
  { value: "complete", label: "Complete", tone: "neutral" },
];

const priorityOptions = [
  { value: "low", label: "Low", bars: 1 },
  { value: "medium", label: "Medium", bars: 2 },
  { value: "high", label: "High", bars: 3 },
] as const;

const defaultOwnerValue = "__current_user__";

export function CreateGoalModal({
  companyId,
  open,
  onOpenChange,
  onGoalCreated,
  goal,
  onGoalUpdated,
}: CreateGoalModalProps) {
  const isEditMode = goal !== undefined;
  const [title, setTitle] = useState(goal?.title ?? "");
  const [goalStatement, setGoalStatement] = useState(goal?.goalStatement ?? "");
  const [whyThisMatters, setWhyThisMatters] = useState(
    goal?.whyThisMatters ?? "",
  );
  const [evidenceSummary, setEvidenceSummary] = useState(
    goal?.evidenceSummary ?? "",
  );
  const [successIndicators, setSuccessIndicators] = useState(
    goal?.successIndicators?.join("\n") ?? "",
  );
  const [priority, setPriority] = useState<"low" | "medium" | "high">(
    goal?.priority ?? "medium",
  );
  const [status, setStatus] = useState<GoalStatus>(goal?.status ?? "on_track");
  const [ownerUserId, setOwnerUserId] = useState(
    goal?.ownerUserId ?? defaultOwnerValue,
  );
  const [startDate, setStartDate] = useState(goal?.startDate ?? "");
  const [targetDate, setTargetDate] = useState(goal?.targetDate ?? "");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const { data: usersData } = useQuery({
    queryKey: ["active-users-for-goal"],
    queryFn: () => api.getActiveUsers(),
    enabled: open,
  });

  const users = usersData || [];

  const indicatorChips = useMemo(
    () =>
      successIndicators
        .split("\n")
        .map((indicator) => indicator.trim())
        .filter(Boolean),
    [successIndicators],
  );

  const resetState = () => {
    setTitle("");
    setGoalStatement("");
    setWhyThisMatters("");
    setEvidenceSummary("");
    setSuccessIndicators("");
    setPriority("medium");
    setStatus("on_track");
    setOwnerUserId(defaultOwnerValue);
    setStartDate("");
    setTargetDate("");
    setError(null);
  };

  const handleClose = () => {
    resetState();
    onOpenChange(false);
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();

    if (!title.trim()) {
      setError("Title is required");
      return;
    }

    setIsSubmitting(true);
    setError(null);

    try {
      if (isEditMode && goal) {
        const updated = await api.updateGoal(goal.id, {
          title: title.trim(),
          goalStatement: goalStatement.trim() || null,
          whyThisMatters: whyThisMatters.trim() || null,
          evidenceSummary: evidenceSummary.trim() || null,
          successIndicators: indicatorChips,
          priority,
          status,
          ownerUserId:
            ownerUserId === defaultOwnerValue ? undefined : ownerUserId,
          startDate: startDate || null,
          targetDate: targetDate || null,
        });
        onGoalUpdated?.(updated);
      } else {
        const created = await api.createGoal(companyId, {
          title: title.trim(),
          goalStatement: goalStatement.trim() || undefined,
          whyThisMatters: whyThisMatters.trim() || undefined,
          evidenceSummary: evidenceSummary.trim() || undefined,
          successIndicators: indicatorChips,
          priority,
          status,
          ownerUserId:
            ownerUserId === defaultOwnerValue ? undefined : ownerUserId,
          startDate: startDate || undefined,
          targetDate: targetDate || undefined,
        });
        onGoalCreated?.(created);
      }
      handleClose();
    } catch (err) {
      console.error(
        isEditMode ? "Failed to update goal:" : "Failed to create goal:",
        err,
      );
      setError(
        err instanceof Error
          ? err.message
          : isEditMode
            ? "Failed to update goal"
            : "Failed to create goal",
      );
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={handleClose}>
      <DialogContent
        className={cn(
          "max-w-3xl gap-0 overflow-hidden p-0",
          "max-h-[92vh] border-border/70",
          "shadow-[0_30px_80px_-20px_rgba(10,8,20,0.6)]",
        )}
      >
        <form
          onSubmit={handleSubmit}
          className="flex max-h-[92vh] flex-col"
        >
          <DialogTitle className="sr-only">
            {isEditMode ? "Edit Goal" : "Create Goal"}
          </DialogTitle>
          <DialogDescription className="sr-only">
            {isEditMode
              ? "Update this account goal's title, rationale, supporting evidence, and success indicators."
              : "Compose a new account goal with a title, structured rationale, supporting evidence, and success indicators."}
          </DialogDescription>
          <header
            className={cn(
              "relative overflow-hidden px-8 pb-7 pt-8",
              "bg-gradient-to-br from-primary/10 via-transparent to-transparent",
            )}
          >
            <div
              aria-hidden
              className="pointer-events-none absolute inset-x-0 top-0 h-px bg-gradient-to-r from-transparent via-primary/60 to-transparent"
            />
            <div
              aria-hidden
              className="pointer-events-none absolute -right-24 -top-24 h-64 w-64 rounded-full bg-primary/10 blur-3xl"
            />

            <div className="relative flex items-center gap-2 text-[10px] font-medium uppercase tracking-[0.3em] text-muted-foreground">
              <span className="flex h-1.5 w-1.5 rounded-full bg-primary" />
              <span className="font-mono">
                {isEditMode ? "Edit goal" : "New goal · draft"}
              </span>
            </div>

            <div className="relative mt-3">
              <Label htmlFor="goal-title" className="sr-only">
                Title *
              </Label>
              <input
                id="goal-title"
                required
                autoFocus
                placeholder="What outcome matters here?"
                value={title}
                onChange={(event) => setTitle(event.target.value)}
                className={cn(
                  "font-display w-full bg-transparent text-3xl font-medium leading-tight tracking-tight text-foreground",
                  "placeholder:text-muted-foreground/40 placeholder:italic",
                  "outline-none focus-visible:outline-none",
                  "sm:text-[2.25rem]",
                )}
              />
              <div
                aria-hidden
                className={cn(
                  "mt-2 h-px w-full origin-left bg-border transition-all duration-500",
                  title ? "scale-x-100 bg-primary/70" : "scale-x-100",
                )}
              />
            </div>

            <div className="relative mt-5">
              <StatusRadioGroup value={status} onChange={setStatus} />
            </div>
          </header>

          <div className="flex-1 overflow-y-auto">
            <div className="grid grid-cols-1 gap-0 md:grid-cols-[260px_1fr]">
              <aside
                className={cn(
                  "border-border/70 bg-muted/20 px-8 py-7",
                  "md:border-r md:border-t-0",
                  "border-t",
                )}
              >
                <MetaBlock label="Priority">
                  <SignalStrengthControl
                    value={priority}
                    onChange={setPriority}
                  />
                </MetaBlock>

                <MetaBlock label="Owner" className="mt-6">
                  <Select value={ownerUserId} onValueChange={setOwnerUserId}>
                    <SelectTrigger id="goal-owner" className="bg-background">
                      <SelectValue placeholder="Current user" />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value={defaultOwnerValue}>
                        Current user
                      </SelectItem>
                      {users.map((user) => (
                        <SelectItem key={user.id} value={user.id}>
                          {user.name}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </MetaBlock>

                <MetaBlock label="Timeline" className="mt-6">
                  <div className="relative space-y-2">
                    <div>
                      <Label
                        htmlFor="goal-start-date"
                        className="mb-1 block text-[10px] font-medium uppercase tracking-wider text-muted-foreground/70"
                      >
                        Start
                      </Label>
                      <Input
                        id="goal-start-date"
                        type="date"
                        value={startDate}
                        onChange={(event) => setStartDate(event.target.value)}
                        className="h-9 bg-background text-xs"
                      />
                    </div>
                    <div
                      aria-hidden
                      className="pointer-events-none absolute left-3 top-[3.1rem] h-2 w-px bg-border"
                    />
                    <div>
                      <Label
                        htmlFor="goal-target-date"
                        className="mb-1 block text-[10px] font-medium uppercase tracking-wider text-muted-foreground/70"
                      >
                        Target
                      </Label>
                      <Input
                        id="goal-target-date"
                        type="date"
                        value={targetDate}
                        onChange={(event) => setTargetDate(event.target.value)}
                        className="h-9 bg-background text-xs"
                      />
                    </div>
                  </div>
                </MetaBlock>

                <div
                  className={cn(
                    "mt-8 rounded-lg border border-dashed border-border/70",
                    "bg-background/30 p-3 text-[11px] text-muted-foreground",
                  )}
                >
                  <div className="mb-1 flex items-center gap-1.5 font-mono text-[10px] uppercase tracking-wider text-muted-foreground/70">
                    <Sparkles className="h-3 w-3" />
                    Tip
                  </div>
                  {isEditMode
                    ? "Refine the goal in place. Changes save as a new revision — the four prompts below sharpen the why and the evidence."
                    : "Write the goal like a headline. Keep it outcome-oriented — the next four prompts flesh out the why and the evidence."}
                </div>
              </aside>

              <section className="px-8 py-7">
                <div className="mb-5 flex items-baseline justify-between">
                  <h3 className="font-display text-sm font-semibold tracking-tight text-foreground">
                    The thinking
                  </h3>
                  <span className="font-mono text-[10px] uppercase tracking-[0.2em] text-muted-foreground/70">
                    04 prompts
                  </span>
                </div>

                <div className="space-y-6">
                  <NumberedPrompt
                    num="01"
                    label="Goal statement"
                    htmlFor="goal-statement"
                    hint="Outcome the customer should achieve."
                  >
                    <Textarea
                      id="goal-statement"
                      placeholder="Enable production use of the new platform."
                      value={goalStatement}
                      onChange={(event) =>
                        setGoalStatement(event.target.value)
                      }
                      rows={2}
                      className="resize-none bg-background/60"
                    />
                  </NumberedPrompt>

                  <NumberedPrompt
                    num="02"
                    label="Why this matters"
                    htmlFor="goal-why-this-matters"
                    hint="Business or customer-success rationale."
                  >
                    <Textarea
                      id="goal-why-this-matters"
                      placeholder="Production adoption proves retained value ahead of renewal."
                      value={whyThisMatters}
                      onChange={(event) =>
                        setWhyThisMatters(event.target.value)
                      }
                      rows={2}
                      className="resize-none bg-background/60"
                    />
                  </NumberedPrompt>

                  <NumberedPrompt
                    num="03"
                    label="Evidence summary"
                    htmlFor="goal-evidence-summary"
                    hint="Calls, docs, or activity that backs this up."
                  >
                    <Textarea
                      id="goal-evidence-summary"
                      placeholder="Architecture doc and recent calls identify production readiness."
                      value={evidenceSummary}
                      onChange={(event) =>
                        setEvidenceSummary(event.target.value)
                      }
                      rows={2}
                      className="resize-none bg-background/60"
                    />
                  </NumberedPrompt>

                  <NumberedPrompt
                    num="04"
                    label="Success indicators"
                    htmlFor="goal-success-indicators"
                    hint="One indicator per line — they render as chips below."
                  >
                    <Textarea
                      id="goal-success-indicators"
                      placeholder={"Production environment identified\nCutover complete"}
                      value={successIndicators}
                      onChange={(event) =>
                        setSuccessIndicators(event.target.value)
                      }
                      rows={3}
                      className="resize-none bg-background/60"
                    />
                    {indicatorChips.length > 0 && (
                      <div className="mt-3 flex flex-wrap gap-1.5">
                        {indicatorChips.map((indicator, idx) => (
                          <span
                            key={`${indicator}-${idx}`}
                            className={cn(
                              "inline-flex animate-in fade-in zoom-in-95 items-center gap-1.5",
                              "rounded-full border border-primary/25 bg-primary/10 px-2.5 py-1",
                              "text-xs text-foreground/90",
                            )}
                            style={{
                              animationDelay: `${Math.min(idx, 6) * 40}ms`,
                              animationDuration: "220ms",
                            }}
                          >
                            <Check className="h-3 w-3 text-primary" />
                            <span className="truncate max-w-[220px]">
                              {indicator}
                            </span>
                          </span>
                        ))}
                      </div>
                    )}
                  </NumberedPrompt>
                </div>
              </section>
            </div>
          </div>

          <footer
            className={cn(
              "flex flex-col-reverse items-stretch gap-3 border-t border-border/70",
              "bg-background/50 px-8 py-4 backdrop-blur",
              "sm:flex-row sm:items-center sm:justify-between",
            )}
          >
            <div className="flex items-center gap-3 text-[11px] text-muted-foreground">
              {error ? (
                <span className="font-medium text-destructive">{error}</span>
              ) : (
                <>
                  <kbd className="rounded border border-border bg-muted px-1.5 py-0.5 font-mono text-[10px] text-muted-foreground">
                    Esc
                  </kbd>
                  <span>
                    to cancel ·{" "}
                    {isEditMode
                      ? "edits save as a new revision"
                      : "only a title is required"}
                  </span>
                </>
              )}
            </div>
            <div className="flex items-center justify-end gap-2">
              <Button
                type="button"
                variant="ghost"
                onClick={handleClose}
                disabled={isSubmitting}
              >
                Cancel
              </Button>
              <Button
                type="submit"
                disabled={isSubmitting}
                className={cn(
                  "group relative",
                  "shadow-[0_0_0_0_hsla(263,70%,58%,0)] transition-shadow duration-300",
                  "hover:shadow-[0_8px_30px_-8px_hsla(263,70%,58%,0.55)]",
                )}
              >
                {isSubmitting ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    {isEditMode ? "Saving…" : "Creating…"}
                  </>
                ) : (
                  <>
                    {isEditMode ? "Save changes" : "Create Goal"}
                    <ArrowRight className="ml-2 h-4 w-4 transition-transform group-hover:translate-x-0.5" />
                  </>
                )}
              </Button>
            </div>
          </footer>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function MetaBlock({
  label,
  children,
  className,
}: {
  label: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <div className={className}>
      <div className="mb-2 font-mono text-[10px] font-medium uppercase tracking-[0.22em] text-muted-foreground/80">
        {label}
      </div>
      {children}
    </div>
  );
}

function NumberedPrompt({
  num,
  label,
  htmlFor,
  hint,
  children,
}: {
  num: string;
  label: string;
  htmlFor: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <div className="group relative grid grid-cols-[3rem_1fr] gap-4">
      <span
        aria-hidden
        className={cn(
          "font-display select-none text-2xl font-medium leading-none",
          "text-muted-foreground/35 transition-colors duration-200",
          "group-focus-within:text-primary/80",
        )}
      >
        {num}
      </span>
      <div>
        <Label
          htmlFor={htmlFor}
          className="block text-[11px] font-semibold uppercase tracking-[0.18em] text-foreground"
        >
          {label}
        </Label>
        {hint && (
          <p className="mt-0.5 text-xs text-muted-foreground/70">{hint}</p>
        )}
        <div className="mt-2">{children}</div>
      </div>
    </div>
  );
}

function StatusRadioGroup({
  value,
  onChange,
}: {
  value: GoalStatus;
  onChange: (next: GoalStatus) => void;
}) {
  return (
    <div
      role="radiogroup"
      aria-label="Status"
      className="flex flex-wrap items-center gap-2"
    >
      {goalStatusOptions.map((option) => {
        const selected = option.value === value;
        const toneRing = {
          healthy:
            "border-[color:hsl(155_70%_45%/0.5)] bg-[color:hsl(155_70%_45%/0.12)] text-[color:hsl(155_70%_45%)]",
          warning:
            "border-[color:hsl(38_95%_55%/0.5)] bg-[color:hsl(38_95%_55%/0.12)] text-[color:hsl(38_95%_55%)]",
          critical:
            "border-[color:hsl(0_85%_60%/0.5)] bg-[color:hsl(0_85%_60%/0.12)] text-[color:hsl(0_85%_60%)]",
          neutral:
            "border-primary/50 bg-primary/12 text-primary",
        }[option.tone];
        const toneDot = {
          healthy: "bg-[color:hsl(155_70%_45%)]",
          warning: "bg-[color:hsl(38_95%_55%)]",
          critical: "bg-[color:hsl(0_85%_60%)]",
          neutral: "bg-primary",
        }[option.tone];
        return (
          <button
            key={option.value}
            type="button"
            role="radio"
            aria-checked={selected}
            onClick={() => onChange(option.value)}
            className={cn(
              "group inline-flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs font-medium transition-all",
              "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
              selected
                ? toneRing
                : "border-border/70 bg-transparent text-muted-foreground hover:border-foreground/30 hover:text-foreground",
            )}
          >
            <span
              className={cn(
                "h-1.5 w-1.5 rounded-full transition-transform",
                selected ? toneDot : "bg-muted-foreground/50",
                selected && "scale-125",
              )}
            />
            {option.label}
          </button>
        );
      })}
    </div>
  );
}

function SignalStrengthControl({
  value,
  onChange,
}: {
  value: "low" | "medium" | "high";
  onChange: (next: "low" | "medium" | "high") => void;
}) {
  return (
    <div
      role="radiogroup"
      aria-label="Priority"
      className={cn(
        "grid grid-cols-3 gap-1 rounded-lg border border-border/70 bg-background/60 p-1",
      )}
    >
      {priorityOptions.map((option) => {
        const active = value === option.value;
        return (
          <button
            key={option.value}
            type="button"
            role="radio"
            aria-label={option.label}
            aria-checked={active}
            onClick={() => onChange(option.value)}
            className={cn(
              "group flex flex-col items-center justify-center gap-1.5 rounded-md px-2 py-2 transition-all",
              "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              active
                ? "bg-primary/15 text-primary shadow-[inset_0_0_0_1px_hsla(263,70%,58%,0.35)]"
                : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
            )}
          >
            <span className="flex items-end gap-[3px]" aria-hidden>
              {[1, 2, 3].map((n) => (
                <span
                  key={n}
                  className={cn(
                    "w-[3px] rounded-full transition-all duration-200",
                    n === 1 && "h-1.5",
                    n === 2 && "h-2.5",
                    n === 3 && "h-3.5",
                    n <= option.bars
                      ? active
                        ? "bg-primary"
                        : "bg-muted-foreground/70 group-hover:bg-foreground"
                      : "bg-muted-foreground/25",
                  )}
                />
              ))}
            </span>
            <span className="text-[10px] font-medium uppercase tracking-[0.15em]">
              {option.label}
            </span>
          </button>
        );
      })}
    </div>
  );
}
