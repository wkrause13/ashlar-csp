import { useState } from "react";
import ReactMarkdown from "react-markdown";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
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
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Checkbox } from "@/components/ui/checkbox";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  Plus,
  Pencil,
  Trash2,
  Loader2,
  GripVertical,
  X,
  MessageSquare,
  Phone,
  Video,
  Mail,
  Calendar,
  Users,
  FileText,
  ClipboardList,
  Target,
  Handshake,
  Presentation,
  Coffee,
  type LucideIcon,
} from "lucide-react";
import { api } from "@/api/client";
import type {
  ActivityTypeConfig,
  CustomFieldDefinition,
  CustomFieldType,
} from "@/api/types";

function generateId(): string {
  return crypto.randomUUID();
}

// Available icons for activity types
const ACTIVITY_ICONS: { name: string; icon: LucideIcon }[] = [
  { name: "message-square", icon: MessageSquare },
  { name: "phone", icon: Phone },
  { name: "video", icon: Video },
  { name: "mail", icon: Mail },
  { name: "calendar", icon: Calendar },
  { name: "users", icon: Users },
  { name: "file-text", icon: FileText },
  { name: "clipboard-list", icon: ClipboardList },
  { name: "target", icon: Target },
  { name: "handshake", icon: Handshake },
  { name: "presentation", icon: Presentation },
  { name: "coffee", icon: Coffee },
];

// Available colors for activity types
const ACTIVITY_COLORS = [
  { name: "blue", class: "bg-blue-500", ring: "ring-blue-500" },
  { name: "green", class: "bg-green-500", ring: "ring-green-500" },
  { name: "purple", class: "bg-purple-500", ring: "ring-purple-500" },
  { name: "orange", class: "bg-orange-500", ring: "ring-orange-500" },
  { name: "red", class: "bg-red-500", ring: "ring-red-500" },
  { name: "yellow", class: "bg-yellow-500", ring: "ring-yellow-500" },
  { name: "pink", class: "bg-pink-500", ring: "ring-pink-500" },
  { name: "teal", class: "bg-teal-500", ring: "ring-teal-500" },
  { name: "indigo", class: "bg-indigo-500", ring: "ring-indigo-500" },
  { name: "gray", class: "bg-gray-500", ring: "ring-gray-500" },
];

function getIconComponent(iconName: string): LucideIcon {
  const found = ACTIVITY_ICONS.find((i) => i.name === iconName);
  return found?.icon || MessageSquare;
}

function getColorClass(colorName: string): string {
  const found = ACTIVITY_COLORS.find((c) => c.name === colorName);
  return found?.class || "bg-blue-500";
}

