import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { Label } from "@/components/ui/label";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { cn } from "@/lib/utils";
import type { Goal } from "@/api/types";
import { Check, ChevronsUpDown, X } from "lucide-react";

interface GoalMultiSelectProps {
  goals: Goal[];
  selectedGoalIds: string[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onToggleGoal: (goalId: string) => void;
  onClearGoals: () => void;
  helperText?: string;
  disabled?: boolean;
}

export function GoalMultiSelect({
  goals,
  selectedGoalIds,
  open,
  onOpenChange,
  onToggleGoal,
  onClearGoals,
  helperText,
  disabled = false,
}: GoalMultiSelectProps) {
  const selectedGoals = selectedGoalIds
    .map((goalId) => goals.find((goal) => goal.id === goalId))
    .filter((goal): goal is Goal => goal != null);

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between gap-2">
        <Label>Goals</Label>
        {selectedGoalIds.length > 0 && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-7 px-2 text-xs"
            onClick={onClearGoals}
            aria-label="Clear goals"
          >
            Clear goals
          </Button>
        )}
      </div>

      <Popover open={open} onOpenChange={onOpenChange}>
        <PopoverTrigger asChild>
          <Button
            type="button"
            variant="outline"
            role="combobox"
            aria-label="Goals"
            aria-expanded={open}
            disabled={disabled}
            className="w-full justify-between h-auto min-h-10"
          >
            <div className="flex flex-wrap gap-1 py-1">
              {selectedGoals.length === 0 ? (
                <span className="text-muted-foreground">Link goals...</span>
              ) : (
                selectedGoals.map((goal) => (
                  <Badge
                    key={goal.id}
                    variant="secondary"
                    className="mr-1"
                    onClick={(event) => {
                      event.stopPropagation();
                      onToggleGoal(goal.id);
                    }}
                  >
                    {goal.title}
                    <X className="h-3 w-3 ml-1 hover:text-destructive" />
                  </Badge>
                ))
              )}
            </div>
            <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-full p-0" align="start">
          <Command>
            <CommandInput placeholder="Search goals..." />
            <CommandList>
              <CommandEmpty>No goals found.</CommandEmpty>
              <CommandGroup>
                {goals.map((goal) => (
                  <CommandItem
                    key={goal.id}
                    value={goal.title}
                    onSelect={() => onToggleGoal(goal.id)}
                  >
                    <Check
                      className={cn(
                        "mr-2 h-4 w-4",
                        selectedGoalIds.includes(goal.id) ? "opacity-100" : "opacity-0"
                      )}
                    />
                    {goal.title}
                  </CommandItem>
                ))}
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>

      {helperText && (
        <p className="text-xs text-muted-foreground">{helperText}</p>
      )}
    </div>
  );
}
