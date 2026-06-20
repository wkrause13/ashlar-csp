import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Pin, PinOff, Loader2 } from "lucide-react";
import { api } from "@/api/client";
import { useQueryClient } from "@tanstack/react-query";

interface PinButtonProps {
  activityId: string;
  isPinned: boolean;
  size?: "sm" | "default" | "lg" | "icon";
  variant?: "default" | "outline" | "ghost" | "secondary";
  className?: string;
}

export function PinButton({ 
  activityId, 
  isPinned: initialIsPinned, 
  size = "sm",
  variant = "outline",
  className,
}: PinButtonProps) {
  const queryClient = useQueryClient();
  const [isPinned, setIsPinned] = useState(initialIsPinned);
  const [isPinning, setIsPinning] = useState(false);

  const handleTogglePin = async () => {
    setIsPinning(true);
    try {
      const newPinnedState = !isPinned;
      await api.setInteractionPinned(activityId, newPinnedState);
      setIsPinned(newPinnedState);
      // Invalidate activities queries to refresh the list
      queryClient.invalidateQueries({ queryKey: ["activities"] });
    } catch (error) {
      console.error("Failed to toggle pin:", error);
    } finally {
      setIsPinning(false);
    }
  };

  const PinIcon = isPinned ? PinOff : Pin;

  return (
    <Button
      variant={isPinned ? "secondary" : variant}
      size={size}
      onClick={handleTogglePin}
      disabled={isPinning}
      className={className}
      title={isPinned ? "Unpin this activity" : "Pin this activity"}
    >
      {isPinning ? (
        <Loader2 className="h-4 w-4 animate-spin" />
      ) : (
        <PinIcon className="h-4 w-4" />
      )}
      {size !== "icon" && (
        <span className="ml-2">{isPinned ? "Unpin" : "Pin"}</span>
      )}
    </Button>
  );
}