export function ActivityTypesSection() {
  const queryClient = useQueryClient();
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [editingType, setEditingType] = useState<ActivityTypeConfig | null>(null);

  const { data: activityTypes, isLoading } = useQuery({
    queryKey: ["activityTypes"],
    queryFn: api.listActivityTypes,
  });

  const createMutation = useMutation({
    mutationFn: api.createActivityType,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["activityTypes"] });
      setIsModalOpen(false);
      setEditingType(null);
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, data }: { id: string; data: Parameters<typeof api.updateActivityType>[1] }) =>
      api.updateActivityType(id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["activityTypes"] });
      setIsModalOpen(false);
      setEditingType(null);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: api.deleteActivityType,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["activityTypes"] });
    },
  });

  const handleCreate = () => {
    setEditingType(null);
    setIsModalOpen(true);
  };

  const handleEdit = (type: ActivityTypeConfig) => {
    if (type.systemType) {
      return;
    }
    setEditingType(type);
    setIsModalOpen(true);
  };

  const handleDelete = (id: string) => {
    const type = activityTypes?.find((item) => item.id === id);
    if (type?.systemType) {
      return;
    }
    if (confirm("Are you sure you want to delete this activity type?")) {
      deleteMutation.mutate(id);
    }
  };

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between">
          <div>
            <CardTitle>Activity Types</CardTitle>
            <CardDescription>
              Configure activity types for logging customer interactions
            </CardDescription>
          </div>
          <Button onClick={handleCreate} size="sm">
            <Plus className="h-4 w-4 mr-2" />
            Add Activity Type
          </Button>
        </div>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <div className="flex items-center justify-center py-8">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        ) : activityTypes && activityTypes.length > 0 ? (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-[60px]">Icon</TableHead>
                <TableHead>Name</TableHead>
                <TableHead>Description</TableHead>
                <TableHead>Custom Fields</TableHead>
                <TableHead className="w-[100px]"></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {activityTypes.map((type) => {
                const IconComponent = getIconComponent(type.icon);
                const colorClass = getColorClass(type.color);
                const isSystemType = !!type.systemType;
                return (
                <TableRow key={type.id} className={isSystemType ? "bg-muted/30" : undefined}>
                  <TableCell>
                    <div className={`w-8 h-8 rounded-md ${colorClass} flex items-center justify-center`}>
                      <IconComponent className="h-4 w-4 text-white" />
                    </div>
                  </TableCell>
                  <TableCell className="font-medium">
                    <div className="flex items-center gap-2">
                      <span>{type.name}</span>
                      {isSystemType && (
                        <Badge variant="secondary" className="text-[10px] uppercase tracking-wide">
                          {`System: ${type.systemType}`}
                        </Badge>
                      )}
                    </div>
                  </TableCell>
                  <TableCell className="text-muted-foreground max-w-[200px] truncate">
                    {type.description || "-"}
                  </TableCell>
                  <TableCell>
                    <div className="flex gap-1 flex-wrap">
                      {type.customFields.length > 0 ? (
                        type.customFields.map((field) => (
                          <Badge key={field.id} variant="secondary" className="text-xs">
                            {field.name}
                          </Badge>
                        ))
                      ) : (
                        <span className="text-muted-foreground text-sm">None</span>
                      )}
                    </div>
                  </TableCell>
                  <TableCell>
                    <div className="flex gap-1">
                      <Button
                        variant="ghost"
                        size="icon"
                        className="h-8 w-8"
                        onClick={() => handleEdit(type)}
                        disabled={isSystemType}
                        title={isSystemType ? "System-backed activity types cannot be edited" : undefined}
                      >
                        <Pencil className="h-4 w-4" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon"
                        className="h-8 w-8 text-red-600 hover:text-red-700"
                        onClick={() => handleDelete(type.id)}
                        disabled={deleteMutation.isPending || isSystemType}
                        title={isSystemType ? "System-backed activity types cannot be deleted" : undefined}
                      >
                        <Trash2 className="h-4 w-4" />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              );
              })}
            </TableBody>
          </Table>
        ) : (
          <p className="text-muted-foreground text-center py-8">
            No activity types configured. Create one to get started.
          </p>
        )}
      </CardContent>

      <ActivityTypeModal
        open={isModalOpen}
        onOpenChange={setIsModalOpen}
        editingType={editingType}
        onSubmit={(data) => {
          if (editingType) {
            updateMutation.mutate({ id: editingType.id, data });
          } else {
            createMutation.mutate(data);
          }
        }}
        isSubmitting={createMutation.isPending || updateMutation.isPending}
      />
    </Card>
  );
}

interface ActivityTypeModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  editingType: ActivityTypeConfig | null;
  onSubmit: (data: { name: string; description?: string; defaultContent?: string; customFields?: CustomFieldDefinition[]; icon?: string; color?: string }) => void;
  isSubmitting: boolean;
}

