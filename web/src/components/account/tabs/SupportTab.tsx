import { useMemo, useState, useCallback, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  Ticket,
  AlertTriangle,
  CheckCircle,
  Clock,
  CircleDot,
  Pause,
  ExternalLink,
  Loader2,
  Search,
} from "lucide-react";
import { useAccountContext } from "../AccountLayout";
import { api } from "@/api/client";
import type { ZendeskTicket } from "@/api/types";
import { TicketModal } from "../TicketModal";
import { useModalDeepLink } from "@/hooks/useModalDeepLink";

// Map Zendesk status to UI config
type UIStatus = "open" | "in_progress" | "waiting" | "resolved" | "closed";

const statusConfig: Record<
  UIStatus,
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

// Map Zendesk priority to UI severity
type UISeverity = "low" | "medium" | "high" | "critical";

const severityConfig: Record<UISeverity, { label: string; className: string }> =
  {
    low: { label: "Low", className: "bg-gray-100 text-gray-800" },
    medium: { label: "Medium", className: "bg-blue-100 text-blue-800" },
    high: { label: "High", className: "bg-orange-100 text-orange-800" },
    critical: { label: "Critical", className: "bg-red-100 text-red-800" },
  };

// Map Zendesk status to UI status
function mapZendeskStatus(status: string): UIStatus {
  switch (status) {
    case "new":
      return "open";
    case "open":
      return "in_progress";
    case "pending":
    case "hold":
      return "waiting";
    case "solved":
      return "resolved";
    case "closed":
      return "closed";
    default:
      return "open";
  }
}

// Map Zendesk priority to UI severity
function mapZendeskPriority(priority: string | null): UISeverity {
  switch (priority) {
    case "urgent":
      return "critical";
    case "high":
      return "high";
    case "normal":
      return "medium";
    case "low":
      return "low";
    default:
      return "medium";
  }
}

function formatAge(dateStr: string): string {
  const date = new Date(dateStr);
  const now = new Date();
  const diffDays = Math.floor((now.getTime() - date.getTime()) / 86400000);

  if (diffDays === 0) return "Today";
  if (diffDays === 1) return "1 day ago";
  if (diffDays < 7) return `${diffDays} days ago`;
  if (diffDays < 30) return `${Math.floor(diffDays / 7)} weeks ago`;
  return `${Math.floor(diffDays / 30)} months ago`;
}

