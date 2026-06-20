import { useState, useEffect } from "react";
import type { TriggerCondition, TriggerConditionType, TriggerEntityType } from "@/api/types";
import { SimpleConditionBuilder } from "./SimpleConditionBuilder";
import { AdvancedConditionBuilder } from "./AdvancedConditionBuilder";
import { Info } from "lucide-react";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";

interface ConditionBuilderProps {
  condition: TriggerCondition;
  onChange: (condition: TriggerCondition) => void;
  entityType: TriggerEntityType;
}

interface SimpleCondition {
  type: TriggerConditionType;
  config: Record<string, unknown>;
}

type Mode = "simple" | "advanced";

/**
 * Determine if a condition tree can be represented in simple mode.
 * Simple mode requires: a single condition OR a top-level AND/OR with only leaf children.
 */
function canUseSimpleMode(condition: TriggerCondition): boolean {
  const type = condition.type;

  // Single leaf condition - yes
  if (type !== "and" && type !== "or") {
    return true;
  }

  // Group with children
  const children = condition.children || [];
  if (children.length === 0) {
    return true;
  }

  // All children must be leaf conditions (not nested groups)
  return children.every((child) => child.type !== "and" && child.type !== "or");
}

/**
 * Convert TriggerCondition to simple mode representation.
 */
function toSimpleConditions(condition: TriggerCondition): {
  conditions: SimpleCondition[];
  logicOperator: "and" | "or";
} {
  const type = condition.type;

  // Single leaf
  if (type !== "and" && type !== "or") {
    return {
      conditions: [
        {
          type: type as TriggerConditionType,
          config: (condition.config || {}) as Record<string, unknown>,
        },
      ],
      logicOperator: "and",
    };
  }

  // Group - filter out any nested "and"/"or" types (shouldn't happen if canUseSimpleMode is correct)
  const children = condition.children || [];
  return {
    conditions: children
      .filter((child) => child.type !== "and" && child.type !== "or")
      .map((child) => ({
        type: child.type as TriggerConditionType,
        config: (child.config || {}) as Record<string, unknown>,
      })),
    logicOperator: type as "and" | "or",
  };
}

/**
 * Convert simple mode representation back to TriggerCondition.
 */
function fromSimpleConditions(
  conditions: SimpleCondition[],
  logicOperator: "and" | "or"
): TriggerCondition {
  if (conditions.length === 0) {
    return {
      type: "time_before_date",
      config: { field: "term_end_date", days: 30, entity_type: "opportunity" },
      order: 0,
    };
  }

  if (conditions.length === 1) {
    return {
      type: conditions[0].type,
      config: conditions[0].config,
      order: 0,
    };
  }

  return {
    type: logicOperator,
    config: {},
    order: 0,
    children: conditions.map((c, i) => ({
      type: c.type,
      config: c.config,
      order: i,
    })),
  };
}

export function ConditionBuilder({
  condition,
  onChange,
  entityType,
}: ConditionBuilderProps) {
  // Determine initial mode based on condition complexity
  const canBeSimple = canUseSimpleMode(condition);
  const [mode, setMode] = useState<Mode>(canBeSimple ? "simple" : "advanced");

  // Simple mode state
  const initialSimple = canBeSimple ? toSimpleConditions(condition) : { conditions: [], logicOperator: "and" as const };
  const [simpleConditions, setSimpleConditions] = useState<SimpleCondition[]>(
    initialSimple.conditions
  );
  const [logicOperator, setLogicOperator] = useState<"and" | "or">(
    initialSimple.logicOperator
  );

  // Sync changes back to parent
  useEffect(() => {
    if (mode === "simple") {
      const newCondition = fromSimpleConditions(simpleConditions, logicOperator);
      // Only update if actually changed to avoid infinite loops
      if (JSON.stringify(newCondition) !== JSON.stringify(condition)) {
        onChange(newCondition);
      }
    }
  }, [simpleConditions, logicOperator, mode]);

  const handleSwitchToAdvanced = () => {
    // Convert current simple conditions to advanced format
    const advancedCondition = fromSimpleConditions(simpleConditions, logicOperator);

    // If we have conditions, wrap in a group to give room for nesting
    if (simpleConditions.length > 0) {
      const wrapped: TriggerCondition = {
        type: "and",
        config: {},
        order: 0,
        children: advancedCondition.type === "and" || advancedCondition.type === "or"
          ? advancedCondition.children
          : [advancedCondition],
      };
      onChange(wrapped);
    }

    setMode("advanced");
  };

  if (mode === "advanced") {
    return (
      <div className="space-y-2">
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <span className="font-medium">Conditions (Advanced)</span>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger>
                <Info className="h-3.5 w-3.5" />
              </TooltipTrigger>
              <TooltipContent>
                <p>Advanced mode supports nested AND/OR groups</p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </div>
        <AdvancedConditionBuilder
          condition={condition}
          onChange={onChange}
          entityType={entityType}
        />
      </div>
    );
  }

  return (
    <SimpleConditionBuilder
      conditions={simpleConditions}
      logicOperator={logicOperator}
      entityType={entityType}
      onConditionsChange={setSimpleConditions}
      onLogicOperatorChange={setLogicOperator}
      onSwitchToAdvanced={handleSwitchToAdvanced}
    />
  );
}
