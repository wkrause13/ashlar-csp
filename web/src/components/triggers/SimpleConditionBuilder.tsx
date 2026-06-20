import { useState } from "react";
import type { TriggerConditionType, TriggerEntityType } from "@/api/types";
import { Button } from "@/components/ui/button";
import { Plus, Settings2 } from "lucide-react";
import { ConditionCategoryGroup } from "./ConditionCategoryGroup";
import { ConfiguredConditionCard } from "./ConfiguredConditionCard";
import { LogicConnectorChip } from "./LogicConnectorChip";
import { ConditionConfigForm } from "./ConditionConfigForms";
import {
  getConditionCategories,
  conditionMeta,
  formatConditionSummary,
} from "./conditionCategories";
import { getDefaultConfig } from "./conditionDefaults";

interface SimpleCondition {
  type: TriggerConditionType;
  config: Record<string, unknown>;
}

interface SimpleConditionBuilderProps {
  conditions: SimpleCondition[];
  logicOperator: "and" | "or";
  entityType: TriggerEntityType;
  onConditionsChange: (conditions: SimpleCondition[]) => void;
  onLogicOperatorChange: (op: "and" | "or") => void;
  onSwitchToAdvanced: () => void;
}

export function SimpleConditionBuilder({
  conditions,
  logicOperator,
  entityType,
  onConditionsChange,
  onLogicOperatorChange,
  onSwitchToAdvanced,
}: SimpleConditionBuilderProps) {
  const [isAddingCondition, setIsAddingCondition] = useState(conditions.length === 0);
  const [editingIndex, setEditingIndex] = useState<number | null>(
    conditions.length === 0 ? null : null
  );

  const categories = getConditionCategories(entityType);

  const handleSelectConditionType = (type: TriggerConditionType) => {
    const newCondition: SimpleCondition = {
      type,
      config: getDefaultConfig(type, entityType),
    };

    if (editingIndex !== null) {
      // Replacing existing condition
      const updated = [...conditions];
      updated[editingIndex] = newCondition;
      onConditionsChange(updated);
    } else {
      // Adding new condition
      onConditionsChange([...conditions, newCondition]);
    }
    setIsAddingCondition(false);
    setEditingIndex(conditions.length); // Expand newly added for configuration
  };

  const handleConfigChange = (index: number, key: string, value: unknown, additionalUpdates?: Record<string, unknown>) => {
    const updated = [...conditions];
    updated[index] = {
      ...updated[index],
      config: {
        ...updated[index].config,
        [key]: value,
        ...additionalUpdates,
      },
    };
    onConditionsChange(updated);
  };

  const handleRemoveCondition = (index: number) => {
    const updated = conditions.filter((_, i) => i !== index);
    onConditionsChange(updated);
    if (updated.length === 0) {
      setIsAddingCondition(true);
    }
    if (editingIndex === index) {
      setEditingIndex(null);
    }
  };

  const handleDoneEditing = () => {
    setEditingIndex(null);
  };

  // If no conditions yet or adding a new one, show category selection
  if (isAddingCondition || conditions.length === 0) {
    return (
      <div className="space-y-6">
        {/* Show existing conditions in collapsed form if any */}
        {conditions.length > 0 && (
          <div className="space-y-2">
            {conditions.map((cond, index) => {
              const meta = conditionMeta[cond.type];
              return (
                <div key={index}>
                  <ConfiguredConditionCard
                    condition={{ type: cond.type, config: cond.config, order: index }}
                    label={meta.label}
                    summary={formatConditionSummary(cond.type, cond.config)}
                    icon={meta.icon}
                    isExpanded={false}
                    onEdit={() => {
                      setIsAddingCondition(false);
                      setEditingIndex(index);
                    }}
                    onRemove={() => handleRemoveCondition(index)}
                  />
                  {index < conditions.length - 1 && (
                    <LogicConnectorChip
                      value={logicOperator}
                      onChange={onLogicOperatorChange}
                    />
                  )}
                </div>
              );
            })}
            <LogicConnectorChip
              value={logicOperator}
              onChange={onLogicOperatorChange}
            />
          </div>
        )}

        {/* Category selection */}
        <div className="space-y-6">
          <div className="text-sm text-muted-foreground">
            {conditions.length === 0
              ? "Select a condition type to get started:"
              : "Add another condition:"}
          </div>
          {categories.map((category) => (
            <ConditionCategoryGroup
              key={category.name}
              category={category}
              selectedType={null}
              onSelect={handleSelectConditionType}
            />
          ))}
        </div>

        {conditions.length > 0 && (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => setIsAddingCondition(false)}
            className="text-muted-foreground"
          >
            Cancel
          </Button>
        )}
      </div>
    );
  }

  // Show configured conditions with optional expanded editing
  return (
    <div className="space-y-2">
      {conditions.map((cond, index) => {
        const meta = conditionMeta[cond.type];
        const isExpanded = editingIndex === index;

        // Skip rendering conditions with unknown types (shouldn't happen, but defensive)
        if (!meta) {
          console.warn(`Unknown condition type: ${cond.type}`);
          return null;
        }

        return (
          <div key={index}>
            <ConfiguredConditionCard
              condition={{ type: cond.type, config: cond.config, order: index }}
              label={meta.label}
              summary={formatConditionSummary(cond.type, cond.config)}
              icon={meta.icon}
              isExpanded={isExpanded}
              onEdit={() => setEditingIndex(index)}
              onRemove={() => handleRemoveCondition(index)}
            >
              {isExpanded && (
                <div className="space-y-4">
                  <ConditionConfigForm
                    type={cond.type}
                    config={cond.config}
                    onChange={(key, value, additionalUpdates) => handleConfigChange(index, key, value, additionalUpdates)}
                    entityType={entityType}
                  />
                  <Button
                    type="button"
                    size="sm"
                    onClick={handleDoneEditing}
                  >
                    Done
                  </Button>
                </div>
              )}
            </ConfiguredConditionCard>

            {index < conditions.length - 1 && (
              <LogicConnectorChip
                value={logicOperator}
                onChange={onLogicOperatorChange}
              />
            )}
          </div>
        );
      })}

      {/* Add condition button */}
      <div className="pt-4 flex items-center justify-between">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => {
            setEditingIndex(null);
            setIsAddingCondition(true);
          }}
        >
          <Plus className="h-4 w-4 mr-1" />
          Add Condition
        </Button>

        {conditions.length >= 2 && (
          <button
            type="button"
            onClick={onSwitchToAdvanced}
            className="text-xs text-muted-foreground hover:text-foreground flex items-center gap-1"
          >
            <Settings2 className="h-3 w-3" />
            Need complex logic? Switch to advanced mode
          </button>
        )}
      </div>
    </div>
  );
}
