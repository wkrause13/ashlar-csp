import { cn } from "@/lib/utils";

interface LogicConnectorChipProps {
  value: "and" | "or";
  onChange: (value: "and" | "or") => void;
}

export function LogicConnectorChip({ value, onChange }: LogicConnectorChipProps) {
  const toggle = () => {
    onChange(value === "and" ? "or" : "and");
  };

  return (
    <div className="flex items-center justify-center py-2">
      <div className="flex items-center">
        <div className="h-6 w-px bg-border" />
        <button
          type="button"
          onClick={toggle}
          className={cn(
            "mx-2 px-3 py-1 rounded-full text-xs font-semibold uppercase tracking-wider",
            "border-2 transition-all duration-200",
            "hover:scale-105 active:scale-95",
            "focus:outline-none focus:ring-2 focus:ring-primary/50",
            value === "and"
              ? "border-blue-500/50 bg-blue-500/10 text-blue-600 dark:text-blue-400"
              : "border-amber-500/50 bg-amber-500/10 text-amber-600 dark:text-amber-400"
          )}
          title={`Click to switch to ${value === "and" ? "OR" : "AND"}`}
        >
          {value}
        </button>
        <div className="h-6 w-px bg-border" />
      </div>
    </div>
  );
}
