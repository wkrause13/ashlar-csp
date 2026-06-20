import type { TriggerCondition } from "@/api/types";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { Check, Pencil, Trash2 } from "lucide-react";
import type { LucideIcon } from "lucide-react";

interface ConfiguredConditionCardProps {
  condition: TriggerCondition;
  label: string;
  summary: string;
  icon: LucideIcon;
  isExpanded: boolean;
  onEdit: () => void;
  onRemove: () => void;
  children?: React.ReactNode; // Config form when expanded
}

export function ConfiguredConditionCard({
  label,
  summary,
  icon: Icon,
  isExpanded,
  onEdit,
  onRemove,
  children,
}: ConfiguredConditionCardProps) {
  return (
    <div
      className={cn(
        "rounded-xl border-2 transition-all duration-200",
        isExpanded
          ? "border-primary bg-primary/5 shadow-lg shadow-primary/10"
          : "border-border/50 bg-background/30"
      )}
    >
      {/* Header - always visible */}
      <div className="p-4 flex items-start gap-3">
        <div
          className={cn(
            "p-2 rounded-lg shrink-0",
            isExpanded
              ? "bg-primary/20 text-primary"
              : "bg-muted text-muted-foreground"
          )}
        >
          <Icon className="h-5 w-5" />
        </div>

        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2">
            {!isExpanded && (
              <Check className="h-4 w-4 text-primary shrink-0" />
            )}
            <span className="font-medium text-sm">{label}</span>
          </div>
          {!isExpanded && (
            <p className="text-sm text-muted-foreground mt-0.5 truncate">
              {summary}
            </p>
          )}
        </div>

        <div className="flex items-center gap-1 shrink-0">
          {!isExpanded && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={onEdit}
              className="h-8 px-2"
            >
              <Pencil className="h-3.5 w-3.5 mr-1" />
              Edit
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={onRemove}
            className="h-8 w-8 text-muted-foreground hover:text-destructive"
          >
            <Trash2 className="h-4 w-4" />
          </Button>
        </div>
      </div>

      {/* Expanded config area */}
      {isExpanded && (
        <div className="px-4 pb-4 pt-0 border-t border-border/50 mt-0">
          <div className="pt-4">{children}</div>
        </div>
      )}
    </div>
  );
}
