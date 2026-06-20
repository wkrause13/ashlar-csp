import { useState, useEffect } from "react";
import { useNavigate, useParams, Link } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/api/client";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  ArrowLeft,
  Mail,
  Phone,
  Building2,
  User,
  Calendar,
  PhoneCall,
  MessageSquare,
  Loader2,
} from "lucide-react";
import type { Activity } from "@/api/types";
import { EmailModal } from "@/components/account/EmailModal";
import { CalendarEventModal } from "@/components/account/CalendarEventModal";
import { GongCallModal } from "@/components/account/GongCallModal";
import { useModalDeepLink } from "@/hooks/useModalDeepLink";

type ActivityFilter = "all" | "email" | "call" | "meeting";

export function ContactDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const [activityFilter, setActivityFilter] = useState<ActivityFilter>("all");

  // Deep link modal state
  const { modalType, itemId, highlightText, openModal, closeModal, isOpen } = useModalDeepLink();
  const [selectedEmail, setSelectedEmail] = useState<Activity | null>(null);
  const [selectedEvent, setSelectedEvent] = useState<Activity | null>(null);
  const [selectedCall, setSelectedCall] = useState<Activity | null>(null);

  const { data: contact, isLoading: contactLoading } = useQuery({
    queryKey: ["contact", id],
    queryFn: () => api.getContact(id!),
    enabled: !!id,
  });

  const { data: activitiesData, isLoading: activitiesLoading } = useQuery({
    queryKey: ["contact-activities", id, activityFilter],
    queryFn: () =>
      api.getContactActivities(
        id!,
        50,
        0,
        activityFilter === "all" ? undefined : activityFilter
      ),
    enabled: !!id,
  });

  const handleActivityClick = (activity: Activity) => {
    if (activity.type === "email") {
      setSelectedEmail(activity);
      openModal("email", activity.id);
    } else if (activity.type === "meeting") {
      setSelectedEvent(activity);
      openModal("meeting", activity.id);
    } else if (activity.type === "call") {
      setSelectedCall(activity);
      openModal("call", activity.id);
    }
  };

  // Handle deep link - find and select item when URL has modal params
  const activities = activitiesData?.activities || [];
  useEffect(() => {
    if (!itemId || !activities.length) return;

    if (modalType === "email") {
      const activity = activities.find((a) => a.id === itemId && a.type === "email");
      if (activity) setSelectedEmail(activity);
    } else if (modalType === "meeting") {
      const activity = activities.find((a) => a.id === itemId && a.type === "meeting");
      if (activity) setSelectedEvent(activity);
    } else if (modalType === "call") {
      const activity = activities.find((a) => a.id === itemId && a.type === "call");
      if (activity) setSelectedCall(activity);
    }
  }, [modalType, itemId, activities]);

  const formatDate = (timestamp: string) => {
    return new Date(timestamp).toLocaleDateString(undefined, {
      weekday: "short",
      month: "short",
      day: "numeric",
      year: "numeric",
    });
  };

  const formatTime = (timestamp: string) => {
    return new Date(timestamp).toLocaleTimeString(undefined, {
      hour: "2-digit",
      minute: "2-digit",
    });
  };

  const getActivityIcon = (type: string) => {
    switch (type) {
      case "email":
        return <Mail className="h-4 w-4" />;
      case "call":
        return <PhoneCall className="h-4 w-4" />;
      case "meeting":
        return <Calendar className="h-4 w-4" />;
      default:
        return <MessageSquare className="h-4 w-4" />;
    }
  };

  const getActivityColor = (type: string) => {
    switch (type) {
      case "email":
        return "bg-blue-100 text-blue-600";
      case "call":
        return "bg-purple-100 text-purple-600";
      case "meeting":
        return "bg-green-100 text-green-600";
      default:
        return "bg-gray-100 text-gray-600";
    }
  };

  if (contactLoading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
      </div>
    );
  }

  if (!contact) {
    return (
      <div className="text-muted-foreground p-6">Contact not found</div>
    );
  }

  const fullName = [contact.firstName, contact.lastName]
    .filter(Boolean)
    .join(" ") || "Unknown Contact";

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-center gap-4">
        <Button
          variant="ghost"
          size="icon"
          onClick={() => navigate(-1)}
        >
          <ArrowLeft className="h-4 w-4" />
        </Button>
        <div className="flex items-center gap-4">
          <div className="h-12 w-12 rounded-full bg-primary/10 flex items-center justify-center">
            <User className="h-6 w-6 text-primary" />
          </div>
          <div>
            <h2 className="text-2xl font-bold tracking-tight">{fullName}</h2>
            {contact.title && (
              <p className="text-muted-foreground">{contact.title}</p>
            )}
          </div>
        </div>
      </div>

      {/* Contact Info Card */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Contact Information</CardTitle>
        </CardHeader>
        <CardContent>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {contact.email && (
              <div className="flex items-start gap-3">
                <Mail className="h-4 w-4 text-muted-foreground mt-0.5" />
                <div>
                  <p className="text-xs text-muted-foreground">Email</p>
                  <a
                    href={`mailto:${contact.email}`}
                    className="text-sm text-primary hover:underline"
                  >
                    {contact.email}
                  </a>
                </div>
              </div>
            )}

            {contact.phone && (
              <div className="flex items-start gap-3">
                <Phone className="h-4 w-4 text-muted-foreground mt-0.5" />
                <div>
                  <p className="text-xs text-muted-foreground">Phone</p>
                  <a
                    href={`tel:${contact.phone}`}
                    className="text-sm hover:underline"
                  >
                    {contact.phone}
                  </a>
                </div>
              </div>
            )}

            {contact.company && (
              <div className="flex items-start gap-3">
                <Building2 className="h-4 w-4 text-muted-foreground mt-0.5" />
                <div>
                  <p className="text-xs text-muted-foreground">Company</p>
                  <Link
                    to={`/accounts/${contact.company.id}/overview`}
                    className="text-sm text-primary hover:underline"
                  >
                    {contact.company.name || "Unknown Company"}
                  </Link>
                </div>
              </div>
            )}
          </div>
        </CardContent>
      </Card>

      {/* Activity Feed */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="text-base">Activity Feed</CardTitle>
              <CardDescription>
                Emails, calls, and meetings with this contact
              </CardDescription>
            </div>
            <div className="flex gap-1">
              {(["all", "email", "call", "meeting"] as ActivityFilter[]).map(
                (filter) => (
                  <Button
                    key={filter}
                    variant={activityFilter === filter ? "secondary" : "ghost"}
                    size="sm"
                    onClick={() => setActivityFilter(filter)}
                    className="text-xs"
                  >
                    {filter === "all" ? "All" : filter.charAt(0).toUpperCase() + filter.slice(1) + "s"}
                  </Button>
                )
              )}
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {activitiesLoading ? (
            <div className="flex items-center justify-center py-8">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : activities.length === 0 ? (
            <div className="text-center py-8 text-muted-foreground">
              No activities found
            </div>
          ) : (
            <div className="space-y-3">
              {activities.map((activity) => (
                <div
                  key={activity.id}
                  className="flex items-start gap-3 p-3 rounded-lg hover:bg-muted/50 cursor-pointer transition-colors"
                  onClick={() => handleActivityClick(activity)}
                >
                  <div
                    className={`h-8 w-8 rounded-full flex items-center justify-center shrink-0 ${getActivityColor(
                      activity.type
                    )}`}
                  >
                    {getActivityIcon(activity.type)}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <p className="text-sm font-medium truncate">
                          {activity.title}
                        </p>
                        {activity.description && (
                          <p className="text-xs text-muted-foreground line-clamp-2 mt-0.5">
                            {activity.description}
                          </p>
                        )}
                      </div>
                      <div className="text-right shrink-0">
                        <p className="text-xs text-muted-foreground">
                          {formatDate(activity.timestamp)}
                        </p>
                        <p className="text-xs text-muted-foreground">
                          {formatTime(activity.timestamp)}
                        </p>
                      </div>
                    </div>
                    <div className="mt-1">
                      <Badge variant="secondary" className="text-xs">
                        {activity.type === "email"
                          ? "Email"
                          : activity.type === "call"
                          ? "Call"
                          : "Meeting"}
                      </Badge>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      {/* Modals */}
      <EmailModal
        companyId={contact.company?.id}
        activity={selectedEmail}
        open={isOpen("email")}
        onOpenChange={(open) => !open && closeModal()}
        highlightText={highlightText ?? undefined}
      />
      <CalendarEventModal
        companyId={contact.company?.id}
        activity={selectedEvent}
        open={isOpen("meeting")}
        onOpenChange={(open) => !open && closeModal()}
      />
      <GongCallModal
        companyId={contact.company?.id}
        activity={selectedCall}
        open={isOpen("call")}
        onOpenChange={(open) => !open && closeModal()}
        highlightText={highlightText ?? undefined}
      />
    </div>
  );
}
