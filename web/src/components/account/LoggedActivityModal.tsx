import { createElement, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from "@/components/ui/dialog";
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
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Clock,
  User,
  Users,
  MessageSquare,
  Phone,
  Video,
  Mail,
  Calendar,
  FileText,
  ClipboardList,
  Target,
  Handshake,
  Presentation,
  Coffee,
  Trash2,
  Loader2,
  Pencil,
  X,
  Check,
  ChevronsUpDown,
  type LucideIcon,
} from "lucide-react";
import { cn } from "@/lib/utils";
import { useNavigate } from "react-router-dom";
import { api } from "@/api/client";
import type { ActivityLog, CustomFieldDefinition, UpdateActivityLogRequest, SurfaceContext } from "@/api/types";
import { PinButton } from "./PinButton";
import { AskAIButton } from "./AskAIButton";
import { GoalMultiSelect } from "./GoalMultiSelect";

// Icon mapping
const ACTIVITY_ICON_MAP: Record<string, LucideIcon> = {
  "message-square": MessageSquare,
  phone: Phone,
  video: Video,
  mail: Mail,
  calendar: Calendar,
  users: Users,
  "file-text": FileText,
  "clipboard-list": ClipboardList,
  target: Target,
  handshake: Handshake,
  presentation: Presentation,
  coffee: Coffee,
};

// Color mapping
const ACTIVITY_COLOR_MAP: Record<string, string> = {
  blue: "bg-blue-500",
  green: "bg-green-500",
  purple: "bg-purple-500",
  orange: "bg-orange-500",
  red: "bg-red-500",
  yellow: "bg-yellow-500",
  pink: "bg-pink-500",
  teal: "bg-teal-500",
  indigo: "bg-indigo-500",
  gray: "bg-gray-500",
};

const ATTENDEE_PREVIEW_LIMIT = 3;
const CUSTOM_FIELD_PREVIEW_LIMIT = 3;

function getActivityIcon(iconName: string | null | undefined): LucideIcon {
  if (!iconName) return MessageSquare;
  return ACTIVITY_ICON_MAP[iconName] || MessageSquare;
}

function getActivityColorClass(colorName: string | null | undefined): string {
  if (!colorName) return "bg-blue-500";
  return ACTIVITY_COLOR_MAP[colorName] || "bg-blue-500";
}

interface LoggedActivityModalProps {
  log: ActivityLog | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onDeleted?: () => void;
  onUpdated?: () => void;
  /** Activity ID for pinning (when opened from activity timeline) */
  activityId?: string;
  /** Whether the activity is pinned */
  isPinned?: boolean;
  /** Whether the log data is loading */
  isLoading?: boolean;
  onAskAIAboutSurface?: (surface: SurfaceContext) => void;
}

