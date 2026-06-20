import { Button } from "@/components/ui/button";
import { Sparkles } from "lucide-react";
import type { SurfaceContext } from "@/api/types";

interface AskAIButtonProps {
  surface: SurfaceContext;
  onAskAI: (surface: SurfaceContext) => void;
}

export function AskAIButton({ surface, onAskAI }: AskAIButtonProps) {
  return (
    <Button
      variant="outline"
      size="sm"
      onClick={() => onAskAI(surface)}
      className="gap-1"
    >
      <Sparkles className="h-3.5 w-3.5" />
      Ask AI
    </Button>
  );
}
