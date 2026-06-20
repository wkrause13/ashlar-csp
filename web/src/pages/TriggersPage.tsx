import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { CreateTriggerModal } from "@/components/triggers/CreateTriggerModal";
import {
  Plus,
  Play,
  Pause,
  MoreVertical,
  Trash2,
  Clock,
  Zap,
  Calendar,
  Loader2,
  AlertCircle,
} from "lucide-react";
import { formatDistanceToNow } from "date-fns";
import type { Trigger } from "@/api/types";

export function TriggersPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [showCreateDialog, setShowCreateDialog] = useState(false);

  const {
    data: triggers,
    isLoading,
    error,
  } = useQuery({
    queryKey: ["triggers"],
    queryFn: () => api.listTriggers(),
  });

  const enableMutation = useMutation({
    mutationFn: (id: string) => api.enableTrigger(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
    },
  });

  const disableMutation = useMutation({
    mutationFn: (id: string) => api.disableTrigger(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.deleteTrigger(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
    },
  });

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Loader2 className="h-8 w-8 animate-spin" />
      </div>
    );
  }

  if (error) {
    return (
      <div className="p-6">
        <div className="flex items-center gap-2 text-destructive">
          <AlertCircle className="h-5 w-5" />
          <span>Failed to load triggers</span>
        </div>
      </div>
    );
  }

  const activeTriggers = triggers?.filter((t) => t.status === "active") || [];
  const disabledTriggers = triggers?.filter((t) => t.status === "disabled") || [];

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-2xl font-bold">Triggers</h1>
            <Badge variant="outline" className="text-xs font-medium bg-amber-500/10 text-amber-600 border-amber-500/30">
              Beta
            </Badge>
          </div>
          <p className="text-muted-foreground">
            Automate actions based on conditions and events
          </p>
        </div>
        <Button onClick={() => setShowCreateDialog(true)}>
          <Plus className="h-4 w-4 mr-2" />
          Create Trigger
        </Button>
      </div>

      <div className="grid grid-cols-3 gap-4">
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-base text-muted-foreground">
              Total Triggers
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div className="text-3xl font-bold">{triggers?.length || 0}</div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-base text-muted-foreground">
              Active
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div className="text-3xl font-bold text-green-600">
              {activeTriggers.length}
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-base text-muted-foreground">
              Disabled
            </CardTitle>
          </CardHeader>
          <CardContent>
            <div className="text-3xl font-bold text-muted-foreground">
              {disabledTriggers.length}
            </div>
          </CardContent>
        </Card>
      </div>

      {triggers && triggers.length > 0 ? (
        <Card>
          <CardHeader>
            <CardTitle>All Triggers</CardTitle>
            <CardDescription>
              Click on a trigger to view details and execution history
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="divide-y">
              {triggers.map((trigger) => (
                <TriggerRow
                  key={trigger.id}
                  trigger={trigger}
                  onView={() => navigate(`/triggers/${trigger.id}`)}
                  onEnable={() => enableMutation.mutate(trigger.id)}
                  onDisable={() => disableMutation.mutate(trigger.id)}
                  onDelete={() => deleteMutation.mutate(trigger.id)}
                  isEnabling={enableMutation.isPending}
                  isDisabling={disableMutation.isPending}
                  isDeleting={deleteMutation.isPending}
                />
              ))}
            </div>
          </CardContent>
        </Card>
      ) : (
        <Card>
          <CardContent className="py-12">
            <div className="text-center">
              <Zap className="h-12 w-12 mx-auto text-muted-foreground mb-4" />
              <h3 className="text-lg font-medium mb-2">No triggers yet</h3>
              <p className="text-muted-foreground mb-4">
                Create your first trigger to automate actions based on customer
                data changes
              </p>
              <Button onClick={() => setShowCreateDialog(true)}>
                <Plus className="h-4 w-4 mr-2" />
                Create Trigger
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      <CreateTriggerModal
        open={showCreateDialog}
        onOpenChange={setShowCreateDialog}
        onSuccess={() => {
          queryClient.invalidateQueries({ queryKey: ["triggers"] });
        }}
      />
    </div>
  );
}

interface TriggerRowProps {
  trigger: Trigger;
  onView: () => void;
  onEnable: () => void;
  onDisable: () => void;
  onDelete: () => void;
  isEnabling: boolean;
  isDisabling: boolean;
  isDeleting: boolean;
}

function TriggerRow({
  trigger,
  onView,
  onEnable,
  onDisable,
  onDelete,
  isEnabling,
  isDisabling,
  isDeleting,
}: TriggerRowProps) {
  const isActive = trigger.status === "active";
  const isPending = isEnabling || isDisabling || isDeleting;

  return (
    <div
      className="flex items-center justify-between py-4 px-2 hover:bg-muted/50 rounded-lg cursor-pointer transition-colors"
      onClick={onView}
    >
      <div className="flex items-center gap-4">
        <div
          className={`p-2 rounded-lg ${
            isActive ? "bg-green-100 text-green-600" : "bg-muted text-muted-foreground"
          }`}
        >
          <Calendar className="h-5 w-5" />
        </div>
        <div>
          <div className="flex items-center gap-2">
            <span className="font-medium">{trigger.name}</span>
            <Badge variant={isActive ? "default" : "secondary"}>
              {trigger.status}
            </Badge>
          </div>
          {trigger.description && (
            <p className="text-sm text-muted-foreground">
              {trigger.description}
            </p>
          )}
          <div className="flex items-center gap-4 mt-1 text-xs text-muted-foreground">
            <span className="capitalize">{trigger.entityType}</span>
            <span>•</span>
            <span>Every {trigger.scheduleIntervalMinutes}m</span>
            <span>•</span>
            <span className="flex items-center gap-1">
              <Clock className="h-3 w-3" />
              {trigger.cooldownHours}h cooldown
            </span>
          </div>
        </div>
      </div>

      <div className="flex items-center gap-2">
        <span className="text-sm text-muted-foreground">
          Updated {formatDistanceToNow(new Date(trigger.updatedAt || trigger.createdAt), { addSuffix: true })}
        </span>
        <DropdownMenu>
          <DropdownMenuTrigger asChild onClick={(e) => e.stopPropagation()}>
            <Button variant="ghost" size="icon" disabled={isPending}>
              {isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <MoreVertical className="h-4 w-4" />
              )}
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {isActive ? (
              <DropdownMenuItem
                onClick={(e) => {
                  e.stopPropagation();
                  onDisable();
                }}
              >
                <Pause className="h-4 w-4 mr-2" />
                Disable
              </DropdownMenuItem>
            ) : (
              <DropdownMenuItem
                onClick={(e) => {
                  e.stopPropagation();
                  onEnable();
                }}
              >
                <Play className="h-4 w-4 mr-2" />
                Enable
              </DropdownMenuItem>
            )}
            <DropdownMenuItem
              onClick={(e) => {
                e.stopPropagation();
                onDelete();
              }}
              className="text-destructive focus:text-destructive"
            >
              <Trash2 className="h-4 w-4 mr-2" />
              Delete
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </div>
  );
}
