import { Sparkles } from "lucide-react";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

interface AgentBadgeProps {
  createdByAgent?: string | null;
  lastEditedByAgent?: string | null;
  className?: string;
}

const agentDisplayName: Record<string, string> = {
  ai_chat: "in-app AI",
  mcp: "MCP agent",
};

function formatAgentName(raw: string): string {
  return agentDisplayName[raw] ?? raw;
}

export function AgentBadge({
  createdByAgent,
  lastEditedByAgent,
  className,
}: AgentBadgeProps) {
  const created = createdByAgent ?? undefined;
  const lastEdited = lastEditedByAgent ?? undefined;
  if (!created && !lastEdited) return null;

  const lines: string[] = [];
  if (created) {
    lines.push(`Created by ${formatAgentName(created)}`);
  }
  if (lastEdited && lastEdited !== created) {
    lines.push(`Last edited by ${formatAgentName(lastEdited)}`);
  }

  return (
    <TooltipProvider delayDuration={200}>
      <Tooltip>
        <TooltipTrigger asChild>
          <span
            className={cn(
              "inline-flex items-center gap-1 rounded-full",
              "border border-primary/30 bg-primary/10 px-1.5 py-0.5",
              "text-[10px] font-medium uppercase tracking-wider text-primary",
              className,
            )}
            aria-label={lines.join(". ")}
          >
            <Sparkles className="h-2.5 w-2.5" />
            AI
          </span>
        </TooltipTrigger>
        <TooltipContent side="top" className="max-w-xs text-xs">
          {lines.map((line, idx) => (
            <div key={idx}>{line}</div>
          ))}
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}