function ActivityTypeModal({
  open,
  onOpenChange,
  editingType,
  onSubmit,
  isSubmitting,
}: ActivityTypeModalProps) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [defaultContent, setDefaultContent] = useState("");
  const [customFields, setCustomFields] = useState<CustomFieldDefinition[]>([]);
  const [icon, setIcon] = useState("message-square");
  const [color, setColor] = useState("blue");
  const [error, setError] = useState<string | null>(null);

  // Reset form when modal opens/closes or editingType changes
  const resetForm = () => {
    if (editingType) {
      setName(editingType.name);
      setDescription(editingType.description || "");
      setDefaultContent(editingType.defaultContent || "");
      setCustomFields(editingType.customFields || []);
      setIcon(editingType.icon || "message-square");
      setColor(editingType.color || "blue");
    } else {
      setName("");
      setDescription("");
      setDefaultContent("");
      setCustomFields([]);
      setIcon("message-square");
      setColor("blue");
    }
    setError(null);
  };

  const handleOpenChange = (newOpen: boolean) => {
    if (newOpen) {
      resetForm();
    }
    onOpenChange(newOpen);
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();

    if (!name.trim()) {
      setError("Name is required");
      return;
    }

    onSubmit({
      name: name.trim(),
      description: description.trim() || undefined,
      defaultContent: defaultContent.trim() || undefined,
      customFields: customFields.length > 0 ? customFields : undefined,
      icon,
      color,
    });
  };

  const addCustomField = () => {
    setCustomFields([
      ...customFields,
      {
        id: generateId(),
        name: "",
        type: "text",
        required: false,
      },
    ]);
  };

  const updateCustomField = (index: number, updates: Partial<CustomFieldDefinition>) => {
    const newFields = [...customFields];
    newFields[index] = { ...newFields[index], ...updates };
    setCustomFields(newFields);
  };

  const removeCustomField = (index: number) => {
    setCustomFields(customFields.filter((_, i) => i !== index));
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="max-w-2xl max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>
            {editingType ? "Edit Activity Type" : "Create Activity Type"}
          </DialogTitle>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="name">Name *</Label>
            <Input
              id="name"
              placeholder="e.g., Customer Call, QBR, Technical Review"
              value={name}
              onChange={(e) => setName(e.target.value)}
              autoFocus
            />
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-2">
              <Label>Icon</Label>
              <div className="grid grid-cols-6 gap-1.5">
                {ACTIVITY_ICONS.map((iconOption) => {
                  const IconComp = iconOption.icon;
                  const isSelected = icon === iconOption.name;
                  return (
                    <button
                      key={iconOption.name}
                      type="button"
                      onClick={() => setIcon(iconOption.name)}
                      className={`p-2 rounded-md border transition-all ${
                        isSelected
                          ? "border-primary bg-primary/10 ring-2 ring-primary"
                          : "border-border hover:border-primary/50 hover:bg-muted"
                      }`}
                    >
                      <IconComp className="h-4 w-4 mx-auto" />
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="space-y-2">
              <Label>Color</Label>
              <div className="grid grid-cols-5 gap-1.5">
                {ACTIVITY_COLORS.map((colorOption) => {
                  const isSelected = color === colorOption.name;
                  return (
                    <button
                      key={colorOption.name}
                      type="button"
                      onClick={() => setColor(colorOption.name)}
                      className={`h-8 rounded-md transition-all ${colorOption.class} ${
                        isSelected ? "ring-2 ring-offset-2 ring-primary" : "hover:opacity-80"
                      }`}
                    />
                  );
                })}
              </div>
              <div className="flex items-center gap-2 mt-2">
                <span className="text-sm text-muted-foreground">Preview:</span>
                <div className={`w-8 h-8 rounded-md ${getColorClass(color)} flex items-center justify-center`}>
                  {(() => {
                    const IconPreview = getIconComponent(icon);
                    return <IconPreview className="h-4 w-4 text-white" />;
                  })()}
                </div>
              </div>
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="description">Description</Label>
            <Input
              id="description"
              placeholder="Brief description of this activity type"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>

          <div className="space-y-2">
            <Label>Default Content Template</Label>
            <Tabs defaultValue="edit" className="w-full">
              <TabsList className="grid w-full grid-cols-2 h-8">
                <TabsTrigger value="edit" className="text-xs">Edit</TabsTrigger>
                <TabsTrigger value="preview" className="text-xs">Preview</TabsTrigger>
              </TabsList>
              <TabsContent value="edit" className="mt-2">
                <Textarea
                  id="defaultContent"
                  placeholder="Template text to pre-fill when logging this activity type... Supports **markdown** formatting."
                  value={defaultContent}
                  onChange={(e) => setDefaultContent(e.target.value)}
                  rows={6}
                  className="font-mono text-sm"
                />
              </TabsContent>
              <TabsContent value="preview" className="mt-2">
                <div className="min-h-[150px] p-3 border rounded-md bg-background text-foreground">
                  {defaultContent ? (
                    <div className="prose prose-sm max-w-none [&_*]:text-inherit [&_h1]:text-foreground [&_h2]:text-foreground [&_h3]:text-foreground [&_p]:text-foreground [&_li]:text-foreground [&_strong]:text-foreground [&_a]:text-primary">
                      <ReactMarkdown>{defaultContent}</ReactMarkdown>
                    </div>
                  ) : (
                    <p className="text-sm text-muted-foreground italic">
                      No content to preview. Start typing in the Edit tab.
                    </p>
                  )}
                </div>
              </TabsContent>
            </Tabs>
            <p className="text-xs text-muted-foreground">
              This will be pre-filled when users create a new activity of this type. Supports Markdown formatting.
            </p>
          </div>

          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label>Custom Fields</Label>
              <Button type="button" variant="outline" size="sm" onClick={addCustomField}>
                <Plus className="h-4 w-4 mr-1" />
                Add Field
              </Button>
            </div>

            {customFields.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                No custom fields. Add fields to capture additional information.
              </p>
            ) : (
              <div className="space-y-2">
                {customFields.map((field, index) => (
                  <CustomFieldEditor
                    key={field.id}
                    field={field}
                    onChange={(updates) => updateCustomField(index, updates)}
                    onRemove={() => removeCustomField(index)}
                  />
                ))}
              </div>
            )}
          </div>

          {error && <p className="text-sm text-red-600">{error}</p>}

          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
              disabled={isSubmitting}
            >
              Cancel
            </Button>
            <Button type="submit" disabled={isSubmitting}>
              {isSubmitting ? (
                <>
                  <Loader2 className="h-4 w-4 mr-2 animate-spin" />
                  Saving...
                </>
              ) : editingType ? (
                "Save Changes"
              ) : (
                "Create"
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

interface CustomFieldEditorProps {
  field: CustomFieldDefinition;
  onChange: (updates: Partial<CustomFieldDefinition>) => void;
  onRemove: () => void;
}

function CustomFieldEditor({ field, onChange, onRemove }: CustomFieldEditorProps) {
  const [optionsText, setOptionsText] = useState(field.options?.join(", ") || "");

  return (
    <div className="flex gap-2 items-start p-3 border rounded-lg bg-muted/30">
      <GripVertical className="h-4 w-4 text-muted-foreground mt-2.5 cursor-move" />

      <div className="flex-1 grid grid-cols-[1fr_120px_auto] gap-2">
        <Input
          placeholder="Field name"
          value={field.name}
          onChange={(e) => onChange({ name: e.target.value })}
        />

        <Select
          value={field.type}
          onValueChange={(v) => onChange({ type: v as CustomFieldType })}
        >
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="text">Text</SelectItem>
            <SelectItem value="date">Date</SelectItem>
            <SelectItem value="dropdown">Dropdown</SelectItem>
            <SelectItem value="checkbox">Checkbox</SelectItem>
          </SelectContent>
        </Select>

        <div className="flex items-center gap-2">
          <Checkbox
            id={`required-${field.id}`}
            checked={field.required}
            onCheckedChange={(checked) => onChange({ required: checked === true })}
          />
          <Label htmlFor={`required-${field.id}`} className="text-sm">
            Required
          </Label>
        </div>
      </div>

      {field.type === "dropdown" && (
        <div className="flex-1">
          <Input
            placeholder="Options (comma-separated)"
            value={optionsText}
            onChange={(e) => {
              setOptionsText(e.target.value);
              onChange({
                options: e.target.value
                  .split(",")
                  .map((o) => o.trim())
                  .filter((o) => o),
              });
            }}
          />
        </div>
      )}

      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="h-8 w-8 text-red-600 hover:text-red-700"
        onClick={onRemove}
      >
        <X className="h-4 w-4" />
      </Button>
    </div>
  );
}
