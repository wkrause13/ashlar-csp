import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Navigate } from "react-router-dom";
import { api } from "@/api/client";
import type { APIKey } from "@/api/types";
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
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
  Search,
  Shield,
  Trash2,
  User,
} from "lucide-react";

export function AdminAPIKeysPage() {
  const queryClient = useQueryClient();
  const { isAdmin, isLoading: authLoading } = useAuth();
  const [searchQuery, setSearchQuery] = useState("");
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
  const [keyRole, setKeyRole] = useState<"admin" | "user">("user");
  const [expiresAt, setExpiresAt] = useState("");

  // Fetch API keys - admins see all, regular users see their own
  const { data: apiKeysData, isLoading } = useQuery({
    queryKey: ["adminApiKeys"],
    queryFn: () => api.listAdminAPIKeys(),
    enabled: isAdmin,
  });

  // Create mutation
  const createMutation = useMutation({
    mutationFn: (data: { name: string; role: "admin" | "user"; expiresAt?: string }) =>
      api.createAdminAPIKey(data),
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: ["adminApiKeys"] });
      setError(null);
      setCreateDialogOpen(false);
      setNewlyCreatedKey(data);
      setViewDialogOpen(true);
      // Reset form
      setKeyName("");
      setKeyRole("user");
      setExpiresAt("");
    },
    onError: (err: Error) => {
      setError(err.message);
    },
  });

  // View key mutation (fetches decrypted key)
  const viewKeyMutation = useMutation({
    mutationFn: (id: string) => api.getAdminAPIKey(id),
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
    mutationFn: (id: string) => api.revokeAdminAPIKey(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["adminApiKeys"] });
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
      role: keyRole,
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

  // Redirect non-admins
  if (!authLoading && !isAdmin) {
    return <Navigate to="/" replace />;
  }

  const apiKeys = apiKeysData?.keys ?? [];
  const totalCount = apiKeysData?.total ?? 0;

  // Filter keys by search query
  const filteredKeys = apiKeys.filter((key) => {
    if (!searchQuery) return true;
    const query = searchQuery.toLowerCase();
    return (
      key.name.toLowerCase().includes(query) ||
      key.creatorEmail.toLowerCase().includes(query) ||
      key.creatorName?.toLowerCase().includes(query) ||
      key.role.toLowerCase().includes(query)
    );
  });

  // Count by role
  const adminKeys = apiKeys.filter((k) => k.role === "admin").length;
  const userKeys = apiKeys.filter((k) => k.role === "user").length;

  const displayKey = newlyCreatedKey || keyToView;

  const getRoleBadgeVariant = (role: string) => {
    return role === "admin" ? "default" : "secondary";
  };

  const getRoleIcon = (role: string) => {
    return role === "admin" ? (
      <Shield className="h-3 w-3" />
    ) : (
      <User className="h-3 w-3" />
    );
  };

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-3xl font-bold tracking-tight flex items-center gap-3">
          <Key className="h-8 w-8" />
          API Key Management
        </h2>
        <p className="text-muted-foreground">
          Create and manage API keys for programmatic access to Customer360
        </p>
      </div>

      {/* Stats Cards */}
      <div className="grid gap-4 md:grid-cols-3">
        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Total API Keys</CardTitle>
            <Key className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{totalCount}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">Admin Keys</CardTitle>
            <Shield className="h-4 w-4 text-amber-500" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{adminKeys}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
            <CardTitle className="text-sm font-medium">User Keys</CardTitle>
            <User className="h-4 w-4 text-muted-foreground" />
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{userKeys}</div>
          </CardContent>
        </Card>
      </div>

      {/* Error/Success Alerts */}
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

      {/* API Keys Table */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle>All API Keys</CardTitle>
              <CardDescription>
                API keys allow programmatic access to Customer360. Keys have their own
                role independent of the creator's role.
              </CardDescription>
            </div>
            <Button onClick={() => setCreateDialogOpen(true)}>
              <Plus className="h-4 w-4 mr-2" />
              Create API Key
            </Button>
          </div>
        </CardHeader>
        <CardContent>
          {/* Search */}
          <div className="flex items-center gap-2 mb-4">
            <div className="relative flex-1 max-w-sm">
              <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
              <Input
                placeholder="Search by name, creator, or role..."
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                className="pl-9"
              />
            </div>
          </div>

          {/* Loading */}
          {isLoading ? (
            <div className="flex items-center justify-center py-8">
              <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
            </div>
          ) : filteredKeys.length > 0 ? (
            <div className="rounded-md border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Name</TableHead>
                    <TableHead>Role</TableHead>
                    <TableHead>Creator</TableHead>
                    <TableHead>Created</TableHead>
                    <TableHead>Expires</TableHead>
                    <TableHead>Last Used</TableHead>
                    <TableHead className="w-[120px]">Actions</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filteredKeys.map((key: APIKey) => (
                    <TableRow key={key.id}>
                      <TableCell className="font-medium">
                        <div className="flex items-center gap-2">
                          <Key className="h-4 w-4 text-muted-foreground" />
                          {key.name}
                        </div>
                      </TableCell>
                      <TableCell>
                        <Badge variant={getRoleBadgeVariant(key.role)} className="gap-1">
                          {getRoleIcon(key.role)}
                          {key.role}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <div>
                          <span className="text-muted-foreground">{key.creatorEmail}</span>
                          {key.creatorName && (
                            <span className="block text-xs text-muted-foreground/70">
                              {key.creatorName}
                            </span>
                          )}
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
                          <span className="text-muted-foreground text-sm">Never</span>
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
              {searchQuery
                ? "No API keys match your search."
                : "No API keys found. Create one to get started."}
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
              Create a new API key for programmatic access. The key will have its own
              permission level independent of your account.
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
              <Label htmlFor="role">Role</Label>
              <Select value={keyRole} onValueChange={(v: "admin" | "user") => setKeyRole(v)}>
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="user">
                    <div className="flex items-center gap-2">
                      <User className="h-4 w-4" />
                      <span>User</span>
                      <span className="text-xs text-muted-foreground ml-2">
                        Standard access
                      </span>
                    </div>
                  </SelectItem>
                  <SelectItem value="admin">
                    <div className="flex items-center gap-2">
                      <Shield className="h-4 w-4 text-amber-500" />
                      <span>Admin</span>
                      <span className="text-xs text-muted-foreground ml-2">
                        Full access
                      </span>
                    </div>
                  </SelectItem>
                </SelectContent>
              </Select>
              <p className="text-xs text-muted-foreground">
                Permission level for this API key. Admin keys have full access.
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
                ? "Your API key has been created. Copy it now - you can view it again from the admin panel."
                : "Use this key in the Authorization header as a Bearer token."}
            </DialogDescription>
          </DialogHeader>
          {displayKey && (
            <div className="space-y-4 py-4">
              <div className="grid grid-cols-2 gap-4">
                <div className="space-y-2">
                  <Label>Name</Label>
                  <p className="text-sm">{displayKey.name}</p>
                </div>
                <div className="space-y-2">
                  <Label>Role</Label>
                  <Badge variant={getRoleBadgeVariant(displayKey.role)} className="gap-1">
                    {getRoleIcon(displayKey.role)}
                    {displayKey.role}
                  </Badge>
                </div>
              </div>
              <div className="space-y-2">
                <Label>Creator</Label>
                <p className="text-sm text-muted-foreground">{displayKey.creatorEmail}</p>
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
              <span className="font-medium">{keyToRevoke?.name}</span>? This action
              cannot be undone and any applications using this key will lose access
              immediately.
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
    </div>
  );
}
