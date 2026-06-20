import { X } from "lucide-react";
import { cn } from "@/lib/utils";
import type { ActivityFilters } from "@/api/types";
import { ACTIVITY_TYPE_LABELS, DATE_PRESET_LABELS } from "./constants";

interface ActiveFilterChipsProps {
  filters: ActivityFilters;
  onRemove: (key: keyof ActivityFilters, value?: string) => void;
  onClearAll: () => void;
  contacts?: Map<string, string>;
  users?: Map<string, string>;
  className?: string;
}

export function ActiveFilterChips({
  filters,
  onRemove,
  onClearAll,
  contacts = new Map(),
  users = new Map(),
  className,
}: ActiveFilterChipsProps) {
  const chips: Array<{ key: string; label: string; onRemove: () => void }> = [];

  // Type filters
  for (const type of filters.types) {
    chips.push({
      key: `type-${type}`,
      label: ACTIVITY_TYPE_LABELS[type],
      onRemove: () => onRemove("types", type),
    });
  }

  // Contact filters
  for (const contactId of filters.contactIds) {
    const name = contacts.get(contactId) || contactId.slice(0, 8);
    chips.push({
      key: `contact-${contactId}`,
      label: name,
      onRemove: () => onRemove("contactIds", contactId),
    });
  }

  // User filters
  for (const userId of filters.userIds) {
    const name = users.get(userId) || userId.slice(0, 8);
    chips.push({
      key: `user-${userId}`,
      label: name,
      onRemove: () => onRemove("userIds", userId),
    });
  }

  // Date filter (only show chip if not the default "all" preset)
  if (filters.datePreset !== "all") {
    const dateLabel =
      filters.datePreset === "custom" && filters.dateFrom && filters.dateTo
        ? `${new Date(filters.dateFrom).toLocaleDateString()} - ${new Date(filters.dateTo).toLocaleDateString()}`
        : DATE_PRESET_LABELS[filters.datePreset];
    chips.push({
      key: "date",
      label: dateLabel,
      onRemove: () => onRemove("datePreset"),
    });
  }

  if (chips.length === 0) {
    return null;
  }

  return (
    <div className={cn("flex flex-wrap items-center gap-2 px-4 py-2 bg-muted/50 border-b", className)}>
      <span className="text-sm text-muted-foreground mr-2">Active filters:</span>

      {chips.map((chip) => (
        <button
          key={chip.key}
          onClick={chip.onRemove}
          className="inline-flex items-center gap-1 px-2 py-1 text-sm bg-card border rounded-md hover:bg-accent transition-colors"
        >
          {chip.label}
          <X className="w-3 h-3" />
        </button>
      ))}

      <button
        onClick={onClearAll}
        className="ml-auto text-sm text-primary hover:text-primary/80"
      >
        Clear all
      </button>
    </div>
  );
}
