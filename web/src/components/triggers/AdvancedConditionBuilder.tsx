import type { TriggerCondition, TriggerConditionType, TriggerEntityType } from "@/api/types";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Button } from "@/components/ui/button";
import { Plus, Trash2 } from "lucide-react";
import {
  conditionMeta,
  dateFieldOptions,
  lifecycleStages,
} from "./conditionCategories";
import { getDefaultConfig } from "./conditionDefaults";

interface AdvancedConditionBuilderProps {
  condition: TriggerCondition;
  onChange: (condition: TriggerCondition) => void;
  entityType: TriggerEntityType;
}

type SimpleConditionType = Exclude<TriggerConditionType, "and" | "or">;

export function AdvancedConditionBuilder({
  condition,
  onChange,
  entityType,
}: AdvancedConditionBuilderProps) {
  const isGroup = condition.type === "and" || condition.type === "or";

  if (isGroup) {
    return (
      <GroupConditionBuilder
        condition={condition}
        onChange={onChange}
        entityType={entityType}
      />
    );
  }

  return (
    <LeafConditionBuilder
      condition={condition}
      onChange={onChange}
      entityType={entityType}
    />
  );
}

interface GroupConditionBuilderProps {
  condition: TriggerCondition;
  onChange: (condition: TriggerCondition) => void;
  entityType: TriggerEntityType;
}

function GroupConditionBuilder({
  condition,
  onChange,
  entityType,
}: GroupConditionBuilderProps) {
  const children = condition.children || [];

  const handleChildChange = (index: number, child: TriggerCondition) => {
    const newChildren = [...children];
    newChildren[index] = child;
    onChange({ ...condition, children: newChildren });
  };

  const handleAddChild = () => {
    const newChild: TriggerCondition = {
      type: "time_before_date",
      config: { field: "term_end_date", days: 30, entity_type: "opportunity" },
      order: children.length,
    };
    onChange({ ...condition, children: [...children, newChild] });
  };

  const handleRemoveChild = (index: number) => {
    const newChildren = children.filter((_, i) => i !== index);
    onChange({ ...condition, children: newChildren });
  };

  const handleTypeChange = (type: "and" | "or") => {
    onChange({ ...condition, type });
  };

  return (
    <div className="rounded-lg border p-4 space-y-4">
      <div className="flex items-center gap-4">
        <Label>Match</Label>
        <Select
          value={condition.type}
          onValueChange={(v) => handleTypeChange(v as "and" | "or")}
        >
          <SelectTrigger className="w-32">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="and">ALL of</SelectItem>
            <SelectItem value="or">ANY of</SelectItem>
          </SelectContent>
        </Select>
        <span className="text-sm text-muted-foreground">the following conditions:</span>
      </div>

      <div className="space-y-3 pl-4 border-l-2 border-muted">
        {children.map((child, index) => (
          <div key={index} className="relative">
            <AdvancedConditionBuilder
              condition={child}
              onChange={(c) => handleChildChange(index, c)}
              entityType={entityType}
            />
            {children.length > 1 && (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="absolute -right-2 -top-2 h-6 w-6"
                onClick={() => handleRemoveChild(index)}
              >
                <Trash2 className="h-4 w-4" />
              </Button>
            )}
          </div>
        ))}
      </div>

      <Button type="button" variant="outline" size="sm" onClick={handleAddChild}>
        <Plus className="h-4 w-4 mr-1" />
        Add Condition
      </Button>
    </div>
  );
}

interface LeafConditionBuilderProps {
  condition: TriggerCondition;
  onChange: (condition: TriggerCondition) => void;
  entityType: TriggerEntityType;
}