export function SupportTab() {
  const { company, investigateTicket, askAIAboutSurface } = useAccountContext();
  const [statusFilter, setStatusFilter] = useState<string>("open");
  const [priorityFilter, setPriorityFilter] = useState<string>("all");
  const [selectedTicket, setSelectedTicket] = useState<ZendeskTicket | null>(null);

  // Deep link modal state
  const { modalType, itemId, openModal, closeModal, isOpen } = useModalDeepLink();

  const handleTicketClick = useCallback((ticket: ZendeskTicket) => {
    setSelectedTicket(ticket);
    openModal("ticket", ticket.id);
  }, [openModal]);

  // Fetch tickets from API
  const { data: tickets = [], isLoading } = useQuery({
    queryKey: ["companyTickets", company.id, statusFilter],
    queryFn: () => api.getCompanyTickets(company.id, 100, 0, statusFilter),
  });

  // Handle deep link - find and select ticket when URL has modal params
  useEffect(() => {
    if (modalType === "ticket" && itemId && tickets.length > 0) {
      const ticket = tickets.find((t) => t.id === itemId);
      if (ticket) setSelectedTicket(ticket);
    }
  }, [modalType, itemId, tickets]);

  // Filter tickets by priority
  const filteredTickets = useMemo(() => {
    if (priorityFilter === "all") return tickets;
    return tickets.filter((t) => {
      const severity = mapZendeskPriority(t.priority);
      return severity === priorityFilter;
    });
  }, [tickets, priorityFilter]);

  // Stats
  const openTickets = tickets.filter((t) =>
    ["new", "open", "pending", "hold"].includes(t.status)
  );
  const criticalTickets = openTickets.filter(
    (t) => t.priority === "urgent"
  );
  const highTickets = openTickets.filter((t) => t.priority === "high");
  const resolvedTickets = tickets.filter((t) =>
    ["solved", "closed"].includes(t.status)
  );

  return (
    <div className="space-y-6">
      {/* Stats cards */}
      <div className="grid gap-4 md:grid-cols-4">
        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <Ticket className="h-3.5 w-3.5" />
              Open Tickets
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">
              {isLoading ? "-" : openTickets.length}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <AlertTriangle className="h-3.5 w-3.5 text-red-600" />
              Critical
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-red-600">
              {isLoading ? "-" : criticalTickets.length}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <AlertTriangle className="h-3.5 w-3.5 text-orange-600" />
              High Priority
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-orange-600">
              {isLoading ? "-" : highTickets.length}
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <CheckCircle className="h-3.5 w-3.5 text-green-600" />
              Resolved
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">
              {isLoading ? "-" : resolvedTickets.length}
            </div>
          </CardContent>
        </Card>
      </div>

      {/* Tickets table */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="text-base">Support Tickets</CardTitle>
              <CardDescription>
                {isLoading
                  ? "Loading..."
                  : `${filteredTickets.length} ticket${filteredTickets.length !== 1 ? "s" : ""}`}
              </CardDescription>
            </div>
            <div className="flex items-center gap-2">
              <Select value={statusFilter} onValueChange={setStatusFilter}>
                <SelectTrigger className="w-28">
                  <SelectValue placeholder="Status" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="open">Open</SelectItem>
                  <SelectItem value="closed">Closed</SelectItem>
                  <SelectItem value="all">All</SelectItem>
                </SelectContent>
              </Select>
              <Select value={priorityFilter} onValueChange={setPriorityFilter}>
                <SelectTrigger className="w-28">
                  <SelectValue placeholder="Priority" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All</SelectItem>
                  <SelectItem value="critical">Critical</SelectItem>
                  <SelectItem value="high">High</SelectItem>
                  <SelectItem value="medium">Medium</SelectItem>
                  <SelectItem value="low">Low</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          {isLoading ? (
            <div className="flex items-center justify-center py-8">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Subject</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Priority</TableHead>
                  <TableHead>Requester</TableHead>
                  <TableHead>Created</TableHead>
                  <TableHead className="w-24">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {filteredTickets.map((ticket) => (
                  <TicketRow
                    key={ticket.id}
                    ticket={ticket}
                    onClick={handleTicketClick}
                    onInvestigate={(t) => {
                      company && investigateTicket({
                        subject: t.subject,
                        description: t.description || undefined,
                        product: company.productsInProduction?.[0] || undefined,
                        ticketId: t.id,
                      });
                    }}
                  />
                ))}
                {filteredTickets.length === 0 && (
                  <TableRow>
                    <TableCell
                      colSpan={6}
                      className="text-center text-muted-foreground py-8"
                    >
                      No tickets found
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <TicketModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        ticket={selectedTicket}
        open={isOpen("ticket")}
        onOpenChange={(open) => !open && closeModal()}
      />
    </div>
  );
}

interface TicketRowProps {
  ticket: ZendeskTicket;
  onClick: (ticket: ZendeskTicket) => void;
  onInvestigate: (ticket: ZendeskTicket) => void;
}

function TicketRow({ ticket, onClick, onInvestigate }: TicketRowProps) {
  const uiStatus = mapZendeskStatus(ticket.status);
  const uiSeverity = mapZendeskPriority(ticket.priority);
  const statusCfg = statusConfig[uiStatus];
  const severityCfg = severityConfig[uiSeverity];
  const StatusIcon = statusCfg.icon;

  const handleOpenInZendesk = (e: React.MouseEvent) => {
    e.stopPropagation();
    if (ticket.url) {
      window.open(ticket.url, "_blank");
    }
  };

  const handleRowClick = () => {
    onClick(ticket);
  };

  return (
    <TableRow className="cursor-pointer hover:bg-muted/50" onClick={handleRowClick}>
      <TableCell>
        <div>
          <span className="font-medium">{ticket.subject}</span>
          {ticket.description && (
            <p className="text-xs text-muted-foreground truncate max-w-md">
              {ticket.description}
            </p>
          )}
        </div>
      </TableCell>
      <TableCell>
        <Badge className={`gap-1 ${statusCfg.className}`}>
          <StatusIcon className="h-3 w-3" />
          {statusCfg.label}
        </Badge>
      </TableCell>
      <TableCell>
        <Badge className={severityCfg.className}>{severityCfg.label}</Badge>
      </TableCell>
      <TableCell className="text-muted-foreground">
        {ticket.requesterName || ticket.requesterEmail || "-"}
      </TableCell>
      <TableCell className="text-muted-foreground">
        {formatAge(ticket.createdAt)}
      </TableCell>
      <TableCell>
        <div className="flex items-center gap-1">
          <Button
            variant="ghost"
            size="icon"
            className="h-8 w-8"
            onClick={(e) => {
              e.stopPropagation();
              onInvestigate(ticket);
            }}
            title="Investigate with AI"
          >
            <Search className="h-4 w-4" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            className="h-8 w-8"
            onClick={handleOpenInZendesk}
            disabled={!ticket.url}
          >
            <ExternalLink className="h-4 w-4" />
          </Button>
        </div>
      </TableCell>
    </TableRow>
  );
}
