import type { TriggerConditionType, TriggerEntityType } from "@/api/types";
import type { ConditionCategory } from "./ConditionCategoryGroup";
import type { LucideIcon } from "lucide-react";
import {
  Calendar,
  Clock,
  Gauge,
  Heart,
  AlertTriangle,
  Equal,
  EqualNot,
  GitCompareArrows,
} from "lucide-react";

export interface ConditionMeta {
  type: TriggerConditionType;
  label: string;
  hint: string;
  icon: LucideIcon;
  category: "time" | "sentiment" | "field";
}

export const conditionMeta: Record<TriggerConditionType, ConditionMeta> = {
  time_before_date: {
    type: "time_before_date",
    label: "Days Before Date",
    hint: "e.g., 30 days before renewal",
    icon: Calendar,
    category: "time",
  },
  time_after_date: {
    type: "time_after_date",
    label: "Days After Date",
    hint: "e.g., 7 days after close date",
    icon: Calendar,
    category: "time",
  },
  time_in_stage: {
    type: "time_in_stage",
    label: "Time in Stage",
    hint: "e.g., stuck in Onboarding 45+ days",
    icon: Clock,
    category: "time",
  },
  sentiment_threshold: {
    type: "sentiment_threshold",
    label: "Sentiment Score",
    hint: "Detect negative sentiment",
    icon: Heart,
    category: "sentiment",
  },
  severity_threshold: {
    type: "severity_threshold",
    label: "Severity Level",
    hint: "Issue severity threshold",
    icon: AlertTriangle,
    category: "sentiment",
  },
  affect_threshold: {
    type: "affect_threshold",
    label: "Affect Intensity",
    hint: "Emotional intensity threshold",
    icon: Gauge,
    category: "sentiment",
  },
  field_equals: {
    type: "field_equals",
    label: "Field Equals",
    hint: "e.g., account_rating = 'At Risk'",
    icon: Equal,
    category: "field",
  },
  field_not_equals: {
    type: "field_not_equals",
    label: "Field Not Equals",
    hint: "e.g., status != 'Closed'",
    icon: EqualNot,
    category: "field",
  },
  field_comparison: {
    type: "field_comparison",
    label: "Field Comparison",
    hint: "e.g., amount > 50000",
    icon: GitCompareArrows,
    category: "field",
  },
};

export function getConditionCategories(entityType?: TriggerEntityType): ConditionCategory[] {
  const categories: ConditionCategory[] = [
    {
      name: "Time-based",
      description: "Trigger based on dates and durations",
      conditions: [
        conditionMeta.time_before_date,
        conditionMeta.time_after_date,
        // time_in_stage only applies to companies (lifecycle stages)
        ...(entityType === "company" || !entityType ? [conditionMeta.time_in_stage] : []),
      ],
    },
    {
      name: "Field Values",
      description: "Trigger based on field values",
      conditions: [
        conditionMeta.field_equals,
        conditionMeta.field_not_equals,
        conditionMeta.field_comparison,
      ],
    },
  ];

  // Sentiment & Metrics apply to companies (aggregated) and interactions (direct)
  if (entityType === "company" || entityType === "interaction" || !entityType) {
    categories.splice(1, 0, {
      name: "Sentiment & Metrics",
      description: entityType === "interaction"
        ? "Trigger based on interaction sentiment"
        : "Trigger based on interaction analysis",
      conditions: [
        conditionMeta.sentiment_threshold,
        conditionMeta.severity_threshold,
        conditionMeta.affect_threshold,
      ],
    });
  }

  return categories;
}

export function formatConditionSummary(
  type: TriggerConditionType,
  config: Record<string, unknown>
): string {
  switch (type) {
    case "time_before_date":
      return `${config.days} days before ${formatFieldName(config.field as string)}`;
    case "time_after_date":
      return `${config.days} days after ${formatFieldName(config.field as string)}`;
    case "time_in_stage":
      return `In "${config.stage_value}" for ${config.days_threshold}+ days`;
    case "sentiment_threshold":
      return `Sentiment ${formatOperator(config.operator as string)} ${config.value}`;
    case "severity_threshold":
      return `Severity ${formatOperator(config.operator as string)} ${config.value}`;
    case "affect_threshold":
      return `Affect ${formatOperator(config.operator as string)} ${config.value}`;
    case "field_equals":
      return `${config.field} = "${config.value}"`;
    case "field_not_equals":
      return `${config.field} != "${config.value}"`;
    case "field_comparison":
      return `${config.field} ${formatOperator(config.operator as string)} ${config.value}`;
    default:
      return type;
  }
}

function formatFieldName(field: string): string {
  return field
    .replace(/_/g, " ")
    .replace(/\b\w/g, (l) => l.toUpperCase());
}

function formatOperator(op: string): string {
  const ops: Record<string, string> = {
    lte: "≤",
    lt: "<",
    gte: "≥",
    gt: ">",
    eq: "=",
  };
  return ops[op] || op;
}

export const dateFieldOptions: Record<TriggerEntityType, { value: string; label: string }[]> = {
  company: [
    { value: "term_end_date", label: "Renewal Date (from opportunities)" },
    { value: "next_cs_meeting_date", label: "Next CS Meeting" },
    { value: "created_at", label: "Account Created" },
  ],
  opportunity: [
    { value: "term_end_date", label: "Term End Date" },
    { value: "close_date", label: "Close Date" },
  ],
  interaction: [
    { value: "occurred_at", label: "Interaction Date" },
  ],
};

export const lifecycleStages = [
  { value: "Evaluation", label: "Evaluation" },
  { value: "Onboarding", label: "Onboarding" },
  { value: "Adoption", label: "Adoption" },
  { value: "Expansion", label: "Expansion" },
  { value: "Renewal", label: "Renewal" },
  { value: "Churned", label: "Churned" },
];
