import { useState, useEffect, useMemo, useRef } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from "@/components/ui/dialog";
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
import { Badge } from "@/components/ui/badge";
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
  Loader2,
  MessageSquare,
  X,
  Check,
  ChevronsUpDown,
  Image as ImageIcon,
} from "lucide-react";
import { cn } from "@/lib/utils";
import { api } from "@/api/client";
import type {
  CreateActivityLogRequest,
  CustomFieldDefinition,
} from "@/api/types";
import { GoalMultiSelect } from "./GoalMultiSelect";

interface LogActivityModalProps {
  companyId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
  /** Optional initial subject to pre-fill */
  initialSubject?: string;
  /** Optional initial content to pre-fill */
  initialContent?: string;
}

export function LogActivityModal({
  companyId,
  open,
  onOpenChange,
  onSuccess,
  initialSubject,
  initialContent,
}: LogActivityModalProps) {
  const queryClient = useQueryClient();
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  // State
  const [activityTypeId, setActivityTypeId] = useState<string>("");
  const [subject, setSubject] = useState("");
  const [content, setContent] = useState("");
  const [activityDate, setActivityDate] = useState(() => {
    // Format current local time for datetime-local input (YYYY-MM-DDTHH:mm)
    const now = new Date();
    const year = now.getFullYear();
    const month = String(now.getMonth() + 1).padStart(2, "0");
    const day = String(now.getDate()).padStart(2, "0");
    const hours = String(now.getHours()).padStart(2, "0");
    const minutes = String(now.getMinutes()).padStart(2, "0");
    return `${year}-${month}-${day}T${hours}:${minutes}`;
  });
  const [customFieldValues, setCustomFieldValues] = useState<
    Record<string, unknown>
  >({});
  const [selectedInternalAttendees, setSelectedInternalAttendees] = useState<
    string[]
  >([]);
  const [selectedExternalAttendees, setSelectedExternalAttendees] = useState<
    string[]
  >([]);
  const [selectedGoalIds, setSelectedGoalIds] = useState<string[]>([]);
  const [internalAttendeesOpen, setInternalAttendeesOpen] = useState(false);
  const [externalAttendeesOpen, setExternalAttendeesOpen] = useState(false);
  const [goalsOpen, setGoalsOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Queries
  const { data: activityTypes } = useQuery({
    queryKey: ["activityTypes"],
    queryFn: api.listActivityTypes,
    enabled: open,
  });

  const { data: users } = useQuery({
    queryKey: ["users"],
    queryFn: () => api.listUsers(),
    enabled: open,
  });

  const { data: contactsResponse } = useQuery({
    queryKey: ["companyContacts", companyId],
    queryFn: () => api.getCompanyContacts(companyId),
    enabled: open,
  });

  const { data: goals = [] } = useQuery({
    queryKey: ["companyGoals", companyId],
    queryFn: () => api.listCompanyGoals(companyId),
    enabled: open,
  });

  const contacts = contactsResponse?.data || [];

  // Get selected activity type config
  const selectedActivityType = useMemo(() => {
    if (!activityTypeId || !activityTypes) return null;
    return activityTypes.find((t) => t.id === activityTypeId) || null;
  }, [activityTypeId, activityTypes]);

  // Reset content when activity type changes (use default content)
  useEffect(() => {
    if (selectedActivityType?.defaultContent) {
      setContent(selectedActivityType.defaultContent);
    }
  }, [selectedActivityType]);

  // Apply initial values when modal opens with pre-filled content
  useEffect(() => {
    if (open) {
      if (initialSubject) {
        setSubject(initialSubject);
      }
      if (initialContent) {
        setContent(initialContent);
      }
    }
  }, [open, initialSubject, initialContent]);

  // Mutation
  const createMutation = useMutation({
    mutationFn: (data: CreateActivityLogRequest) =>
      api.createActivityLog(companyId, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["activityLogs", companyId] });
      onSuccess?.();
      handleClose();
    },
    onError: (err) => {
      setError(err instanceof Error ? err.message : "Failed to log activity");
    },
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    createMutation.mutate({
      activityTypeId: activityTypeId || undefined,
      subject: subject.trim() || undefined,
      content: content.trim() || undefined,
      activityDate: new Date(activityDate).toISOString(),
      customFieldValues:
        Object.keys(customFieldValues).length > 0
          ? customFieldValues
          : undefined,
      internalAttendees:
        selectedInternalAttendees.length > 0
          ? selectedInternalAttendees
          : undefined,
      externalAttendees:
        selectedExternalAttendees.length > 0
          ? selectedExternalAttendees
          : undefined,
      goalIds: selectedGoalIds.length > 0 ? selectedGoalIds : undefined,
    });
  };

  const handleClose = () => {
    setActivityTypeId("");
    setSubject("");
    setContent("");
    // Reset to current local time
    const now = new Date();
    const year = now.getFullYear();
    const month = String(now.getMonth() + 1).padStart(2, "0");
    const day = String(now.getDate()).padStart(2, "0");
    const hours = String(now.getHours()).padStart(2, "0");
    const minutes = String(now.getMinutes()).padStart(2, "0");
    setActivityDate(`${year}-${month}-${day}T${hours}:${minutes}`);
    setCustomFieldValues({});
    setSelectedInternalAttendees([]);
    setSelectedExternalAttendees([]);
    setSelectedGoalIds([]);
    setError(null);
    onOpenChange(false);
  };

  const updateCustomFieldValue = (fieldId: string, value: unknown) => {
    setCustomFieldValues((prev) => ({
      ...prev,
      [fieldId]: value,
    }));
  };

  const toggleInternalAttendee = (userId: string) => {
    setSelectedInternalAttendees((prev) =>
      prev.includes(userId)
        ? prev.filter((id) => id !== userId)
        : [...prev, userId]
    );
  };

  const toggleExternalAttendee = (contactId: string) => {
    setSelectedExternalAttendees((prev) =>
      prev.includes(contactId)
        ? prev.filter((id) => id !== contactId)
        : [...prev, contactId]
    );
  };

  const toggleGoal = (goalId: string) => {
    setSelectedGoalIds((prev) =>
      prev.includes(goalId)
        ? prev.filter((id) => id !== goalId)
        : [...prev, goalId]
    );
  };

  const insertImageAtCursor = (dataUrl: string) => {
    const textarea = textareaRef.current;
    if (!textarea) return;

    const start = textarea.selectionStart;
    const end = textarea.selectionEnd;
    const before = content.substring(0, start);
    const after = content.substring(end);
    const imageMarkdown = `\n![image](${dataUrl})\n`;

    const newContent = before + imageMarkdown + after;
    setContent(newContent);

    // Reset cursor position after state update
    setTimeout(() => {
      textarea.focus();
      const newCursorPos = start + imageMarkdown.length;
      textarea.setSelectionRange(newCursorPos, newCursorPos);
    }, 0);
  };

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (file && file.type.startsWith("image/")) {
      const reader = new FileReader();
      reader.onload = (event) => {
        const result = event.target?.result;
        if (typeof result === "string") {
          insertImageAtCursor(result);
        }
      };
      reader.readAsDataURL(file);
    }
  };

  const handlePaste = (e: React.ClipboardEvent) => {
    const items = e.clipboardData?.items;
    if (!items) return;

    for (let i = 0; i < items.length; i++) {
      if (items[i].type.indexOf("image") !== -1) {
        const file = items[i].getAsFile();
        if (file) {
          const reader = new FileReader();
          reader.onload = (event) => {
            const result = event.target?.result;
            if (typeof result === "string") {
              insertImageAtCursor(result);
            }
          };
          reader.readAsDataURL(file);
        }
      }
    }
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    const files = e.dataTransfer.files;
    if (files.length > 0 && files[0].type.startsWith("image/")) {
      const reader = new FileReader();
      reader.onload = (event) => {
        const result = event.target?.result;
        if (typeof result === "string") {
          insertImageAtCursor(result);
        }
      };
      reader.readAsDataURL(files[0]);
    }
  };

  return (
    <Dialog open={open} onOpenChange={handleClose}>
      <DialogContent aria-describedby={undefined} className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <MessageSquare className="h-5 w-5" />
            Log Activity
          </DialogTitle>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4">
          {/* Activity Type */}
          <div className="space-y-2">
            <Label htmlFor="activityType">Activity Type</Label>
            <Select value={activityTypeId} onValueChange={setActivityTypeId}>
              <SelectTrigger id="activityType">
                <SelectValue placeholder="Select an activity type..." />
              </SelectTrigger>
              <SelectContent>
                {activityTypes?.map((type) => (
                  <SelectItem key={type.id} value={type.id}>
                    {type.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {/* Subject */}
          <div className="space-y-2">
            <Label htmlFor="subject">Subject</Label>
            <Input
              id="subject"
              placeholder="Brief subject for this activity"
              value={subject}
              onChange={(e) => setSubject(e.target.value)}
            />
          </div>

          {/* Activity Date */}
          <div className="space-y-2">
            <Label htmlFor="activityDate">Date & Time</Label>
            <Input
              id="activityDate"
              type="datetime-local"
              value={activityDate}
              onChange={(e) => setActivityDate(e.target.value)}
            />
          </div>

          <GoalMultiSelect
            goals={goals}
            selectedGoalIds={selectedGoalIds}
            open={goalsOpen}
            onOpenChange={setGoalsOpen}
            onToggleGoal={toggleGoal}
            onClearGoals={() => setSelectedGoalIds([])}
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
                <TabsTrigger value="edit" className="text-xs">
                  Edit
                </TabsTrigger>
                <TabsTrigger value="preview" className="text-xs">
                  Preview
                </TabsTrigger>
              </TabsList>
              <TabsContent value="edit" className="mt-2 space-y-2">
                <div className="flex justify-end">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="h-8 text-xs gap-2"
                    onClick={() => fileInputRef.current?.click()}
                  >
                    <ImageIcon className="h-3.5 w-3.5" />
                    Add Image
                  </Button>
                  <input
                    type="file"
                    ref={fileInputRef}
                    className="hidden"
                    accept="image/*"
                    onChange={handleFileChange}
                  />
                </div>
                <Textarea
                  id="content"
                  ref={textareaRef}
                  placeholder="Activity details and notes... Supports **markdown** formatting."
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                  onPaste={handlePaste}
                  onDrop={handleDrop}
                  rows={6}
                  className="font-mono text-sm"
                />
              </TabsContent>
              <TabsContent value="preview" className="mt-2">
                <div className="min-h-[150px] p-3 border rounded-md bg-background text-foreground">
                  {content ? (
                    <MarkdownRenderer allowHtml className="[&_img]:max-h-[400px] [&_img]:rounded-md [&_img]:mx-auto [&_img]:block [&_img]:my-4">
                      {content}
                    </MarkdownRenderer>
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
          {selectedActivityType &&
            selectedActivityType.customFields.length > 0 && (
              <div className="space-y-3 border-t pt-4">
                <Label className="text-base">Additional Fields</Label>
                {selectedActivityType.customFields.map((field) => (
                  <CustomFieldInput
                    key={field.id}
                    field={field}
                    value={customFieldValues[field.id]}
                    onChange={(value) =>
                      updateCustomFieldValue(field.id, value)
                    }
                  />
                ))}
              </div>
            )}

          {/* Internal Attendees */}
          {users && users.length > 0 && (
            <div className="space-y-2 border-t pt-4">
              <Label>Internal Attendees</Label>
              <Popover
                open={internalAttendeesOpen}
                onOpenChange={setInternalAttendeesOpen}
              >
                <PopoverTrigger asChild>
                  <Button
                    variant="outline"
                    role="combobox"
                    aria-expanded={internalAttendeesOpen}
                    className="w-full justify-between h-auto min-h-10"
                  >
                    <div className="flex flex-wrap gap-1 py-1">
                      {selectedInternalAttendees.length === 0 ? (
                        <span className="text-muted-foreground">
                          Select team members...
                        </span>
                      ) : (
                        selectedInternalAttendees.map((userId) => {
                          const user = users.find((u) => u.id === userId);
                          return (
                            <Badge
                              key={userId}
                              variant="secondary"
                              className="mr-1"
                              onClick={(e) => {
                                e.stopPropagation();
                                toggleInternalAttendee(userId);
                              }}
                            >
                              {user?.name || user?.email}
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
                    <CommandInput placeholder="Search team members..." />
                    <CommandList>
                      <CommandEmpty>No team members found.</CommandEmpty>
                      <CommandGroup>
                        {users.map((user) => (
                          <CommandItem
                            key={user.id}
                            value={user.name || user.email}
                            onSelect={() => toggleInternalAttendee(user.id)}
                          >
                            <Check
                              className={cn(
                                "mr-2 h-4 w-4",
                                selectedInternalAttendees.includes(user.id)
                                  ? "opacity-100"
                                  : "opacity-0"
                              )}
                            />
                            <div className="flex flex-col">
                              <span>{user.name || user.email}</span>
                              {user.name && (
                                <span className="text-xs text-muted-foreground">
                                  {user.email}
                                </span>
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
          )}

          {/* External Attendees */}
          {contacts.length > 0 && (
            <div className="space-y-2">
              <Label>External Attendees (Contacts)</Label>
              <Popover
                open={externalAttendeesOpen}
                onOpenChange={setExternalAttendeesOpen}
              >
                <PopoverTrigger asChild>
                  <Button
                    variant="outline"
                    role="combobox"
                    aria-expanded={externalAttendeesOpen}
                    className="w-full justify-between h-auto min-h-10"
                  >
                    <div className="flex flex-wrap gap-1 py-1">
                      {selectedExternalAttendees.length === 0 ? (
                        <span className="text-muted-foreground">
                          Select contacts...
                        </span>
                      ) : (
                        selectedExternalAttendees.map((contactId) => {
                          const contact = contacts.find(
                            (c) => c.id === contactId
                          );
                          return (
                            <Badge
                              key={contactId}
                              variant="secondary"
                              className="mr-1"
                              onClick={(e) => {
                                e.stopPropagation();
                                toggleExternalAttendee(contactId);
                              }}
                            >
                              {contact?.firstName} {contact?.lastName}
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
                    <CommandInput placeholder="Search contacts..." />
                    <CommandList>
                      <CommandEmpty>No contacts found.</CommandEmpty>
                      <CommandGroup>
                        {contacts.map((contact) => (
                          <CommandItem
                            key={contact.id}
                            value={`${contact.firstName} ${contact.lastName} ${
                              contact.email || ""
                            }`}
                            onSelect={() => toggleExternalAttendee(contact.id)}
                          >
                            <Check
                              className={cn(
                                "mr-2 h-4 w-4",
                                selectedExternalAttendees.includes(contact.id)
                                  ? "opacity-100"
                                  : "opacity-0"
                              )}
                            />
                            <div className="flex flex-col">
                              <span>
                                {contact.firstName} {contact.lastName}
                              </span>
                              {contact.title && (
                                <span className="text-xs text-muted-foreground">
                                  {contact.title}
                                </span>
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
          )}

          {error && <p className="text-sm text-red-600">{error}</p>}

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={handleClose}
              disabled={createMutation.isPending}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={createMutation.isPending}>
              {createMutation.isPending ? (
                <>
                  <Loader2 className="h-4 w-4 mr-2 animate-spin" />
                  Saving...
                </>
              ) : (
                "Log Activity"
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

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
