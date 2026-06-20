import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Pencil, Star, Trash2, Users, Server, UserPlus, X } from "lucide-react";
import { cn } from "@/lib/utils";
import type { AccountTeam, ContactAtRisk, ContactWithActivity, EnvironmentSuggestion } from "@/api/types";
import { SuggestionCard } from "./SuggestionCard";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";

interface TeamCardProps {
  team: AccountTeam;
  contacts?: ContactWithActivity[];
  atRiskContacts?: ContactAtRisk[];
  suggestions?: EnvironmentSuggestion[];
  onEdit?: (team: AccountTeam) => void;
  onDelete?: (teamId: string) => void;
  onAddMember?: (teamId: string) => void;
  onRemoveMember?: (teamId: string, memberId: string) => void;
  onUpdateMemberRole?: (teamId: string, memberId: string, role: string | null) => void;
  onMemberClick?: (contactId: string) => void;
  onSentimentRiskClick?: (contactEmail: string) => void;
  onApproveSuggestion?: (id: string) => void;
  onDismissSuggestion?: (id: string) => void;
  approvingSuggestionId?: string | null;
  dismissingSuggestionId?: string | null;
}

function getInitials(firstName: string, lastName: string): string {
  return `${firstName?.charAt(0) ?? ""}${lastName?.charAt(0) ?? ""}`.toUpperCase();
}

