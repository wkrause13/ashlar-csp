import { useState } from "react";
import type { TriggerConditionType, TriggerEntityType, EntityType } from "@/api/types";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/api/client";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { Button } from "@/components/ui/button";
import { Check, ChevronsUpDown, Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";
import { dateFieldOptions, lifecycleStages } from "./conditionCategories";

// Map trigger entity types to API entity types
function triggerEntityToApiEntity(triggerEntity: TriggerEntityType): EntityType {
  const mapping: Record<TriggerEntityType, EntityType> = {
    company: "companies",
    opportunity: "opportunities",
    interaction: "companies", // interactions don't have their own metadata endpoint, use companies
  };
  return mapping[triggerEntity];
}

// Searchable field combobox component
interface FieldComboboxProps {
  value: string;
  onChange: (value: string) => void;
  entityType: TriggerEntityType;
  placeholder?: string;
}

// Custom hook to get field metadata
function useFieldMetadata(entityType: TriggerEntityType) {
  const apiEntityType = triggerEntityToApiEntity(entityType);
  return useQuery({
    queryKey: ["entityMetadata", apiEntityType],
    queryFn: () => api.getEntityMetadata(apiEntityType),
    staleTime: 5 * 60 * 1000, // Cache for 5 minutes
  });
}

function FieldCombobox({ value, onChange, entityType, placeholder = "Select field..." }: FieldComboboxProps) {
  const [open, setOpen] = useState(false);
  const { data: fields, isLoading } = useFieldMetadata(entityType);
  const selectedField = fields?.find((f) => f.name === value);

  const handleSelectField = (fieldName: string) => {
    onChange(fieldName);
    setOpen(false);
  };

  const handleOpenChange = (newOpen: boolean) => {
    setOpen(newOpen);
  };

  return (
    <Popover open={open} onOpenChange={handleOpenChange} modal={true}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-expanded={open}
          className="w-full justify-between font-normal"
        >
          {isLoading ? (
            <span className="flex items-center gap-2 text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" />
              Loading fields...
            </span>
          ) : selectedField ? (
            selectedField.label
          ) : value ? (
            // Show the raw value if it's not in the list (custom field)
            value
          ) : (
            <span className="text-muted-foreground">{placeholder}</span>
          )}
          <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[300px] p-0" align="start">
        <Command>
          <CommandInput placeholder="Search fields..." />
          <CommandList>
            <CommandEmpty>No fields found.</CommandEmpty>
            <CommandGroup>
              {fields?.map((field) => (
                <CommandItem
                  key={field.name}
                  value={field.name}
                  keywords={[field.label, field.name]}
                  onSelect={() => handleSelectField(field.name)}
                >
                  <Check
                    className={cn(
                      "mr-2 h-4 w-4",
                      value === field.name ? "opacity-100" : "opacity-0"
                    )}
                  />
                  <div className="flex flex-col">
                    <span>{field.label}</span>
                    <span className="text-xs text-muted-foreground">{field.name}</span>
                  </div>
                </CommandItem>
              ))}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

// Smart value input that adapts to the field's data type
interface FieldValueInputProps {
  value: string;
  onChange: (value: string) => void;
  entityType: TriggerEntityType;
  fieldName: string;
  placeholder?: string;
}

function FieldValueInput({ value, onChange, entityType, fieldName, placeholder = "Enter value..." }: FieldValueInputProps) {
  const { data: fields } = useFieldMetadata(entityType);
  const fieldMeta = fields?.find((f) => f.name === fieldName);

  // If no field selected or field not found, show disabled input
  if (!fieldName) {
    return (
      <Input
        disabled
        placeholder="Select a field first"
        className="text-muted-foreground"
      />
    );
  }

  // If field metadata is loading or not found, show text input
  if (!fieldMeta) {
    return (
      <Input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
      />
    );
  }

  // Boolean field - show true/false select
  if (fieldMeta.type === "boolean") {
    return (
      <Select value={value || ""} onValueChange={onChange}>
        <SelectTrigger>
          <SelectValue placeholder="Select value..." />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="true">True</SelectItem>
          <SelectItem value="false">False</SelectItem>
        </SelectContent>
      </Select>
    );
  }

  // Select field with options - show dropdown
  if ((fieldMeta.type === "select" || fieldMeta.type === "multiselect") && fieldMeta.options?.length) {
    return (
      <Select value={value || ""} onValueChange={onChange}>
        <SelectTrigger>
          <SelectValue placeholder="Select value..." />
        </SelectTrigger>
        <SelectContent>
          {fieldMeta.options.map((option) => (
            <SelectItem key={option} value={option}>
              {option}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    );
  }

  // Number field - show number input
  if (fieldMeta.type === "number") {
    return (
      <Input
        type="number"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
      />
    );
  }

  // Date field - show date input
  if (fieldMeta.type === "date") {
    return (
      <Input
        type="date"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    );
  }

  // Default: text input
  return (
    <Input
      value={value}
      onChange={(e) => onChange(e.target.value)}
      placeholder={placeholder}
    />
  );
}

interface ConfigProps {
  config: Record<string, unknown>;
  onChange: (key: string, value: unknown, additionalUpdates?: Record<string, unknown>) => void;
}

interface TimeBasedDateConfigProps extends ConfigProps {
  entityType: TriggerEntityType;
  conditionType: "time_before_date" | "time_after_date";
}

export function TimeBasedDateConfig({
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

export function ThresholdConfig({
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

export function TimeInStageConfig({ config, onChange }: ConfigProps) {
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

interface FieldConfigProps extends ConfigProps {
  entityType: TriggerEntityType;
}

export function FieldEqualsConfig({ config, onChange, entityType }: FieldConfigProps) {
  const fieldName = (config.field as string) || "";

  return (
    <div className="grid grid-cols-2 gap-4">
      <div className="space-y-2">
        <Label>Field Name</Label>
        <FieldCombobox
          value={fieldName}
          onChange={(value) => {
            // Batch both updates together to avoid stale state issues
            onChange("field", value, { value: "" });
          }}
          entityType={entityType}
          placeholder="Select a field..."
        />
      </div>
      <div className="space-y-2">
        <Label>Value</Label>
        <FieldValueInput
          value={(config.value as string) || ""}
          onChange={(value) => onChange("value", value)}
          entityType={entityType}
          fieldName={fieldName}
          placeholder="Enter value..."
        />
      </div>
    </div>
  );
}

export function FieldNotEqualsConfig({ config, onChange, entityType }: FieldConfigProps) {
  const fieldName = (config.field as string) || "";

  return (
    <div className="grid grid-cols-2 gap-4">
      <div className="space-y-2">
        <Label>Field Name</Label>
        <FieldCombobox
          value={fieldName}
          onChange={(value) => {
            // Batch both updates together to avoid stale state issues
            onChange("field", value, { value: "" });
          }}
          entityType={entityType}
          placeholder="Select a field..."
        />
      </div>
      <div className="space-y-2">
        <Label>Value (not equal to)</Label>
        <FieldValueInput
          value={(config.value as string) || ""}
          onChange={(value) => onChange("value", value)}
          entityType={entityType}
          fieldName={fieldName}
          placeholder="Enter value..."
        />
      </div>
    </div>
  );
}

export function FieldComparisonConfig({ config, onChange, entityType }: FieldConfigProps) {
  const fieldName = (config.field as string) || "";

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        Compare a numeric field against a value using operators like greater than, less than, etc.
      </p>
      <div className="grid grid-cols-3 gap-4">
        <div className="space-y-2">
          <Label>Field Name</Label>
          <FieldCombobox
            value={fieldName}
            onChange={(value) => {
              onChange("field", value);
            }}
            entityType={entityType}
            placeholder="Select a field..."
          />
        </div>
        <div className="space-y-2">
          <Label>Operator</Label>
          <Select
            value={(config.operator as string) || "gte"}
            onValueChange={(v) => onChange("operator", v)}
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="gt">Greater than (&gt;)</SelectItem>
              <SelectItem value="gte">Greater than or equal (≥)</SelectItem>
              <SelectItem value="lt">Less than (&lt;)</SelectItem>
              <SelectItem value="lte">Less than or equal (≤)</SelectItem>
              <SelectItem value="eq">Equal to (=)</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-2">
          <Label>Value</Label>
          <Input
            type="text"
            inputMode="decimal"
            value={config.value !== undefined && config.value !== null ? String(config.value) : ""}
            onChange={(e) => {
              const val = e.target.value.trim();
              // Store as number if valid, otherwise keep the string for continued typing
              if (val === "") {
                onChange("value", "");
              } else {
                const num = parseFloat(val);
                onChange("value", isNaN(num) ? val : num);
              }
            }}
            onBlur={(e) => {
              // On blur, ensure we have a valid number (default to 0 if empty)
              const val = e.target.value.trim();
              if (val === "" || isNaN(parseFloat(val))) {
                onChange("value", 0);
              }
            }}
            placeholder="e.g., 50000"
          />
        </div>
      </div>
    </div>
  );
}

interface ConditionConfigFormProps {
  type: TriggerConditionType;
  config: Record<string, unknown>;
  onChange: (key: string, value: unknown, additionalUpdates?: Record<string, unknown>) => void;
  entityType: TriggerEntityType;
}

export function ConditionConfigForm({
  type,
  config,
  onChange,
  entityType,
}: ConditionConfigFormProps) {
  switch (type) {
    case "time_before_date":
    case "time_after_date":
      return (
        <TimeBasedDateConfig
          config={config}
          onChange={onChange}
          entityType={entityType}
          conditionType={type}
        />
      );

    case "sentiment_threshold":
      return (
        <ThresholdConfig
          config={config}
          onChange={onChange}
          label="Sentiment Score"
          description="Score ranges from -1 (very negative) to +1 (very positive)"
          min={-1}
          max={1}
        />
      );

    case "severity_threshold":
      return (
        <ThresholdConfig
          config={config}
          onChange={onChange}
          label="Severity Score"
          description="Score ranges from 0 (low severity) to 1 (critical severity)"
          min={0}
          max={1}
        />
      );

    case "affect_threshold":
      return (
        <ThresholdConfig
          config={config}
          onChange={onChange}
          label="Affect Strength"
          description="Score ranges from 0 (calm) to 1 (intense emotional affect)"
          min={0}
          max={1}
        />
      );

    case "time_in_stage":
      return <TimeInStageConfig config={config} onChange={onChange} />;

    case "field_equals":
      return <FieldEqualsConfig config={config} onChange={onChange} entityType={entityType} />;

    case "field_not_equals":
      return <FieldNotEqualsConfig config={config} onChange={onChange} entityType={entityType} />;

    case "field_comparison":
      return <FieldComparisonConfig config={config} onChange={onChange} entityType={entityType} />;

    default:
      return null;
  }
}