export function LoggedActivityModal({ log, open, onOpenChange, onDeleted, onUpdated, activityId, isPinned, isLoading, onAskAIAboutSurface }: LoggedActivityModalProps) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);

  // Edit mode state
  const [isEditing, setIsEditing] = useState(false);
  const [editedSubject, setEditedSubject] = useState("");
  const [editedContent, setEditedContent] = useState("");
  const [editedActivityDate, setEditedActivityDate] = useState("");
  const [editedCustomFieldValues, setEditedCustomFieldValues] = useState<Record<string, unknown>>({});
  const [editedInternalAttendees, setEditedInternalAttendees] = useState<string[]>([]);
  const [editedExternalAttendees, setEditedExternalAttendees] = useState<string[]>([]);
  const [editedGoalIds, setEditedGoalIds] = useState<string[]>([]);
  const [internalAttendeesOpen, setInternalAttendeesOpen] = useState(false);
  const [externalAttendeesOpen, setExternalAttendeesOpen] = useState(false);
  const [goalsOpen, setGoalsOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [showAllInternalAttendees, setShowAllInternalAttendees] = useState(false);
  const [showAllExternalAttendees, setShowAllExternalAttendees] = useState(false);
  const [showAllCustomFields, setShowAllCustomFields] = useState(false);

  // Queries for edit mode
  const { data: activityTypes } = useQuery({
    queryKey: ["activityTypes"],
    queryFn: api.listActivityTypes,
    enabled: open && isEditing,
  });

  const { data: users } = useQuery({
    queryKey: ["users"],
    queryFn: () => api.listUsers(),
    enabled: open && isEditing,
  });

  const { data: contactsResponse } = useQuery({
    queryKey: ["companyContacts", log?.companyId],
    queryFn: () => api.getCompanyContacts(log!.companyId),
    enabled: open && isEditing && !!log?.companyId,
  });

  const { data: goals = [] } = useQuery({
    queryKey: ["companyGoals", log?.companyId],
    queryFn: () => api.listCompanyGoals(log!.companyId),
    enabled: open && isEditing && !!log?.companyId,
  });

  const contacts = contactsResponse?.data || [];

  // Get the activity type config for custom fields
  const selectedActivityType = useMemo(() => {
    if (!log?.activityTypeId || !activityTypes) return null;
    return activityTypes.find((t) => t.id === log.activityTypeId) || null;
  }, [log, activityTypes]);

  const deleteMutation = useMutation({
    mutationFn: () => {
      if (!log) throw new Error("No log to delete");
      return api.deleteActivityLog(log.companyId, log.id);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["activityLogs", log?.companyId] });
      setShowDeleteConfirm(false);
      onOpenChange(false);
      onDeleted?.();
    },
  });

  const updateMutation = useMutation({
    mutationFn: (data: UpdateActivityLogRequest) => {
      if (!log) throw new Error("No log to update");
      return api.updateActivityLog(log.companyId, log.id, data);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["activityLogs", log?.companyId] });
      setIsEditing(false);
      setError(null);
      onUpdated?.();
    },
    onError: (err) => {
      setError(err instanceof Error ? err.message : "Failed to update activity");
    },
  });

  // Resolve icon from activity type metadata
  const iconElement = createElement(getActivityIcon(log?.activityTypeIcon), {
    className: "h-5 w-5 text-white",
  });
  const colorClass = getActivityColorClass(log?.activityTypeColor);

  // Show loading state when modal is open but data is loading
  if (!log || isLoading) {
    if (!open) return null;
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-2xl max-h-[85vh] overflow-hidden flex flex-col" aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle>Loading Activity</DialogTitle>
          </DialogHeader>
          <div className="flex items-center justify-center py-12">
            <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
          </div>
        </DialogContent>
      </Dialog>
    );
  }

  if (log.systemType === "transcript") {
    return null;
  }

  const formatDate = (timestamp: string) => {
    return new Date(timestamp).toLocaleString(undefined, {
      weekday: "short",
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "2-digit",
      minute: "2-digit",
    });
  };

  const handleContactClick = (contactId: string) => {
    onOpenChange(false);
    navigate(`/contacts/${contactId}`);
  };

  const handleEditClick = () => {
    // Initialize edit state from log
    setEditedSubject(log.subject || "");
    setEditedContent(log.content || "");
    setEditedActivityDate(new Date(log.activityDate).toISOString().slice(0, 16));
    setEditedCustomFieldValues(log.customFieldValues || {});
    setEditedInternalAttendees(log.internalAttendees?.map((a) => a.id) || []);
    setEditedExternalAttendees(log.externalAttendees?.map((a) => a.id) || []);
    setEditedGoalIds(log.goals?.map((goal) => goal.id) || []);
    setError(null);
    setIsEditing(true);
  };

  const handleCancelEdit = () => {
    setIsEditing(false);
    setError(null);
  };

  const handleSaveEdit = () => {
    updateMutation.mutate({
      subject: editedSubject.trim() || undefined,
      content: editedContent.trim() || undefined,
      activityDate: new Date(editedActivityDate).toISOString(),
      customFieldValues: Object.keys(editedCustomFieldValues).length > 0 ? editedCustomFieldValues : undefined,
      internalAttendees: editedInternalAttendees,
      externalAttendees: editedExternalAttendees,
      goalIds: editedGoalIds,
    });
  };

  const updateCustomFieldValue = (fieldId: string, value: unknown) => {
    setEditedCustomFieldValues((prev) => ({
      ...prev,
      [fieldId]: value,
    }));
  };

  const toggleInternalAttendee = (userId: string) => {
    setEditedInternalAttendees((prev) =>
      prev.includes(userId) ? prev.filter((id) => id !== userId) : [...prev, userId]
    );
  };

  const toggleExternalAttendee = (contactId: string) => {
    setEditedExternalAttendees((prev) =>
      prev.includes(contactId) ? prev.filter((id) => id !== contactId) : [...prev, contactId]
    );
  };

  const toggleGoal = (goalId: string) => {
    setEditedGoalIds((prev) =>
      prev.includes(goalId) ? prev.filter((id) => id !== goalId) : [...prev, goalId]
    );
  };

  const handleModalClose = (newOpen: boolean) => {
    if (!newOpen) {
      setIsEditing(false);
      setError(null);
      setShowAllInternalAttendees(false);
      setShowAllExternalAttendees(false);
      setShowAllCustomFields(false);
    }
    onOpenChange(newOpen);
  };


  const internalAttendees = log.internalAttendees || [];
  const externalAttendees = log.externalAttendees || [];
  const customFieldEntries = Object.entries(log.customFieldValues || {});
  const visibleInternalAttendees = showAllInternalAttendees
    ? internalAttendees
    : internalAttendees.slice(0, ATTENDEE_PREVIEW_LIMIT);
  const visibleExternalAttendees = showAllExternalAttendees
    ? externalAttendees
    : externalAttendees.slice(0, ATTENDEE_PREVIEW_LIMIT);
  const visibleCustomFieldEntries = showAllCustomFields
    ? customFieldEntries
    : customFieldEntries.slice(0, CUSTOM_FIELD_PREVIEW_LIMIT);

  return (
    <Dialog open={open} onOpenChange={handleModalClose}>
      <DialogContent aria-describedby={undefined} className="max-w-3xl max-h-[80vh] overflow-hidden flex flex-col">
        <DialogHeader>
          <div className="flex items-start gap-3">
            <div className={`h-10 w-10 rounded-md ${colorClass} flex items-center justify-center shrink-0`}>
              {iconElement}
            </div>
            <div className="flex-1 min-w-0">
              {isEditing ? (
                <Input
                  value={editedSubject}
                  onChange={(e) => setEditedSubject(e.target.value)}
                  placeholder="Subject"
                  className="text-lg font-semibold"
                />
              ) : (
                <DialogTitle className="text-lg font-semibold leading-tight">
                  {log.subject || log.activityTypeName || "Logged Activity"}
                </DialogTitle>
              )}
              <div className="flex items-center gap-2 mt-1">
                {log.activityTypeName && (
                  <Badge variant="secondary" className="text-xs">
                    {log.activityTypeName}
                  </Badge>
                )}
              </div>
            </div>
            {isEditing ? (
              <div className="flex gap-1 shrink-0">
                <Button
                  variant="ghost"
                  size="icon"
                  onClick={handleCancelEdit}
                  disabled={updateMutation.isPending}
                >
                  <X className="h-4 w-4" />
                </Button>
              </div>
            ) : (
              <div className="flex gap-1 shrink-0">
                {onAskAIAboutSurface && (
                <AskAIButton surface={{ sourceType: "activity_log", recordId: log.id, title: log.subject || log.activityTypeName || "Activity" }} onAskAI={(s) => { onOpenChange(false); onAskAIAboutSurface(s); }} />
              )}
                {activityId && (
                  <PinButton 
                    activityId={activityId} 
                    isPinned={isPinned ?? false} 
                    size="icon"
                    variant="ghost"
                  />
                )}
                <Button
                  variant="ghost"
                  size="icon"
                  className="text-muted-foreground hover:text-foreground"
                  onClick={handleEditClick}
                  aria-label="Edit activity"
                >
                  <Pencil className="h-4 w-4" />
                </Button>
                <Button
                  variant="ghost"
                  size="icon"
                  className="text-muted-foreground hover:text-destructive"
                  onClick={() => setShowDeleteConfirm(true)}
                  aria-label="Delete activity"
                >
                  <Trash2 className="h-4 w-4" />
                </Button>
              </div>
            )}
          </div>
        </DialogHeader>

        {isEditing ? (
          // Edit mode
          <div className="flex-1 overflow-y-auto space-y-4 py-4">
            {/* Activity Date */}
            <div className="space-y-2">
              <Label htmlFor="activityDate">Date & Time</Label>
              <Input
                id="activityDate"
                type="datetime-local"
                value={editedActivityDate}
                onChange={(e) => setEditedActivityDate(e.target.value)}
              />
            </div>

            <GoalMultiSelect
              goals={goals}
              selectedGoalIds={editedGoalIds}
              open={goalsOpen}
              onOpenChange={setGoalsOpen}
              onToggleGoal={toggleGoal}
              onClearGoals={() => setEditedGoalIds([])}
              helperText={
                goals.length > 0
                  ? "Link this activity to one or more goals for this account."
                  : "No goals available for this account yet."
              }
              disabled={goals.length === 0}
            />

            {/* Content */}
            <div className="space-y-2">
              <Label>Notes</Label>
              <Tabs defaultValue="edit" className="w-full">
                <TabsList className="grid w-full grid-cols-2 h-8">
                  <TabsTrigger value="edit" className="text-xs">Edit</TabsTrigger>
                  <TabsTrigger value="preview" className="text-xs">Preview</TabsTrigger>
                </TabsList>
                <TabsContent value="edit" className="mt-2">
                  <Textarea
                    id="content"
                    placeholder="Activity details and notes... Supports **markdown** formatting."
                    value={editedContent}
                    onChange={(e) => setEditedContent(e.target.value)}
                    rows={6}
                    className="font-mono text-sm"
                  />
                </TabsContent>
                <TabsContent value="preview" className="mt-2">
                  <div className="min-h-[150px] p-3 border rounded-md bg-background text-foreground">
                    {editedContent ? (
                      <MarkdownRenderer variant="compact">{editedContent}</MarkdownRenderer>
                    ) : (
                      <p className="text-sm text-muted-foreground italic">
                        No content to preview. Start typing in the Edit tab.
                      </p>
                    )}
                  </div>
                </TabsContent>
              </Tabs>
              <p className="text-xs text-muted-foreground">
                Supports Markdown formatting for rich text.
              </p>
            </div>

            {/* Custom Fields */}
            {selectedActivityType && selectedActivityType.customFields.length > 0 && (
              <div className="space-y-3 border-t pt-4">
                <Label className="text-base">Additional Fields</Label>
                {selectedActivityType.customFields.map((field) => (
                  <CustomFieldInput
                    key={field.id}
                    field={field}
                    value={editedCustomFieldValues[field.id]}
                    onChange={(value) => updateCustomFieldValue(field.id, value)}
                  />
                ))}
              </div>
            )}

            {/* Internal Attendees */}
            {users && users.length > 0 && (
              <div className="border-t pt-4">
                <AttendeeSelect
                  label="Internal Attendees"
                  placeholder="Select team members..."
                  searchPlaceholder="Search team members..."
                  emptyMessage="No team members found."
                  items={users}
                  selectedIds={editedInternalAttendees}
                  isOpen={internalAttendeesOpen}
                  onOpenChange={setInternalAttendeesOpen}
                  onToggle={toggleInternalAttendee}
                  getItemId={(user) => user.id}
                  getItemLabel={(user) => user.name || user.email}
                  getItemSubLabel={(user) => user.name ? user.email : null}
                  getSearchValue={(user) => user.name || user.email}
                />
              </div>
            )}

            {/* External Attendees */}
            {contacts.length > 0 && (
              <AttendeeSelect
                label="External Attendees (Contacts)"
                placeholder="Select contacts..."
                searchPlaceholder="Search contacts..."
                emptyMessage="No contacts found."
                items={contacts}
                selectedIds={editedExternalAttendees}
                isOpen={externalAttendeesOpen}
                onOpenChange={setExternalAttendeesOpen}
                onToggle={toggleExternalAttendee}
                getItemId={(contact) => contact.id}
                getItemLabel={(contact) => `${contact.firstName} ${contact.lastName}`}
                getItemSubLabel={(contact) => contact.title || null}
                getSearchValue={(contact) => `${contact.firstName} ${contact.lastName} ${contact.email || ''}`}
              />
            )}

            {error && <p className="text-sm text-red-600">{error}</p>}
          </div>
        ) : (
          // View mode
          <>
            {/* Activity metadata */}
            <div className="space-y-2.5 py-3 border-b">
              <div className="grid gap-2 sm:grid-cols-2">
                <div className="flex items-start gap-2.5">
                  <Clock className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                  <div className="min-w-0">
                    <p className="text-xs text-muted-foreground">Date & Time</p>
                    <p className="text-sm">{formatDate(log.activityDate)}</p>
                  </div>
                </div>

                {log.createdByName && (
                  <div className="flex items-start gap-2.5">
                    <User className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                    <div className="min-w-0">
                      <p className="text-xs text-muted-foreground">Logged by</p>
                      <p className="text-sm">{log.createdByName}</p>
                      {log.createdByEmail && (
                        <p className="text-xs text-muted-foreground truncate">{log.createdByEmail}</p>
                      )}
                    </div>
                  </div>
                )}
              </div>

              {internalAttendees.length > 0 && (
                <div className="flex items-start gap-2.5">
                  <Users className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                  <div className="min-w-0 flex-1">
                    <p className="text-xs text-muted-foreground">
                      Internal Attendees ({internalAttendees.length})
                    </p>
                    <div className="flex flex-wrap gap-1 mt-1">
                      {visibleInternalAttendees.map((attendee) => (
                        <Badge key={attendee.id} variant="outline" className="text-[11px]">
                          {attendee.name || attendee.email}
                        </Badge>
                      ))}
                    </div>
                    {internalAttendees.length > ATTENDEE_PREVIEW_LIMIT && (
                      <Button
                        variant="link"
                        className="h-auto px-0 py-0.5 text-xs text-muted-foreground"
                        onClick={() => setShowAllInternalAttendees((prev) => !prev)}
                      >
                        {showAllInternalAttendees ? "Show less" : `Show all ${internalAttendees.length}`}
                      </Button>
                    )}
                  </div>
                </div>
              )}

              {externalAttendees.length > 0 && (
                <div className="flex items-start gap-2.5">
                  <Users className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                  <div className="min-w-0 flex-1">
                    <p className="text-xs text-muted-foreground">
                      External Attendees ({externalAttendees.length})
                    </p>
                    <div className="flex flex-wrap gap-1 mt-1">
                      {visibleExternalAttendees.map((contact) => (
                        <Badge
                          key={contact.id}
                          variant="outline"
                          className="text-[11px] cursor-pointer hover:bg-primary hover:text-primary-foreground"
                          onClick={() => handleContactClick(contact.id)}
                        >
                          {contact.firstName} {contact.lastName}
                          {contact.title && ` - ${contact.title}`}
                        </Badge>
                      ))}
                    </div>
                    {externalAttendees.length > ATTENDEE_PREVIEW_LIMIT && (
                      <Button
                        variant="link"
                        className="h-auto px-0 py-0.5 text-xs text-muted-foreground"
                        onClick={() => setShowAllExternalAttendees((prev) => !prev)}
                      >
                        {showAllExternalAttendees ? "Show less" : `Show all ${externalAttendees.length}`}
                      </Button>
                    )}
                  </div>
                </div>
              )}

              {log.goals.length > 0 && (
                <div className="flex items-start gap-2.5">
                  <Target className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                  <div className="min-w-0 flex-1">
                    <p className="text-xs text-muted-foreground">Linked Goals</p>
                    <div className="flex flex-wrap gap-1 mt-1">
                      {log.goals.map((goal) => (
                        <Badge key={goal.id} variant="outline" className="text-[11px]">
                          {goal.title}
                        </Badge>
                      ))}
                    </div>
                  </div>
                </div>
              )}

              {/* Custom field values */}
              {customFieldEntries.length > 0 && (
                <div className="flex items-start gap-2.5">
                  <ClipboardList className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                  <div className="min-w-0 flex-1">
                    <p className="text-xs text-muted-foreground">Additional Fields</p>
                    <div className="space-y-1 mt-1">
                      {visibleCustomFieldEntries.map(([key, value]) => (
                        <div key={key} className="text-xs">
                          <span className="text-muted-foreground">{key}: </span>
                          <span>{String(value)}</span>
                        </div>
                      ))}
                    </div>
                    {customFieldEntries.length > CUSTOM_FIELD_PREVIEW_LIMIT && (
                      <Button
                        variant="link"
                        className="h-auto px-0 py-0.5 text-xs text-muted-foreground"
                        onClick={() => setShowAllCustomFields((prev) => !prev)}
                      >
                        {showAllCustomFields ? "Show less" : `Show all ${customFieldEntries.length}`}
                      </Button>
                    )}
                  </div>
                </div>
              )}
            </div>

            {/* Activity content/notes */}
            <div className="flex-1 overflow-y-auto py-3">
              {log.content ? (
                <MarkdownRenderer variant="compact">{log.content}</MarkdownRenderer>
              ) : (
                <p className="text-sm text-muted-foreground italic">
                  No notes recorded for this activity
                </p>
              )}
            </div>

            {/* Footer with timestamp */}
            <div className="pt-4 border-t text-xs text-muted-foreground">
              Created {formatDate(log.createdAt)}
              {log.updatedAt !== log.createdAt && (
                <span> · Updated {formatDate(log.updatedAt)}</span>
              )}
            </div>
          </>
        )}

        {/* Edit mode footer */}
        {isEditing && (
          <DialogFooter className="border-t pt-4">
            <Button type="button" variant="outline" onClick={handleCancelEdit} disabled={updateMutation.isPending}>
              Cancel
            </Button>
            <Button onClick={handleSaveEdit} disabled={updateMutation.isPending}>
              {updateMutation.isPending ? (
                <>
                  <Loader2 className="h-4 w-4 mr-2 animate-spin" />
                  Saving...
                </>
              ) : (
                "Save Changes"
              )}
            </Button>
          </DialogFooter>
        )}
      </DialogContent>

      {/* Delete confirmation dialog */}
      <AlertDialog open={showDeleteConfirm} onOpenChange={setShowDeleteConfirm}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete Activity Log</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete this logged activity? This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deleteMutation.isPending}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => deleteMutation.mutate()}
              disabled={deleteMutation.isPending}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {deleteMutation.isPending ? (
                <>
                  <Loader2 className="h-4 w-4 mr-2 animate-spin" />
                  Deleting...
                </>
              ) : (
                "Delete"
              )}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Dialog>
  );
}

