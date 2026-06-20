import { Pin } from "lucide-react";
import { cn } from "@/lib/utils";

interface TimelineDateHeaderProps {
  label: string;
}

export function TimelineDateHeader({ label }: TimelineDateHeaderProps) {
  const isPinned = label === "Pinned";
  
  return (
    <div
      className={cn(
        "sticky top-0 z-10 bg-card/95 backdrop-blur",
        "py-2 px-4 text-sm font-medium",
        "border-b",
        isPinned 
          ? "text-amber-600 dark:text-amber-400 bg-amber-50/80 dark:bg-amber-950/30" 
          : "text-muted-foreground"
      )}
    >
      {isPinned ? (
        <span className="flex items-center gap-1.5">
          <Pin className="h-3.5 w-3.5 fill-current" />
          {label}
        </span>
      ) : (
        label
      )}
    </div>
  );
}
