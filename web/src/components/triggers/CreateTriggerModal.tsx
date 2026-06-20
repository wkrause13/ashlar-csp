import { useState, useEffect } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api";
import type {
  Trigger,
  CreateTriggerRequest,
  TriggerCondition,
  TriggerAction,
  TriggerEntityType,
  TriggerScope,
} from "@/api/types";
import { Badge } from "@/components/ui/badge";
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
import * as DialogPrimitive from "@radix-ui/react-dialog";
import {
  Dialog,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
} from "@/components/ui/dialog";
import { ConditionBuilder } from "./ConditionBuilder";
import { ActionBuilder } from "./ActionBuilder";
import {
  Loader2,
  Zap,
  Check,
  Calendar,
  Timer,
  Building2,
  Briefcase,
  MessageSquare,
  Sparkles,
  ChevronRight,
  Play,
  X,
} from "lucide-react";
import { cn } from "@/lib/utils";

interface CreateTriggerModalProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: (trigger: Trigger) => void;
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

type Step = "basics" | "conditions" | "actions" | "review";

const steps: { id: Step; label: string; icon: React.ReactNode }[] = [
  { id: "basics", label: "Basics", icon: <Sparkles className="h-4 w-4" /> },
  { id: "conditions", label: "When", icon: <Zap className="h-4 w-4" /> },
  { id: "actions", label: "Then", icon: <Play className="h-4 w-4" /> },
  { id: "review", label: "Review", icon: <Check className="h-4 w-4" /> },
];

