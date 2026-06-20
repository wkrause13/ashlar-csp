import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Ticket,
  User,
  Clock,
  Calendar,
  AlertTriangle,
  CheckCircle,
  CircleDot,
  Pause,
  ExternalLink,
} from "lucide-react";
import type { Ticket as TicketType, TicketStatus, TicketSeverity } from "@/api/types";

const statusConfig: Record<
  TicketStatus,
  { label: string; icon: React.ElementType; className: string }
> = {
  open: {
    label: "Open",
    icon: CircleDot,
    className: "bg-blue-100 text-blue-800",
  },
  in_progress: {
    label: "In Progress",
    icon: Clock,
    className: "bg-yellow-100 text-yellow-800",
  },
  waiting: {
    label: "Waiting",
    icon: Pause,
    className: "bg-gray-100 text-gray-800",
  },
  resolved: {
    label: "Resolved",
    icon: CheckCircle,
    className: "bg-green-100 text-green-800",
  },
  closed: {
    label: "Closed",
    icon: CheckCircle,
    className: "bg-gray-100 text-gray-600",
  },
};

const severityConfig: Record<TicketSeverity, { label: string; className: string }> = {
  low: { label: "Low", className: "bg-gray-100 text-gray-800" },
  medium: { label: "Medium", className: "bg-blue-100 text-blue-800" },
  high: { label: "High", className: "bg-orange-100 text-orange-800" },
  critical: { label: "Critical", className: "bg-red-100 text-red-800" },
};

interface TicketDetailProps {
  ticket: TicketType;
}

export function TicketDetail({ ticket }: TicketDetailProps) {
  const statusCfg = statusConfig[ticket.status];
  const severityCfg = severityConfig[ticket.severity];
  const StatusIcon = statusCfg.icon;

  const isHighSeverity = ticket.severity === "critical" || ticket.severity === "high";

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-start gap-4">
        <div
          className={`h-10 w-10 rounded flex items-center justify-center ${
            isHighSeverity ? "bg-red-100" : "bg-muted"
          }`}
        >
          <Ticket
            className={`h-5 w-5 ${isHighSeverity ? "text-red-600" : "text-muted-foreground"}`}
          />
        </div>
        <div className="flex-1">
          <h3 className="font-semibold">{ticket.subject}</h3>
          <div className="flex items-center gap-2 mt-2">
            <Badge className={`gap-1 ${statusCfg.className}`}>
              <StatusIcon className="h-3 w-3" />
              {statusCfg.label}
            </Badge>
            <Badge className={severityCfg.className}>
              {isHighSeverity && <AlertTriangle className="h-3 w-3 mr-1" />}
              {severityCfg.label}
            </Badge>
          </div>
        </div>
      </div>

      {/* Actions */}
      <div className="flex gap-2">
        <Button variant="outline" size="sm">
          <ExternalLink className="h-4 w-4 mr-2" />
          Ticketing System
        </Button>
      </div>

      {/* Description */}
      {ticket.description && (
        <div className="space-y-2">
          <h4 className="text-sm font-medium text-muted-foreground">
            Description
          </h4>
          <p className="text-sm">{ticket.description}</p>
        </div>
      )}

      {/* Details */}
      <div className="space-y-4">
        <h4 className="text-sm font-medium text-muted-foreground">Details</h4>

        <div className="flex items-start gap-3">
          <Calendar className="h-4 w-4 text-muted-foreground mt-0.5" />
          <div>
            <p className="text-xs text-muted-foreground">Created</p>
            <p className="text-sm">
              {new Date(ticket.createdAt).toLocaleString()}
            </p>
          </div>
        </div>

        {ticket.contactName && (
          <div className="flex items-start gap-3">
            <User className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Reported by</p>
              <p className="text-sm text-primary">{ticket.contactName}</p>
            </div>
          </div>
        )}

        {ticket.assigneeName && (
          <div className="flex items-start gap-3">
            <User className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Assigned to</p>
              <p className="text-sm">{ticket.assigneeName}</p>
            </div>
          </div>
        )}

        {ticket.resolvedAt && (
          <div className="flex items-start gap-3">
            <CheckCircle className="h-4 w-4 text-green-600 mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Resolved</p>
              <p className="text-sm">
                {new Date(ticket.resolvedAt).toLocaleString()}
              </p>
            </div>
          </div>
        )}
      </div>

      {/* Metadata */}
      <div className="pt-4 border-t space-y-2">
        <p className="text-xs text-muted-foreground">
          Last updated: {new Date(ticket.updatedAt).toLocaleString()}
        </p>
        <p className="text-xs text-muted-foreground font-mono">ID: {ticket.id}</p>
      </div>
    </div>
  );
}
