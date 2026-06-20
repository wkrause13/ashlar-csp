import type { TriggerConditionType, TriggerEntityType } from "@/api/types";
import { dateFieldOptions } from "./conditionCategories";

export function getDefaultConfig(
  type: TriggerConditionType,
  entityType: TriggerEntityType
): Record<string, unknown> {
  const defaultDateField = dateFieldOptions[entityType]?.[0]?.value ?? "term_end_date";

  switch (type) {
    case "time_before_date":
      return { field: defaultDateField, days: 30, entity_type: entityType };
    case "time_after_date":
      return { field: defaultDateField, days: 7, entity_type: entityType };
    case "time_in_stage":
      return { stage_field: "lifecycle_phase", stage_value: "", days_threshold: 45 };
    case "sentiment_threshold":
      return { operator: "lte", value: -0.4 };
    case "severity_threshold":
      return { operator: "gte", value: 0.5 };
    case "affect_threshold":
      return { operator: "gte", value: 0.5 };
    case "field_equals":
      return { field: "", value: "" };
    case "field_not_equals":
      return { field: "", value: "" };
    case "field_comparison":
      return { field: "", operator: "gte", value: 0 };
    default:
      return {};
  }
}
