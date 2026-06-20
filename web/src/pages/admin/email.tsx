import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Navigate } from "react-router-dom";
import { api } from "@/api/client";
import type { BulkEmailBounce, EmailServiceAccount, EmailServiceAccountDetail, ServiceAccountUser } from "@/api/types";
import { useAuth } from "@/context/AuthContext";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Progress } from "@/components/ui/progress";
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
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  Mail,
  MailX,
  CheckCircle,
  Loader2,
  Plus,
  Users,
  Trash2,
  Settings,
  UserMinus,
  AlertTriangle,
  Search,
} from "lucide-react";
import { cn } from "@/lib/utils";

// ---------------------------------------------------------------------------
// Service Accounts Section
// ---------------------------------------------------------------------------

function ServiceAccountsSection() {
  const queryClient = useQueryClient();
  const [isConnecting, setIsConnecting] = useState(false);
  const [selectedAccount, setSelectedAccount] = useState<EmailServiceAccountDetail | null>(null);
  const [showManageUsers, setShowManageUsers] = useState(false);
  const [showDeleteConfirm, setShowDeleteConfirm] = useState<string | null>(null);
  const [userSearchQuery, setUserSearchQuery] = useState("");

  const { data: accounts = [], isLoading } = useQuery({
    queryKey: ["service-accounts"],
    queryFn: () => api.listServiceAccounts(),
  });

  const { data: allUsers = [] } = useQuery({
    queryKey: ["users"],
    queryFn: () => api.listUsers(),
  });

  const toggleStatusMutation = useMutation({
    mutationFn: ({ id, isActive }: { id: string; isActive: boolean }) =>
      api.updateServiceAccount(id, { isActive }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["service-accounts"] });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.deleteServiceAccount(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["service-accounts"] });
      setShowDeleteConfirm(null);
    },
  });

  const grantAccessMutation = useMutation({
    mutationFn: ({ accountId, userIds }: { accountId: string; userIds: string[] }) =>
      api.grantServiceAccountAccess(accountId, userIds),
    onSuccess: async (_data, variables) => {
      queryClient.invalidateQueries({ queryKey: ["service-accounts"] });
      // Refetch and update the selected account to show changes immediately
      try {
        const updated = await api.getServiceAccount(variables.accountId);
        setSelectedAccount(updated);
      } catch (err) {
        console.error("Failed to refresh account details:", err);
      }
    },
  });

  const revokeAccessMutation = useMutation({
    mutationFn: ({ accountId, userId }: { accountId: string; userId: string }) =>
      api.revokeServiceAccountAccess(accountId, userId),
    onSuccess: async (_data, variables) => {
      queryClient.invalidateQueries({ queryKey: ["service-accounts"] });
      // Refetch and update the selected account to show changes immediately
      try {
        const updated = await api.getServiceAccount(variables.accountId);
        setSelectedAccount(updated);
      } catch (err) {
        console.error("Failed to refresh account details:", err);
      }
    },
  });

  const handleConnectAccount = async () => {
    setIsConnecting(true);
    try {
      const { auth_url } = await api.getServiceAccountAuthUrl();
      // Redirect to Google OAuth - callback handled in settings.tsx
      window.location.href = auth_url;
    } catch (err) {
      console.error("Failed to get auth URL:", err);
      setIsConnecting(false);
    }
  };

  const handleManageUsers = async (account: EmailServiceAccount) => {
    try {
      const detail = await api.getServiceAccount(account.id);
      setSelectedAccount(detail);
      setUserSearchQuery("");
      setShowManageUsers(true);
    } catch (err) {
      console.error("Failed to load account details:", err);
    }
  };

  const isTokenExpired = (expiry: string) => {
    return new Date(expiry) < new Date();
  };

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between">
          <div>
            <CardTitle className="flex items-center gap-2">
              <Settings className="h-5 w-5" />
              Service Accounts
            </CardTitle>
            <CardDescription>
              Shared Gmail accounts that team members can send from
            </CardDescription>
          </div>
          <Button onClick={handleConnectAccount} disabled={isConnecting}>
            {isConnecting ? (
              <Loader2 className="h-4 w-4 animate-spin mr-2" />
            ) : (
              <Plus className="h-4 w-4 mr-2" />
            )}
            Connect Account
          </Button>
        </div>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <div className="flex items-center justify-center py-8">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        ) : accounts.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-12 text-center border-2 border-dashed rounded-lg">
            <div className="h-12 w-12 rounded-full bg-muted flex items-center justify-center mb-4">
              <Mail className="h-6 w-6 text-muted-foreground" />
            </div>
            <h3 className="text-lg font-medium">No service accounts</h3>
            <p className="text-muted-foreground mt-1 max-w-sm">
              Connect a shared Gmail account to let team members send emails on its behalf.
            </p>
            <Button onClick={handleConnectAccount} className="mt-4" disabled={isConnecting}>
              {isConnecting ? (
                <Loader2 className="h-4 w-4 animate-spin mr-2" />
              ) : (
                <Plus className="h-4 w-4 mr-2" />
              )}
              Connect Account
            </Button>
          </div>
        ) : (
          <div className="rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Email Address</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead>Token</TableHead>
                  <TableHead>Campaigns</TableHead>
                  <TableHead>Users</TableHead>
                  <TableHead className="w-[150px]">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {accounts.map((account: EmailServiceAccount) => (
                  <TableRow key={account.id}>
                    <TableCell className="font-medium">{account.email}</TableCell>
                    <TableCell>
                      <div className="flex items-center gap-2">
                        <Switch
                          checked={account.isActive}
                          onCheckedChange={(checked) =>
                            toggleStatusMutation.mutate({ id: account.id, isActive: checked })
                          }
                          disabled={toggleStatusMutation.isPending}
                        />
                        <span className={cn(
                          "text-sm",
                          account.isActive ? "text-green-600" : "text-muted-foreground"
                        )}>
                          {account.isActive ? "Active" : "Disabled"}
                        </span>
                      </div>
                    </TableCell>
                    <TableCell>
                      {isTokenExpired(account.tokenExpiry) ? (
                        <Badge variant="destructive" className="gap-1">
                          <AlertTriangle className="h-3 w-3" />
                          Expired
                        </Badge>
                      ) : (
                        <Badge variant="secondary" className="text-green-600">
                          Valid
                        </Badge>
                      )}
                    </TableCell>
                    <TableCell>
                      <span className="tabular-nums">{account.campaignCount ?? 0}</span>
                    </TableCell>
                    <TableCell>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => handleManageUsers(account)}
                        className="gap-1"
                      >
                        <Users className="h-4 w-4" />
                        Manage
                      </Button>
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => setShowDeleteConfirm(account.id)}
                          className="text-destructive hover:text-destructive"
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
        )}
      </CardContent>

      {/* Manage Users Dialog */}
      <Dialog open={showManageUsers} onOpenChange={setShowManageUsers}>
        <DialogContent className="max-w-2xl max-h-[85vh] p-0 gap-0 overflow-hidden bg-gradient-to-b from-card to-card/95 border-border/50 flex flex-col">
          {/* Header with gradient accent */}
          <div className="relative px-6 pt-6 pb-4 border-b border-border/50">
            <div className="absolute inset-0 bg-gradient-to-r from-emerald-500/5 via-teal-500/5 to-cyan-500/5" />
            <div className="relative">
              <div className="flex items-start justify-between">
                <div className="flex items-center gap-4">
                  <div className="relative">
                    <div className="h-12 w-12 rounded-2xl bg-gradient-to-br from-emerald-500 to-teal-600 flex items-center justify-center shadow-lg shadow-emerald-500/20">
                      <Mail className="h-6 w-6 text-white" />
                    </div>
                    <div className="absolute -bottom-1 -right-1 h-5 w-5 rounded-full bg-card border-2 border-card flex items-center justify-center">
                      <Users className="h-3 w-3 text-muted-foreground" />
                    </div>
                  </div>
                  <div>
                    <DialogTitle className="text-lg font-semibold tracking-tight">
                      Access Control
                    </DialogTitle>
                    <DialogDescription className="font-mono text-xs mt-0.5 text-emerald-600 dark:text-emerald-400">
                      {selectedAccount?.email}
                    </DialogDescription>
                  </div>
                </div>
                <Badge
                  variant="outline"
                  className="tabular-nums font-mono text-[10px] border-emerald-500/30 text-emerald-600 dark:text-emerald-400 bg-emerald-500/5"
                >
                  {selectedAccount?.users.length || 0} authorized
                </Badge>
              </div>
            </div>
          </div>

          {selectedAccount && (
            <div className="flex divide-x divide-border/50 h-[400px] overflow-hidden">
              {/* Authorized Users Panel */}
              <div className="flex-1 flex flex-col">
                <div className="px-4 py-3 border-b border-border/30 bg-muted/30">
                  <div className="flex items-center gap-2">
                    <div className="h-2 w-2 rounded-full bg-emerald-500 animate-pulse" />
                    <span className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
                      Authorized
                    </span>
                  </div>
                </div>
                <ScrollArea className="flex-1">
                  <div className="p-3 space-y-2">
                    {selectedAccount.users.length === 0 ? (
                      <div className="flex flex-col items-center justify-center py-12 text-center">
                        <div className="h-16 w-16 rounded-full bg-muted/50 flex items-center justify-center mb-3">
                          <Users className="h-7 w-7 text-muted-foreground/50" />
                        </div>
                        <p className="text-sm text-muted-foreground">No users authorized</p>
                        <p className="text-xs text-muted-foreground/60 mt-1">
                          Add users from the right panel
                        </p>
                      </div>
                    ) : (
                      selectedAccount.users.map((user: ServiceAccountUser, index: number) => (
                        <div
                          key={user.id}
                          className="group relative flex items-center gap-3 p-3 rounded-xl bg-gradient-to-r from-emerald-500/5 to-transparent border border-emerald-500/10 hover:border-emerald-500/20 transition-all duration-200"
                          style={{ animationDelay: `${index * 50}ms` }}
                        >
                          <div className="relative shrink-0">
                            <div className="h-10 w-10 rounded-xl bg-gradient-to-br from-emerald-500 to-teal-600 flex items-center justify-center text-white text-sm font-semibold shadow-md">
                              {(user.userName || user.userEmail).slice(0, 2).toUpperCase()}
                            </div>
                            <div className="absolute -bottom-0.5 -right-0.5 h-3.5 w-3.5 rounded-full bg-emerald-500 border-2 border-card flex items-center justify-center">
                              <CheckCircle className="h-2 w-2 text-white" />
                            </div>
                          </div>
                          <div className="flex-1 min-w-0">
                            <p className="text-sm font-medium truncate">
                              {user.userName || user.userEmail.split('@')[0]}
                            </p>
                            <p className="text-xs text-muted-foreground truncate font-mono">
                              {user.userEmail}
                            </p>
                          </div>
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() =>
                              revokeAccessMutation.mutate({
                                accountId: selectedAccount.id,
                                userId: user.userId,
                              })
                            }
                            disabled={revokeAccessMutation.isPending}
                            className="opacity-0 group-hover:opacity-100 transition-opacity h-8 w-8 p-0 rounded-lg text-muted-foreground hover:text-red-500 hover:bg-red-500/10"
                          >
                            <UserMinus className="h-4 w-4" />
                          </Button>
                        </div>
                      ))
                    )}
                  </div>
                </ScrollArea>
              </div>

              {/* Available Users Panel */}
              <div className="flex-1 flex flex-col bg-muted/20">
                <div className="px-4 py-3 border-b border-border/30 space-y-3">
                  <div className="flex items-center gap-2">
                    <div className="h-2 w-2 rounded-full bg-muted-foreground/40" />
                    <span className="text-xs font-semibold uppercase tracking-widest text-muted-foreground">
                      Available
                    </span>
                  </div>
                  <div className="relative">
                    <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground/50" />
                    <Input
                      placeholder="Search by name or email..."
                      value={userSearchQuery}
                      onChange={(e) => setUserSearchQuery(e.target.value)}
                      className="pl-9 h-9 bg-background/50 border-border/50 text-sm"
                    />
                  </div>
                </div>
                <ScrollArea className="flex-1">
                  <div className="p-3 space-y-2">
                    {allUsers
                      .filter(
                        (u: { id: string; email: string; name: string | null }) =>
                          !selectedAccount.users.some((su: ServiceAccountUser) => su.userId === u.id)
                      )
                      .filter((u: { email: string; name: string | null }) => {
                        if (!userSearchQuery.trim()) return true;
                        const query = userSearchQuery.toLowerCase();
                        return (
                          u.email.toLowerCase().includes(query) ||
                          (u.name && u.name.toLowerCase().includes(query))
                        );
                      })
                      .map((user: { id: string; email: string; name: string | null }, index: number) => (
                        <div
                          key={user.id}
                          className="group flex items-center gap-3 p-3 rounded-xl border border-transparent hover:border-border/50 hover:bg-card/80 transition-all duration-200 cursor-pointer"
                          style={{ animationDelay: `${index * 30}ms` }}
                          onClick={() =>
                            grantAccessMutation.mutate({
                              accountId: selectedAccount.id,
                              userIds: [user.id],
                            })
                          }
                        >
                          <div className="relative shrink-0">
                            <div className="h-10 w-10 rounded-xl bg-muted flex items-center justify-center text-muted-foreground text-sm font-semibold group-hover:bg-primary/10 group-hover:text-primary transition-colors">
                              {(user.name || user.email).slice(0, 2).toUpperCase()}
                            </div>
                          </div>
                          <div className="flex-1 min-w-0">
                            <p className="text-sm font-medium truncate text-muted-foreground group-hover:text-foreground transition-colors">
                              {user.name || user.email.split('@')[0]}
                            </p>
                            <p className="text-xs text-muted-foreground/60 truncate font-mono">
                              {user.email}
                            </p>
                          </div>
                          <div className="opacity-0 group-hover:opacity-100 transition-opacity">
                            <div className="h-8 w-8 rounded-lg bg-primary/10 flex items-center justify-center">
                              <Plus className="h-4 w-4 text-primary" />
                            </div>
                          </div>
                        </div>
                      ))}
                    {(() => {
                      const availableUsers = allUsers.filter(
                        (u: { id: string }) =>
                          !selectedAccount.users.some((su: ServiceAccountUser) => su.userId === u.id)
                      );
                      const filteredUsers = availableUsers.filter((u: { email: string; name: string | null }) => {
                        if (!userSearchQuery.trim()) return true;
                        const query = userSearchQuery.toLowerCase();
                        return (
                          u.email.toLowerCase().includes(query) ||
                          (u.name && u.name.toLowerCase().includes(query))
                        );
                      });

                      if (availableUsers.length === 0) {
                        return (
                          <div className="flex flex-col items-center justify-center py-12 text-center">
                            <div className="h-16 w-16 rounded-full bg-muted/50 flex items-center justify-center mb-3">
                              <CheckCircle className="h-7 w-7 text-emerald-500/50" />
                            </div>
                            <p className="text-sm text-muted-foreground">All users authorized</p>
                            <p className="text-xs text-muted-foreground/60 mt-1">
                              Everyone has access
                            </p>
                          </div>
                        );
                      }

                      if (filteredUsers.length === 0 && userSearchQuery.trim()) {
                        return (
                          <div className="flex flex-col items-center justify-center py-12 text-center">
                            <div className="h-16 w-16 rounded-full bg-muted/50 flex items-center justify-center mb-3">
                              <Search className="h-7 w-7 text-muted-foreground/50" />
                            </div>
                            <p className="text-sm text-muted-foreground">No results found</p>
                            <p className="text-xs text-muted-foreground/60 mt-1">
                              Try a different search term
                            </p>
                          </div>
                        );
                      }

                      return null;
                    })()}
                  </div>
                </ScrollArea>
              </div>
            </div>
          )}

          {/* Footer */}
          <div className="px-6 py-4 border-t border-border/50 bg-muted/20 flex items-center justify-between">
            <p className="text-xs text-muted-foreground">
              Click a user to add or remove access
            </p>
            <Button
              variant="outline"
              onClick={() => setShowManageUsers(false)}
              className="px-6"
            >
              Done
            </Button>
          </div>
        </DialogContent>
      </Dialog>

      {/* Delete Confirmation */}
      <AlertDialog open={!!showDeleteConfirm} onOpenChange={() => setShowDeleteConfirm(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete Service Account?</AlertDialogTitle>
            <AlertDialogDescription>
              This will remove the service account and revoke access for all users.
              Past campaigns will retain their records but won't be retryable.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => showDeleteConfirm && deleteMutation.mutate(showDeleteConfirm)}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {deleteMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                "Delete"
              )}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Bounced Contacts Section
