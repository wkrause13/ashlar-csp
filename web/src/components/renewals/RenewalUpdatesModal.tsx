import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import type { ActivityLog } from "@/api/types";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { MarkdownTextarea } from "@/components/ui/markdown-textarea";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";
import { Badge } from "@/components/ui/badge";
import { Loader2, Pencil, X, Check, Plus, MessageSquare, Clock } from "lucide-react";
import { cn } from "@/lib/utils";

const SYSTEM_TYPE_RENEWAL_UPDATE = "renewal_update";

function formatRelativeTime(date: Date): string {
  const now = new Date();
  const diffMs = now.getTime() - date.getTime();
  const diffMins = Math.floor(diffMs / 60000);
  const diffHours = Math.floor(diffMs / 3600000);
  const diffDays = Math.floor(diffMs / 86400000);

  if (diffMins < 1) return "Just now";
  if (diffMins < 60) return `${diffMins}m ago`;
  if (diffHours < 24) return `${diffHours}h ago`;
  if (diffDays < 7) return `${diffDays}d ago`;
  return date.toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric" });
}

interface RenewalUpdatesModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  companyId: string;
  companyName?: string;
}

export function RenewalUpdatesModal({ open, onOpenChange, companyId, companyName }: RenewalUpdatesModalProps) {
  const queryClient = useQueryClient();
  const [newValue, setNewValue] = useState("");
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editValue, setEditValue] = useState<string>("");
  const [showAddForm, setShowAddForm] = useState(false);

  const { data, isLoading, isError } = useQuery({
    queryKey: ["renewalUpdates", companyId],
    enabled: open && Boolean(companyId),
    queryFn: () => api.listActivityLogs(companyId, 100, 0, undefined, SYSTEM_TYPE_RENEWAL_UPDATE),
  });

  const updates = useMemo(() => data?.logs ?? [], [data]);

  const createMutation = useMutation({
    mutationFn: (content: string) =>
      api.createActivityLog(companyId, {
        subject: "Renewal Update",
        content,
        activityDate: new Date().toISOString(),
        customFieldValues: { system_type: SYSTEM_TYPE_RENEWAL_UPDATE },
      }),
    onSuccess: async () => {
      setNewValue("");
      setShowAddForm(false);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["renewalUpdates", companyId] }),
        queryClient.invalidateQueries({ queryKey: ["renewals"] }),
        queryClient.invalidateQueries({ queryKey: ["activities", companyId] }),
      ]);
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, content }: { id: string; content: string }) =>
      api.updateActivityLog(companyId, id, {
        subject: "Renewal Update",
        content,
        customFieldValues: { system_type: SYSTEM_TYPE_RENEWAL_UPDATE },
      }),
    onSuccess: async () => {
      setEditingId(null);
      setEditValue("");
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["renewalUpdates", companyId] }),
        queryClient.invalidateQueries({ queryKey: ["renewals"] }),
        queryClient.invalidateQueries({ queryKey: ["activities", companyId] }),
      ]);
    },
  });

  const handleStartEdit = (u: ActivityLog) => {
    setEditingId(u.id);
    setEditValue(u.content ?? "");
  };

  const handleCancelEdit = () => {
    setEditingId(null);
    setEditValue("");
  };

  const handleSaveEdit = () => {
    if (!editingId) return;
    updateMutation.mutate({ id: editingId, content: editValue });
  };

  const handleAdd = () => {
    const trimmed = newValue.trim();
    if (!trimmed) return;
    createMutation.mutate(trimmed);
  };

  const handleCancelAdd = () => {
    setNewValue("");
    setShowAddForm(false);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="max-w-3xl max-h-[85vh] flex flex-col"
        onOpenAutoFocus={(e) => e.preventDefault()}
      >
        <DialogHeader className="flex-shrink-0">
          <div className="flex items-center justify-between">
            <DialogTitle className="text-lg">
              Renewal Updates{companyName ? `: ${companyName}` : ""}
            </DialogTitle>
            {!showAddForm && (
              <Button
                size="sm"
                onClick={() => setShowAddForm(true)}
                className="mr-6"
              >
                <Plus className="h-4 w-4 mr-1" />
                New Update
              </Button>
            )}
          </div>
          {updates.length > 0 && (
            <p className="text-xs text-muted-foreground mt-1">
              {updates.length} update{updates.length !== 1 ? "s" : ""} — latest shown first
            </p>
          )}
        </DialogHeader>

        <div className="flex-1 overflow-y-auto min-h-0 space-y-4 pr-1">
          {/* Add Update Form (collapsible, shown at top when active) */}
          {showAddForm && (
            <div className="rounded-lg border-2 border-dashed border-primary/30 bg-primary/5 p-4 space-y-3">
              <div className="flex items-center gap-2 text-sm font-medium">
                <Plus className="h-4 w-4 text-primary" />
                New Update
              </div>
              <MarkdownTextarea
                value={newValue}
                onChange={setNewValue}
                className="min-h-[100px]"
                placeholder="What's the latest on this renewal?"
                editorLabel="Renewal update editor"
                previewClassName="max-h-[200px] overflow-y-auto"
              />
              <div className="flex items-center justify-between">
                <div className="text-xs text-muted-foreground">
                  Appears in account timeline and activity log.
                </div>
                <div className="flex items-center gap-2">
                  <Button variant="ghost" size="sm" onClick={handleCancelAdd} disabled={createMutation.isPending}>
                    Cancel
                  </Button>
                  <Button size="sm" onClick={handleAdd} disabled={createMutation.isPending || newValue.trim().length === 0}>
                    {createMutation.isPending && <Loader2 className="h-4 w-4 animate-spin mr-1" />}
                    Post Update
                  </Button>
                </div>
              </div>
            </div>
          )}

          {/* History / Timeline */}
          {isLoading ? (
            <div className="flex items-center justify-center gap-2 py-12 text-sm text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" />
              Loading updates...
            </div>
          ) : isError ? (
            <div className="text-sm text-destructive py-8 text-center">Failed to load renewal updates.</div>
          ) : updates.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-12 text-center">
              <MessageSquare className="h-10 w-10 text-muted-foreground/40 mb-3" />
              <div className="text-sm font-medium text-muted-foreground">No renewal updates yet</div>
              <p className="text-xs text-muted-foreground mt-1 mb-4">
                Add the first update to track renewal progress for this account.
              </p>
              {!showAddForm && (
                <Button size="sm" variant="outline" onClick={() => setShowAddForm(true)}>
                  <Plus className="h-4 w-4 mr-1" />
                  Add First Update
                </Button>
              )}
            </div>
          ) : (
            <div className="relative">
              {/* Vertical timeline line */}
              <div className="absolute left-[15px] top-2 bottom-2 w-px bg-border" />

              <div className="space-y-1">
                {updates.map((u, index) => {
                  const createdAt = u.activityDate ? new Date(u.activityDate) : null;
                  const updatedAt = u.updatedAt ? new Date(u.updatedAt) : null;
                  const isEdited =
                    createdAt && updatedAt ? updatedAt.getTime() > createdAt.getTime() + 5000 : false;
                  const isEditing = editingId === u.id;
                  const isLatest = index === 0;

                  return (
                    <div key={u.id} className="relative pl-9 pb-4">
                      {/* Timeline dot */}
                      <div
                        className={cn(
                          "absolute left-[11px] top-[6px] h-[9px] w-[9px] rounded-full border-2",
                          isLatest
                            ? "border-primary bg-primary"
                            : "border-muted-foreground/40 bg-background"
                        )}
                      />

                      <div
                        className={cn(
                          "group rounded-lg border p-4 transition-colors",
                          isEditing && "border-primary/50 bg-primary/5",
                          isLatest && !isEditing && "border-primary/20 bg-card"
                        )}
                      >
                        {/* Header */}
                        <div className="flex items-start justify-between gap-3 mb-2">
                          <div className="flex items-center gap-2 min-w-0 flex-wrap">
                            {isLatest && (
                              <Badge variant="secondary" className="text-[10px] px-1.5 py-0 bg-primary/10 text-primary border-primary/20">
                                Latest
                              </Badge>
                            )}
                            {u.createdByName && (
                              <span className="text-xs font-medium text-foreground">{u.createdByName}</span>
                            )}
                            <div className="flex items-center gap-1 text-xs text-muted-foreground">
                              <Clock className="h-3 w-3" />
                              {createdAt ? formatRelativeTime(createdAt) : "Unknown"}
                            </div>
                            {isEdited && (
                              <span className="text-[10px] text-muted-foreground italic">
                                (edited)
                              </span>
                            )}
                          </div>

                          <div className="flex items-center gap-1 flex-shrink-0">
                            {isEditing ? (
                              <>
                                <Button variant="ghost" size="sm" onClick={handleCancelEdit} disabled={updateMutation.isPending} className="h-7 px-2 text-xs">
                                  <X className="h-3 w-3 mr-1" />
                                  Cancel
                                </Button>
                                <Button size="sm" onClick={handleSaveEdit} disabled={updateMutation.isPending} className="h-7 px-2 text-xs">
                                  {updateMutation.isPending ? (
                                    <Loader2 className="h-3 w-3 animate-spin mr-1" />
                                  ) : (
                                    <Check className="h-3 w-3 mr-1" />
                                  )}
                                  Save
                                </Button>
                              </>
                            ) : (
                              <Button variant="ghost" size="sm" onClick={() => handleStartEdit(u)} className="h-7 px-2 text-xs opacity-0 group-hover:opacity-100 hover:opacity-100 focus:opacity-100">
                                <Pencil className="h-3 w-3 mr-1" />
                                Edit
                              </Button>
                            )}
                          </div>
                        </div>

                        {/* Content */}
                        <div>
                          {isEditing ? (
                            <MarkdownTextarea
                              value={editValue}
                              onChange={setEditValue}
                              className="min-h-[100px]"
                              placeholder="Edit renewal update..."
                              editorLabel="Edit renewal update editor"
                              previewClassName="max-h-[200px] overflow-y-auto"
                            />
                          ) : (
                            <MarkdownRenderer variant="compact">{u.content || ""}</MarkdownRenderer>
                          )}
                        </div>

                        {/* Full timestamp */}
                        {createdAt && !isEditing && (
                          <div className="text-[10px] text-muted-foreground/60 mt-2">
                            {createdAt.toLocaleString("en-US", {
                              weekday: "short",
                              month: "short",
                              day: "numeric",
                              year: "numeric",
                              hour: "numeric",
                              minute: "2-digit",
                            })}
                            {isEdited && updatedAt
                              ? ` — edited ${updatedAt.toLocaleString("en-US", {
                                  month: "short",
                                  day: "numeric",
                                  hour: "numeric",
                                  minute: "2-digit",
                                })}`
                              : ""}
                          </div>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
