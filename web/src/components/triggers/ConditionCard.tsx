import type { TriggerConditionType } from "@/api/types";
import { cn } from "@/lib/utils";
import { Check } from "lucide-react";
import type { LucideIcon } from "lucide-react";

export interface ConditionCardProps {
  type: TriggerConditionType;
  label: string;
  hint: string;
  icon: LucideIcon;
  isSelected: boolean;
  isDisabled?: boolean;
  onClick: () => void;
}

export function ConditionCard({
  label,
  hint,
  icon: Icon,
  isSelected,
  isDisabled,
  onClick,
}: ConditionCardProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={isDisabled}
      className={cn(
        "relative p-4 rounded-xl text-left transition-all duration-200",
        "border-2 w-full",
        "hover:shadow-md focus:outline-none focus:ring-2 focus:ring-primary/50",
        isSelected
          ? "border-primary bg-primary/5 shadow-lg shadow-primary/10"
          : "border-border/50 bg-background/30 hover:border-primary/30 hover:bg-muted/30",
        isDisabled && "opacity-50 cursor-not-allowed"
      )}
    >
      <div
        className={cn(
          "mb-2 p-2 w-fit rounded-lg transition-colors",
          isSelected
            ? "bg-primary/20 text-primary"
            : "bg-muted text-muted-foreground"
        )}
      >
        <Icon className="h-5 w-5" />
      </div>
      <div className="font-medium text-sm">{label}</div>
      <div className="text-xs text-muted-foreground mt-0.5">{hint}</div>
      {isSelected && (
        <div className="absolute top-3 right-3">
          <Check className="h-4 w-4 text-primary" />
        </div>
      )}
    </button>
  );
}
