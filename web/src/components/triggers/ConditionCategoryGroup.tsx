import type { TriggerConditionType } from "@/api/types";
import { ConditionCard, type ConditionCardProps } from "./ConditionCard";

export interface ConditionCategory {
  name: string;
  description?: string;
  conditions: Omit<ConditionCardProps, "isSelected" | "onClick">[];
}

interface ConditionCategoryGroupProps {
  category: ConditionCategory;
  selectedType: TriggerConditionType | null;
  onSelect: (type: TriggerConditionType) => void;
}

export function ConditionCategoryGroup({
  category,
  selectedType,
  onSelect,
}: ConditionCategoryGroupProps) {
  return (
    <div className="space-y-3">
      <div>
        <h4 className="text-sm font-medium text-foreground">{category.name}</h4>
        {category.description && (
          <p className="text-xs text-muted-foreground">{category.description}</p>
        )}
      </div>
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
        {category.conditions.map((condition) => (
          <ConditionCard
            key={condition.type}
            {...condition}
            isSelected={selectedType === condition.type}
            onClick={() => onSelect(condition.type)}
          />
        ))}
      </div>
    </div>
  );
}
