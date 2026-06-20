import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, ChevronsUpDown, Loader2, Target } from "lucide-react";
import { api } from "@/api/client";
import type { EvidenceStrength, GoalActivityLinkTarget } from "@/api/types";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

interface GoalLinkControlProps {
  companyId: string;
  target: GoalActivityLinkTarget | null;
  disabled?: boolean;
}

type AttributionDraft = {
  rationale: string;
  evidenceStrength: EvidenceStrength;
};

const evidenceStrengthOptions: { value: EvidenceStrength; label: string }[] = [
  { value: "low", label: "Low" },
  { value: "medium", label: "Medium" },
  { value: "high", label: "High" },
];

function getTargetLabel(target: GoalActivityLinkTarget | null): string {
  switch (target?.sourceType) {
    case "gmail_email":
      return "Link this thread to goals";
    case "calendar_event":
      return "Link this meeting to goals";
    case "gong_call":
      return "Link this call to goals";
    case "zendesk_ticket":
      return "Link this ticket to goals";
    case "activity_log":
      return "Link this activity to goals";
    default:
      return "Link to goals";
  }
}

export function GoalLinkControl({
  companyId,
  target,
  disabled = false,
}: GoalLinkControlProps) {
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [draftGoalIds, setDraftGoalIds] = useState<string[] | null>(null);
  const [attributionDrafts, setAttributionDrafts] = useState<
    Record<string, AttributionDraft>
  >({});

  const linkQueryKey = [
    "goalActivityLinks",
    companyId,
    target?.sourceType,
    target?.sourceRecordId ?? "",
    target?.conversationKey ?? "",
  ] as const;

  const { data: goals = [], isLoading: isLoadingGoals } = useQuery({
    queryKey: ["companyGoals", companyId],
    queryFn: () => api.listCompanyGoals(companyId),
    enabled: open && !!target,
  });

  const { data: linkedGoalsResponse, isLoading: isLoadingLinks } = useQuery({
    queryKey: linkQueryKey,
    queryFn: () => api.getGoalActivityLinks(companyId, target!),
    enabled: open && !!target,
  });

  const linkedGoalIds = useMemo(
    () => linkedGoalsResponse?.goals.map((goal) => goal.id) ?? [],
    [linkedGoalsResponse],
  );
  const selectedGoalIds = draftGoalIds ?? linkedGoalIds;

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen);
    if (!nextOpen) {
      setDraftGoalIds(null);
      setAttributionDrafts({});
    }
  };

  const saveMutation = useMutation({
    mutationFn: (goalIds: string[]) => {
      if (!target) {
        throw new Error("Missing goal activity target");
      }
      const hasAttributionDetails = goalIds.some((goalId) => {
        const draft = attributionDrafts[goalId];
        return (
          !!draft &&
          (draft.rationale.trim() !== "" || draft.evidenceStrength !== "medium")
        );
      });
      if (hasAttributionDetails) {
        return api.replaceGoalActivityLinks(companyId, {
          ...target,
          goalAttributions: goalIds.map((goalId) => {
            const draft = attributionDrafts[goalId] ?? {
              rationale: "",
              evidenceStrength: "medium" as EvidenceStrength,
            };
            return {
              goalId,
              rationale: draft.rationale.trim() || undefined,
              evidenceStrength: draft.evidenceStrength,
            };
          }),
        });
      }
      return api.replaceGoalActivityLinks(companyId, {
        ...target,
        goalIds,
      });
    },
    onSuccess: (response) => {
      queryClient.setQueryData(linkQueryKey, response);
      setDraftGoalIds(null);
      setAttributionDrafts({});
      queryClient.invalidateQueries({ queryKey: ["companyGoals", companyId] });
      queryClient.invalidateQueries({
        queryKey: ["goalActivityLinks", companyId],
      });
      setOpen(false);
    },
  });

  const selectedCount = selectedGoalIds.length;
  const buttonLabel = useMemo(() => {
    if (isLoadingLinks && open) return "Loading goals...";
    if (selectedCount === 0) return "Goals";
    if (selectedCount === 1) return "1 Goal";
    return `${selectedCount} Goals`;
  }, [isLoadingLinks, open, selectedCount]);

  const toggleGoal = (goalId: string) => {
    setDraftGoalIds((currentDraft) => {
      const current = currentDraft ?? selectedGoalIds;
      if (current.includes(goalId)) {
        return current.filter((id) => id !== goalId);
      }
      return [...current, goalId];
    });
  };

  const clearGoals = () => {
    setDraftGoalIds([]);
    setAttributionDrafts({});
  };

  const selectedGoals = useMemo(
    () => goals.filter((goal) => selectedGoalIds.includes(goal.id)),
    [goals, selectedGoalIds],
  );

  const getAttributionDraft = (goalId: string): AttributionDraft => {
    const existing = linkedGoalsResponse?.goals.find(
      (goal) => goal.id === goalId,
    );
    return (
      attributionDrafts[goalId] ?? {
        rationale: existing?.rationale ?? "",
        evidenceStrength: existing?.evidenceStrength ?? "medium",
      }
    );
  };

  const updateAttributionDraft = (
    goalId: string,
    patch: Partial<AttributionDraft>,
  ) => {
    setAttributionDrafts((current) => {
      const existing = linkedGoalsResponse?.goals.find(
        (goal) => goal.id === goalId,
      );
      const previous = current[goalId] ?? {
        rationale: existing?.rationale ?? "",
        evidenceStrength: existing?.evidenceStrength ?? "medium",
      };
      return {
        ...current,
        [goalId]: {
          ...previous,
          ...patch,
        },
      };
    });
  };

  const isBusy = isLoadingGoals || isLoadingLinks || saveMutation.isPending;

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          disabled={disabled || !target || saveMutation.isPending}
          className="gap-2"
        >
          {saveMutation.isPending ? (
            <Loader2 className="h-4 w-4 animate-spin" />
          ) : (
            <Target className="h-4 w-4" />
          )}
          <span>{buttonLabel}</span>
          <ChevronsUpDown className="h-3.5 w-3.5 opacity-60" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-80 p-3" align="end">
        <div className="space-y-3">
          <div className="space-y-1">
            <p className="text-sm font-medium">Goals</p>
            <p className="text-xs text-muted-foreground">
              {getTargetLabel(target)}
            </p>
          </div>

          <Command>
            <CommandInput placeholder="Search goals..." />
            <CommandList>
              <CommandEmpty>No goals found.</CommandEmpty>
              <CommandGroup>
                {goals.map((goal) => (
                  <CommandItem
                    key={goal.id}
                    value={goal.title}
                    onSelect={() => toggleGoal(goal.id)}
                  >
                    <Check
                      className={cn(
                        "mr-2 h-4 w-4",
                        selectedGoalIds.includes(goal.id)
                          ? "opacity-100"
                          : "opacity-0",
                      )}
                    />
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <span className="truncate">{goal.title}</span>
                      </TooltipTrigger>
                      <TooltipContent className="max-w-md">
                        {goal.title}
                      </TooltipContent>
                    </Tooltip>
                  </CommandItem>
                ))}
              </CommandGroup>
            </CommandList>
          </Command>

          {selectedGoals.length > 0 && (
            <div className="max-h-64 space-y-3 overflow-y-auto border-t border-border/50 pt-3">
              {selectedGoals.map((goal) => {
                const draft = getAttributionDraft(goal.id);
                return (
                  <div
                    key={goal.id}
                    className="space-y-2 rounded-md bg-muted/30 p-2"
                  >
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <p className="text-xs font-medium truncate">{goal.title}</p>
                      </TooltipTrigger>
                      <TooltipContent className="max-w-md">
                        {goal.title}
                      </TooltipContent>
                    </Tooltip>
                    <div className="space-y-1.5">
                      <Label htmlFor={`goal-attribution-rationale-${goal.id}`}>
                        Rationale for {goal.title}
                      </Label>
                      <Textarea
                        id={`goal-attribution-rationale-${goal.id}`}
                        value={draft.rationale}
                        onChange={(event) =>
                          updateAttributionDraft(goal.id, {
                            rationale: event.target.value,
                          })
                        }
                        rows={2}
                        placeholder="Why this activity relates to the goal"
                      />
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor={`goal-attribution-strength-${goal.id}`}>
                        Evidence strength for {goal.title}
                      </Label>
                      <Select
                        value={draft.evidenceStrength}
                        onValueChange={(value) =>
                          updateAttributionDraft(goal.id, {
                            evidenceStrength: value as EvidenceStrength,
                          })
                        }
                      >
                        <SelectTrigger
                          id={`goal-attribution-strength-${goal.id}`}
                          aria-label={`Evidence strength for ${goal.title}`}
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {evidenceStrengthOptions.map((option) => (
                            <SelectItem key={option.value} value={option.value}>
                              {option.label}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                  </div>
                );
              })}
            </div>
          )}

          <div className="flex items-center justify-between gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={isBusy || selectedGoalIds.length === 0}
              onClick={clearGoals}
            >
              Clear
            </Button>
            <Button
              type="button"
              size="sm"
              disabled={isBusy}
              onClick={() => saveMutation.mutate(selectedGoalIds)}
            >
              {isBusy ? (
                <>
                  <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                  Saving
                </>
              ) : (
                "Save"
              )}
            </Button>
          </div>

          {saveMutation.isError && (
            <p className="text-xs text-destructive">
              {saveMutation.error instanceof Error
                ? saveMutation.error.message
                : "Failed to update goal links"}
            </p>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}
