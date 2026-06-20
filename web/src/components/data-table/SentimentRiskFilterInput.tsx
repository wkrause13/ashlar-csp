import { memo, useCallback } from "react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { 
  RISK_CATEGORY_LABELS, 
  RISK_CATEGORY_VALUES, 
  RISK_CATEGORY_COLORS,
  TREND_CATEGORY_LABELS,
  TREND_CATEGORY_VALUES,
  TREND_CATEGORY_ICONS
} from "@/api/types";

interface SentimentRiskFilterInputProps {
  value: unknown;
  onChange: (value: unknown, customProps?: Record<string, unknown>) => void;
  condition: any; // Using any for simplicity as it's passed from FilterRule
}

export const SentimentRiskFilterInput = memo(function SentimentRiskFilterInput({
  value,
  onChange,
  condition,
}: SentimentRiskFilterInputProps) {
  // Extract sub-type (risk vs trend) and timeRange from condition or default
  const subType = (condition.subType as string) || "risk";
  const timeRange = condition.timeRange || 90;

  const handleSubTypeChange = useCallback((newSubType: string) => {
    onChange(value, { subType: newSubType });
  }, [value, onChange]);

  const handleCategoryChange = useCallback((newCategory: string) => {
    onChange(newCategory, { subType });
  }, [subType, onChange]);

  const handleTimeRangeChange = useCallback((newTimeRange: string) => {
    onChange(value, { subType, timeRange: parseInt(newTimeRange, 10) });
  }, [value, subType, onChange]);

  return (
    <div className="flex items-center gap-2">
      {/* Sub-type Selector: Risk vs Trend */}
      <Select value={subType} onValueChange={handleSubTypeChange}>
        <SelectTrigger className="w-[140px]">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="risk">Risk Category</SelectItem>
          <SelectItem value="trend">Trend Category</SelectItem>
        </SelectContent>
      </Select>

      {/* Category Selector */}
      <Select value={value as string} onValueChange={handleCategoryChange}>
        <SelectTrigger className="w-[160px]">
          <SelectValue placeholder="Select..." />
        </SelectTrigger>
        <SelectContent>
          {subType === "risk" ? (
            RISK_CATEGORY_VALUES.map((cat) => (
              <SelectItem key={cat} value={cat}>
                <div className="flex items-center gap-2">
                  <div 
                    className="w-2 h-2 rounded-full" 
                    style={{ backgroundColor: RISK_CATEGORY_COLORS[cat] }}
                  />
                  {RISK_CATEGORY_LABELS[cat]}
                </div>
              </SelectItem>
            ))
          ) : (
            TREND_CATEGORY_VALUES.map((cat) => (
              <SelectItem key={cat} value={cat}>
                <div className="flex items-center gap-2">
                  <span>{TREND_CATEGORY_ICONS[cat]}</span>
                  {TREND_CATEGORY_LABELS[cat]}
                </div>
              </SelectItem>
            ))
          )}
        </SelectContent>
      </Select>

      {/* Time Range Selector */}
      <Select value={timeRange.toString()} onValueChange={handleTimeRangeChange}>
        <SelectTrigger className="w-[140px]">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="30">Last 30 days</SelectItem>
          <SelectItem value="90">Last 90 days</SelectItem>
          <SelectItem value="180">Last 180 days</SelectItem>
          <SelectItem value="365">Last year</SelectItem>
          <SelectItem value="0">All time</SelectItem>
        </SelectContent>
      </Select>
    </div>
  );
});
