import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { ChevronDown } from "lucide-react";

type Account360PageSidebarProps = {
  subtitle: string;
  searchSlot: ReactNode;
  filtersSlot?: ReactNode;
  bodySlot: ReactNode;
  footerSlot?: ReactNode;
};

type Account360SidebarFilterSelectProps = {
  ariaLabel: string;
  value: string;
  onValueChange: (value: string) => void;
  options: Array<{ value: string; label: string }>;
  className?: string;
};

export function Account360PageSidebar({
  subtitle,
  searchSlot,
  filtersSlot,
  bodySlot,
  footerSlot,
}: Account360PageSidebarProps) {
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="border-b border-border/50 px-4 pt-5 pb-3">
        <Link to="/" className="group flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 ring-1 ring-violet-400/30 shadow-lg shadow-violet-500/20 transition-transform group-hover:scale-105">
            <span className="text-sm font-bold font-display text-background">C3</span>
          </div>
          <div>
            <div className="text-lg font-display font-semibold tracking-tight">Customer360</div>
            <p className="text-xs text-muted-foreground">{subtitle}</p>
          </div>
        </Link>
      </div>

      <div className="shrink-0 space-y-2 px-2 py-2">
        {searchSlot}
        {filtersSlot}
      </div>

      <div className="flex-1 min-h-0 px-2 pb-4">{bodySlot}</div>

      {footerSlot ? <div className="shrink-0 px-2 pb-3">{footerSlot}</div> : null}
    </div>
  );
}

export function Account360SidebarFilterSelect({
  ariaLabel,
  value,
  onValueChange,
  options,
  className,
}: Account360SidebarFilterSelectProps) {
  return (
    <div className={`relative ${className ?? ""}`.trim()}>
      <select
        aria-label={ariaLabel}
        value={value}
        onChange={(event) => onValueChange(event.target.value)}
        className="h-8 w-full appearance-none rounded-md border border-border/60 bg-muted/30 pl-2.5 pr-7 text-[11px] text-foreground transition-all duration-200 hover:border-border hover:bg-muted/50 focus:border-primary/40 focus:bg-muted/50 focus:outline-none focus:ring-2 focus:ring-primary/20 focus:shadow-[0_0_0_3px_hsla(263,70%,50%,0.08)]"
      >
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
      <ChevronDown className="pointer-events-none absolute right-2 top-1/2 h-3 w-3 -translate-y-1/2 text-muted-foreground" />
    </div>
  );
}
