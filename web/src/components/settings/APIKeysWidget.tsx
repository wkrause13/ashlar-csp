import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import type { APIKey } from "@/api/types";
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
  Clock,
  Copy,
  Eye,
  Key,
  Loader2,
  Plus,
  Trash2,
} from "lucide-react";

export function APIKeysWidget() {
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);

  // Dialog states
  const [createDialogOpen, setCreateDialogOpen] = useState(false);
  const [viewDialogOpen, setViewDialogOpen] = useState(false);
  const [revokeDialogOpen, setRevokeDialogOpen] = useState(false);
  const [keyToView, setKeyToView] = useState<APIKey | null>(null);
  const [keyToRevoke, setKeyToRevoke] = useState<APIKey | null>(null);
  const [newlyCreatedKey, setNewlyCreatedKey] = useState<APIKey | null>(null);
  const [copied, setCopied] = useState(false);

  // Create form state
  const [keyName, setKeyName] = useState("");
  const [expiresAt, setExpiresAt] = useState("");

  // Fetch my API keys
  const { data: apiKeysData, isLoading } = useQuery({
    queryKey: ["myApiKeys"],
    queryFn: () => api.listMyAPIKeys(),
  });

  // Create mutation
  const createMutation = useMutation({
    mutationFn: (data: { name: string; role: "admin" | "user"; expiresAt?: string }) =>
      api.createMyAPIKey(data),
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: ["myApiKeys"] });
      setError(null);
      setCreateDialogOpen(false);
      setNewlyCreatedKey(data);
      setViewDialogOpen(true);
      // Reset form
      setKeyName("");
      setExpiresAt("");
    },
    onError: (err: Error) => {
      setError(err.message);
    },
  });

  // View key mutation (fetches decrypted key)
  const viewKeyMutation = useMutation({
    mutationFn: (id: string) => api.getMyAPIKey(id),
    onSuccess: (data) => {
      setKeyToView(data);
      setViewDialogOpen(true);
    },
    onError: (err: Error) => {
      setError(err.message);
    },
  });

  // Revoke mutation
  const revokeMutation = useMutation({
    mutationFn: (id: string) => api.revokeMyAPIKey(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["myApiKeys"] });
      setError(null);
      setSuccess("API key revoked successfully");
      setRevokeDialogOpen(false);
      setKeyToRevoke(null);
      setTimeout(() => setSuccess(null), 5000);
    },
    onError: (err: Error) => {
      setError(err.message);
    },
  });

  const handleCreate = () => {
    if (!keyName) {
      setError("Name is required");
      return;
    }
    setError(null);

    // Convert datetime-local to ISO 8601
    let expiresAtISO: string | undefined;
    if (expiresAt) {
      expiresAtISO = new Date(expiresAt).toISOString();
    }

    createMutation.mutate({
      name: keyName,
      role: "user", // Self-service keys are always user role
      expiresAt: expiresAtISO,
    });
  };

  const handleViewKey = (key: APIKey) => {
    setKeyToView(null);
    setNewlyCreatedKey(null);
    viewKeyMutation.mutate(key.id);
  };

  const handleRevokeClick = (key: APIKey) => {
    setKeyToRevoke(key);
    setRevokeDialogOpen(true);
  };

  const handleConfirmRevoke = () => {
    if (keyToRevoke) {
      revokeMutation.mutate(keyToRevoke.id);
    }
  };

  const handleCopyKey = async (key: string) => {
    try {
      await navigator.clipboard.writeText(key);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setError("Failed to copy to clipboard");
    }
  };

  const handleCloseViewDialog = () => {
    setViewDialogOpen(false);
    setKeyToView(null);
    setNewlyCreatedKey(null);
    setCopied(false);
  };

  const apiKeys = apiKeysData?.keys ?? [];
  const displayKey = newlyCreatedKey || keyToView;

  return (
    <>
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="flex items-center gap-2">
                <Key className="h-5 w-5" />
                API Keys
              </CardTitle>
              <CardDescription>
                Create API keys for programmatic access to Customer360
              </CardDescription>
            </div>
            <Button onClick={() => setCreateDialogOpen(true)} size="sm">
              <Plus className="h-4 w-4 mr-2" />
              Create Key
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          {/* Error/Success Alerts */}
          {error && (
            <div className="flex items-center gap-2 p-3 mb-4 bg-destructive/10 text-destructive rounded-md">
              <AlertCircle className="h-4 w-4" />
              <span className="text-sm">{error}</span>
            </div>
          )}

          {success && (
            <div className="flex items-center gap-2 p-3 mb-4 bg-green-500/10 text-green-600 dark:text-green-400 rounded-md">
              <Check className="h-4 w-4" />
              <span className="text-sm">{success}</span>
            </div>
          )}

          {/* Loading */}
          {isLoading ? (
            <div className="flex items-center justify-center py-8">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : apiKeys.length > 0 ? (
            <div className="rounded-md border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Name</TableHead>
                    <TableHead>Created</TableHead>
                    <TableHead>Expires</TableHead>
                    <TableHead>Last Used</TableHead>
                    <TableHead className="w-[100px]">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {apiKeys.map((key: APIKey) => (
                    <TableRow key={key.id}>
                      <TableCell className="font-medium">
                        <div className="flex items-center gap-2">
                          <Key className="h-4 w-4 text-muted-foreground" />
                          {key.name}
                        </div>
                      </TableCell>
                      <TableCell className="text-muted-foreground">
                        {new Date(key.createdAt).toLocaleDateString()}
                      </TableCell>
                      <TableCell>
                        {key.expiresAt ? (
                          <Badge
                            variant={
                              new Date(key.expiresAt) < new Date()
                                ? "destructive"
                                : "outline"
                            }
                          >
                            <Clock className="h-3 w-3 mr-1" />
                            {new Date(key.expiresAt).toLocaleDateString()}
                          </Badge>
                        ) : (
                          <span className="text-muted-foreground text-sm">
                            Never
                          </span>
                        )}
                      </TableCell>
                      <TableCell className="text-muted-foreground">
                        {key.lastUsedAt
                          ? new Date(key.lastUsedAt).toLocaleDateString()
                          : "Never"}
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center gap-1">
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8 text-muted-foreground hover:text-foreground"
                            onClick={() => handleViewKey(key)}
                            disabled={viewKeyMutation.isPending}
                            title="View key"
                          >
                            {viewKeyMutation.isPending &&
                            viewKeyMutation.variables === key.id ? (
                              <Loader2 className="h-4 w-4 animate-spin" />
                            ) : (
                              <Eye className="h-4 w-4" />
                            )}
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8 text-muted-foreground hover:text-destructive"
                            onClick={() => handleRevokeClick(key)}
                            disabled={revokeMutation.isPending}
                            title="Revoke key"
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
            <p className="text-muted-foreground text-center py-8">
              No API keys yet. Create one to get started with programmatic
              access.
            </p>
          )}
        </CardContent>
      </Card>

      {/* Create API Key Dialog */}
      <Dialog open={createDialogOpen} onOpenChange={setCreateDialogOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Create API Key</DialogTitle>
            <DialogDescription>
              Create a new API key for programmatic access to Customer360. Keys
              you create will have standard user permissions.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-4">
            <div className="space-y-2">
              <Label htmlFor="name">Name</Label>
              <Input
                id="name"
                placeholder="e.g., CI/CD Pipeline Key"
                value={keyName}
                onChange={(e) => setKeyName(e.target.value)}
              />
              <p className="text-xs text-muted-foreground">
                A descriptive name to identify this key's purpose.
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="expires">Expiration (optional)</Label>
              <Input
                id="expires"
                type="datetime-local"
                value={expiresAt}
                onChange={(e) => setExpiresAt(e.target.value)}
              />
              <p className="text-xs text-muted-foreground">
                Leave blank for a permanent key.
              </p>
            </div>
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setCreateDialogOpen(false)}
              disabled={createMutation.isPending}
            >
              Cancel
            </Button>
            <Button onClick={handleCreate} disabled={createMutation.isPending}>
              {createMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin mr-2" />
              ) : (
                <Plus className="h-4 w-4 mr-2" />
              )}
              Create Key
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* View API Key Dialog */}
      <Dialog open={viewDialogOpen} onOpenChange={handleCloseViewDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {newlyCreatedKey ? "API Key Created" : "API Key Details"}
            </DialogTitle>
            <DialogDescription>
              {newlyCreatedKey
                ? "Your API key has been created. Copy it now - you can view it again later from settings."
                : "Use this key in the Authorization header as a Bearer token."}
            </DialogDescription>
          </DialogHeader>
          {displayKey && (
            <div className="space-y-4 py-4">
              <div className="space-y-2">
                <Label>Name</Label>
                <p className="text-sm">{displayKey.name}</p>
              </div>
              <div className="space-y-2">
                <Label>API Key</Label>
                <div className="flex items-center gap-2">
                  <code className="flex-1 p-3 bg-muted rounded-md text-sm font-mono break-all">
                    {displayKey.key}
                  </code>
                  <Button
                    variant="outline"
                    size="icon"
                    onClick={() => displayKey.key && handleCopyKey(displayKey.key)}
                    className="shrink-0"
                  >
                    {copied ? (
                      <Check className="h-4 w-4 text-green-500" />
                    ) : (
                      <Copy className="h-4 w-4" />
                    )}
                  </Button>
                </div>
              </div>
              <div className="p-3 bg-muted/50 rounded-md text-sm">
                <p className="font-medium mb-1">Usage:</p>
                <code className="text-xs text-muted-foreground">
                  Authorization: Bearer {displayKey.key}
                </code>
              </div>
            </div>
          )}
          <DialogFooter>
            <Button onClick={handleCloseViewDialog}>Done</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Revoke Confirmation Dialog */}
      <AlertDialog open={revokeDialogOpen} onOpenChange={setRevokeDialogOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Revoke API Key</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to revoke{" "}
              <span className="font-medium">{keyToRevoke?.name}</span>? This
              action cannot be undone and any applications using this key will
              lose access immediately.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleConfirmRevoke}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {revokeMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                "Revoke"
              )}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
