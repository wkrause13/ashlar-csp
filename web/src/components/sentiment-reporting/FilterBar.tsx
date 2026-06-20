import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { X } from "lucide-react";

interface FilterBarProps {
  timeWindow: number;
  onTimeWindowChange: (window: number) => void;
  sourceTypes: string[];
  onSourceTypesChange: (types: string[]) => void;
  onReset: () => void;
}

const AVAILABLE_SOURCES = [
  { value: "zendesk_comment", label: "Zendesk" },
  { value: "gong_call", label: "Gong Calls" },
  { value: "gmail_email", label: "Emails" },
  { value: "calendar_event", label: "Meetings" },
  { value: "activity_log", label: "Activities" },
];

export function FilterBar({
  timeWindow,
  onTimeWindowChange,
  sourceTypes,
  onSourceTypesChange,
  onReset,
}: FilterBarProps) {
  const toggleSourceType = (type: string) => {
    if (sourceTypes.includes(type)) {
      onSourceTypesChange(sourceTypes.filter((t) => t !== type));
    } else {
      onSourceTypesChange([...sourceTypes, type]);
    }
  };

  const hasActiveFilters =
    sourceTypes.length > 0 || timeWindow !== 90;

  return (
    <div className="flex flex-wrap items-center gap-3 p-4 bg-muted/30 rounded-lg border border-border/50">
      {/* Time Window */}
      <Select
        value={timeWindow.toString()}
        onValueChange={(v) => onTimeWindowChange(parseInt(v))}
      >
        <SelectTrigger className="w-[120px] h-9">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="30">30 days</SelectItem>
          <SelectItem value="60">60 days</SelectItem>
          <SelectItem value="90">90 days</SelectItem>
          <SelectItem value="180">6 months</SelectItem>
          <SelectItem value="365">1 year</SelectItem>
        </SelectContent>
      </Select>

      {/* Source Types */}
      <div className="flex items-center gap-2">
        <span className="text-xs text-muted-foreground">Sources:</span>
        {AVAILABLE_SOURCES.map((source) => {
          const isActive = sourceTypes.includes(source.value);
          return (
            <Badge
              key={source.value}
              variant={isActive ? "default" : "outline"}
              className="cursor-pointer"
              onClick={() => toggleSourceType(source.value)}
            >
              {source.label}
              {isActive && (
                <X className="h-3 w-3 ml-1" onClick={(e) => {
                  e.stopPropagation();
                  toggleSourceType(source.value);
                }} />
              )}
            </Badge>
          );
        })}
      </div>

      {/* Reset */}
      {hasActiveFilters && (
        <Button variant="ghost" size="sm" onClick={onReset}>
          Reset
        </Button>
      )}
    </div>
  );
}