export function TeamCard({
  team,
  contacts = [],
  atRiskContacts = [],
  suggestions = [],
  onEdit,
  onDelete,
  onAddMember,
  onRemoveMember,
  onUpdateMemberRole,
  onMemberClick,
  onSentimentRiskClick,
  onApproveSuggestion,
  onDismissSuggestion,
  approvingSuggestionId,
  dismissingSuggestionId,
}: TeamCardProps) {
  const membersSorted = [...team.members].sort((a, b) => {
    const contactA = contacts.find((c) => c.id === a.contactId);
    const contactB = contacts.find((c) => c.id === b.contactId);
    return (contactB?.totalActivityCount ?? 0) - (contactA?.totalActivityCount ?? 0);
  });
  return (
    <Card>
      <CardHeader className="pb-3">
        <div className="flex items-start justify-between">
          <div className="space-y-1">
            {team.description ? (
              <TooltipProvider delayDuration={200}>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <CardTitle className="text-base flex items-center gap-2 cursor-help">
                      <Users className="h-4 w-4 text-muted-foreground" />
                      {team.name}
                    </CardTitle>
                  </TooltipTrigger>
                  <TooltipContent side="top" className="max-w-sm">
                    <MarkdownRenderer variant="compact">
                      {team.description}
                    </MarkdownRenderer>
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            ) : (
              <CardTitle className="text-base flex items-center gap-2">
                <Users className="h-4 w-4 text-muted-foreground" />
                {team.name}
              </CardTitle>
            )}
            {team.function && (
              <Badge className="bg-teal-100 text-teal-800 border-transparent text-xs">
                {team.function}
              </Badge>
            )}
          </div>
          <div className="flex items-center gap-1">
            {onEdit && (
              <Button
                variant="ghost"
                size="icon"
                className="h-7 w-7"
                onClick={() => onEdit(team)}
              >
                <Pencil className="h-3.5 w-3.5" />
              </Button>
            )}
            {onDelete && (
              <Button
                variant="ghost"
                size="icon"
                className="h-7 w-7 text-muted-foreground hover:text-destructive"
                onClick={() => onDelete(team.id)}
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            )}
          </div>
        </div>
      </CardHeader>
      <CardContent className="space-y-3">
        {/* Environment links */}
        {team.environments.length > 0 && (
          <div className="flex flex-wrap gap-1.5">
            {team.environments.map((env) => (
              <Badge
                key={env.environmentId}
                variant="outline"
                className="text-xs gap-1 font-normal"
              >
                <Server className="h-3 w-3" />
                {env.environmentName}
                {env.relationship && (
                  <span className="text-muted-foreground">
                    ({env.relationship})
                  </span>
                )}
              </Badge>
            ))}
          </div>
        )}

        {/* Member list */}
        <div className="space-y-2">
          {team.members.length > 0 ? (
            <div className="space-y-1.5">
              {membersSorted.map((member) => {
                const contact = contacts.find((c) => c.id === member.contactId);
                return (
                  <div
                    key={member.contactId}
                    className="flex items-center gap-2 p-2 rounded-md hover:bg-accent/50 transition-colors group"
                  >
                    <button
                      onClick={() => onMemberClick?.(member.contactId)}
                      className="flex-1 text-left min-w-0 cursor-pointer"
                    >
                      <div className="flex items-center gap-2 min-w-0">
                        <div className="h-6 w-6 rounded-full bg-muted flex items-center justify-center flex-shrink-0">
                          <span className="text-[10px] font-medium">
                            {getInitials(member.firstName, member.lastName)}
                          </span>
                        </div>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-1">
                            <span className="text-sm font-medium truncate">
                              {member.firstName} {member.lastName}
                            </span>
                            {onUpdateMemberRole && (
                              <button
                                onClick={(e) => {
                                  e.stopPropagation();
                                  onUpdateMemberRole(
                                    team.id,
                                    member.contactId,
                                    member.role === "lead" ? null : "lead"
                                  );
                                }}
                                className={cn(
                                  "flex-shrink-0 transition-colors cursor-pointer",
                                  member.role === "lead"
                                    ? "text-amber-500"
                                    : "text-muted-foreground/0 group-hover:text-muted-foreground/60"
                                )}
                                title={member.role === "lead" ? "Remove as team lead" : "Set as team lead"}
                              >
                                <Star className={cn("h-3 w-3", member.role === "lead" && "fill-amber-500")} />
                              </button>
                            )}
                            {!onUpdateMemberRole && member.role === "lead" && (
                              <Star className="h-3 w-3 text-amber-500 fill-amber-500 flex-shrink-0" />
                            )}
                          </div>
                          {member.title && (
                            <div className="text-xs text-muted-foreground truncate">
                              {member.title}
                            </div>
                          )}
                        </div>
                      </div>
                    </button>
                    <div className="flex items-center gap-2 flex-shrink-0">
                      {contact && (
                        <div className="text-xs text-muted-foreground">
                          {contact.totalActivityCount} {contact.totalActivityCount === 1 ? "activity" : "activities"}
                        </div>
                      )}
                      {(() => {
                        const atRisk = atRiskContacts.find(
                          (c) => c.contact_email === member.email
                        );
                        if (atRisk && atRisk.negative_count > 0) {
                          return (
                            <button
                              onClick={() =>
                                onSentimentRiskClick?.(member.email)
                              }
                              className="text-xs px-2 py-0.5 rounded-full bg-rose-100 text-rose-700 hover:bg-rose-200 transition-colors cursor-pointer font-medium"
                              title={`${atRisk.negative_count} negative interaction${atRisk.negative_count !== 1 ? "s" : ""}`}
                            >
                              {atRisk.negative_count} at risk
                            </button>
                          );
                        }
                        return null;
                      })()}
                    </div>
                    {onRemoveMember && (
                      <button
                        onClick={() =>
                          onRemoveMember(team.id, member.contactId)
                        }
                        className="opacity-0 group-hover:opacity-100 transition-opacity p-1 h-6 w-6 flex items-center justify-center hover:bg-destructive/20 rounded flex-shrink-0"
                      >
                        <X className="h-3.5 w-3.5 text-muted-foreground hover:text-destructive" />
                      </button>
                    )}
                  </div>
                );
              })}
            </div>
          ) : (
            <p className="text-xs text-muted-foreground">No members yet</p>
          )}
          {onAddMember && (
            <Button
              variant="ghost"
              size="sm"
              className="h-6 text-xs mt-2"
              onClick={() => onAddMember(team.id)}
            >
              <UserPlus className="h-3 w-3 mr-1" />
              Add Member
            </Button>
          )}
        </div>

        {/* Team-related suggestions */}
        {suggestions.length > 0 && (
          <div className="space-y-2 pt-1">
            {suggestions.map((suggestion) => (
              <SuggestionCard
                key={suggestion.id}
                suggestion={suggestion}
                onApprove={onApproveSuggestion ?? (() => {})}
                onDismiss={onDismissSuggestion ?? (() => {})}
                isApproving={approvingSuggestionId === suggestion.id}
                isDismissing={dismissingSuggestionId === suggestion.id}
              />
            ))}
          </div>
        )}
      </CardContent>
    </Card>
  );
}