// ---------------------------------------------------------------------------

function BouncedContactsSection() {
  const queryClient = useQueryClient();

  const { data: bounces = [], isLoading } = useQuery({
    queryKey: ["bulk-email-bounces"],
    queryFn: () => api.listBulkEmailBounces(100, 0),
  });

  const dismissMutation = useMutation({
    mutationFn: (id: string) => api.dismissBulkEmailBounce(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["bulk-email-bounces"] });
    },
  });

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <MailX className="h-5 w-5" />
          Bounced Contacts
        </CardTitle>
        <CardDescription>
          Email addresses that bounced during bulk email campaigns
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <div className="flex items-center justify-center py-8">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        ) : bounces.length === 0 ? (
          <div className="flex flex-col items-center justify-center py-12 text-center">
            <CheckCircle className="h-12 w-12 text-green-500 mb-4" />
            <h3 className="text-lg font-medium">No bounced contacts</h3>
            <p className="text-muted-foreground mt-1">
              All email addresses are healthy.
            </p>
          </div>
        ) : (
          <div className="rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Email Address</TableHead>
                  <TableHead>Bounce Reason</TableHead>
                  <TableHead>Campaign Subject</TableHead>
                  <TableHead>Campaign Date</TableHead>
                  <TableHead className="w-[100px]">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {bounces.map((bounce: BulkEmailBounce) => (
                  <TableRow key={bounce.id}>
                    <TableCell className="font-medium">
                      {bounce.emailAddress}
                    </TableCell>
                    <TableCell className="text-muted-foreground max-w-[300px] truncate">
                      {bounce.errorMessage || "Unknown"}
                    </TableCell>
                    <TableCell className="text-muted-foreground">
                      {bounce.campaignSubject}
                    </TableCell>
                    <TableCell className="text-muted-foreground">
                      {new Date(bounce.campaignCreatedAt).toLocaleDateString()}
                    </TableCell>
                    <TableCell>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => dismissMutation.mutate(bounce.id)}
                        disabled={dismissMutation.isPending}
                      >
                        {dismissMutation.isPending ? (
                          <Loader2 className="h-4 w-4 animate-spin" />
                        ) : (
                          "Dismiss"
                        )}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Bulk Email Settings Section
// ---------------------------------------------------------------------------

function BulkEmailSettingsSection() {
  const queryClient = useQueryClient();
  const [limitInput, setLimitInput] = useState("");

  const { data: settings, isLoading } = useQuery({
    queryKey: ["bulk-email-settings"],
    queryFn: () => api.getBulkEmailSettings(),
  });

  const updateMutation = useMutation({
    mutationFn: (dailySendLimit: number) =>
      api.updateBulkEmailSettings({ dailySendLimit }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["bulk-email-settings"] });
      setLimitInput("");
    },
  });

  const usagePercent = settings && settings.dailySendLimit > 0
    ? Math.round((settings.dailySendCount / settings.dailySendLimit) * 100)
    : 0;

  const effectiveLimitInput = limitInput !== ""
    ? limitInput
    : String(settings?.dailySendLimit ?? "");
  const parsedLimit = Number.parseInt(effectiveLimitInput, 10);
  const canSave = Number.isFinite(parsedLimit) && parsedLimit > 0 && !updateMutation.isPending;

  const handleSave = () => {
    if (!canSave) return;
    updateMutation.mutate(parsedLimit);
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>Bulk Email Settings</CardTitle>
        <CardDescription>
          Configure daily email sending limits for campaigns
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {isLoading ? (
          <div className="flex items-center justify-center py-8">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        ) : (
          <>
            <div className="space-y-2">
              <div className="flex justify-between text-sm">
                <span className="text-muted-foreground">Daily usage</span>
                <span>
                  {settings?.dailySendCount ?? 0} / {settings?.dailySendLimit ?? 0} emails sent today
                </span>
              </div>
              <Progress value={usagePercent} />
            </div>

            <div className="space-y-2">
              <Label htmlFor="daily-send-limit">Daily send limit</Label>
              <div className="flex gap-2">
                <Input
                  id="daily-send-limit"
                  type="number"
                  min={1}
                  value={effectiveLimitInput}
                  onChange={(e) => setLimitInput(e.target.value)}
                />
                <Button onClick={handleSave} disabled={!canSave}>
                  {updateMutation.isPending ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    "Save"
                  )}
                </Button>
              </div>
            </div>
          </>
        )}
      </CardContent>
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Main Page
// ---------------------------------------------------------------------------

export function EmailAdminPage() {
  const { isAdmin, isLoading: authLoading } = useAuth();

  // Redirect non-admins
  if (!authLoading && !isAdmin) {
    return <Navigate to="/" replace />;
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-3xl font-bold tracking-tight flex items-center gap-3">
          <Mail className="h-8 w-8" />
          Email Settings
        </h2>
        <p className="text-muted-foreground">
          Manage service accounts and email delivery
        </p>
      </div>

      <Tabs defaultValue="service-accounts" className="space-y-4">
        <TabsList>
          <TabsTrigger value="service-accounts" className="gap-2">
            <Settings className="h-4 w-4" />
            Service Accounts
          </TabsTrigger>
          <TabsTrigger value="bounces" className="gap-2">
            <MailX className="h-4 w-4" />
            Bounced Contacts
          </TabsTrigger>
          <TabsTrigger value="bulk-settings" className="gap-2">
            <Mail className="h-4 w-4" />
            Bulk Settings
          </TabsTrigger>
        </TabsList>

        <TabsContent value="service-accounts">
          <ServiceAccountsSection />
        </TabsContent>

        <TabsContent value="bounces">
          <BouncedContactsSection />
        </TabsContent>

        <TabsContent value="bulk-settings">
          <BulkEmailSettingsSection />
        </TabsContent>
      </Tabs>
    </div>
  );
}
