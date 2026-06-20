import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api";
import type {
  Trigger,
  CreateTriggerRequest,
  UpdateTriggerRequest,
  TriggerCondition,
  TriggerAction,
  TriggerEntityType,
  TriggerScope,
} from "@/api/types";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ConditionBuilder } from "./ConditionBuilder";
import { ActionBuilder } from "./ActionBuilder";
import { Loader2 } from "lucide-react";

interface TriggerFormProps {
  trigger?: Trigger;
  onSuccess?: (trigger: Trigger) => void;
  onCancel?: () => void;
}

const defaultCondition: TriggerCondition = {
  type: "time_before_date",
  config: { field: "term_end_date", days: 30, entity_type: "opportunity" },
  order: 0,
};

const defaultAction: TriggerAction = {
  type: "slack_message",
  config: {
    message_template: "Renewal alert: {{.company.name}} is due for renewal",
    include_company_link: true,
  },
  order: 0,
};

export function TriggerForm({ trigger, onSuccess, onCancel }: TriggerFormProps) {
  const queryClient = useQueryClient();
  const isEditing = !!trigger;

  const [name, setName] = useState(trigger?.name || "");
  const [description, setDescription] = useState(trigger?.description || "");
  const [entityType, setEntityType] = useState<TriggerEntityType>(
    trigger?.entityType || "company"
  );
  const [scope, setScope] = useState<TriggerScope>(trigger?.scope || "personal");
  const [cooldownHours, setCooldownHours] = useState(trigger?.cooldownHours || 24);
  const [scheduleIntervalMinutes, setScheduleIntervalMinutes] = useState(
    trigger?.scheduleIntervalMinutes || 5
  );
  const [maxFiresPerHour, setMaxFiresPerHour] = useState(
    trigger?.maxFiresPerHour || 100
  );
  const [conditions, setConditions] = useState<TriggerCondition>(
    trigger?.conditions || defaultCondition
  );
  const [actions, setActions] = useState<TriggerAction[]>(
    trigger?.actions || [defaultAction]
  );

  const createMutation = useMutation({
    mutationFn: (data: CreateTriggerRequest) => api.createTrigger(data),
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
      onSuccess?.(data);
    },
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, data }: { id: string; data: UpdateTriggerRequest }) =>
      api.updateTrigger(id, data),
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
      queryClient.invalidateQueries({ queryKey: ["trigger", trigger?.id] });
      onSuccess?.(data);
    },
  });

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();

    if (isEditing && trigger) {
      updateMutation.mutate({
        id: trigger.id,
        data: {
          name,
          description: description || undefined,
          scope,
          cooldownHours,
          scheduleIntervalMinutes,
          maxFiresPerHour,
          conditions,
          actions,
        },
      });
    } else {
      createMutation.mutate({
        name,
        description: description || undefined,
        entityType,
        scope,
        cooldownHours,
        scheduleIntervalMinutes,
        maxFiresPerHour,
        conditions,
        actions,
      });
    }
  };

  const isPending = createMutation.isPending || updateMutation.isPending;
  const error = createMutation.error || updateMutation.error;

  return (
    <form onSubmit={handleSubmit} className="space-y-6">
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-4">
          <div className="space-y-2">
            <Label htmlFor="name">Trigger Name</Label>
            <Input
              id="name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g., 30-day renewal reminder"
              required
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="scope">Scope</Label>
            <Select value={scope} onValueChange={(v) => setScope(v as TriggerScope)}>
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="personal">My Accounts</SelectItem>
                <SelectItem value="organization">All Accounts</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>

        <div className="space-y-2">
          <Label htmlFor="description">Description (optional)</Label>
          <Textarea
            id="description"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="Describe what this trigger does..."
            rows={2}
          />
        </div>

        {!isEditing && (
          <div className="space-y-2">
            <Label htmlFor="entityType">Entity Type</Label>
            <Select
              value={entityType}
              onValueChange={(v) => setEntityType(v as TriggerEntityType)}
            >
              <SelectTrigger className="w-48">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="company">Company</SelectItem>
                <SelectItem value="opportunity">Opportunity</SelectItem>
                <SelectItem value="interaction">Interaction</SelectItem>
              </SelectContent>
            </Select>
          </div>
        )}

        <div className="grid grid-cols-3 gap-4">
          <div className="space-y-2">
            <Label htmlFor="scheduleInterval">Check Every (minutes)</Label>
            <Input
              id="scheduleInterval"
              type="number"
              min={1}
              value={scheduleIntervalMinutes}
              onChange={(e) => setScheduleIntervalMinutes(parseInt(e.target.value) || 5)}
              className="w-32"
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="cooldown">Cooldown (hours)</Label>
            <Input
              id="cooldown"
              type="number"
              min={0}
              value={cooldownHours}
              onChange={(e) => setCooldownHours(parseInt(e.target.value) || 0)}
              className="w-32"
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="maxFires">Max Fires / Hour</Label>
            <Input
              id="maxFires"
              type="number"
              min={1}
              value={maxFiresPerHour}
              onChange={(e) => setMaxFiresPerHour(parseInt(e.target.value) || 100)}
              className="w-32"
            />
          </div>
        </div>
        <p className="text-sm text-muted-foreground">
          Trigger will be evaluated every {scheduleIntervalMinutes} minutes, with a {cooldownHours} hour cooldown between fires
        </p>
      </div>

      <div className="space-y-4">
        <h3 className="text-lg font-medium">Conditions</h3>
        <p className="text-sm text-muted-foreground">
          Triggers fire when conditions <strong>become true</strong>, not while they remain true.
          For example, "lifecycle_phase = At Risk" fires once when a company enters that state.
        </p>
        <ConditionBuilder
          condition={conditions}
          onChange={setConditions}
          entityType={entityType}
        />
      </div>

      <div className="space-y-4">
        <h3 className="text-lg font-medium">Actions</h3>
        <ActionBuilder actions={actions} onChange={setActions} />
      </div>

      {error && (
        <div className="rounded-md bg-destructive/15 p-3 text-sm text-destructive">
          {error instanceof Error ? error.message : "An error occurred"}
        </div>
      )}

      <div className="flex justify-end gap-3">
        {onCancel && (
          <Button type="button" variant="outline" onClick={onCancel}>
            Cancel
          </Button>
        )}
        <Button type="submit" disabled={isPending || !name}>
          {isPending && <Loader2 className="mr-2 h-4 w-4 animate-spin" />}
          {isEditing ? "Update Trigger" : "Create Trigger"}
        </Button>
      </div>
    </form>
  );
}
