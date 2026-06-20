import { useState } from "react";
import { useParams, useNavigate } from "react-router-dom";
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
  Dialog,
  DialogContent,
  DialogDescription,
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
import { TriggerForm } from "@/components/triggers/TriggerForm";
import {
  ArrowLeft,
  Edit2,
  Trash2,
  Play,
  Pause,
  TestTube,
  Clock,
  Loader2,
  CheckCircle,
  XCircle,
  AlertTriangle,
} from "lucide-react";
import { formatDistanceToNow } from "date-fns";

export function TriggerDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const [showEditDialog, setShowEditDialog] = useState(false);
  const [showDeleteDialog, setShowDeleteDialog] = useState(false);
  const [testResult, setTestResult] = useState<{ wouldFire: boolean; matchingEntities: number } | null>(null);

  const { data: trigger, isLoading, error } = useQuery({
    queryKey: ["trigger", id],
    queryFn: () => api.getTrigger(id!),
    enabled: !!id,
  });

  const { data: executions } = useQuery({
    queryKey: ["triggerExecutions", id],
    queryFn: () => api.listTriggerExecutions(id!, 10, 0),
    enabled: !!id,
  });

  const enableMutation = useMutation({
    mutationFn: () => api.enableTrigger(id!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["trigger", id] });
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
    },
  });

  const disableMutation = useMutation({
    mutationFn: () => api.disableTrigger(id!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["trigger", id] });
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => api.deleteTrigger(id!),
    onSuccess: () => {
      navigate("/triggers");
    },
  });

  const testMutation = useMutation({
    mutationFn: () => api.testTrigger(id!, { entityId: "" }),
    onSuccess: (result) => {
      setTestResult(result);
    },
  });

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-64">
        <Loader2 className="h-8 w-8 animate-spin" />
      </div>
    );
  }

  if (error || !trigger) {
    return (
      <div className="p-6">
        <div className="flex items-center gap-4 mb-6">
          <Button variant="ghost" onClick={() => navigate("/triggers")}>
            <ArrowLeft className="h-4 w-4 mr-2" />
            Back
          </Button>
        </div>
        <div className="text-center text-muted-foreground">
          Trigger not found
        </div>
      </div>
    );
  }

  const isEnabled = trigger.status === "active";

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-4">
          <Button variant="ghost" onClick={() => navigate("/triggers")}>
            <ArrowLeft className="h-4 w-4 mr-2" />
            Back
          </Button>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-2xl font-bold">{trigger.name}</h1>
              <Badge variant="outline" className="text-xs font-medium bg-amber-500/10 text-amber-600 border-amber-500/30">
                Beta
              </Badge>
            </div>
            {trigger.description && (
              <p className="text-muted-foreground">{trigger.description}</p>
            )}
          </div>
        </div>

        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            onClick={() => testMutation.mutate()}
            disabled={testMutation.isPending}
          >
            {testMutation.isPending ? (
              <Loader2 className="h-4 w-4 mr-2 animate-spin" />
            ) : (
              <TestTube className="h-4 w-4 mr-2" />
            )}
            Test
          </Button>

          {isEnabled ? (
            <Button
              variant="outline"
              onClick={() => disableMutation.mutate()}
              disabled={disableMutation.isPending}
            >
              {disableMutation.isPending ? (
                <Loader2 className="h-4 w-4 mr-2 animate-spin" />
              ) : (
                <Pause className="h-4 w-4 mr-2" />
              )}
              Disable
            </Button>
          ) : (
            <Button
              variant="outline"
              onClick={() => enableMutation.mutate()}
              disabled={enableMutation.isPending}
            >
              {enableMutation.isPending ? (
                <Loader2 className="h-4 w-4 mr-2 animate-spin" />
              ) : (
                <Play className="h-4 w-4 mr-2" />
              )}
              Enable
            </Button>
          )}

          <Button variant="outline" onClick={() => setShowEditDialog(true)}>
            <Edit2 className="h-4 w-4 mr-2" />
            Edit
          </Button>

          <Button
            variant="outline"
            className="text-destructive"
            onClick={() => setShowDeleteDialog(true)}
          >
            <Trash2 className="h-4 w-4 mr-2" />
            Delete
          </Button>
        </div>
      </div>

      {testResult && (
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-base">Test Result</CardTitle>
          </CardHeader>
          <CardContent>
            <div className="flex items-center gap-4">
              {testResult.wouldFire ? (
                <>
                  <CheckCircle className="h-5 w-5 text-green-500" />
                  <span>
                    Trigger would fire for {testResult.matchingEntities} entities
                  </span>
                </>
              ) : (
                <>
                  <XCircle className="h-5 w-5 text-muted-foreground" />
                  <span>No matching entities found</span>
                </>
              )}
            </div>
          </CardContent>
        </Card>
      )}

      <div className="grid grid-cols-3 gap-6">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Status</CardTitle>
          </CardHeader>
          <CardContent>
            <Badge variant={isEnabled ? "default" : "secondary"}>
              {trigger.status}
            </Badge>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Entity Type</CardTitle>
          </CardHeader>
          <CardContent>
            <span className="capitalize">{trigger.entityType}</span>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Schedule</CardTitle>
          </CardHeader>
          <CardContent>
            <span>Every {trigger.scheduleIntervalMinutes} minutes</span>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Scope</CardTitle>
          </CardHeader>
          <CardContent>
            <span className="capitalize">{trigger.scope.replace("_", " ")}</span>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Cooldown</CardTitle>
          </CardHeader>
          <CardContent>
            <div className="flex items-center gap-2">
              <Clock className="h-4 w-4 text-muted-foreground" />
              {trigger.cooldownHours} hours
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">Created</CardTitle>
          </CardHeader>
          <CardContent>
            {trigger.createdAt ? formatDistanceToNow(new Date(trigger.createdAt), { addSuffix: true }) : "Unknown"}
          </CardContent>
        </Card>
      </div>

      <div className="grid grid-cols-2 gap-6">
        <Card>
          <CardHeader>
            <CardTitle>Conditions</CardTitle>
            <CardDescription>When this trigger will fire</CardDescription>
          </CardHeader>
          <CardContent>
            <ConditionDisplay condition={trigger.conditions} />
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Actions</CardTitle>
            <CardDescription>What happens when this trigger fires</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="space-y-3">
              {trigger.actions.map((action, index) => (
                <div
                  key={index}
                  className="flex items-center gap-3 p-3 rounded-lg bg-muted"
                >
                  <span className="text-sm font-medium text-muted-foreground">
                    {index + 1}.
                  </span>
                  <span className="capitalize">
                    {action.type.replace("_", " ")}
                  </span>
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Recent Executions</CardTitle>
          <CardDescription>Last 10 times this trigger fired</CardDescription>
        </CardHeader>
        <CardContent>
          {executions?.executions && executions.executions.length > 0 ? (
            <div className="space-y-2">
              {executions.executions.map((exec) => (
                <div
                  key={exec.id}
                  className="flex items-center justify-between p-3 rounded-lg bg-muted"
                >
                  <div className="flex items-center gap-3">
                    {exec.status === "success" ? (
                      <CheckCircle className="h-4 w-4 text-green-500" />
                    ) : exec.status === "partial" ? (
                      <AlertTriangle className="h-4 w-4 text-yellow-500" />
                    ) : (
                      <XCircle className="h-4 w-4 text-red-500" />
                    )}
                    <span className="text-sm">
                      Entity: {exec.entityId.substring(0, 8)}...
                    </span>
                  </div>
                  <span className="text-sm text-muted-foreground">
                    {exec.executedAt ? formatDistanceToNow(new Date(exec.executedAt), {
                      addSuffix: true,
                    }) : "Unknown"}
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <div className="text-center text-muted-foreground py-8">
              No executions yet
            </div>
          )}
        </CardContent>
      </Card>

      <Dialog open={showEditDialog} onOpenChange={setShowEditDialog}>
        <DialogContent className="max-w-3xl max-h-[90vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Edit Trigger</DialogTitle>
            <DialogDescription>
              Update the trigger configuration
            </DialogDescription>
          </DialogHeader>
          <TriggerForm
            trigger={trigger}
            onSuccess={() => {
              setShowEditDialog(false);
              queryClient.invalidateQueries({ queryKey: ["trigger", id] });
            }}
            onCancel={() => setShowEditDialog(false)}
          />
        </DialogContent>
      </Dialog>

      <AlertDialog open={showDeleteDialog} onOpenChange={setShowDeleteDialog}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete Trigger</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete this trigger? This action cannot be
              undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => deleteMutation.mutate()}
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
    </div>
  );
}

interface ConditionDisplayProps {
  condition: {
    type: string;
    config?: Record<string, unknown>;
    children?: ConditionDisplayProps["condition"][];
  };
  depth?: number;
}

function ConditionDisplay({ condition, depth = 0 }: ConditionDisplayProps) {
  const isGroup = condition.type === "and" || condition.type === "or";

  if (isGroup) {
    return (
      <div className={`space-y-2 ${depth > 0 ? "pl-4 border-l-2 border-muted" : ""}`}>
        <span className="text-sm font-medium text-muted-foreground">
          {condition.type.toUpperCase()}
        </span>
        {condition.children?.map((child, index) => (
          <ConditionDisplay key={index} condition={child} depth={depth + 1} />
        ))}
      </div>
    );
  }

  const config = condition.config || {};
  let description = "";

  switch (condition.type) {
    case "time_before_date":
      description = `${config.days} days before ${config.field}`;
      break;
    case "time_after_date":
      description = `${config.days} days after ${config.field}`;
      break;
    case "time_in_stage":
      description = `In "${config.stage_value}" for ${config.days_threshold}+ days`;
      break;
    case "sentiment_threshold":
      description = `Sentiment ${formatOperator(config.operator as string)} ${config.value}`;
      break;
    case "severity_threshold":
      description = `Severity ${formatOperator(config.operator as string)} ${config.value}`;
      break;
    case "affect_threshold":
      description = `Affect ${formatOperator(config.operator as string)} ${config.value}`;
      break;
    case "field_equals":
      description = `${config.field} = "${config.value}"`;
      break;
    case "field_not_equals":
      description = `${config.field} != "${config.value}"`;
      break;
    case "field_comparison":
      description = `${config.field} ${formatOperator(config.operator as string)} ${config.value}`;
      break;
    default:
      description = condition.type;
  }

  return (
    <div className="p-3 rounded-lg bg-muted">
      <span className="text-sm">{description}</span>
    </div>
  );
}

function formatOperator(op?: string) {
  const ops: Record<string, string> = {
    lte: "≤",
    lt: "<",
    gte: "≥",
    gt: ">",
    eq: "=",
  };
  if (!op) {
    return "";
  }
  return ops[op] || op;
}
