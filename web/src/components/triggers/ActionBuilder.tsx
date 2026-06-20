import { useQuery } from "@tanstack/react-query";
import { api } from "@/api";
import type { TriggerAction, TriggerActionType, SlackWebhook } from "@/api/types";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Button } from "@/components/ui/button";
import { Plus, Trash2, GripVertical } from "lucide-react";

interface ActionBuilderProps {
  actions: TriggerAction[];
  onChange: (actions: TriggerAction[]) => void;
}

const actionTypeLabels: Record<TriggerActionType, string> = {
  slack_message: "Send Slack Message",
  field_mutation: "Update Field",
  agent_invocation: "Invoke Agent",
};

export function ActionBuilder({ actions, onChange }: ActionBuilderProps) {
  const handleActionChange = (index: number, action: TriggerAction) => {
    const newActions = [...actions];
    newActions[index] = action;
    onChange(newActions);
  };

  const handleAddAction = () => {
    const newAction: TriggerAction = {
      type: "slack_message",
      config: {
        message_template: "",
        include_company_link: true,
      },
      order: actions.length,
    };
    onChange([...actions, newAction]);
  };

  const handleRemoveAction = (index: number) => {
    const newActions = actions.filter((_, i) => i !== index);
    onChange(newActions.map((a, i) => ({ ...a, order: i })));
  };

  const handleMoveAction = (fromIndex: number, toIndex: number) => {
    if (toIndex < 0 || toIndex >= actions.length) return;
    const newActions = [...actions];
    const [removed] = newActions.splice(fromIndex, 1);
    newActions.splice(toIndex, 0, removed);
    onChange(newActions.map((a, i) => ({ ...a, order: i })));
  };

  return (
    <div className="space-y-4">
      {actions.map((action, index) => (
        <div key={index} className="relative rounded-lg border p-4">
          <div className="absolute left-2 top-1/2 -translate-y-1/2 cursor-grab text-muted-foreground">
            <GripVertical className="h-4 w-4" />
          </div>
          <div className="absolute right-2 top-2 flex gap-1">
            {index > 0 && (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-6 w-6"
                onClick={() => handleMoveAction(index, index - 1)}
              >
                <span className="text-xs">^</span>
              </Button>
            )}
            {actions.length > 1 && (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="h-6 w-6"
                onClick={() => handleRemoveAction(index)}
              >
                <Trash2 className="h-4 w-4" />
              </Button>
            )}
          </div>

          <div className="pl-6 space-y-4">
            <div className="flex items-center gap-4">
              <span className="text-sm font-medium text-muted-foreground">
                {index + 1}.
              </span>
              <Select
                value={action.type}
                onValueChange={(type) =>
                  handleActionChange(index, {
                    ...action,
                    type: type as TriggerActionType,
                    config: getDefaultConfig(type as TriggerActionType),
                  })
                }
              >
                <SelectTrigger className="w-48">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {Object.entries(actionTypeLabels).map(([value, label]) => (
                    <SelectItem key={value} value={value}>{label}</SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>

            {action.type === "slack_message" && (
              <SlackActionConfig
                config={action.config}
                onChange={(config) => handleActionChange(index, { ...action, config })}
                slackWebhookId={action.slackWebhookId}
                onWebhookChange={(webhookId) => handleActionChange(index, { ...action, slackWebhookId: webhookId })}
              />
            )}

            {action.type === "field_mutation" && (
              <FieldMutationConfig
                config={action.config}
                onChange={(config) => handleActionChange(index, { ...action, config })}
              />
            )}

            {action.type === "agent_invocation" && (
              <AgentInvocationConfig
                config={action.config}
                onChange={(config) => handleActionChange(index, { ...action, config })}
              />
            )}
          </div>
        </div>
      ))}

      <Button type="button" variant="outline" onClick={handleAddAction}>
        <Plus className="h-4 w-4 mr-1" />
        Add Action
      </Button>
    </div>
  );
}

function getDefaultConfig(type: TriggerActionType): Record<string, unknown> {
  switch (type) {
    case "slack_message":
      return {
        message_template: "",
        include_company_link: true,
      };
    case "field_mutation":
      return {
        entity_type: "company",
        field: "",
        value: "",
      };
    case "agent_invocation":
      return {
        agent_name: "",
        parameters: {},
      };
  }
}

interface ConfigProps {
  config: Record<string, unknown>;
  onChange: (config: Record<string, unknown>) => void;
}

interface SlackConfigProps {
  config: Record<string, unknown>;
  onChange: (config: Record<string, unknown>) => void;
  slackWebhookId?: string;
  onWebhookChange: (webhookId: string) => void;
}

function SlackActionConfig({ config, onChange, slackWebhookId, onWebhookChange }: SlackConfigProps) {
  const { data: webhooks } = useQuery({
    queryKey: ["slackWebhooks"],
    queryFn: () => api.listSlackWebhooks(),
  });

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-4">
        <div className="space-y-2">
          <Label>Slack Channel <span className="text-destructive">*</span></Label>
          <Select
            value={slackWebhookId || ""}
            onValueChange={onWebhookChange}
          >
            <SelectTrigger className={!slackWebhookId ? "border-destructive/50" : ""}>
              <SelectValue placeholder="Select channel..." />
            </SelectTrigger>
            <SelectContent>
              {webhooks?.map((w: SlackWebhook) => (
                <SelectItem key={w.id} value={w.id}>
                  {w.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {!slackWebhookId && (
            <p className="text-xs text-destructive">Required: Select a Slack channel</p>
          )}
        </div>
        <div className="space-y-2">
          <Label>Channel (optional)</Label>
          <Input
            value={(config.channel as string) || ""}
            onChange={(e) => onChange({ ...config, channel: e.target.value })}
            placeholder="#channel or leave empty for default"
          />
        </div>
      </div>

      <div className="space-y-2">
        <Label>Message Template</Label>
        <Textarea
          value={(config.message_template as string) || ""}
          onChange={(e) => onChange({ ...config, message_template: e.target.value })}
          placeholder="Alert: {{.company.name}} renewal is approaching ({{.company.csm_owner}})"
          rows={3}
        />
        <p className="text-xs text-muted-foreground">
          Use {`{{.company.field}}`} for template variables
        </p>
      </div>

      <div className="flex items-center space-x-2">
        <Checkbox
          id="includeLink"
          checked={(config.include_company_link as boolean) ?? true}
          onCheckedChange={(checked) =>
            onChange({ ...config, include_company_link: checked })
          }
        />
        <Label htmlFor="includeLink" className="font-normal">
          Include link to company in Customer360
        </Label>
      </div>
    </div>
  );
}

function FieldMutationConfig({ config, onChange }: ConfigProps) {
  return (
    <div className="grid grid-cols-3 gap-4">
      <div className="space-y-2">
        <Label>Entity Type</Label>
        <Select
          value={(config.entity_type as string) || "company"}
          onValueChange={(v) => onChange({ ...config, entity_type: v })}
        >
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="company">Company</SelectItem>
            <SelectItem value="opportunity">Opportunity</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <div className="space-y-2">
        <Label>Field Name</Label>
        <Input
          value={(config.field as string) || ""}
          onChange={(e) => onChange({ ...config, field: e.target.value })}
          placeholder="e.g., account_rating"
        />
      </div>
      <div className="space-y-2">
        <Label>New Value</Label>
        <Input
          value={(config.value as string) || ""}
          onChange={(e) => onChange({ ...config, value: e.target.value })}
          placeholder="e.g., At Risk"
        />
      </div>
    </div>
  );
}

function AgentInvocationConfig({ config, onChange }: ConfigProps) {
  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <Label>Agent Name</Label>
        <Select
          value={(config.agent_name as string) || ""}
          onValueChange={(v) => onChange({ ...config, agent_name: v })}
        >
          <SelectTrigger>
            <SelectValue placeholder="Select agent..." />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="renewal_outreach">Renewal Outreach Agent</SelectItem>
            <SelectItem value="risk_assessment">Risk Assessment Agent</SelectItem>
            <SelectItem value="health_check">Health Check Agent</SelectItem>
          </SelectContent>
        </Select>
      </div>

      <div className="space-y-2">
        <Label>Parameters (JSON, optional)</Label>
        <Textarea
          value={
            typeof config.parameters === "object"
              ? JSON.stringify(config.parameters, null, 2)
              : ""
          }
          onChange={(e) => {
            try {
              const params = e.target.value ? JSON.parse(e.target.value) : {};
              onChange({ ...config, parameters: params });
            } catch {
              // Keep current value if JSON is invalid
            }
          }}
          placeholder='{}'
          rows={3}
          className="font-mono text-sm"
        />
      </div>
    </div>
  );
}