function LeafConditionBuilder({
  condition,
  onChange,
  entityType,
}: LeafConditionBuilderProps) {
  const conditionType = condition.type as SimpleConditionType;
  const config = (condition.config || {}) as Record<string, unknown>;

  const handleTypeChange = (type: TriggerConditionType | "and" | "or") => {
    if (type === "and" || type === "or") {
      // Convert to group
      onChange({
        type,
        config: {},
        order: condition.order,
        children: [condition],
      });
    } else {
      // Reset config for new type
      const newConfig = getDefaultConfig(type as SimpleConditionType, entityType);
      onChange({ ...condition, type: type as TriggerConditionType, config: newConfig });
    }
  };

  const handleConfigChange = (key: string, value: unknown, additionalUpdates?: Record<string, unknown>) => {
    onChange({
      ...condition,
      config: { ...config, [key]: value, ...additionalUpdates },
    });
  };

  return (
    <div className="rounded-lg border p-4 space-y-4">
      <div className="space-y-2">
        <Label>Condition Type</Label>
        <Select value={conditionType} onValueChange={handleTypeChange}>
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="and">Group: ALL (AND)</SelectItem>
            <SelectItem value="or">Group: ANY (OR)</SelectItem>
            {Object.entries(conditionMeta).map(([value, meta]) => (
              <SelectItem key={value} value={value}>{meta.label}</SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      {(conditionType === "time_before_date" || conditionType === "time_after_date") && (
        <TimeBasedDateConfig
          config={config}
          onChange={handleConfigChange}
          entityType={entityType}
          conditionType={conditionType}
        />
      )}

      {conditionType === "sentiment_threshold" && (
        <SentimentThresholdConfig
          config={config}
          onChange={handleConfigChange}
          label="Sentiment Score"
          description="Score ranges from -1 (very negative) to +1 (very positive)"
          min={-1}
          max={1}
        />
      )}

      {conditionType === "severity_threshold" && (
        <SentimentThresholdConfig
          config={config}
          onChange={handleConfigChange}
          label="Severity Score"
          description="Score ranges from 0 (low severity) to 1 (critical severity)"
          min={0}
          max={1}
        />
      )}

      {conditionType === "affect_threshold" && (
        <SentimentThresholdConfig
          config={config}
          onChange={handleConfigChange}
          label="Affect Strength"
          description="Score ranges from 0 (calm) to 1 (intense emotional affect)"
          min={0}
          max={1}
        />
      )}

      {conditionType === "time_in_stage" && (
        <TimeInStageConfig config={config} onChange={handleConfigChange} />
      )}

      {conditionType === "field_equals" && (
        <FieldEqualsConfig config={config} onChange={handleConfigChange} />
      )}

      {conditionType === "field_not_equals" && (
        <FieldNotEqualsConfig config={config} onChange={handleConfigChange} />
      )}
    </div>
  );
}

interface ConfigProps {
  config: Record<string, unknown>;
  onChange: (key: string, value: unknown) => void;
}

interface TimeBasedDateConfigProps extends ConfigProps {
  entityType: TriggerEntityType;
  conditionType: "time_before_date" | "time_after_date";
}

function TimeBasedDateConfig({
  config,
  onChange,
  entityType,
  conditionType,
}: TimeBasedDateConfigProps) {
  const fields = dateFieldOptions[entityType] || dateFieldOptions.company;
  const label = conditionType === "time_before_date" ? "Days Before" : "Days After";

  return (
    <div className="grid grid-cols-2 gap-4">
      <div className="space-y-2">
        <Label>Date Field</Label>
        <Select
          value={(config.field as string) || "term_end_date"}
          onValueChange={(v) => onChange("field", v)}
        >
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {fields.map((f) => (
              <SelectItem key={f.value} value={f.value}>
                {f.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-2">
        <Label>{label}</Label>
        <Input
          type="number"
          min={0}
          value={(config.days as number) || 30}
          onChange={(e) => onChange("days", parseInt(e.target.value) || 0)}
        />
      </div>
    </div>
  );
}

interface ThresholdConfigProps extends ConfigProps {
  label: string;
  description: string;
  min: number;
  max: number;
}

function SentimentThresholdConfig({
  config,
  onChange,
  label,
  description,
  min,
  max,
}: ThresholdConfigProps) {
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">{description}</p>
      <div className="grid grid-cols-2 gap-4">
        <div className="space-y-2">
          <Label>Operator</Label>
          <Select
            value={(config.operator as string) || "lte"}
            onValueChange={(v) => onChange("operator", v)}
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="lte">Less than or equal (≤)</SelectItem>
              <SelectItem value="lt">Less than (&lt;)</SelectItem>
              <SelectItem value="gte">Greater than or equal (≥)</SelectItem>
              <SelectItem value="gt">Greater than (&gt;)</SelectItem>
              <SelectItem value="eq">Equal to (=)</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-2">
          <Label>{label}</Label>
          <Input
            type="number"
            step={0.1}
            min={min}
            max={max}
            value={(config.value as number) ?? (min + max) / 2}
            onChange={(e) => onChange("value", parseFloat(e.target.value) || 0)}
          />
        </div>
      </div>
    </div>
  );
}

function TimeInStageConfig({ config, onChange }: ConfigProps) {
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        Trigger when a company has been in a specific lifecycle stage for more than X days
      </p>
      <div className="grid grid-cols-2 gap-4">
        <div className="space-y-2">
          <Label>Lifecycle Stage</Label>
          <Select
            value={(config.stage_value as string) || ""}
            onValueChange={(v) => onChange("stage_value", v)}
          >
            <SelectTrigger>
              <SelectValue placeholder="Select a stage" />
            </SelectTrigger>
            <SelectContent>
              {lifecycleStages.map((stage) => (
                <SelectItem key={stage.value} value={stage.value}>
                  {stage.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-2">
          <Label>Days in Stage (threshold)</Label>
          <Input
            type="number"
            min={1}
            value={(config.days_threshold as number) || 45}
            onChange={(e) => onChange("days_threshold", parseInt(e.target.value) || 0)}
          />
        </div>
      </div>
    </div>
  );
}

function FieldEqualsConfig({ config, onChange }: ConfigProps) {
  return (
    <div className="grid grid-cols-2 gap-4">
      <div className="space-y-2">
        <Label>Field Name</Label>
        <Input
          value={(config.field as string) || ""}
          onChange={(e) => onChange("field", e.target.value)}
          placeholder="e.g., account_rating"
        />
      </div>
      <div className="space-y-2">
        <Label>Value</Label>
        <Input
          value={(config.value as string) || ""}
          onChange={(e) => onChange("value", e.target.value)}
          placeholder="e.g., At Risk"
        />
      </div>
    </div>
  );
}

function FieldNotEqualsConfig({ config, onChange }: ConfigProps) {
  return (
    <div className="grid grid-cols-2 gap-4">
      <div className="space-y-2">
        <Label>Field Name</Label>
        <Input
          value={(config.field as string) || ""}
          onChange={(e) => onChange("field", e.target.value)}
          placeholder="e.g., lifecycle_phase"
        />
      </div>
      <div className="space-y-2">
        <Label>Value (not equal to)</Label>
        <Input
          value={(config.value as string) || ""}
          onChange={(e) => onChange("value", e.target.value)}
          placeholder="e.g., Churned"
        />
      </div>
    </div>
  );
}