export function CreateTriggerModal({
  open,
  onOpenChange,
  onSuccess,
}: CreateTriggerModalProps) {
  const queryClient = useQueryClient();
  const [currentStep, setCurrentStep] = useState<Step>("basics");
  const [isAnimating, setIsAnimating] = useState(false);

  // Form state
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [entityType, setEntityType] = useState<TriggerEntityType>("company");
  const [scope, setScope] = useState<TriggerScope>("personal");
  const [cooldownHours, setCooldownHours] = useState(24);
  const [scheduleIntervalMinutes, setScheduleIntervalMinutes] = useState(5);
  const [maxFiresPerHour, setMaxFiresPerHour] = useState(100);
  const [conditions, setConditions] =
    useState<TriggerCondition>(defaultCondition);
  const [actions, setActions] = useState<TriggerAction[]>([defaultAction]);

  // Reset form when modal opens
  useEffect(() => {
    if (open) {
      setCurrentStep("basics");
      setName("");
      setDescription("");
      setEntityType("company");
      setScope("personal");
      setCooldownHours(24);
      setScheduleIntervalMinutes(5);
      setMaxFiresPerHour(100);
      setConditions(defaultCondition);
      setActions([defaultAction]);
    }
  }, [open]);

  const createMutation = useMutation({
    mutationFn: (data: CreateTriggerRequest) => api.createTrigger(data),
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: ["triggers"] });
      onSuccess?.(data);
      onOpenChange(false);
    },
  });

  const handleSubmit = () => {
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
  };

  const currentStepIndex = steps.findIndex((s) => s.id === currentStep);

  const goToStep = (step: Step) => {
    setIsAnimating(true);
    setTimeout(() => {
      setCurrentStep(step);
      setIsAnimating(false);
    }, 150);
  };

  const nextStep = () => {
    const nextIndex = currentStepIndex + 1;
    if (nextIndex < steps.length) {
      goToStep(steps[nextIndex].id);
    }
  };

  const prevStep = () => {
    const prevIndex = currentStepIndex - 1;
    if (prevIndex >= 0) {
      goToStep(steps[prevIndex].id);
    }
  };

  const canProceed = () => {
    switch (currentStep) {
      case "basics":
        return name.trim().length > 0;
      case "conditions":
        return true;
      case "actions":
        // Must have at least one action, and all slack_message actions must have a webhook
        return actions.length > 0 && actions.every(
          (a) => a.type !== "slack_message" || (a.slackWebhookId && a.slackWebhookId.length > 0)
        );
      case "review":
        return true;
      default:
        return false;
    }
  };

  const entityIcons: Record<TriggerEntityType, React.ReactNode> = {
    company: <Building2 className="h-5 w-5" />,
    opportunity: <Briefcase className="h-5 w-5" />,
    interaction: <MessageSquare className="h-5 w-5" />,
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogPortal>
        <DialogOverlay className="bg-black/60 backdrop-blur-sm" />
        <DialogPrimitive.Content
          className={cn(
            "fixed left-[50%] top-[50%] translate-x-[-50%] translate-y-[-50%] z-50",
            "w-full max-w-4xl h-[90vh] rounded-2xl",
            "bg-gradient-to-br from-card via-card to-background",
            "border border-border/50",
            "shadow-2xl shadow-black/20",
            "animate-in fade-in-0 zoom-in-95 duration-300",
            "focus:outline-none"
          )}
        >
            <DialogTitle className="sr-only">Create Automation</DialogTitle>
            {/* Decorative circuit pattern background */}
            <div className="absolute inset-0 pointer-events-none overflow-hidden rounded-2xl trigger-modal-circuit">
              <svg className="absolute w-full h-full" xmlns="http://www.w3.org/2000/svg">
                <defs>
                  <pattern
                    id="circuit"
                    x="0"
                    y="0"
                    width="100"
                    height="100"
                    patternUnits="userSpaceOnUse"
                  >
                    <path
                      d="M10 10h80M10 10v30M90 10v80M10 90h80M10 50h40M50 50v40"
                      stroke="currentColor"
                      strokeWidth="1"
                      fill="none"
                    />
                    <circle cx="10" cy="10" r="3" fill="currentColor" />
                    <circle cx="90" cy="10" r="3" fill="currentColor" />
                    <circle cx="10" cy="90" r="3" fill="currentColor" />
                    <circle cx="90" cy="90" r="3" fill="currentColor" />
                    <circle cx="50" cy="50" r="2" fill="currentColor" />
                  </pattern>
                </defs>
                <rect width="100%" height="100%" fill="url(#circuit)" />
              </svg>
            </div>

            {/* Gradient accent line at top */}
            <div className="absolute top-0 left-0 right-0 h-px bg-gradient-to-r from-transparent via-primary/50 to-transparent z-10" />

            {/* Close button */}
            <button
              onClick={() => onOpenChange(false)}
              className={cn(
                "absolute top-4 right-4 z-20 p-2 rounded-full",
                "bg-muted/50 hover:bg-muted",
                "text-muted-foreground hover:text-foreground",
                "transition-all duration-200",
                "focus:outline-none focus:ring-2 focus:ring-primary/50"
              )}
            >
              <X className="h-4 w-4" />
            </button>

            {/* Grid container for header/content/footer */}
            <div className="relative h-full grid grid-rows-[auto_1fr_auto] overflow-hidden">
              {/* Header with progress */}
              <div className="px-8 pt-6 pb-4 border-b border-border/50">
              {/* Title */}
              <div className="flex items-center gap-3 mb-6">
                <div
                  className={cn(
                    "p-2.5 rounded-xl",
                    "bg-gradient-to-br from-primary/20 to-primary/5",
                    "border border-primary/20",
                    "shadow-lg shadow-primary/10"
                  )}
                >
                  <Zap className="h-5 w-5 text-primary" />
                </div>
                <div>
                  <div className="flex items-center gap-2">
                    <h2 className="text-xl font-semibold tracking-tight">
                      Create Automation
                    </h2>
                    <Badge variant="outline" className="text-xs font-medium bg-amber-500/10 text-amber-600 border-amber-500/30">
                      Beta
                    </Badge>
                  </div>
                  <p className="text-sm text-muted-foreground">
                    Build powerful automated workflows
                  </p>
                </div>
              </div>

              {/* Step progress */}
              <div className="flex items-center justify-between">
                {steps.map((step, index) => {
                  const isActive = step.id === currentStep;
                  const isComplete = index < currentStepIndex;
                  const isClickable = index <= currentStepIndex;

                  return (
                    <div key={step.id} className="flex items-center flex-1">
                      <button
                        onClick={() => isClickable && goToStep(step.id)}
                        disabled={!isClickable}
                        className={cn(
                          "flex items-center gap-2 px-3 py-2 rounded-lg transition-all duration-300",
                          isActive &&
                            "bg-primary/10 text-primary shadow-sm shadow-primary/10",
                          isComplete && "text-primary/80",
                          !isActive && !isComplete && "text-muted-foreground",
                          isClickable && "cursor-pointer hover:bg-muted/50",
                          !isClickable && "cursor-not-allowed opacity-50"
                        )}
                      >
                        <div
                          className={cn(
                            "flex items-center justify-center w-7 h-7 rounded-full text-xs font-medium transition-all duration-300",
                            isActive &&
                              "bg-primary text-primary-foreground shadow-lg shadow-primary/30",
                            isComplete &&
                              "bg-primary/20 text-primary border border-primary/30",
                            !isActive &&
                              !isComplete &&
                              "bg-muted border border-border"
                          )}
                        >
                          {isComplete ? (
                            <Check className="h-3.5 w-3.5" />
                          ) : (
                            step.icon
                          )}
                        </div>
                        <span className="text-sm font-medium hidden sm:block">
                          {step.label}
                        </span>
                      </button>

                      {index < steps.length - 1 && (
                        <div className="flex-1 mx-2 h-px relative">
                          <div className="absolute inset-0 bg-border" />
                          <div
                            className={cn(
                              "absolute inset-y-0 left-0 bg-gradient-to-r from-primary to-primary/50 transition-all duration-500",
                              isComplete ? "right-0" : "right-full"
                            )}
                          />
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>

              {/* Content area */}
              <div className="px-8 py-6 min-h-0 overflow-y-auto">
              <div
                className={cn(
                  "transition-all duration-150",
                  isAnimating && "opacity-0 translate-y-2"
                )}
              >
                {/* Step: Basics */}
                {currentStep === "basics" && (
                  <div className="space-y-6">
                    <div className="space-y-4">
                      <div className="space-y-2">
                        <Label
                          htmlFor="name"
                          className="text-sm font-medium flex items-center gap-2"
                        >
                          <span>Trigger Name</span>
                          <span className="text-destructive">*</span>
                        </Label>
                        <Input
                          id="name"
                          value={name}
                          onChange={(e) => setName(e.target.value)}
                          placeholder="e.g., 30-day renewal reminder"
                          className={cn(
                            "h-12 text-base",
                            "bg-background/50 border-border/50",
                            "focus:border-primary focus:ring-primary/20",
                            "placeholder:text-muted-foreground/60"
                          )}
                        />
                      </div>

                      <div className="space-y-2">
                        <Label htmlFor="description" className="text-sm font-medium">
                          Description
                          <span className="text-muted-foreground ml-1 font-normal">
                            (optional)
                          </span>
                        </Label>
                        <Textarea
                          id="description"
                          value={description}
                          onChange={(e) => setDescription(e.target.value)}
                          placeholder="Describe what this trigger does..."
                          rows={2}
                          className={cn(
                            "bg-background/50 border-border/50",
                            "focus:border-primary focus:ring-primary/20",
                            "placeholder:text-muted-foreground/60"
                          )}
                        />
                      </div>
                    </div>

                    {/* Entity Type Cards */}
                    <div className="space-y-3">
                      <Label className="text-sm font-medium">
                        What should this trigger monitor?
                      </Label>
                      <div className="grid grid-cols-3 gap-3">
                        {(
                          [
                            {
                              value: "company" as TriggerEntityType,
                              label: "Companies",
                              desc: "Account-level events",
                            },
                            {
                              value: "opportunity" as TriggerEntityType,
                              label: "Opportunities",
                              desc: "Deal & renewal tracking",
                            },
                            {
                              value: "interaction" as TriggerEntityType,
                              label: "Interactions",
                              desc: "Emails, calls, meetings",
                            },
                          ] as const
                        ).map((option) => (
                          <button
                            key={option.value}
                            type="button"
                            onClick={() => setEntityType(option.value)}
                            className={cn(
                              "relative p-4 rounded-xl text-left transition-all duration-200",
                              "border-2 trigger-card-selectable",
                              entityType === option.value
                                ? "border-primary bg-primary/5 shadow-lg shadow-primary/10"
                                : "border-border/50 bg-background/30 hover:border-primary/30 hover:bg-muted/30"
                            )}
                          >
                            <div
                              className={cn(
                                "mb-2 p-2 w-fit rounded-lg",
                                entityType === option.value
                                  ? "bg-primary/20 text-primary"
                                  : "bg-muted text-muted-foreground"
                              )}
                            >
                              {entityIcons[option.value]}
                            </div>
                            <div className="font-medium text-sm">
                              {option.label}
                            </div>
                            <div className="text-xs text-muted-foreground mt-0.5">
                              {option.desc}
                            </div>
                            {entityType === option.value && (
                              <div className="absolute top-3 right-3">
                                <Check className="h-4 w-4 text-primary" />
                              </div>
                            )}
                          </button>
                        ))}
                      </div>
                    </div>

                    {/* Schedule Settings */}
                    <div className="space-y-3">
                      <Label className="text-sm font-medium flex items-center gap-2">
                        <Calendar className="h-4 w-4 text-muted-foreground" />
                        Schedule Settings
                      </Label>
                      <div className="grid grid-cols-3 gap-4 p-4 rounded-xl bg-muted/30 border border-border/50">
                        <div className="space-y-2">
                          <Label className="text-xs text-muted-foreground">Check Every</Label>
                          <div className="flex items-center gap-2">
                            <Input
                              type="number"
                              min={1}
                              value={scheduleIntervalMinutes}
                              onChange={(e) =>
                                setScheduleIntervalMinutes(parseInt(e.target.value) || 5)
                              }
                              className="h-10 w-20 bg-background/50 border-border/50"
                            />
                            <span className="text-sm text-muted-foreground">min</span>
                          </div>
                        </div>
                        <div className="space-y-2">
                          <Label className="text-xs text-muted-foreground">Cooldown</Label>
                          <div className="flex items-center gap-2">
                            <Input
                              type="number"
                              min={0}
                              value={cooldownHours}
                              onChange={(e) =>
                                setCooldownHours(parseInt(e.target.value) || 0)
                              }
                              className="h-10 w-20 bg-background/50 border-border/50"
                            />
                            <span className="text-sm text-muted-foreground">hours</span>
                          </div>
                        </div>
                        <div className="space-y-2">
                          <Label className="text-xs text-muted-foreground">Max Fires/Hour</Label>
                          <Input
                            type="number"
                            min={1}
                            value={maxFiresPerHour}
                            onChange={(e) =>
                              setMaxFiresPerHour(parseInt(e.target.value) || 100)
                            }
                            className="h-10 w-24 bg-background/50 border-border/50"
                          />
                        </div>
                      </div>
                    </div>

                    {/* Scope */}
                    <div className="space-y-2">
                      <Label className="text-sm font-medium">Scope</Label>
                      <Select
                        value={scope}
                        onValueChange={(v) => setScope(v as TriggerScope)}
                      >
                        <SelectTrigger className="h-11 w-48 bg-background/50 border-border/50">
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="personal">My Accounts</SelectItem>
                          <SelectItem value="organization">All Accounts</SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                  </div>
                )}

                {/* Step: Conditions */}
                {currentStep === "conditions" && (
                  <div className="space-y-4">
                    <div className="flex items-center gap-3 pb-4 border-b border-border/50">
                      <div className="p-2 rounded-lg bg-amber-500/10 text-amber-500">
                        <Zap className="h-5 w-5" />
                      </div>
                      <div>
                        <h3 className="font-semibold">When this happens...</h3>
                        <p className="text-sm text-muted-foreground">
                          Define the conditions that will activate this trigger
                        </p>
                      </div>
                    </div>

                    {/* State-transition explanation */}
                    <div className="p-3 rounded-lg bg-blue-500/5 border border-blue-500/20 text-sm">
                      <div className="flex gap-2">
                        <div className="shrink-0 mt-0.5">
                          <svg className="h-4 w-4 text-blue-500" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M13 16h-1v-4h-1m1-4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
                          </svg>
                        </div>
                        <div className="text-muted-foreground">
                          <span className="font-medium text-foreground">Triggers fire on state changes.</span>{" "}
                          When conditions become true (not while they remain true), the action executes once.
                          For example, "lifecycle_phase = At Risk" fires when a company <em>enters</em> that state.
                        </div>
                      </div>
                    </div>

                    <ConditionBuilder
                      condition={conditions}
                      onChange={setConditions}
                      entityType={entityType}
                    />
                  </div>
                )}

                {/* Step: Actions */}
                {currentStep === "actions" && (
                  <div className="space-y-4">
                    <div className="flex items-center gap-3 pb-4 border-b border-border/50">
                      <div className="p-2 rounded-lg bg-green-500/10 text-green-500">
                        <Play className="h-5 w-5" />
                      </div>
                      <div>
                        <h3 className="font-semibold">...Do this</h3>
                        <p className="text-sm text-muted-foreground">
                          Choose the actions to execute when conditions are met
                        </p>
                      </div>
                    </div>
                    <ActionBuilder actions={actions} onChange={setActions} />
                  </div>
                )}

                {/* Step: Review */}
                {currentStep === "review" && (
                  <div className="space-y-6">
                    <div className="flex items-center gap-3 pb-4 border-b border-border/50">
                      <div className="p-2 rounded-lg bg-primary/10 text-primary">
                        <Check className="h-5 w-5" />
                      </div>
                      <div>
                        <h3 className="font-semibold">Review & Create</h3>
                        <p className="text-sm text-muted-foreground">
                          Confirm your automation settings
                        </p>
                      </div>
                    </div>

                    {/* Summary cards */}
                    <div className="space-y-4">
                      {/* Trigger info */}
                      <div className="p-4 rounded-xl bg-muted/30 border border-border/50 space-y-3">
                        <div className="flex items-center justify-between">
                          <span className="text-xs uppercase tracking-wider text-muted-foreground font-medium">
                            Trigger
                          </span>
                          <button
                            onClick={() => goToStep("basics")}
                            className="text-xs text-primary hover:underline"
                          >
                            Edit
                          </button>
                        </div>
                        <div>
                          <h4 className="font-semibold text-lg">{name}</h4>
                          {description && (
                            <p className="text-sm text-muted-foreground mt-1">
                              {description}
                            </p>
                          )}
                        </div>
                        <div className="flex items-center gap-4 text-sm text-muted-foreground">
                          <span className="flex items-center gap-1.5">
                            {entityIcons[entityType]}
                            <span className="capitalize">{entityType}</span>
                          </span>
                          <span className="flex items-center gap-1.5">
                            <Calendar className="h-4 w-4" />
                            <span>Every {scheduleIntervalMinutes}m</span>
                          </span>
                          <span className="flex items-center gap-1.5">
                            <Timer className="h-4 w-4" />
                            {cooldownHours}h cooldown
                          </span>
                        </div>
                      </div>

                      {/* Flow visualization */}
                      <div className="relative">
                        <div className="absolute left-6 top-0 bottom-0 w-px flow-line-animated" />

                        {/* Condition summary */}
                        <div className="relative pl-12 pb-6">
                          <div className="absolute left-4 top-1 w-4 h-4 rounded-full bg-amber-500 border-4 border-background shadow-lg shadow-amber-500/30" />
                          <div className="p-4 rounded-xl bg-amber-500/5 border border-amber-500/20">
                            <div className="flex items-center justify-between mb-2">
                              <span className="text-xs uppercase tracking-wider text-amber-500 font-medium">
                                When
                              </span>
                              <button
                                onClick={() => goToStep("conditions")}
                                className="text-xs text-primary hover:underline"
                              >
                                Edit
                              </button>
                            </div>
                            <p className="text-sm">
                              {formatConditionSummary(conditions)}
                            </p>
                          </div>
                        </div>

                        {/* Action summary */}
                        <div className="relative pl-12">
                          <div className="absolute left-4 top-1 w-4 h-4 rounded-full bg-green-500 border-4 border-background shadow-lg shadow-green-500/30" />
                          <div className="p-4 rounded-xl bg-green-500/5 border border-green-500/20">
                            <div className="flex items-center justify-between mb-2">
                              <span className="text-xs uppercase tracking-wider text-green-500 font-medium">
                                Then
                              </span>
                              <button
                                onClick={() => goToStep("actions")}
                                className="text-xs text-primary hover:underline"
                              >
                                Edit
                              </button>
                            </div>
                            <div className="space-y-2">
                              {actions.map((action, i) => (
                                <div
                                  key={i}
                                  className="text-sm flex items-center gap-2"
                                >
                                  <span className="w-5 h-5 rounded-full bg-green-500/20 text-green-500 text-xs flex items-center justify-center">
                                    {i + 1}
                                  </span>
                                  {formatActionSummary(action)}
                                </div>
                              ))}
                            </div>
                          </div>
                        </div>
                      </div>
                    </div>

                    {createMutation.error && (
                      <div className="p-4 rounded-xl bg-destructive/10 border border-destructive/20 text-destructive text-sm">
                        {createMutation.error instanceof Error
                          ? createMutation.error.message
                          : "An error occurred"}
                      </div>
                    )}
                  </div>
                )}
              </div>
            </div>

              {/* Footer */}
              <div className="px-8 py-4 border-t border-border/50 bg-muted/20">
              <div className="flex items-center justify-between">
                <Button
                  type="button"
                  variant="ghost"
                  onClick={currentStep === "basics" ? () => onOpenChange(false) : prevStep}
                  className="gap-2"
                >
                  {currentStep === "basics" ? "Cancel" : "Back"}
                </Button>

                {currentStep === "review" ? (
                  <Button
                    onClick={handleSubmit}
                    disabled={createMutation.isPending}
                    className={cn(
                      "gap-2 px-6 btn-shimmer",
                      "bg-gradient-to-r from-primary to-primary/80",
                      "hover:from-primary/90 hover:to-primary/70",
                      "shadow-lg shadow-primary/20",
                      "transition-all duration-300",
                      "hover:shadow-xl hover:shadow-primary/30",
                      "hover:scale-[1.02]"
                    )}
                  >
                    {createMutation.isPending ? (
                      <>
                        <Loader2 className="h-4 w-4 animate-spin" />
                        Creating...
                      </>
                    ) : (
                      <>
                        <Sparkles className="h-4 w-4" />
                        Create Trigger
                      </>
                    )}
                  </Button>
                ) : (
                  <Button
                    onClick={nextStep}
                    disabled={!canProceed()}
                    className="gap-2 px-6"
                  >
                    Continue
                    <ChevronRight className="h-4 w-4" />
                  </Button>
                )}
              </div>
            </div>
            </div>
        </DialogPrimitive.Content>
      </DialogPortal>
    </Dialog>
  );
}

function formatConditionSummary(condition: TriggerCondition): string {
  const type = condition.type;
  const config = condition.config as Record<string, unknown>;

  switch (type) {
    case "and":
      return `All of: ${condition.children?.length || 0} conditions`;
    case "or":
      return `Any of: ${condition.children?.length || 0} conditions`;
    case "time_before_date":
      return `${config.days} days before ${formatField(config.field as string)}`;
    case "time_after_date":
      return `${config.days} days after ${formatField(config.field as string)}`;
    case "sentiment_threshold":
      return `Sentiment ${formatOperator(config.operator as string)} ${config.value}`;
    case "severity_threshold":
      return `Severity ${formatOperator(config.operator as string)} ${config.value}`;
    case "affect_threshold":
      return `Affect ${formatOperator(config.operator as string)} ${config.value}`;
    case "time_in_stage":
      return `In "${config.stage_value}" stage for ${config.days_threshold}+ days`;
    case "field_equals":
      return `${config.field} equals "${config.value}"`;
    case "field_not_equals":
      return `${config.field} not equals "${config.value}"`;
    default:
      return type;
  }
}

function formatField(field: string): string {
  return field
    .replace(/_/g, " ")
    .replace(/\b\w/g, (l) => l.toUpperCase());
}

function formatOperator(op: string): string {
  const ops: Record<string, string> = {
    lte: "≤",
    lt: "<",
    gte: "≥",
    gt: ">",
    eq: "=",
  };
  return ops[op] || op;
}

function formatActionSummary(action: TriggerAction): string {
  const config = action.config as Record<string, unknown>;

  switch (action.type) {
    case "slack_message":
      return `Send Slack message${config.webhook_name ? ` via ${config.webhook_name}` : ""}`;
    case "field_mutation":
      return `Set ${config.field} to "${config.value}"`;
    case "agent_invocation":
      return `Run ${config.agent_name || "agent"}`;
    default:
      return action.type;
  }
}
