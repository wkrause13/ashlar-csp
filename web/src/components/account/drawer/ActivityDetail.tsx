import { useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Phone,
  Mail,
  Calendar,
  MessageSquare,
  Hash,
  Ticket,
  Rocket,
  Pin,
  PinOff,
  User,
  Clock,
  CheckSquare,
  Loader2,
  Github,
} from "lucide-react";
import type { Activity, ActivityType } from "@/api/types";
import { api } from "@/api/client";

const activityConfig: Record<
  ActivityType,
  { label: string; icon: React.ElementType; className: string }
> = {
  // Legacy UI types
  call: {
    label: "Call",
    icon: Phone,
    className: "bg-green-100 text-green-800",
  },
  email: {
    label: "Email",
    icon: Mail,
    className: "bg-blue-100 text-blue-800",
  },
  meeting: {
    label: "Meeting",
    icon: Calendar,
    className: "bg-purple-100 text-purple-800",
  },
  note: {
    label: "Note",
    icon: MessageSquare,
    className: "bg-gray-100 text-gray-800",
  },
  slack: {
    label: "Slack",
    icon: Hash,
    className: "bg-pink-100 text-pink-800",
  },
  ticket: {
    label: "Ticket",
    icon: Ticket,
    className: "bg-orange-100 text-orange-800",
  },
  deploy: {
    label: "Deploy",
    icon: Rocket,
    className: "bg-cyan-100 text-cyan-800",
  },
  // Backend source types
  gmail_email: {
    label: "Gmail",
    icon: Mail,
    className: "bg-blue-100 text-blue-800",
  },
  gong_call: {
    label: "Gong Call",
    icon: Phone,
    className: "bg-green-100 text-green-800",
  },
  zendesk_comment: {
    label: "Zendesk",
    icon: Ticket,
    className: "bg-orange-100 text-orange-800",
  },
  calendar_event: {
    label: "Calendar",
    icon: Calendar,
    className: "bg-purple-100 text-purple-800",
  },
  activity_log: {
    label: "Activity Log",
    icon: MessageSquare,
    className: "bg-gray-100 text-gray-800",
  },
  zendesk_ticket: {
    label: "Zendesk Ticket",
    icon: Ticket,
    className: "bg-red-100 text-red-800",
  },
  github_issue: {
    label: "GitHub Issue",
    icon: Github,
    className: "bg-gray-100 text-gray-800",
  },
};

interface ActivityDetailProps {
  activity: Activity;
  onPinnedChange?: (activityId: string, isPinned: boolean) => void;
}

export function ActivityDetail({ activity, onPinnedChange }: ActivityDetailProps) {
  const config = activityConfig[activity.type];
  const Icon = config.icon;
  const [isPinned, setIsPinned] = useState(activity.pinned);
  const [isPinning, setIsPinning] = useState(false);

  const handleTogglePin = async () => {
    setIsPinning(true);
    try {
      const newPinnedState = !isPinned;
      await api.setInteractionPinned(activity.id, newPinnedState);
      setIsPinned(newPinnedState);
      onPinnedChange?.(activity.id, newPinnedState);
    } catch (error) {
      console.error("Failed to toggle pin:", error);
    } finally {
      setIsPinning(false);
    }
  };

  const PinIcon = isPinned ? PinOff : Pin;

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-start gap-4">
        <div className="h-10 w-10 rounded-full bg-muted flex items-center justify-center">
          <Icon className="h-5 w-5 text-muted-foreground" />
        </div>
        <div className="flex-1">
          <div className="flex items-center gap-2">
            <h3 className="font-semibold">{activity.title}</h3>
            {isPinned && (
              <Pin className="h-4 w-4 text-amber-500 fill-amber-500" />
            )}
          </div>
          <div className="flex items-center gap-2 mt-1">
            <Badge className={config.className}>{config.label}</Badge>
          </div>
        </div>
      </div>

      {/* Actions */}
      <div className="flex gap-2">
        <Button 
          variant={isPinned ? "secondary" : "outline"} 
          size="sm"
          onClick={handleTogglePin}
          disabled={isPinning}
        >
          {isPinning ? (
            <Loader2 className="h-4 w-4 mr-2 animate-spin" />
          ) : (
            <PinIcon className="h-4 w-4 mr-2" />
          )}
          {isPinned ? "Unpin" : "Pin"}
        </Button>
        <Button variant="outline" size="sm">
          <CheckSquare className="h-4 w-4 mr-2" />
          Create Follow-up
        </Button>
      </div>

      {/* Description */}
      {activity.description && (
        <div className="space-y-2">
          <h4 className="text-sm font-medium text-muted-foreground">
            Description
          </h4>
          <p className="text-sm">{activity.description}</p>
        </div>
      )}

      {/* Details */}
      <div className="space-y-4">
        <h4 className="text-sm font-medium text-muted-foreground">Details</h4>

        <div className="flex items-start gap-3">
          <Clock className="h-4 w-4 text-muted-foreground mt-0.5" />
          <div>
            <p className="text-xs text-muted-foreground">When</p>
            <p className="text-sm">
              {new Date(activity.timestamp).toLocaleString()}
            </p>
          </div>
        </div>

        {activity.userName && (
          <div className="flex items-start gap-3">
            <User className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Logged by</p>
              <p className="text-sm">{activity.userName}</p>
            </div>
          </div>
        )}

        {activity.contactName && (
          <div className="flex items-start gap-3">
            <User className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Contact</p>
              <p className="text-sm text-primary">{activity.contactName}</p>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
