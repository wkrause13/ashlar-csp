import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Calendar,
  Clock,
  MapPin,
  Video,
  ExternalLink,
  User,
  Users,
  Loader2,
  AlertCircle,
} from "lucide-react";
import { useNavigate } from "react-router-dom";
import type { Activity, SurfaceContext } from "@/api/types";
import { PinButton } from "./PinButton";
import { AskAIButton } from "./AskAIButton";
import { GoalLinkControl } from "./GoalLinkControl";
import { buildGoalActivityLinkTarget } from "./goalLinkTarget";

interface Attendee {
  email: string;
  displayName?: string;
  responseStatus?: string;
  isOrganizer: boolean;
  isSelf: boolean;
  endUserId?: string;
  endUserName?: string;
}

interface CalendarEventModalProps {
  companyId?: string;
  activity: Activity | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isLoading?: boolean;
  isError?: boolean;
  onAskAIAboutSurface?: (surface: SurfaceContext) => void;
}

export function CalendarEventModal({
  companyId,
  activity,
  open,
  onOpenChange,
  isLoading,
  isError,
  onAskAIAboutSurface,
}: CalendarEventModalProps) {
  const navigate = useNavigate();
  const goalLinkTarget = buildGoalActivityLinkTarget(activity);

  // Show error state when fetching the activity failed
  if (isError) {
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-md">
          <div className="flex flex-col items-center justify-center py-8 text-center">
            <div className="h-12 w-12 rounded-full bg-red-100 flex items-center justify-center mb-4">
              <AlertCircle className="h-6 w-6 text-red-600" />
            </div>
            <DialogTitle className="text-lg font-semibold mb-2">
              Event Not Found
            </DialogTitle>
            <p className="text-sm text-muted-foreground">
              This calendar event could not be loaded. It may have been deleted or moved.
            </p>
            <Button
              variant="outline"
              className="mt-4"
              onClick={() => onOpenChange(false)}
            >
              Close
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    );
  }

  // Show loading state when modal should be open but data is not yet available
  if (!activity || isLoading) {
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-2xl max-h-[80vh] overflow-hidden flex flex-col">
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        </DialogContent>
      </Dialog>
    );
  }

  if (activity.type !== "meeting") {
    return null;
  }

  const metadata = activity.metadata as {
    location?: string;
    endTime?: string;
    isAllDay?: boolean;
    htmlLink?: string;
    hangoutLink?: string;
    attendees?: Attendee[];
  };

  const handleAttendeeClick = (endUserId: string) => {
    onOpenChange(false); // Close the modal
    navigate(`/contacts/${endUserId}`);
  };

  const formatDateTime = (timestamp: string, isAllDay?: boolean) => {
    const date = new Date(timestamp);
    if (isAllDay) {
      return date.toLocaleDateString(undefined, {
        weekday: "long",
        year: "numeric",
        month: "long",
        day: "numeric",
      });
    }
    return date.toLocaleString(undefined, {
      weekday: "short",
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  };

  const formatTimeRange = () => {
    const start = new Date(activity.timestamp);
    const end = metadata.endTime ? new Date(metadata.endTime) : null;

    if (metadata.isAllDay) {
      if (end) {
        const endDate = new Date(end);
        endDate.setDate(endDate.getDate() - 1); // All-day events end at midnight next day
        if (start.toDateString() === endDate.toDateString()) {
          return formatDateTime(activity.timestamp, true);
        }
        return `${start.toLocaleDateString(undefined, {
          month: "short",
          day: "numeric",
        })} - ${endDate.toLocaleDateString(undefined, {
          month: "short",
          day: "numeric",
          year: "numeric",
        })}`;
      }
      return formatDateTime(activity.timestamp, true);
    }

    const startTime = start.toLocaleTimeString(undefined, {
      hour: "2-digit",
      minute: "2-digit",
    });

    if (end) {
      const endTime = end.toLocaleTimeString(undefined, {
        hour: "2-digit",
        minute: "2-digit",
      });
      return `${startTime} - ${endTime}`;
    }

    return startTime;
  };

  const formatDate = () => {
    return new Date(activity.timestamp).toLocaleDateString(undefined, {
      weekday: "long",
      year: "numeric",
      month: "long",
      day: "numeric",
    });
  };

  const getResponseBadge = (status?: string) => {
    switch (status) {
      case "accepted":
        return <Badge variant="outline" className="text-xs bg-green-50 text-green-700 border-green-200">Accepted</Badge>;
      case "declined":
        return <Badge variant="outline" className="text-xs bg-red-50 text-red-700 border-red-200">Declined</Badge>;
      case "tentative":
        return <Badge variant="outline" className="text-xs bg-yellow-50 text-yellow-700 border-yellow-200">Maybe</Badge>;
      case "needsAction":
        return <Badge variant="outline" className="text-xs bg-gray-50 text-gray-700 border-gray-200">Pending</Badge>;
      default:
        return null;
    }
  };

  // Parse attendees, filtering out self only if they're also the organizer, sorted alphabetically
  const attendees = (metadata.attendees || [])
    .filter(a => !(a.isSelf && a.isOrganizer))
    .sort((a, b) => {
      const nameA = (a.displayName || a.endUserName || a.email).toLowerCase();
      const nameB = (b.displayName || b.endUserName || b.email).toLowerCase();
      return nameA.localeCompare(nameB);
    });


  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl max-h-[80vh] overflow-hidden flex flex-col">
        <DialogHeader>
          <div className="flex items-start gap-3">
            <div className="h-10 w-10 rounded-full bg-green-100 flex items-center justify-center shrink-0">
              <Calendar className="h-5 w-5 text-green-600" />
            </div>
            <div className="flex-1 min-w-0">
              <DialogTitle className="text-lg font-semibold leading-tight">
                {activity.title}
              </DialogTitle>
              <div className="flex items-center gap-2 mt-1">
                <Badge variant="secondary" className="text-xs">
                  {metadata.isAllDay ? "All Day" : "Meeting"}
                </Badge>
              </div>
            </div>
            <div className="flex items-center gap-2 shrink-0">
              {companyId && goalLinkTarget && (
                <GoalLinkControl companyId={companyId} target={goalLinkTarget} />
              )}
              {onAskAIAboutSurface && (
                <AskAIButton surface={{ sourceType: "calendar_event", recordId: activity.id, title: activity.title }} onAskAI={(s) => { onOpenChange(false); onAskAIAboutSurface(s); }} />
              )}
              <PinButton 
                activityId={activity.id} 
                isPinned={activity.pinned} 
                size="icon"
                variant="ghost"
              />
              {metadata.hangoutLink && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => window.open(metadata.hangoutLink, "_blank")}
                >
                  <Video className="h-4 w-4 mr-1" />
                  Join
                </Button>
              )}
              {metadata.htmlLink && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => window.open(metadata.htmlLink, "_blank")}
                >
                  <ExternalLink className="h-4 w-4 mr-1" />
                  Calendar
                </Button>
              )}
            </div>
          </div>
        </DialogHeader>

        {/* Event details */}
        <div className="space-y-4 py-4 flex-1 overflow-y-auto">
          {/* Date and time */}
          <div className="flex items-start gap-3">
            <Clock className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
            <div className="min-w-0">
              <p className="text-sm font-medium">{formatDate()}</p>
              <p className="text-sm text-muted-foreground">{formatTimeRange()}</p>
            </div>
          </div>

          {/* Location */}
          {metadata.location && (
            <div className="flex items-start gap-3">
              <MapPin className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div className="min-w-0">
                <p className="text-xs text-muted-foreground">Location</p>
                <p className="text-sm break-words">{metadata.location}</p>
              </div>
            </div>
          )}

          {/* Organizer */}
          {activity.userName && (
            <div className="flex items-start gap-3">
              <User className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div className="min-w-0">
                <p className="text-xs text-muted-foreground">Organizer</p>
                <p className="text-sm">{activity.userName}</p>
              </div>
            </div>
          )}

          {/* Attendees */}
          {attendees.length > 0 && (
            <div className="flex items-start gap-3">
              <Users className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
              <div className="min-w-0 flex-1">
                <p className="text-xs text-muted-foreground mb-2">Attendees ({attendees.length})</p>
                <div className="space-y-2">
                  {attendees.map((attendee, index) => {
                    const displayName = attendee.displayName || attendee.endUserName || attendee.email;
                    return (
                      <div key={`${attendee.email}-${index}`} className="flex items-center gap-2">
                        <div className={`h-6 w-6 rounded-full flex items-center justify-center text-xs font-medium shrink-0 ${
                          attendee.endUserId ? "bg-green-100 text-green-700" : "bg-blue-100 text-blue-700"
                        }`}>
                          {displayName.charAt(0).toUpperCase()}
                        </div>
                        <span
                          onClick={attendee.endUserId ? () => handleAttendeeClick(attendee.endUserId!) : undefined}
                          className={`text-sm truncate ${attendee.endUserId ? "hover:text-primary hover:underline cursor-pointer" : ""}`}
                        >
                          {displayName}
                        </span>
                        {attendee.isOrganizer && (
                          <Badge variant="outline" className="text-xs">Organizer</Badge>
                        )}
                        {getResponseBadge(attendee.responseStatus)}
                      </div>
                    );
                  })}
                </div>
              </div>
            </div>
          )}

          {/* Description */}
          {activity.description && (
            <div className="border-t pt-4">
              <p className="text-xs text-muted-foreground mb-2">Description</p>
              <div
                className="text-sm prose prose-sm max-w-none [&_a]:text-primary [&_a]:underline"
                dangerouslySetInnerHTML={{ __html: activity.description }}
              />
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
