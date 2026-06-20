import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Mail, Phone, User, Star, Building2 } from "lucide-react";
import type { Contact } from "@/api/types";

const roleColors: Record<string, string> = {
  "Decision Maker": "bg-purple-100 text-purple-800",
  "Technical Champion": "bg-blue-100 text-blue-800",
  "End User": "bg-gray-100 text-gray-800",
  "Executive Sponsor": "bg-amber-100 text-amber-800",
  Influencer: "bg-green-100 text-green-800",
  Evaluator: "bg-cyan-100 text-cyan-800",
};

interface ContactDetailProps {
  contact: Contact;
}

export function ContactDetail({ contact }: ContactDetailProps) {
  return (
    <div className="space-y-6">
      {/* Header with avatar */}
      <div className="flex items-start gap-4">
        <div className="h-14 w-14 rounded-full bg-primary/10 flex items-center justify-center">
          <User className="h-7 w-7 text-primary" />
        </div>
        <div className="flex-1">
          <div className="flex items-center gap-2">
            <h3 className="font-semibold text-lg">
              {contact.firstName} {contact.lastName}
            </h3>
            {contact.isPrimary && (
              <Star className="h-4 w-4 text-primary fill-primary" />
            )}
          </div>
          <p className="text-sm text-muted-foreground">{contact.title}</p>
          {contact.role && (
            <Badge className={`mt-1 ${roleColors[contact.role] || "bg-gray-100"}`}>
              {contact.role}
            </Badge>
          )}
        </div>
      </div>

      {/* Actions */}
      <div className="flex gap-2">
        {contact.email && (
          <Button variant="outline" size="sm" asChild>
            <a href={`mailto:${contact.email}`}>
              <Mail className="h-4 w-4 mr-2" />
              Email
            </a>
          </Button>
        )}
        {contact.phone && (
          <Button variant="outline" size="sm" asChild>
            <a href={`tel:${contact.phone}`}>
              <Phone className="h-4 w-4 mr-2" />
              Call
            </a>
          </Button>
        )}
      </div>

      {/* Details */}
      <div className="space-y-4">
        <h4 className="text-sm font-medium text-muted-foreground">
          Contact Information
        </h4>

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

        {contact.companyName && (
          <div className="flex items-start gap-3">
            <Building2 className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Company</p>
              <p className="text-sm">{contact.companyName}</p>
            </div>
          </div>
        )}
      </div>

      {/* Metadata */}
      <div className="pt-4 border-t space-y-2">
        <p className="text-xs text-muted-foreground">
          Created: {new Date(contact.createdAt).toLocaleDateString()}
        </p>
        <p className="text-xs text-muted-foreground">
          Updated: {new Date(contact.updatedAt).toLocaleDateString()}
        </p>
        <p className="text-xs text-muted-foreground font-mono">
          SF ID: {contact.sourceId}
        </p>
      </div>
    </div>
  );
}
