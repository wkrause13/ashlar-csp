import { useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MarkdownTextarea } from "@/components/ui/markdown-textarea";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import {
  Search,
  Mail,
  Phone,
  Star,
  User,
  ChevronLeft,
  ChevronRight,
  PhoneCall,
  Calendar,
  Activity,
  Ticket,
  Plus,
  Loader2,
  Users,
  MoreHorizontal,
} from "lucide-react";
import { useAccountContext } from "../AccountLayout";
import { api } from "@/api/client";
import { TeamCard } from "../TeamCard";
import { SuggestionCard } from "../SuggestionCard";
import { CreateContactDialog } from "../CreateContactDialog";
import { EditContactDialog } from "../EditContactDialog";
import type {
  AccountTeam,
  ContactWithActivity,
  CreateTeamRequest,
  UpdateTeamRequest,
  EnvironmentSuggestion,
} from "@/api/types";

const roleColors: Record<string, string> = {
  "Decision Maker": "bg-purple-100 text-purple-800",
  "Technical Champion": "bg-blue-100 text-blue-800",
  "End User": "bg-gray-100 text-gray-800",
  "Executive Sponsor": "bg-amber-100 text-amber-800",
  Influencer: "bg-green-100 text-green-800",
  Evaluator: "bg-cyan-100 text-cyan-800",
};

const TEAM_SUGGESTION_TYPES = new Set([
  "create_team",
  "update_team",
  "add_team_member",
  "remove_team_member",
  "link_team_environment",
  "unlink_team_environment",
]);

const PAGE_SIZE = 25;

