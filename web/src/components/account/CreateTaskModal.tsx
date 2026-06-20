import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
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
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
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
import { Loader2, Plus, Check, ChevronsUpDown, X, User } from "lucide-react";
import { api } from "@/api/client";
import { cn } from "@/lib/utils";
import type { Task, TaskPriority } from "@/api/types";
import { Badge } from "@/components/ui/badge";
import { Switch } from "@/components/ui/switch";

interface CreateTaskModalProps {
  companyId?: string;
  initialGoalId?: string | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onTaskCreated: (task: Task) => void;
  showAccountPicker?: boolean;
}

export function CreateTaskModal({
  companyId: initialCompanyId,
  initialGoalId = null,
  open,
  onOpenChange,
  onTaskCreated,
  showAccountPicker = false,
}: CreateTaskModalProps) {
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [dueDate, setDueDate] = useState("");
  const [priority, setPriority] = useState<TaskPriority>("medium");
  const [selectedAccountIds, setSelectedAccountIds] = useState<string[]>(
    initialCompanyId ? [initialCompanyId] : []
  );
  const [accountSearchOpen, setAccountSearchOpen] = useState(false);
  const [assigneeSearchOpen, setAssigneeSearchOpen] = useState(false);
  const [selectedAssigneeId, setSelectedAssigneeId] = useState<string | null>(null);
  const [useExternalAssignee, setUseExternalAssignee] = useState(false);
  const [externalAssignee, setExternalAssignee] = useState("");
  const [selectedGoalId, setSelectedGoalId] = useState<string | null>(initialGoalId);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Fetch companies for picker
  const { data: companiesData } = useQuery({
    queryKey: ["companies-for-task-picker"],
    queryFn: () => api.listCompanies(500, 0),
    enabled: showAccountPicker && open,
  });

  // Fetch active users for assignee picker
  const { data: usersData } = useQuery({
    queryKey: ["active-users-for-task"],
    queryFn: () => api.getActiveUsers(),
    enabled: open,
  });

  const selectedGoalAccountId = selectedAccountIds.length === 1 ? selectedAccountIds[0] : null;
  const { data: goalsData, isLoading: isLoadingGoals } = useQuery({
    queryKey: ["companyGoals", selectedGoalAccountId],
    queryFn: () => api.listCompanyGoals(selectedGoalAccountId!),
    enabled: open && !!selectedGoalAccountId,
  });

  const companies = companiesData?.companies || [];
  const users = usersData || [];
  const goals = goalsData || [];
  const canSelectGoal = selectedAccountIds.length === 1;

  const selectedAccounts = companies.filter((c) => selectedAccountIds.includes(c.id));
  const selectedAssignee = users.find((u) => u.id === selectedAssigneeId);

  useEffect(() => {
    if (!open) {
      return;
    }

    if (initialCompanyId && !showAccountPicker) {
      setSelectedAccountIds([initialCompanyId]);
    }
    setSelectedGoalId(initialGoalId);
  }, [open, initialCompanyId, initialGoalId, showAccountPicker]);

  useEffect(() => {
    if (selectedAccountIds.length !== 1) {
      setSelectedGoalId(null);
    }
  }, [selectedAccountIds]);

  const handleAccountSelect = (companyId: string) => {
    setSelectedAccountIds((prev) => {
      if (prev.includes(companyId)) {
        return prev.filter((id) => id !== companyId);
      }
      return [...prev, companyId];
    });
  };

  const handleRemoveAccount = (companyId: string) => {
    setSelectedAccountIds((prev) => prev.filter((id) => id !== companyId));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();

    if (!title.trim()) {
      setError("Title is required");
      return;
    }

    setIsSubmitting(true);
    setError(null);

    try {
      const task = await api.createTask({
        accountIds: selectedAccountIds.length > 0 ? selectedAccountIds : undefined,
        title: title.trim(),
        description: description.trim() || undefined,
        dueDate: dueDate || undefined,
        priority,
        assigneeId: !useExternalAssignee && selectedAssigneeId ? selectedAssigneeId : undefined,
        externalAssignee: useExternalAssignee && externalAssignee.trim() ? externalAssignee.trim() : undefined,
        goalId: selectedGoalId || undefined,
      });

      onTaskCreated(task);
      handleClose();
    } catch (err) {
      console.error("Failed to create task:", err);
      setError(err instanceof Error ? err.message : "Failed to create task");
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleClose = () => {
    setTitle("");
    setDescription("");
    setDueDate("");
    setPriority("medium");
    setSelectedAccountIds(initialCompanyId ? [initialCompanyId] : []);
    setSelectedAssigneeId(null);
    setUseExternalAssignee(false);
    setExternalAssignee("");
    setSelectedGoalId(initialGoalId);
    setError(null);
    onOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={handleClose}>
      <DialogContent className="max-w-lg max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Plus className="h-5 w-5" />
            Create Task
          </DialogTitle>
        </DialogHeader>

        <form onSubmit={handleSubmit} className="space-y-4">
          {/* Account Picker (Multi-select) */}
          {showAccountPicker && (
            <div className="space-y-2">
              <Label>Accounts (optional)</Label>
              <Popover open={accountSearchOpen} onOpenChange={setAccountSearchOpen}>
                <PopoverTrigger asChild>
                  <Button
                    variant="outline"
                    role="combobox"
                    aria-expanded={accountSearchOpen}
                    className="w-full justify-between"
                  >
                    {selectedAccounts.length > 0
                      ? `${selectedAccounts.length} account${selectedAccounts.length > 1 ? "s" : ""} selected`
                      : "Select accounts..."}
                    <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
                  </Button>
                </PopoverTrigger>
                <PopoverContent className="w-[400px] p-0">
                  <Command>
                    <CommandInput placeholder="Search accounts..." />
                    <CommandList>
                      <CommandEmpty>No account found.</CommandEmpty>
                      <CommandGroup>
                        {companies.map((company) => (
                          <CommandItem
                            key={company.id}
                            value={company.name || company.id}
                            onSelect={() => handleAccountSelect(company.id)}
                          >
                            <Check
                              className={cn(
                                "mr-2 h-4 w-4",
                                selectedAccountIds.includes(company.id) ? "opacity-100" : "opacity-0"
                              )}
                            />
                            {company.name || "Unnamed Account"}
                          </CommandItem>
                        ))}
                      </CommandGroup>
                    </CommandList>
                  </Command>
                </PopoverContent>
              </Popover>
              {/* Selected accounts badges */}
              {selectedAccounts.length > 0 && (
                <div className="flex flex-wrap gap-1 mt-2">
                  {selectedAccounts.map((company) => (
                    <Badge key={company.id} variant="secondary" className="gap-1">
                      {company.name || "Unnamed"}
                      <button
                        type="button"
                        onClick={() => handleRemoveAccount(company.id)}
                        className="ml-1 hover:text-destructive"
                      >
                        <X className="h-3 w-3" />
                      </button>
                    </Badge>
                  ))}
                </div>
              )}
            </div>
          )}

          {/* Title */}
          <div className="space-y-2">
            <Label htmlFor="title">Title *</Label>
            <Input
              id="title"
              placeholder="Enter task title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              autoFocus={!showAccountPicker}
            />
          </div>

          {/* Description */}
          <div className="space-y-2">
            <Label htmlFor="description">Description</Label>
            <Textarea
              id="description"
              placeholder="Enter task description (optional)"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              rows={3}
            />
          </div>

          {/* Due Date and Priority */}
          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-2">
              <Label htmlFor="dueDate">Due Date</Label>
              <Input
                id="dueDate"
                type="date"
                value={dueDate}
                onChange={(e: React.ChangeEvent<HTMLInputElement>) => setDueDate(e.target.value)}
              />
            </div>

            <div className="space-y-2">
              <Label htmlFor="priority">Priority</Label>
              <Select value={priority} onValueChange={(v) => setPriority(v as TaskPriority)}>
                <SelectTrigger id="priority">
                  <SelectValue placeholder="Select priority" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="low">Low</SelectItem>
                  <SelectItem value="medium">Medium</SelectItem>
                  <SelectItem value="high">High</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>

          {/* Assignee Section */}
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <Label>Assignee</Label>
              <div className="flex items-center gap-2 text-sm">
                <span className={cn(!useExternalAssignee && "font-medium")}>Team member</span>
                <Switch
                  checked={useExternalAssignee}
                  onCheckedChange={(checked) => {
                    setUseExternalAssignee(checked);
                    if (checked) {
                      setSelectedAssigneeId(null);
                    } else {
                      setExternalAssignee("");
                    }
                  }}
                />
                <span className={cn(useExternalAssignee && "font-medium")}>External</span>
              </div>
            </div>

            {!useExternalAssignee ? (
              <Popover open={assigneeSearchOpen} onOpenChange={setAssigneeSearchOpen}>
                <PopoverTrigger asChild>
                  <Button
                    variant="outline"
                    role="combobox"
                    aria-expanded={assigneeSearchOpen}
                    className="w-full justify-between"
                  >
                    <span className="flex items-center gap-2">
                      <User className="h-4 w-4 text-muted-foreground" />
                      {selectedAssignee?.name || "Select assignee..."}
                    </span>
                    <ChevronsUpDown className="ml-2 h-4 w-4 shrink-0 opacity-50" />
                  </Button>
                </PopoverTrigger>
                <PopoverContent className="w-[400px] p-0">
                  <Command>
                    <CommandInput placeholder="Search team members..." />
                    <CommandList>
                      <CommandEmpty>No team member found.</CommandEmpty>
                      <CommandGroup>
                        {/* Option to clear selection */}
                        <CommandItem
                          value="__none__"
                          onSelect={() => {
                            setSelectedAssigneeId(null);
                            setAssigneeSearchOpen(false);
                          }}
                        >
                          <Check
                            className={cn(
                              "mr-2 h-4 w-4",
                              !selectedAssigneeId ? "opacity-100" : "opacity-0"
                            )}
                          />
                          <span className="text-muted-foreground">No assignee</span>
                        </CommandItem>
                        {users.map((user) => (
                          <CommandItem
                            key={user.id}
                            value={user.name || user.email}
                            onSelect={() => {
                              setSelectedAssigneeId(user.id);
                              setAssigneeSearchOpen(false);
                            }}
                          >
                            <Check
                              className={cn(
                                "mr-2 h-4 w-4",
                                selectedAssigneeId === user.id ? "opacity-100" : "opacity-0"
                              )}
                            />
                            <div className="flex flex-col">
                              <span>{user.name}</span>
                              <span className="text-xs text-muted-foreground">{user.email}</span>
                            </div>
                          </CommandItem>
                        ))}
                      </CommandGroup>
                    </CommandList>
                  </Command>
                </PopoverContent>
              </Popover>
            ) : (
              <Input
                placeholder="Enter external assignee name or email"
                value={externalAssignee}
                onChange={(e) => setExternalAssignee(e.target.value)}
              />
            )}
          </div>

          <div className="space-y-2">
            <Label htmlFor="task-goal">Goal</Label>
            <Select
              value={selectedGoalId ?? "__none__"}
              onValueChange={(value) => setSelectedGoalId(value === "__none__" ? null : value)}
              disabled={!canSelectGoal || isLoadingGoals}
            >
              <SelectTrigger id="task-goal" aria-label="Goal">
                <SelectValue
                  placeholder={
                    canSelectGoal
                      ? isLoadingGoals
                        ? "Loading goals..."
                        : "Select goal..."
                      : "Select exactly one account to link a goal"
                  }
                />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__none__">No goal</SelectItem>
                {goals.map((goal) => (
                  <SelectItem key={goal.id} value={goal.id}>
                    {goal.title}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {!canSelectGoal && (
              <p className="text-xs text-muted-foreground">
                Goal linking is only available for tasks with exactly one account.
              </p>
            )}
          </div>

          {error && (
            <p className="text-sm text-red-600">{error}</p>
          )}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={handleClose} disabled={isSubmitting}>
              Cancel
            </Button>
            <Button type="submit" disabled={isSubmitting}>
              {isSubmitting ? (
                <>
                  <Loader2 className="h-4 w-4 mr-2 animate-spin" />
                  Creating...
                </>
              ) : (
                <>
                  <Plus className="h-4 w-4 mr-2" />
                  Create Task
                </>
              )}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
