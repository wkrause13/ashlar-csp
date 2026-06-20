import { memo, useMemo, useCallback, useState, useEffect, useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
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
import { X, ChevronDown } from "lucide-react";
import type { FilterCondition, FieldMetadata } from "./types";
import { OPERATOR_LABELS } from "./types";
import { SentimentRiskFilterInput } from "./SentimentRiskFilterInput";
import { api } from "@/api/client";

interface FilterRuleProps {
  condition: FilterCondition;
  metadata: FieldMetadata[];
  onChange: (condition: FilterCondition) => void;
  onRemove: () => void;
}

export const FilterRule = memo(function FilterRule({
  condition,
  metadata,
  onChange,
  onRemove,
}: FilterRuleProps) {
  // Get the selected field's metadata
  const fieldMeta = useMemo(() => {
    return metadata.find((m) => m.name === condition.field);
  }, [metadata, condition.field]);

  // Get available operators for the selected field
  const operators = useMemo(() => {
    if (!fieldMeta) return [];
    return fieldMeta.operators;
  }, [fieldMeta]);

  // Check if operator needs a value input
  const needsValue = !["is_empty", "is_not_empty"].includes(condition.operator);

  // Memoize handlers to prevent child re-renders
  const handleFieldChange = useCallback(
    (field: string) => {
      const fieldMeta = metadata.find((m) => m.name === field);
      let defaultOp = "eq";
      let defaultValue: unknown = "";

      if (fieldMeta) {
        if (fieldMeta.operators.includes("contains")) {
          defaultOp = "contains";
        } else {
          defaultOp = fieldMeta.operators[0] ?? "eq";
        }
        // Use empty array for multiselect types
        if (fieldMeta.type === "multiselect") {
          defaultValue = [];
        }
      }

      onChange({
        ...condition,
        field,
        operator: defaultOp,
        value: defaultValue,
      });
    },
    [condition, onChange, metadata]
  );

  const handleOperatorChange = useCallback(
    (operator: string) => {
      onChange({
        ...condition,
        operator,
      });
    },
    [condition, onChange]
  );

  const handleValueChange = useCallback(
    (value: unknown, customProps?: Record<string, unknown>) => {
      onChange({
        ...condition,
        value,
        ...customProps,
      });
    },
    [condition, onChange]
  );

  return (
    <div className="flex items-center gap-2">
      {/* Field selector */}
      <Select value={condition.field} onValueChange={handleFieldChange}>
        <SelectTrigger className="w-[180px]">
          <SelectValue placeholder="Select field" />
        </SelectTrigger>
        <SelectContent>
          {metadata
            .filter((m) => m.filterable)
            .map((m) => (
              <SelectItem key={m.name} value={m.name}>
                {m.label}
              </SelectItem>
            ))}
        </SelectContent>
      </Select>

      {/* Operator selector */}
      <Select value={condition.operator} onValueChange={handleOperatorChange}>
        <SelectTrigger className="w-[180px]">
          <SelectValue placeholder="Select operator" />
        </SelectTrigger>
        <SelectContent>
          {operators.map((op) => (
            <SelectItem key={op} value={op}>
              {OPERATOR_LABELS[op] ?? op}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>

      {/* Value input */}
      {needsValue && (
        <ValueInput
          value={condition.value}
          fieldMeta={fieldMeta}
          onChange={handleValueChange}
          condition={condition}
        />
      )}

      {/* Remove button */}
      <Button
        variant="ghost"
        size="icon"
        onClick={onRemove}
        className="shrink-0"
      >
        <X className="h-4 w-4" />
      </Button>
    </div>
  );
});

interface ValueInputProps {
  value: unknown;
  fieldMeta?: FieldMetadata;
  onChange: (value: unknown, customProps?: Record<string, unknown>) => void;
  condition: FilterCondition;
}

const ValueInput = memo(function ValueInput({
  value,
  fieldMeta,
  onChange,
  condition,
}: ValueInputProps) {
  const type = fieldMeta?.type ?? "string";

  // All hooks must be called before any conditional returns
  // Use local state for text/number inputs to prevent focus loss during parent re-renders
  const [localValue, setLocalValue] = useState(value);
  const onChangeRef = useRef(onChange);
  // eslint-disable-next-line react-hooks/refs
  onChangeRef.current = onChange;

  // Sync local state when external value changes (e.g., field/operator change resets value)
  useEffect(() => {
    setLocalValue(value);
  }, [value]);

  const handleTextChange = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const newValue = e.target.value;
      setLocalValue(newValue);
      onChangeRef.current(newValue);
    },
    []
  );

  const handleNumberChange = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const rawValue = e.target.value;
      setLocalValue(rawValue);
      const num = parseFloat(rawValue);
      onChangeRef.current(isNaN(num) ? rawValue : num);
    },
    []
  );

  const handleDateChange = useCallback(
    (e: React.ChangeEvent<HTMLInputElement>) => {
      const newValue = e.target.value;
      setLocalValue(newValue);
      onChangeRef.current(newValue);
    },
    []
  );

  const handleBooleanChange = useCallback((v: string) => {
    onChangeRef.current(v === "true");
  }, []);

  // Handle select type with predefined options
  const handleSelectChange = useCallback((v: string) => {
    onChangeRef.current(v);
  }, []);

  // Handle multiselect toggle
  const handleMultiselectToggle = useCallback(
    (option: string, checked: boolean) => {
      const currentValue = Array.isArray(value) ? value : [];
      let newValue: string[];
      if (checked) {
        newValue = [...currentValue, option];
      } else {
        newValue = currentValue.filter((v) => v !== option);
      }
      onChangeRef.current(newValue);
    },
    [value]
  );

  // Handle special sentiment risk filter (after hooks)
  if (fieldMeta?.isSpecial && fieldMeta.name === "sentiment_risk") {
    return (
      <SentimentRiskFilterInput
        value={value}
        onChange={onChange}
        condition={condition}
      />
    );
  }

  switch (type) {
    case "multiselect":
      return (
        <MultiselectInput
          value={value}
          fieldMeta={fieldMeta}
          onToggle={handleMultiselectToggle}
        />
      );

    case "select":
      return (
        <Select
          value={typeof value === "string" ? value : ""}
          onValueChange={handleSelectChange}
        >
          <SelectTrigger className="w-[180px]">
            <SelectValue placeholder="Select..." />
          </SelectTrigger>
          <SelectContent>
            {fieldMeta?.options?.map((option) => (
              <SelectItem key={option} value={option}>
                {option}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      );

    case "boolean":
      return (
        <Select
          value={value === true ? "true" : value === false ? "false" : ""}
          onValueChange={handleBooleanChange}
        >
          <SelectTrigger className="w-[120px]">
            <SelectValue placeholder="Select..." />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="true">Yes</SelectItem>
            <SelectItem value="false">No</SelectItem>
          </SelectContent>
        </Select>
      );

    case "number":
      return (
        <Input
          type="number"
          value={localValue as string | number}
          onChange={handleNumberChange}
          className="w-[150px]"
          placeholder="Enter value..."
        />
      );

    case "date":
      return (
        <Input
          type="date"
          value={localValue as string}
          onChange={handleDateChange}
          className="w-[150px]"
        />
      );

    default:
      return (
        <Input
          type="text"
          value={localValue as string}
          onChange={handleTextChange}
          className="w-[200px]"
          placeholder="Enter value..."
        />
      );
  }
});

// Multiselect input component that supports both static and dynamic options
interface MultiselectInputProps {
  value: unknown;
  fieldMeta?: FieldMetadata;
  onToggle: (option: string, checked: boolean) => void;
}

function MultiselectInput({ value, fieldMeta, onToggle }: MultiselectInputProps) {
  const selectedValues = Array.isArray(value) ? (value as string[]) : [];
  const selectedCount = selectedValues.length;

  // Fields whose options are fetched dynamically from the API rather than
  // hardcoded in metadata (owners + products, which reflect live data).
  const dynamicFields = ["csm_owner", "cse_owner", "csa_owner", "owner_name", "products"];
  const isDynamicField = Boolean(fieldMeta?.name && dynamicFields.includes(fieldMeta.name));

  // Fetch options dynamically for these fields
  const { data: dynamicOptions } = useQuery<string[]>({
    queryKey: ["filter-options", fieldMeta?.name],
    queryFn: () => {
      switch (fieldMeta?.name) {
        case "csm_owner":
          return api.getCSMOwners();
        case "cse_owner":
          return api.getCSEOwners();
        case "csa_owner":
          return api.getCSAOwners();
        case "owner_name":
          return api.getAccountOwners();
        case "products":
          return api.getProductOptions();
        default:
          return Promise.resolve([]);
      }
    },
    enabled: isDynamicField && !fieldMeta?.options?.length,
    staleTime: 5 * 60 * 1000, // Cache for 5 minutes
  });

  // Use static options if available, otherwise use dynamic options
  const options: string[] = fieldMeta?.options?.length ? fieldMeta.options : dynamicOptions ?? [];

  // Determine placeholder text based on field
  const placeholderMap: Record<string, string> = {
    csm_owner: "Select CSM owners...",
    cse_owner: "Select CSE owners...",
    csa_owner: "Select CSA owners...",
    owner_name: "Select account owners...",
    products: "Select products...",
  };
  const placeholderText = fieldMeta?.name && placeholderMap[fieldMeta.name]
    ? placeholderMap[fieldMeta.name]
    : "Select options...";

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          className="w-[200px] justify-between font-normal"
        >
          <span className="truncate">
            {selectedCount === 0
              ? placeholderText
              : selectedCount === 1
              ? selectedValues[0]
              : `${selectedCount} selected`}
          </span>
          <ChevronDown className="h-4 w-4 opacity-50 shrink-0 ml-2" />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-[220px] p-2" align="start">
        <div className="space-y-1 max-h-[250px] overflow-y-auto">
          {options.length === 0 ? (
            <div className="px-2 py-1.5 text-sm text-muted-foreground">
              Loading options...
            </div>
          ) : (
            options.map((option) => (
              <label
                key={option}
                className="flex items-center gap-2 px-2 py-1.5 rounded hover:bg-muted cursor-pointer"
              >
                <Checkbox
                  checked={selectedValues.includes(option)}
                  onCheckedChange={(checked) =>
                    onToggle(option, checked === true)
                  }
                />
                <span className="text-sm truncate">{option}</span>
              </label>
            ))
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}