// Reusable attendee selection component
interface AttendeeSelectProps<T> {
  label: string;
  placeholder: string;
  searchPlaceholder: string;
  emptyMessage: string;
  items: T[];
  selectedIds: string[];
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  onToggle: (id: string) => void;
  getItemId: (item: T) => string;
  getItemLabel: (item: T) => string;
  getItemSubLabel?: (item: T) => string | null;
  getSearchValue: (item: T) => string;
}

function AttendeeSelect<T>({
  label,
  placeholder,
  searchPlaceholder,
  emptyMessage,
  items,
  selectedIds,
  isOpen,
  onOpenChange,
  onToggle,
  getItemId,
  getItemLabel,
  getItemSubLabel,
  getSearchValue,
}: AttendeeSelectProps<T>) {
  return (
    <div className="space-y-2">
      <Label>{label}</Label>
      <Popover open={isOpen} onOpenChange={onOpenChange}>
        <PopoverTrigger asChild>
          <Button
            variant="outline"
            role="combobox"
            aria-expanded={isOpen}
            className="w-full justify-between h-auto min-h-10"
          >
            <div className="flex flex-wrap gap-1 py-1">
              {selectedIds.length === 0 ? (
                <span className="text-muted-foreground">{placeholder}</span>
              ) : (
                selectedIds.map((id) => {
                  const item = items.find((i) => getItemId(i) === id);
                  if (!item) return null;
                  return (
                    <Badge
                      key={id}
                      variant="secondary"
                      className="mr-1"
                      onClick={(e) => {
                        e.stopPropagation();
                        onToggle(id);
                      }}
                    >
                      {getItemLabel(item)}
                      <X className="h-3 w-3 ml-1 hover:text-destructive" />
                    </Badge>
                  );
                })
              )}
            </div>
            <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-full p-0" align="start">
          <Command>
            <CommandInput placeholder={searchPlaceholder} />
            <CommandList>
              <CommandEmpty>{emptyMessage}</CommandEmpty>
              <CommandGroup>
                {items.map((item) => (
                  <CommandItem
                    key={getItemId(item)}
                    value={getSearchValue(item)}
                    onSelect={() => onToggle(getItemId(item))}
                  >
                    <Check
                      className={cn(
                        "mr-2 h-4 w-4",
                        selectedIds.includes(getItemId(item)) ? "opacity-100" : "opacity-0"
                      )}
                    />
                    <div className="flex flex-col">
                      <span>{getItemLabel(item)}</span>
                      {getItemSubLabel && getItemSubLabel(item) && (
                        <span className="text-xs text-muted-foreground">{getItemSubLabel(item)}</span>
                      )}
                    </div>
                  </CommandItem>
                ))}
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </div>
  );
}

