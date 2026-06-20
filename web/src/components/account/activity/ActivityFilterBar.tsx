import { useState } from "react";
import { Filter } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";
import type { ActivityFilters, ActivityType, DatePreset } from "@/api/types";
import { FILTERABLE_ACTIVITY_TYPES, DATE_PRESET_LABELS } from "./constants";

interface ActivityFilterBarProps {
  filters: ActivityFilters;
  onFiltersChange: (filters: Partial<ActivityFilters>) => void;
  className?: string;
}

export function ActivityFilterBar({ filters, onFiltersChange, className }: ActivityFilterBarProps) {
  const [open, setOpen] = useState(false);

  const activeCount =
    (filters.types.length > 0 ? filters.types.length : 0) +
    (filters.contactIds.length > 0 ? 1 : 0) +
    (filters.userIds.length > 0 ? 1 : 0) +
    (filters.datePreset !== "all" ? 1 : 0);

  const toggleType = (type: ActivityType) => {
    const newTypes = filters.types.includes(type)
      ? filters.types.filter((t) => t !== type)
      : [...filters.types, type];
    onFiltersChange({ types: newTypes });
  };

  const setDatePreset = (preset: DatePreset) => {
    onFiltersChange({
      datePreset: preset,
      dateFrom: preset === "custom" ? filters.dateFrom : undefined,
      dateTo: preset === "custom" ? filters.dateTo : undefined,
    });
  };

  return (
    <div className={cn("flex items-center gap-2", className)}>
      <Button
        variant={activeCount > 0 ? "default" : "outline"}
        size="sm"
        onClick={() => setOpen(!open)}
      >
        <Filter className="w-4 h-4" />
        Filters
        {activeCount > 0 && (
          <span className="ml-1 px-1.5 py-0.5 text-xs bg-white/20 rounded-full">
            {activeCount}
          </span>
        )}
      </Button>

      {open && (
        <div className="absolute z-50 mt-2 w-80 p-4 bg-popover border rounded-md shadow-lg">
          <h3 className="font-medium mb-3 text-foreground">Activity Types</h3>
          <div className="space-y-2 mb-4">
            {FILTERABLE_ACTIVITY_TYPES.map(({ type, label }) => (
              <div key={type} className="flex items-center gap-2">
                <input
                  type="checkbox"
                  id={`type-${type}`}
                  checked={filters.types.includes(type)}
                  onChange={() => toggleType(type)}
                  className="rounded accent-primary"
                />
                <Label htmlFor={`type-${type}`} className="cursor-pointer text-sm">
                  {label}
                </Label>
              </div>
            ))}
          </div>

          <h3 className="font-medium mb-3 text-foreground">Date Range</h3>
          <div className="space-y-2">
            {Object.entries(DATE_PRESET_LABELS).map(([preset, label]) => (
              <div key={preset} className="flex items-center gap-2">
                <input
                  type="radio"
                  name="datePreset"
                  id={`date-${preset}`}
                  checked={filters.datePreset === preset}
                  onChange={() => setDatePreset(preset as DatePreset)}
                  className="accent-primary"
                />
                <Label htmlFor={`date-${preset}`} className="cursor-pointer text-sm">
                  {label}
                </Label>
              </div>
            ))}
          </div>

          {/* Custom date range inputs */}
          {filters.datePreset === "custom" && (
            <div className="mt-3 space-y-2 pl-5">
              <div className="space-y-1">
                <Label htmlFor="date-from" className="text-xs text-muted-foreground">
                  From
                </Label>
                <Input
                  type="date"
                  id="date-from"
                  value={filters.dateFrom?.split("T")[0] || ""}
                  onChange={(e) => {
                    const date = e.target.value;
                    onFiltersChange({
                      dateFrom: date ? `${date}T00:00:00Z` : undefined,
                    });
                  }}
                  className="h-8 text-sm"
                />
              </div>
              <div className="space-y-1">
                <Label htmlFor="date-to" className="text-xs text-muted-foreground">
                  To
                </Label>
                <Input
                  type="date"
                  id="date-to"
                  value={filters.dateTo?.split("T")[0] || ""}
                  onChange={(e) => {
                    const date = e.target.value;
                    onFiltersChange({
                      dateTo: date ? `${date}T23:59:59Z` : undefined,
                    });
                  }}
                  className="h-8 text-sm"
                />
              </div>
            </div>
          )}

          <button
            onClick={() => setOpen(false)}
            className="mt-4 w-full px-3 py-2 text-sm border rounded hover:bg-accent text-foreground"
          >
            Close
          </button>
        </div>
      )}
    </div>
  );
}
