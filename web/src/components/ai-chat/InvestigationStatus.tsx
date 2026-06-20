import type { InvestigationStatus as InvestigationStatusType } from '@/api/types';
import type { CompletedStep } from '@/services/aiChatService';
import { Card, CardContent } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import { Loader2, CheckCircle, XCircle, Clock } from 'lucide-react';
import { cn } from '@/lib/utils';

interface InvestigationStatusProps {
  status: InvestigationStatusType;
  currentStep?: string;
  elapsedSeconds?: number;
  stepsCompleted?: number;
  totalSteps?: number;
  completedSteps?: CompletedStep[];
}

function formatElapsedTime(seconds: number): string {
  const minutes = Math.floor(seconds / 60);
  const remainingSeconds = seconds % 60;
  if (minutes === 0) {
    return `${remainingSeconds}s`;
  }
  return `${minutes}m ${remainingSeconds}s`;
}

function getStatusIcon(status: InvestigationStatusType) {
  switch (status) {
    case 'pending':
    case 'running':
      return <Loader2 className="h-4 w-4 animate-spin text-violet-500" />;
    case 'completed':
      return <CheckCircle className="h-4 w-4 text-green-500" />;
    case 'failed':
      return <XCircle className="h-4 w-4 text-red-500" />;
  }
}

function getStatusBadgeVariant(status: InvestigationStatusType) {
  switch (status) {
    case 'pending':
      return 'secondary' as const;
    case 'running':
      return 'default' as const;
    case 'completed':
      return 'success' as const;
    case 'failed':
      return 'destructive' as const;
  }
}

function getStepStatusIcon(status: string) {
  if (status === 'success') {
    return <CheckCircle className="h-3 w-3 text-green-500 shrink-0" />;
  }
  return <XCircle className="h-3 w-3 text-red-500 shrink-0" />;
}

export function InvestigationStatusCard({
  status,
  currentStep,
  elapsedSeconds,
  stepsCompleted,
  totalSteps,
  completedSteps,
}: InvestigationStatusProps) {
  const isActive = status === 'pending' || status === 'running';
  const hasProgress = totalSteps !== undefined && totalSteps > 0;
  const progressPercent = hasProgress && stepsCompleted !== undefined
    ? Math.round((stepsCompleted / totalSteps) * 100)
    : 0;

  return (
    <Card className={cn(
      'border',
      isActive ? 'border-violet-500/30 bg-violet-500/5' : 'border-border/50'
    )}>
      <CardContent className="p-4">
        <div className="flex items-start gap-3">
          <div className="mt-0.5">
            {getStatusIcon(status)}
          </div>
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2 mb-1">
              <span className="text-sm font-medium">Investigation</span>
              <Badge variant={getStatusBadgeVariant(status)} className="text-[10px] px-1.5 py-0">
                {status}
              </Badge>
              {hasProgress && stepsCompleted !== undefined && (
                <span className="text-[10px] text-muted-foreground ml-auto">
                  {stepsCompleted}/{totalSteps} steps
                </span>
              )}
            </div>

            {/* Progress bar */}
            {hasProgress && isActive && (
              <div className="w-full h-1.5 bg-muted rounded-full overflow-hidden mb-2">
                <div
                  className="h-full bg-violet-500 rounded-full transition-all duration-500 ease-out"
                  style={{ width: `${Math.max(progressPercent, 5)}%` }}
                />
              </div>
            )}

            {/* Current step */}
            {currentStep && (
              <p className="text-xs text-muted-foreground">
                {currentStep}
              </p>
            )}

            {/* Completed steps list */}
            {completedSteps && completedSteps.length > 0 && (
              <div className="mt-2 space-y-1">
                {completedSteps.map((step) => (
                  <div key={step.step} className="flex items-center gap-1.5 text-[11px] text-muted-foreground/80">
                    {getStepStatusIcon(step.status)}
                    <span className="truncate">{step.command}</span>
                  </div>
                ))}
              </div>
            )}

            {elapsedSeconds !== undefined && elapsedSeconds > 0 && (
              <div className="flex items-center gap-1 mt-1.5 text-xs text-muted-foreground">
                <Clock className="h-3 w-3" />
                <span>{formatElapsedTime(elapsedSeconds)}</span>
              </div>
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  );
}