export function PeopleTab() {
  const { company } = useAccountContext();
  const navigate = useNavigate();
  const [searchQuery, setSearchQuery] = useState("");
  const [page, setPage] = useState(0);
  const [createTeamOpen, setCreateTeamOpen] = useState(false);
  const [createContactOpen, setCreateContactOpen] = useState(false);
  const [editingTeam, setEditingTeam] = useState<string | null>(null);
  const [addingMemberToTeam, setAddingMemberToTeam] = useState<string | null>(null);
  const [selectedMemberIds, setSelectedMemberIds] = useState<Set<string>>(new Set());
  const [memberSearchQuery, setMemberSearchQuery] = useState("");
  const [newTeam, setNewTeam] = useState<CreateTeamRequest>({
    name: "",
    function: "",
    description: "",
  });
  const [approvingSuggestionId, setApprovingSuggestionId] = useState<
    string | null
  >(null);
  const [dismissingSuggestionId, setDismissingSuggestionId] = useState<
    string | null
  >(null);

  const queryClient = useQueryClient();

  // Fetch contacts
  const { data: contactsData } = useQuery({
    queryKey: ["company-contacts", company.id, page],
    queryFn: () => api.getCompanyContacts(company.id, PAGE_SIZE, page * PAGE_SIZE),
    enabled: !!company.id,
  });

  // Fetch teams
  const { data: teams, isLoading: teamsLoading } = useQuery({
    queryKey: ["company-teams", company.id],
    queryFn: () => api.getCompanyTeams(company.id),
    enabled: !!company.id,
  });

  // Fetch team suggestions
  const { data: teamSuggestions } = useQuery({
    queryKey: ["company-suggestions", company.id, "team"],
    queryFn: () => api.getCompanySuggestions(company.id, "team"),
    enabled: !!company.id,
  });

  // Fetch sentiment trends (includes at-risk contacts with negative interaction counts)
  const { data: sentimentData } = useQuery({
    queryKey: ["company-sentiment-trends", company.id],
    queryFn: () =>
      api.getSentimentTrends(company.id, {
        window: 90,
      }),
    enabled: !!company.id,
  });

  const contacts = contactsData?.data ?? [];

  // Filter contacts by search
  const filteredContacts = useMemo(() => {
    if (!searchQuery) return contacts;
    const search = searchQuery.toLowerCase();
    return contacts.filter(
      (c) =>
        c.firstName?.toLowerCase().includes(search) ||
        c.lastName?.toLowerCase().includes(search) ||
        c.email?.toLowerCase().includes(search) ||
        c.title?.toLowerCase().includes(search) ||
        c.role?.toLowerCase().includes(search)
    );
  }, [contacts, searchQuery]);

  const primaryContact = contacts.find((c) => c.isPrimary);

  // Pagination calculations
  const totalContacts = contactsData?.total ?? 0;
  const totalPages = Math.ceil(totalContacts / PAGE_SIZE);
  const startRecord = page * PAGE_SIZE + 1;
  const endRecord = Math.min((page + 1) * PAGE_SIZE, totalContacts);

  // Categorize suggestions: those targeting a specific team vs general team suggestions
  const pendingSuggestions = useMemo(() => {
    if (!teamSuggestions) return { byTeamId: new Map<string, EnvironmentSuggestion[]>(), general: [] as EnvironmentSuggestion[] };

    const byTeamId = new Map<string, EnvironmentSuggestion[]>();
    const general: EnvironmentSuggestion[] = [];

    for (const s of teamSuggestions) {
      if (!TEAM_SUGGESTION_TYPES.has(s.suggestionType)) continue;
      if (s.status !== "pending") continue;

      if (s.targetId && s.suggestionType !== "create_team") {
        const existing = byTeamId.get(s.targetId) ?? [];
        existing.push(s);
        byTeamId.set(s.targetId, existing);
      } else {
        general.push(s);
      }
    }

    return { byTeamId, general };
  }, [teamSuggestions]);

  // Mutations
  const createTeamMutation = useMutation({
    mutationFn: (data: CreateTeamRequest) =>
      api.createTeam(company.id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-teams", company.id] });
      setCreateTeamOpen(false);
      setNewTeam({ name: "", function: "", description: "" });
    },
  });

  const deleteTeamMutation = useMutation({
    mutationFn: (teamId: string) => api.deleteTeam(teamId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-teams", company.id] });
    },
  });

  const updateTeamMutation = useMutation({
    mutationFn: ({ teamId, data }: { teamId: string; data: UpdateTeamRequest }) =>
      api.updateTeam(teamId, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-teams", company.id] });
      setEditingTeam(null);
      setCreateTeamOpen(false);
      setNewTeam({ name: "", function: "", description: "" });
    },
  });

  const addTeamMemberMutation = useMutation({
    mutationFn: async ({ teamId, contactIds }: { teamId: string; contactIds: string[] }) => {
      await Promise.all(
        contactIds.map((contactId) => api.addTeamMember(teamId, contactId))
      );
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-teams", company.id] });
      setAddingMemberToTeam(null);
      setSelectedMemberIds(new Set());
    },
  });

  const removeTeamMemberMutation = useMutation({
    mutationFn: ({ teamId, memberId }: { teamId: string; memberId: string }) =>
      api.removeTeamMember(teamId, memberId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-teams", company.id] });
    },
  });

  const updateTeamMemberRoleMutation = useMutation({
    mutationFn: ({ teamId, memberId, role }: { teamId: string; memberId: string; role: string | null }) =>
      api.updateTeamMember(teamId, memberId, role),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-teams", company.id] });
    },
  });

  const approveSuggestionMutation = useMutation({
    mutationFn: (suggestionId: string) => api.approveSuggestion(suggestionId),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-suggestions", company.id, "team"],
      });
      queryClient.invalidateQueries({
        queryKey: ["company-teams", company.id],
      });
      setApprovingSuggestionId(null);
    },
    onError: () => {
      setApprovingSuggestionId(null);
    },
  });

  const dismissSuggestionMutation = useMutation({
    mutationFn: (suggestionId: string) => api.dismissSuggestion(suggestionId),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["company-suggestions", company.id, "team"],
      });
      setDismissingSuggestionId(null);
    },
    onError: () => {
      setDismissingSuggestionId(null);
    },
  });

  const handleApproveSuggestion = (id: string) => {
    setApprovingSuggestionId(id);
    approveSuggestionMutation.mutate(id);
  };

  const handleDismissSuggestion = (id: string) => {
    setDismissingSuggestionId(id);
    dismissSuggestionMutation.mutate(id);
  };

  const handleEditTeam = (team: AccountTeam) => {
    setEditingTeam(team.id);
    setNewTeam({
      name: team.name,
      function: team.function || "",
      description: team.description || "",
    });
    setCreateTeamOpen(true);
  };

  const handleSubmitTeamForm = () => {
    if (!newTeam.name.trim()) return;
    if (editingTeam) {
      updateTeamMutation.mutate({
        teamId: editingTeam,
        data: {
          name: newTeam.name.trim(),
          function: newTeam.function?.trim() || undefined,
          description: (newTeam.description ?? "").trim(),
        },
      });
    } else {
      createTeamMutation.mutate({
        name: newTeam.name.trim(),
        function: newTeam.function?.trim() || undefined,
        description: (newTeam.description ?? "").trim(),
      });
    }
  };

  const handleAddMemberToTeam = (teamId: string) => {
    setAddingMemberToTeam(teamId);
    setSelectedMemberIds(new Set());
  };

  const handleSubmitAddMembers = () => {
    if (selectedMemberIds.size === 0 || !addingMemberToTeam) return;
    addTeamMemberMutation.mutate({
      teamId: addingMemberToTeam,
      contactIds: Array.from(selectedMemberIds),
    });
  };

  const toggleMemberSelection = (contactId: string) => {
    const newSelected = new Set(selectedMemberIds);
    if (newSelected.has(contactId)) {
      newSelected.delete(contactId);
    } else {
      newSelected.add(contactId);
    }
    setSelectedMemberIds(newSelected);
  };

  const handleRemoveTeamMember = (teamId: string, memberId: string) => {
    removeTeamMemberMutation.mutate({ teamId, memberId });
  };

  const handleUpdateMemberRole = (teamId: string, memberId: string, role: string | null) => {
    updateTeamMemberRoleMutation.mutate({ teamId, memberId, role });
  };

  const handleMemberClick = (contactId: string) => {
    navigate(`/contacts/${contactId}`);
  };

  const handleSentimentRiskClick = (contactEmail: string) => {
    const accountId = company.id;
    navigate(`/accounts/${accountId}/sentiment`, {
      state: { selectedContactEmail: contactEmail },
    });
  };

  const handleDeleteTeam = (teamId: string) => {
    deleteTeamMutation.mutate(teamId);
  };

  return (
    <div className="space-y-6">
      {/* Teams Section */}
      <div className="space-y-4">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold flex items-center gap-2">
            <Users className="h-4 w-4" />
            Teams
            {teams && teams.length > 0 && (
              <Badge variant="secondary" className="text-xs">
                {teams.length}
              </Badge>
            )}
          </h3>
          <Dialog open={createTeamOpen} onOpenChange={setCreateTeamOpen}>
            <DialogTrigger asChild>
              <Button variant="outline" size="sm" className="h-7 text-xs">
                <Plus className="h-3.5 w-3.5 mr-1" />
                Add Team
              </Button>
            </DialogTrigger>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>{editingTeam ? "Edit Team" : "Create Team"}</DialogTitle>
                <DialogDescription>
                  {editingTeam
                    ? "Update team information."
                    : "Add a new team to this account."}
                </DialogDescription>
              </DialogHeader>
              <div className="space-y-4 py-2">
                <div className="space-y-2">
                  <Label htmlFor="team-name">Name</Label>
                  <Input
                    id="team-name"
                    placeholder="e.g. Platform Engineering"
                    value={newTeam.name}
                    onChange={(e) =>
                      setNewTeam((prev) => ({ ...prev, name: e.target.value }))
                    }
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="team-function">Function</Label>
                  <Input
                    id="team-function"
                    placeholder="e.g. SRE, DevOps, Security"
                    value={newTeam.function ?? ""}
                    onChange={(e) =>
                      setNewTeam((prev) => ({
                        ...prev,
                        function: e.target.value,
                      }))
                    }
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="team-description">Description</Label>
                  <MarkdownTextarea
                    value={newTeam.description ?? ""}
                    onChange={(value) =>
                      setNewTeam((prev) => ({ ...prev, description: value }))
                    }
                    placeholder="Optional description about this team (supports markdown)"
                    showPreview={true}
                    editorLabel="Team description markdown editor"
                  />
                </div>
              </div>
              <DialogFooter>
                <Button
                  variant="outline"
                  onClick={() => {
                    setCreateTeamOpen(false);
                    setEditingTeam(null);
                    setNewTeam({ name: "", function: "", description: "" });
                  }}
                >
                  Cancel
                </Button>
                <Button
                  onClick={handleSubmitTeamForm}
                  disabled={
                    !newTeam.name.trim() ||
                    createTeamMutation.isPending ||
                    updateTeamMutation.isPending
                  }
                >
                  {(createTeamMutation.isPending ||
                    updateTeamMutation.isPending) && (
                    <Loader2 className="h-4 w-4 animate-spin mr-1" />
                  )}
                  {editingTeam ? "Save" : "Create"}
                </Button>
              </DialogFooter>
            </DialogContent>
          </Dialog>
        </div>

        {/* General team suggestions (e.g. create_team) */}
        {pendingSuggestions.general.length > 0 && (
          <div className="space-y-2">
            {pendingSuggestions.general.map((suggestion) => (
              <SuggestionCard
                key={suggestion.id}
                suggestion={suggestion}
                onApprove={handleApproveSuggestion}
                onDismiss={handleDismissSuggestion}
                isApproving={approvingSuggestionId === suggestion.id}
                isDismissing={dismissingSuggestionId === suggestion.id}
              />
            ))}
          </div>
        )}

        {/* Team cards grid */}
        {teamsLoading ? (
          <div className="flex items-center justify-center py-8">
            <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
          </div>
        ) : teams && teams.length > 0 ? (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {teams.map((team) => (
              <TeamCard
                key={team.id}
                team={team}
                contacts={contacts}
                atRiskContacts={sentimentData?.contacts_at_risk || []}
                suggestions={pendingSuggestions.byTeamId.get(team.id)}
                onEdit={handleEditTeam}
                onDelete={handleDeleteTeam}
                onAddMember={handleAddMemberToTeam}
                onRemoveMember={handleRemoveTeamMember}
                onUpdateMemberRole={handleUpdateMemberRole}
                onMemberClick={handleMemberClick}
                onSentimentRiskClick={handleSentimentRiskClick}
                onApproveSuggestion={handleApproveSuggestion}
                onDismissSuggestion={handleDismissSuggestion}
                approvingSuggestionId={approvingSuggestionId}
                dismissingSuggestionId={dismissingSuggestionId}
              />
            ))}
          </div>
        ) : (
          <Card>
            <CardContent className="py-6">
              <p className="text-sm text-muted-foreground text-center">
                No teams defined for this account yet.
              </p>
            </CardContent>
          </Card>
        )}
      </div>

      {/* Primary Contact Card */}
      {primaryContact && (
        <Card className="border-primary/20 bg-primary/5">
          <CardHeader className="pb-3">
            <div className="flex items-center gap-2">
              <Star className="h-4 w-4 text-primary fill-primary" />
              <CardTitle className="text-base">Primary Contact</CardTitle>
            </div>
          </CardHeader>
          <CardContent>
            <div className="flex items-start gap-4">
              <div className="h-12 w-12 rounded-full bg-primary/10 flex items-center justify-center">
                <User className="h-6 w-6 text-primary" />
              </div>
              <div className="flex-1">
                <h3 className="font-semibold">
                  {primaryContact.firstName} {primaryContact.lastName}
                </h3>
                <p className="text-sm text-muted-foreground">
                  {primaryContact.title}
                </p>
                <div className="flex items-center gap-4 mt-2">
                  {primaryContact.email && (
                    <a
                      href={`mailto:${primaryContact.email}`}
                      className="flex items-center gap-1 text-sm text-primary hover:underline"
                    >
                      <Mail className="h-3.5 w-3.5" />
                      {primaryContact.email}
                    </a>
                  )}
                  {primaryContact.phone && (
                    <a
                      href={`tel:${primaryContact.phone}`}
                      className="flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
                    >
                      <Phone className="h-3.5 w-3.5" />
                      {primaryContact.phone}
                    </a>
                  )}
                </div>
              </div>
              {primaryContact.role && (
                <Badge
                  className={roleColors[primaryContact.role] || "bg-gray-100"}
                >
                  {primaryContact.role}
                </Badge>
              )}
            </div>
          </CardContent>
        </Card>
      )}

      {/* Contacts Table */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="text-base">All Contacts</CardTitle>
              <CardDescription>
                {totalContacts} contact
                {totalContacts !== 1 ? "s" : ""} at this account
              </CardDescription>
            </div>
            <Button
              variant="outline"
              size="sm"
              className="h-7 text-xs"
              onClick={() => setCreateContactOpen(true)}
            >
              <Plus className="h-3.5 w-3.5 mr-1" />
              Add Contact
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          <div className="relative w-72 mb-4">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
            <Input
              placeholder="Search contacts..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="pl-10"
            />
          </div>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>Title</TableHead>
                <TableHead>Email</TableHead>
                <TableHead>Support Contact</TableHead>
                <TableHead>Activity</TableHead>
                <TableHead className="w-20">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filteredContacts.map((contact) => (
                <ContactRow key={contact.id} contact={contact} />
              ))}
              {filteredContacts.length === 0 && (
                <TableRow>
                  <TableCell
                    colSpan={6}
                    className="text-center text-muted-foreground py-8"
                  >
                    No contacts found
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>

          {/* Pagination Controls */}
          {totalPages > 1 && (
            <div className="flex items-center justify-between mt-4 pt-4 border-t">
              <div className="text-sm text-muted-foreground">
                Showing {startRecord} to {endRecord} of {totalContacts} contacts
              </div>
              <div className="flex items-center gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setPage((p) => Math.max(0, p - 1))}
                  disabled={page === 0}
                >
                  <ChevronLeft className="h-4 w-4 mr-1" />
                  Previous
                </Button>
                <span className="text-sm text-muted-foreground">
                  Page {page + 1} of {totalPages}
                </span>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setPage((p) => Math.min(totalPages - 1, p + 1))}
                  disabled={page >= totalPages - 1}
                >
                  Next
                  <ChevronRight className="h-4 w-4 ml-1" />
                </Button>
              </div>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Create Contact Dialog */}
      <CreateContactDialog
        companyId={company.id}
        open={createContactOpen}
        onOpenChange={setCreateContactOpen}
        onSuccess={() => {
          setPage(0);
        }}
      />

      {/* Add Team Members Dialog */}
      <Dialog open={!!addingMemberToTeam} onOpenChange={(open) => {
        if (!open) {
          setAddingMemberToTeam(null);
          setMemberSearchQuery("");
          setSelectedMemberIds(new Set());
        }
      }}>
        <DialogContent className="max-h-[80vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Add Team Members</DialogTitle>
            <DialogDescription>
              Select one or more contacts to add to this team.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-2">
            <div className="space-y-2">
              <Label htmlFor="member-search">Search contacts</Label>
              <Input
                id="member-search"
                placeholder="Search by name or email..."
                value={memberSearchQuery}
                onChange={(e) => setMemberSearchQuery(e.target.value)}
              />
            </div>
            {selectedMemberIds.size > 0 && (
              <div className="space-y-2">
                <Label>Selected ({selectedMemberIds.size})</Label>
                <div className="flex flex-wrap gap-2">
                  {Array.from(selectedMemberIds).map((id) => {
                    const contact = contacts.find((c) => c.id === id);
                    if (!contact) return null;
                    return (
                      <div
                        key={id}
                        className="bg-primary text-primary-foreground px-2 py-1 rounded-md text-sm flex items-center gap-2"
                      >
                        {contact.firstName} {contact.lastName}
                        <button
                          onClick={() => toggleMemberSelection(id)}
                          className="ml-1 hover:opacity-80"
                        >
                          ×
                        </button>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}
            <div className="space-y-2 max-h-64 overflow-y-auto border border-input rounded-md">
              {(() => {
                const filtered = memberSearchQuery
                  ? contacts.filter(
                      (c) =>
                        c.firstName
                          ?.toLowerCase()
                          .includes(memberSearchQuery.toLowerCase()) ||
                        c.lastName
                          ?.toLowerCase()
                          .includes(memberSearchQuery.toLowerCase()) ||
                        c.email
                          ?.toLowerCase()
                          .includes(memberSearchQuery.toLowerCase())
                    )
                  : contacts;

                if (filtered.length === 0) {
                  return (
                    <div className="px-3 py-2 text-sm text-muted-foreground">
                      {memberSearchQuery
                        ? "No contacts found"
                        : "Type to search contacts"}
                    </div>
                  );
                }

                return filtered.map((contact) => (
                  <label
                    key={contact.id}
                    className="flex items-start gap-3 px-3 py-2 hover:bg-accent transition-colors cursor-pointer"
                  >
                    <Checkbox
                      checked={selectedMemberIds.has(contact.id)}
                      onCheckedChange={() => toggleMemberSelection(contact.id)}
                      className="mt-1"
                    />
                    <div className="flex-1 min-w-0">
                      <div className="font-medium">
                        {contact.firstName} {contact.lastName}
                      </div>
                      {contact.email && (
                        <div className="text-xs text-muted-foreground truncate">
                          {contact.email}
                        </div>
                      )}
                    </div>
                  </label>
                ));
              })()}
            </div>
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setAddingMemberToTeam(null);
                setMemberSearchQuery("");
                setSelectedMemberIds(new Set());
              }}
              disabled={addTeamMemberMutation.isPending}
            >
              Cancel
            </Button>
            <Button
              onClick={handleSubmitAddMembers}
              disabled={selectedMemberIds.size === 0 || addTeamMemberMutation.isPending}
            >
              {addTeamMemberMutation.isPending && (
                <Loader2 className="h-4 w-4 animate-spin mr-2" />
              )}
              Add {selectedMemberIds.size > 0 ? `${selectedMemberIds.size} ` : ""}Member
              {selectedMemberIds.size !== 1 ? "s" : ""}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

function isArchived(c: ContactWithActivity): boolean {
  return c.leadStatus === "Invalid" && c.disposition === "No longer at company";
}

function ContactRow({ contact }: { contact: ContactWithActivity }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { company } = useAccountContext();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);

  const archiveMutation = useMutation({
    mutationFn: () => api.archiveContact(contact.id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-contacts", company.id] });
      setConfirmOpen(false);
    },
    onError: (err) => {
      console.error("Failed to archive contact:", err);
    },
  });

  const archived = isArchived(contact);

  const handleRowClick = () => {
    navigate(`/contacts/${contact.id}`);
  };

  return (
    <>
      <TableRow className="cursor-pointer hover:bg-muted/50" onClick={handleRowClick}>
        <TableCell>
          <div className="flex items-center gap-3">
            <div className="h-8 w-8 rounded-full bg-muted flex items-center justify-center">
              <span className="text-xs font-medium">
                {contact.firstName?.charAt(0)}
                {contact.lastName?.charAt(0)}
              </span>
            </div>
            <div>
              <div className="flex items-center gap-2">
                <span className="font-medium">
                  {contact.firstName} {contact.lastName}
                </span>
                {contact.isPrimary && (
                  <Star className="h-3.5 w-3.5 text-primary fill-primary" />
                )}
                {archived && (
                  <Badge variant="secondary" className="text-xs">
                    Archived
                  </Badge>
                )}
              </div>
            </div>
          </div>
        </TableCell>
        <TableCell className="text-muted-foreground">
          {contact.title || "-"}
        </TableCell>
        <TableCell>
          {contact.email ? (
            <a
              href={`mailto:${contact.email}`}
              className="text-sm text-primary hover:underline"
              onClick={(e) => e.stopPropagation()}
            >
              {contact.email}
            </a>
          ) : (
            "-"
          )}
        </TableCell>
        <TableCell onClick={(e) => e.stopPropagation()}>
          <SupportContactCell contact={contact} />
        </TableCell>
        <TableCell>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <div className="flex items-center gap-2">
                  <div className="flex items-center gap-1">
                    <Activity className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="text-sm font-medium">{contact.totalActivityCount}</span>
                  </div>
                </div>
              </TooltipTrigger>
              <TooltipContent>
                <div className="text-xs space-y-1">
                  <div className="flex items-center gap-2">
                    <PhoneCall className="h-3 w-3" />
                    <span>{contact.gongCallCount} calls</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Mail className="h-3 w-3" />
                    <span>{contact.emailCount} emails</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Calendar className="h-3 w-3" />
                    <span>{contact.calendarEventCount} meetings</span>
                  </div>
                  <div className="flex items-center gap-2">
                    <Ticket className="h-3 w-3" />
                    <span>{contact.zendeskTicketCount} tickets</span>
                  </div>
                </div>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </TableCell>
        <TableCell onClick={(e) => e.stopPropagation()}>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon" className="h-8 w-8">
                <MoreHorizontal className="h-4 w-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onClick={() => navigate(`/contacts/${contact.id}`)}>
                Open details
              </DropdownMenuItem>
              {!archived && (
                <DropdownMenuItem onClick={() => setEditOpen(true)}>
                  Edit contact…
                </DropdownMenuItem>
              )}
              {!archived && (
                <DropdownMenuItem
                  className="text-destructive focus:text-destructive"
                  onSelect={(e) => {
                    e.preventDefault();
                    setConfirmOpen(true);
                  }}
                >
                  Archive contact…
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        </TableCell>
      </TableRow>

      <EditContactDialog
        contact={contact}
        companyId={company.id}
        open={editOpen}
        onOpenChange={setEditOpen}
      />

      <AlertDialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              Archive {contact.firstName} {contact.lastName}?
            </AlertDialogTitle>
            <AlertDialogDescription>
              This will set their Lead Status to &ldquo;Invalid&rdquo; and Disposition
              to &ldquo;No longer at company&rdquo; in Salesforce. This action
              cannot be undone from Customer360.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            {archiveMutation.isError && (
              <p className="text-xs text-destructive">
                Failed to archive. Please try again.
              </p>
            )}
            <AlertDialogCancel disabled={archiveMutation.isPending}>
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={(e) => {
                e.preventDefault();
                archiveMutation.mutate();
              }}
              disabled={archiveMutation.isPending}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {archiveMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                "Archive"
              )}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}

type SupportFlagKey =
  | "glooEdgeSupportContact"
  | "glooMeshSupportContact"
  | "fipsSupportContact"
  | "agentgatewaySupportContact"
  | "kagentSupportContact"
  | "agentregistrySupportContact";

const SUPPORT_FLAGS: { key: SupportFlagKey; label: string; short: string }[] = [
  { key: "glooEdgeSupportContact", label: "Gloo Edge Support Contact", short: "Gloo Edge" },
  { key: "glooMeshSupportContact", label: "Gloo Mesh Support Contact", short: "Gloo Mesh" },
  { key: "fipsSupportContact", label: "FIPS Support Contact", short: "FIPS" },
  { key: "agentgatewaySupportContact", label: "agentgateway Support Contact", short: "agentgateway" },
  { key: "kagentSupportContact", label: "kagent Support Contact", short: "kagent" },
  { key: "agentregistrySupportContact", label: "agentregistry Support Contact", short: "agentregistry" },
];

function SupportContactCell({ contact }: { contact: ContactWithActivity }) {
  const queryClient = useQueryClient();
  const { company } = useAccountContext();
  const [open, setOpen] = useState(false);

  const updateMutation = useMutation({
    mutationFn: (patch: Partial<Record<SupportFlagKey, boolean>>) =>
      api.updateContactSupportContacts(contact.id, patch),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company-contacts", company.id] });
    },
  });

  const activeBadges = SUPPORT_FLAGS.filter((f) => contact[f.key]);

  const handleToggle = (key: SupportFlagKey, value: boolean) => {
    updateMutation.mutate({ [key]: value } as Partial<Record<SupportFlagKey, boolean>>);
  };

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          type="button"
          onClick={(e) => e.stopPropagation()}
          className="flex flex-wrap gap-1 min-h-[1.5rem] min-w-[2rem] text-left rounded hover:bg-accent/50 px-1 py-0.5 -mx-1 -my-0.5"
          aria-label="Edit support contact flags"
        >
          {activeBadges.length === 0 ? (
            <span className="text-xs text-muted-foreground">-</span>
          ) : (
            activeBadges.map((f) => (
              <Badge key={f.key} variant="secondary" className="text-xs">
                {f.short}
              </Badge>
            ))
          )}
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-64"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <Label className="text-sm font-medium">Support Contacts</Label>
            {updateMutation.isPending && (
              <Loader2 className="h-3.5 w-3.5 animate-spin text-muted-foreground" />
            )}
          </div>
          <div className="space-y-2">
            {SUPPORT_FLAGS.map((f) => (
              <div key={f.key} className="flex items-center gap-2">
                <Checkbox
                  id={`${contact.id}-${f.key}`}
                  checked={contact[f.key]}
                  disabled={updateMutation.isPending}
                  onCheckedChange={(checked) =>
                    handleToggle(f.key, checked === true)
                  }
                />
                <Label
                  htmlFor={`${contact.id}-${f.key}`}
                  className="font-normal cursor-pointer text-sm"
                >
                  {f.label}
                </Label>
              </div>
            ))}
          </div>
          {updateMutation.isError && (
            <p className="text-xs text-destructive">
              Failed to update. Try again.
            </p>
          )}
        </div>
      </PopoverContent>
    </Popover>
  );
}
