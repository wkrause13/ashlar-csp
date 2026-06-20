import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { AlertTriangle, CheckCircle, Ticket, Phone, Mail, Calendar, FileText, ChevronRight } from "lucide-react";
import { format } from "date-fns";
import { cn } from "@/lib/utils";
import type { ContactAtRisk } from "@/api/types";

interface AtRiskContactsCardProps {
  contacts: ContactAtRisk[];
  selectedContactEmail: string | null;
  onSelectContact: (email: string | null) => void;
}

const SOURCE_ICONS: Record<string, React.ElementType> = {
  zendesk_comment: Ticket,
  gong_call: Phone,
  gmail_email: Mail,
  calendar_event: Calendar,
  activity_log: FileText,
};

function getInitials(name: string): string {
  if (!name) return "?";
  const parts = name.split(/[\s@]+/).filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  return name.slice(0, 2).toUpperCase();
}

export function AtRiskContactsCard({
  contacts,
  selectedContactEmail,
  onSelectContact,
}: AtRiskContactsCardProps) {
  if (contacts.length === 0) {
    return (
      <Card>
        <CardHeader className="pb-2">
          <div className="flex items-center gap-2">
            <CheckCircle className="h-5 w-5 text-emerald-500" />
            <CardTitle className="text-base font-medium">At-Risk Contacts</CardTitle>
          </div>
        </CardHeader>
        <CardContent>
          <div className="flex flex-col items-center justify-center py-8 text-center">
            <div className="p-3 bg-emerald-500/10 rounded-full mb-3">
              <CheckCircle className="h-6 w-6 text-emerald-500" />
            </div>
            <p className="text-sm font-medium">No at-risk contacts</p>
            <p className="text-xs text-muted-foreground mt-1">
              All interactions in this period were neutral or positive.
            </p>
          </div>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card className="border-l-[3px] border-l-rose-500">
      <CardHeader className="pb-2">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <AlertTriangle className="h-5 w-5 text-rose-500" />
            <CardTitle className="text-base font-medium">At-Risk Contacts</CardTitle>
          </div>
          <Badge variant="secondary" className="bg-rose-500/10 text-rose-600 border-rose-500/20">
            {contacts.length}
          </Badge>
        </div>
        <p className="text-xs text-muted-foreground">
          Contacts with negative sentiment this period
          {selectedContactEmail && (
            <button
              onClick={() => onSelectContact(null)}
              className="ml-2 text-rose-600 hover:underline"
            >
              Clear filter
            </button>
          )}
        </p>
      </CardHeader>
      <CardContent className="p-0">
        <div className="divide-y divide-dashed divide-border">
          {contacts.map((contact) => {
            const isSelected = selectedContactEmail === contact.contact_email;
            const displayName = contact.contact_name || contact.contact_email || "Unknown Contact";

            return (
              <div
                key={contact.contact_email}
                onClick={() => onSelectContact(isSelected ? null : contact.contact_email)}
                className={cn(
                  "flex items-center gap-3 p-4 cursor-pointer transition-all",
                  "hover:bg-muted/30 hover:-translate-y-px hover:shadow-sm",
                  isSelected && "bg-rose-50 dark:bg-rose-950/20"
                )}
              >
                {/* Avatar */}
                <div className={cn(
                  "flex-shrink-0 w-10 h-10 rounded-full flex items-center justify-center text-sm font-medium",
                  "bg-rose-500/10 text-rose-600 ring-2 ring-rose-500/20"
                )}>
                  {getInitials(displayName)}
                </div>

                {/* Contact Info */}
                <div className="flex-1 min-w-0">
                  <p className="text-sm font-medium truncate">{displayName}</p>
                  <div className="flex items-center gap-2 mt-0.5">
                    <span className="text-xs text-muted-foreground">
                      {format(new Date(contact.last_negative_at), "MMM d")}
                    </span>
                    <span className="text-muted-foreground">·</span>
                    <div className="flex items-center gap-1">
                      {contact.sources.map((source) => {
                        const Icon = SOURCE_ICONS[source] || FileText;
                        return (
                          <Icon
                            key={source}
                            className="h-3 w-3 text-muted-foreground"
                          />
                        );
                      })}
                    </div>
                  </div>
                </div>

                {/* Count Badge */}
                <Badge
                  variant="secondary"
                  className="bg-rose-500/10 text-rose-600 border-rose-500/20 font-medium"
                >
                  -{contact.negative_count}
                </Badge>

                {/* Chevron */}
                <ChevronRight className="h-4 w-4 text-muted-foreground" />
              </div>
            );
          })}
        </div>
      </CardContent>
    </Card>
  );
}
