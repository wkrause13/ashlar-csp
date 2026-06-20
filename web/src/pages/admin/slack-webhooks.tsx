import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Navigate } from "react-router-dom";
import { api } from "@/api/client";
import type { SlackWebhook, CreateSlackWebhookRequest, UpdateSlackWebhookRequest } from "@/api/types";
import { useAuth } from "@/context/AuthContext";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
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
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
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
import {
  AlertCircle,
  Check,
  Loader2,
  MessageSquare,
  Pencil,
  Plus,
  Send,
  Trash2,
  Webhook,
} from "lucide-react";
import { formatDistanceToNow } from "date-fns";

export function SlackWebhooksPage() {
  const queryClient = useQueryClient();
  const { isAdmin, isLoading: authLoading } = useAuth();
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [createDialogOpen, setCreateDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);
  const [selectedWebhook, setSelectedWebhook] = useState<SlackWebhook | null>(null);
  const [affectedTriggers, setAffectedTriggers] = useState<{ id: string; name: string }[]>([]);
  const [checkingUsage, setCheckingUsage] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  // Form state
  const [formData, setFormData] = useState<CreateSlackWebhookRequest>({
    name: "",
    description: "",
    webhookUrl: "",
    defaultChannel: "",
  });

  const { data: webhooks, isLoading } = useQuery({
    queryKey: ["slackWebhooks"],
    queryFn: api.listSlackWebhooks,
    enabled: isAdmin,
  });

  const createMutation = useMutation({
    mutationFn: (data: CreateSlackWebhookRequest) => api.createSlackWebhook(data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["slackWebhooks"] });
      setCreateDialogOpen(false);
      resetForm();
      setSuccess("Webhook created successfully");
      setTimeout(() => setSuccess(null), 5000);
    },
    onError: (err: Error) => {
      setFormError(err.message);
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, data }: { id: string; data: UpdateSlackWebhookRequest }) =>
      api.updateSlackWebhook(id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["slackWebhooks"] });
      setEditDialogOpen(false);
      setSelectedWebhook(null);
      resetForm();
      setSuccess("Webhook updated successfully");
      setTimeout(() => setSuccess(null), 5000);
    },
    onError: (err: Error) => {
      setFormError(err.message);
    },
  });

  const deleteMutation = useMutation({
    mutationFn: ({ id, force }: { id: string; force: boolean }) => api.deleteSlackWebhook(id, force),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["slackWebhooks"] });
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
      setDeleteDialogOpen(false);
      setSelectedWebhook(null);
      setAffectedTriggers([]);
      const msg = affectedTriggers.length > 0
        ? `Webhook deleted and removed from ${affectedTriggers.length} trigger(s)`
        : "Webhook deleted successfully";
      setSuccess(msg);
      setTimeout(() => setSuccess(null), 5000);
    },
    onError: (err: Error) => {
      setError(err.message);
    },
  });

  const testMutation = useMutation({
    mutationFn: (id: string) => api.testSlackWebhook(id),
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ["slackWebhooks"] });
      setSuccess(result.message || "Test message sent successfully");
      setTimeout(() => setSuccess(null), 5000);
    },
    onError: (err: Error) => {
      setError(err.message);
    },
  });

  const resetForm = () => {
    setFormData({
      name: "",
      description: "",
      webhookUrl: "",
      defaultChannel: "",
    });
    setFormError(null);
  };

  const handleCreate = () => {
    setFormError(null);
    if (!formData.name.trim()) {
      setFormError("Name is required");
      return;
    }
    if (!formData.webhookUrl.trim()) {
      setFormError("Webhook URL is required");
      return;
    }
    if (!formData.webhookUrl.startsWith("https://hooks.slack.com/")) {
      setFormError("Webhook URL must be a valid Slack webhook URL");
      return;
    }
    createMutation.mutate(formData);
  };

  const handleUpdate = () => {
    if (!selectedWebhook) return;
    setFormError(null);
    if (!formData.name.trim()) {
      setFormError("Name is required");
      return;
    }
    updateMutation.mutate({
      id: selectedWebhook.id,
      data: {
        name: formData.name,
        description: formData.description || undefined,
        webhookUrl: formData.webhookUrl || undefined,
        defaultChannel: formData.defaultChannel || undefined,
      },
    });
  };

  const openEditDialog = (webhook: SlackWebhook) => {
    setSelectedWebhook(webhook);
    setFormData({
      name: webhook.name,
      description: webhook.description || "",
      webhookUrl: "", // Don't show existing URL for security
      defaultChannel: webhook.defaultChannel || "",
    });
    setFormError(null);
    setEditDialogOpen(true);
  };

  const openDeleteDialog = async (webhook: SlackWebhook) => {
    setSelectedWebhook(webhook);
    setAffectedTriggers([]);
    setCheckingUsage(true);
    setDeleteDialogOpen(true);

    try {
      const usage = await api.getSlackWebhookUsage(webhook.id);
      setAffectedTriggers(usage.triggers);
    } catch {
      // If usage check fails, proceed without the list
      setAffectedTriggers([]);
    } finally {
      setCheckingUsage(false);
    }
  };

  const handleTest = (webhook: SlackWebhook) => {
    setError(null);
    testMutation.mutate(webhook.id);
  };

  // Redirect non-admins
  if (!authLoading && !isAdmin) {
    return <Navigate to="/" replace />;
  }

  const activeWebhooks = webhooks?.filter((w) => w.isActive) ?? [];
  const inactiveWebhooks = webhooks?.filter((w) => !w.isActive) ?? [];

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-3xl font-bold tracking-tight flex items-center gap-3">
            <Webhook className="h-8 w-8" />
            Slack Webhooks
          </h2>
          <p className="text-muted-foreground">
            Manage Slack webhook integrations for trigger notifications
          </p>
        </div>
        <Button onClick={() => { resetForm(); setCreateDialogOpen(true); }}>
          <Plus className="h-4 w-4 mr-2" />
          Add Webhook
        </Button>
      </div>

      {/* Stats Cards */}
      <div className="grid gap-4 md:grid-cols-3">
        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Total Webhooks</CardTitle>
            <Webhook className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{webhooks?.length ?? 0}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Active</CardTitle>
            <Check className="h-4 w-4 text-green-500" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-green-600">{activeWebhooks.length}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Inactive</CardTitle>
            <AlertCircle className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold text-muted-foreground">{inactiveWebhooks.length}</div>
          </CardContent>
        </Card>
      </div>

      {/* Alerts */}
      {error && (
        <div className="flex items-center gap-2 p-3 bg-destructive/10 text-destructive rounded-md">
          <AlertCircle className="h-4 w-4" />
          <span className="text-sm">{error}</span>
        </div>
      )}

      {success && (
        <div className="flex items-center gap-2 p-3 bg-green-500/10 text-green-600 dark:text-green-400 rounded-md">
          <Check className="h-4 w-4" />
          <span className="text-sm">{success}</span>
        </div>
      )}

      {/* Webhooks Table */}
      <Card>
        <CardHeader>
          <CardTitle>All Webhooks</CardTitle>
          <CardDescription>
            Webhooks are used by triggers to send notifications to Slack channels.
            Create a webhook in Slack first, then register it here.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {isLoading ? (
            <div className="flex items-center justify-center py-8">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : webhooks && webhooks.length > 0 ? (
            <div className="rounded-md border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Name</TableHead>
                    <TableHead>Default Channel</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead>Last Used</TableHead>
                    <TableHead>Last Error</TableHead>
                    <TableHead className="w-[180px]">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {webhooks.map((webhook) => (
                    <TableRow key={webhook.id}>
                      <TableCell>
                        <div>
                          <div className="font-medium flex items-center gap-2">
                            <MessageSquare className="h-4 w-4 text-muted-foreground" />
                            {webhook.name}
                          </div>
                          {webhook.description && (
                            <p className="text-sm text-muted-foreground">{webhook.description}</p>
                          )}
                        </div>
                      </TableCell>
                      <TableCell>
                        {webhook.defaultChannel ? (
                          <code className="text-sm bg-muted px-1.5 py-0.5 rounded">
                            {webhook.defaultChannel}
                          </code>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </TableCell>
                      <TableCell>
                        <Badge variant={webhook.isActive ? "default" : "secondary"}>
                          {webhook.isActive ? "Active" : "Inactive"}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-muted-foreground">
                        {webhook.lastUsedAt
                          ? formatDistanceToNow(new Date(webhook.lastUsedAt), { addSuffix: true })
                          : "Never"}
                      </TableCell>
                      <TableCell>
                        {webhook.lastErrorAt ? (
                          <div className="text-sm">
                            <span className="text-destructive">
                              {formatDistanceToNow(new Date(webhook.lastErrorAt), { addSuffix: true })}
                            </span>
                            {webhook.lastErrorMessage && (
                              <p className="text-xs text-muted-foreground truncate max-w-[150px]" title={webhook.lastErrorMessage}>
                                {webhook.lastErrorMessage}
                              </p>
                            )}
                          </div>
                        ) : (
                          <span className="text-muted-foreground">—</span>
                        )}
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center gap-1">
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8"
                            onClick={() => handleTest(webhook)}
                            disabled={testMutation.isPending}
                            title="Send test message"
                          >
                            {testMutation.isPending ? (
                              <Loader2 className="h-4 w-4 animate-spin" />
                            ) : (
                              <Send className="h-4 w-4" />
                            )}
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8"
                            onClick={() => openEditDialog(webhook)}
                            title="Edit webhook"
                          >
                            <Pencil className="h-4 w-4" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8 text-muted-foreground hover:text-destructive"
                            onClick={() => openDeleteDialog(webhook)}
                            disabled={deleteMutation.isPending}
                            title="Delete webhook"
                          >
                            <Trash2 className="h-4 w-4" />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          ) : (
            <div className="text-center py-12">
              <Webhook className="h-12 w-12 mx-auto text-muted-foreground mb-4" />
              <h3 className="text-lg font-medium mb-2">No webhooks configured</h3>
              <p className="text-muted-foreground mb-4">
                Add a Slack webhook to enable trigger notifications
              </p>
              <Button onClick={() => { resetForm(); setCreateDialogOpen(true); }}>
                <Plus className="h-4 w-4 mr-2" />
                Add Webhook
              </Button>
            </div>
          )}
        </CardContent>
      </Card>

      {/* Create Dialog */}
      <Dialog open={createDialogOpen} onOpenChange={(open) => {
        setCreateDialogOpen(open);
        if (!open) setFormError(null);
      }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Add Slack Webhook</DialogTitle>
            <DialogDescription>
              Create an Incoming Webhook in Slack, then paste the URL here.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-4">
            {formError && (
              <div className="flex items-center gap-2 p-3 bg-destructive/10 text-destructive rounded-md text-sm">
                <AlertCircle className="h-4 w-4 shrink-0" />
                <span>{formError}</span>
              </div>
            )}
            <div className="space-y-2">
              <Label htmlFor="name">Name *</Label>
              <Input
                id="name"
                placeholder="e.g., customer-alerts"
                value={formData.name}
                onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              />
              <p className="text-xs text-muted-foreground">
                This name is used to reference the webhook in triggers
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="description">Description</Label>
              <Textarea
                id="description"
                placeholder="e.g., Alerts for at-risk customers"
                value={formData.description}
                onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                rows={2}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="webhookUrl">Webhook URL *</Label>
              <Input
                id="webhookUrl"
                type="password"
                placeholder="https://hooks.slack.com/services/..."
                value={formData.webhookUrl}
                onChange={(e) => setFormData({ ...formData, webhookUrl: e.target.value })}
              />
              <p className="text-xs text-muted-foreground">
                Get this from Slack: Apps → Incoming Webhooks → Add to Channel
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="defaultChannel">Default Channel</Label>
              <Input
                id="defaultChannel"
                placeholder="#channel-name"
                value={formData.defaultChannel}
                onChange={(e) => setFormData({ ...formData, defaultChannel: e.target.value })}
              />
              <p className="text-xs text-muted-foreground">
                Optional: Override the channel configured in Slack
              </p>
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setCreateDialogOpen(false)}>
              Cancel
            </Button>
            <Button onClick={handleCreate} disabled={createMutation.isPending}>
              {createMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin mr-2" />
              ) : (
                <Plus className="h-4 w-4 mr-2" />
              )}
              Create Webhook
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Edit Dialog */}
      <Dialog open={editDialogOpen} onOpenChange={(open) => {
        setEditDialogOpen(open);
        if (!open) setFormError(null);
      }}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Edit Webhook</DialogTitle>
            <DialogDescription>
              Update the webhook configuration. Leave webhook URL empty to keep existing.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-4">
            {formError && (
              <div className="flex items-center gap-2 p-3 bg-destructive/10 text-destructive rounded-md text-sm">
                <AlertCircle className="h-4 w-4 shrink-0" />
                <span>{formError}</span>
              </div>
            )}
            <div className="space-y-2">
              <Label htmlFor="edit-name">Name *</Label>
              <Input
                id="edit-name"
                value={formData.name}
                onChange={(e) => setFormData({ ...formData, name: e.target.value })}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-description">Description</Label>
              <Textarea
                id="edit-description"
                value={formData.description}
                onChange={(e) => setFormData({ ...formData, description: e.target.value })}
                rows={2}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-webhookUrl">New Webhook URL</Label>
              <Input
                id="edit-webhookUrl"
                type="password"
                placeholder="Leave empty to keep existing"
                value={formData.webhookUrl}
                onChange={(e) => setFormData({ ...formData, webhookUrl: e.target.value })}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-defaultChannel">Default Channel</Label>
              <Input
                id="edit-defaultChannel"
                placeholder="#channel-name"
                value={formData.defaultChannel}
                onChange={(e) => setFormData({ ...formData, defaultChannel: e.target.value })}
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setEditDialogOpen(false)}>
              Cancel
            </Button>
            <Button onClick={handleUpdate} disabled={updateMutation.isPending}>
              {updateMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin mr-2" />
              ) : (
                <Check className="h-4 w-4 mr-2" />
              )}
              Save Changes
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Confirmation Dialog */}
      <AlertDialog open={deleteDialogOpen} onOpenChange={(open) => {
        setDeleteDialogOpen(open);
        if (!open) {
          setAffectedTriggers([]);
          setCheckingUsage(false);
        }
      }}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete Webhook</AlertDialogTitle>
            <AlertDialogDescription asChild>
              <div className="space-y-3">
                <p>
                  Are you sure you want to delete the webhook{" "}
                  <span className="font-medium">{selectedWebhook?.name}</span>?
                </p>

                {checkingUsage && (
                  <div className="flex items-center gap-2 text-muted-foreground">
                    <Loader2 className="h-4 w-4 animate-spin" />
                    <span>Checking for affected triggers...</span>
                  </div>
                )}

                {!checkingUsage && affectedTriggers.length > 0 && (
                  <div className="p-3 bg-amber-500/10 border border-amber-500/20 rounded-md">
                    <p className="font-medium text-amber-600 dark:text-amber-400 mb-2">
                      This webhook is used by {affectedTriggers.length} trigger{affectedTriggers.length !== 1 ? "s" : ""}:
                    </p>
                    <ul className="text-sm space-y-1 max-h-32 overflow-y-auto">
                      {affectedTriggers.map((trigger) => (
                        <li key={trigger.id} className="flex items-center gap-2">
                          <span className="w-1.5 h-1.5 rounded-full bg-amber-500" />
                          {trigger.name}
                        </li>
                      ))}
                    </ul>
                    <p className="text-sm mt-2 text-muted-foreground">
                      The Slack action will be removed from these triggers.
                    </p>
                  </div>
                )}

                {!checkingUsage && affectedTriggers.length === 0 && (
                  <p className="text-muted-foreground">
                    This webhook is not used by any triggers.
                  </p>
                )}
              </div>
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => selectedWebhook && deleteMutation.mutate({
                id: selectedWebhook.id,
                force: affectedTriggers.length > 0
              })}
              disabled={checkingUsage}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {deleteMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : affectedTriggers.length > 0 ? (
                "Delete and Remove from Triggers"
              ) : (
                "Delete"
              )}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