// Custom field input component
interface CustomFieldInputProps {
  field: CustomFieldDefinition;
  value: unknown;
  onChange: (value: unknown) => void;
}

function CustomFieldInput({ field, onChange, value }: CustomFieldInputProps) {
  switch (field.type) {
    case "text":
      return (
        <div className="space-y-1">
          <Label htmlFor={field.id}>
            {field.name}
            {field.required && <span className="text-red-500 ml-1">*</span>}
          </Label>
          <Input
            id={field.id}
            value={(value as string) || ""}
            onChange={(e) => onChange(e.target.value)}
            required={field.required}
          />
        </div>
      );

    case "date":
      return (
        <div className="space-y-1">
          <Label htmlFor={field.id}>
            {field.name}
            {field.required && <span className="text-red-500 ml-1">*</span>}
          </Label>
          <Input
            id={field.id}
            type="date"
            value={(value as string) || ""}
            onChange={(e) => onChange(e.target.value)}
            required={field.required}
          />
        </div>
      );

    case "dropdown":
      return (
        <div className="space-y-1">
          <Label htmlFor={field.id}>
            {field.name}
            {field.required && <span className="text-red-500 ml-1">*</span>}
          </Label>
          <Select value={(value as string) || ""} onValueChange={onChange}>
            <SelectTrigger id={field.id}>
              <SelectValue placeholder="Select..." />
            </SelectTrigger>
            <SelectContent>
              {field.options?.map((option) => (
                <SelectItem key={option} value={option}>
                  {option}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      );

    case "checkbox":
      return (
        <div className="flex items-center gap-2">
          <Checkbox
            id={field.id}
            checked={(value as boolean) || false}
            onCheckedChange={onChange}
          />
          <Label htmlFor={field.id} className="cursor-pointer">
            {field.name}
            {field.required && <span className="text-red-500 ml-1">*</span>}
          </Label>
        </div>
      );

    default:
      return null;
  }
}
