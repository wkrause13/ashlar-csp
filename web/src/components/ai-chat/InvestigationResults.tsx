import { useState } from 'react';
import type { InvestigationConclusion, InvestigationLog } from '@/api/types';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Badge } from '@/components/ui/badge';
import {
  CheckCircle,
  XCircle,
  AlertTriangle,
  HelpCircle,
  ChevronDown,
  ChevronRight,
  Download,
  Clock,
  Terminal,
} from 'lucide-react';
import { cn } from '@/lib/utils';

interface InvestigationResultsProps {
  conclusion: InvestigationConclusion;
  summary: string;
  resolution?: string;
  logs: InvestigationLog[];
  bundleUrl?: string;
  environmentExpiresAt?: string;
}

function getConclusionConfig(conclusion: InvestigationConclusion) {
  switch (conclusion) {
    case 'reproduced':
      return {
        icon: XCircle,
        label: 'Reproduced',
        borderClass: 'border-red-500/40',
        badgeClass: 'bg-red-100 text-red-800 border-transparent',
        iconClass: 'text-red-500',
      };
    case 'not_reproduced':
      return {
        icon: CheckCircle,
        label: 'Not Reproduced',
        borderClass: 'border-green-500/40',
        badgeClass: 'bg-green-100 text-green-800 border-transparent',
        iconClass: 'text-green-500',
      };
    case 'answered':
      return {
        icon: CheckCircle,
        label: 'Answered',
        borderClass: 'border-blue-500/40',
        badgeClass: 'bg-blue-100 text-blue-800 border-transparent',
        iconClass: 'text-blue-500',
      };
    case 'needs_info':
      return {
        icon: HelpCircle,
        label: 'Needs Info',
        borderClass: 'border-yellow-500/40',
        badgeClass: 'bg-yellow-100 text-yellow-800 border-transparent',
        iconClass: 'text-yellow-500',
      };
    case 'error':
      return {
        icon: AlertTriangle,
        label: 'Error',
        borderClass: 'border-red-500/40',
        badgeClass: 'bg-red-100 text-red-800 border-transparent',
        iconClass: 'text-red-500',
      };
  }
}

function getLogStatusIcon(status: InvestigationLog['status']) {
  switch (status) {
    case 'success':
      return <CheckCircle className="h-3 w-3 text-green-500 shrink-0" />;
    case 'error':
      return <XCircle className="h-3 w-3 text-red-500 shrink-0" />;
    case 'skipped':
      return <AlertTriangle className="h-3 w-3 text-yellow-500 shrink-0" />;
  }
}

export function InvestigationResults({
  conclusion,
  summary,
  resolution,
  logs,
  bundleUrl,
  environmentExpiresAt,
}: InvestigationResultsProps) {
  const [logsExpanded, setLogsExpanded] = useState(false);

  const config = getConclusionConfig(conclusion);
  const ConclusionIcon = config.icon;

  return (
    <Card className={cn('border', config.borderClass)}>
      <CardHeader className="p-4 pb-0">
        <div className="flex items-center gap-2">
          <ConclusionIcon className={cn('h-4 w-4', config.iconClass)} />
          <CardTitle className="text-sm font-semibold">Investigation Result</CardTitle>
          <Badge className={cn('text-[10px] px-1.5 py-0 ml-auto', config.badgeClass)}>
            {config.label}
          </Badge>
        </div>
      </CardHeader>
      <CardContent className="p-4 pt-3 space-y-3">
        {/* Summary */}
        <p className="text-sm text-foreground">{summary}</p>

        {/* Resolution */}
        {resolution && (
          <div className="rounded-lg bg-muted/50 p-3">
            <p className="text-xs font-medium text-muted-foreground mb-1">Resolution</p>
            <p className="text-sm text-foreground">{resolution}</p>
          </div>
        )}

        {/* Collapsible Logs */}
        {logs.length > 0 && (
          <div>
            <button
              onClick={() => setLogsExpanded(!logsExpanded)}
              className="flex items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground transition-colors"
            >
              {logsExpanded ? (
                <ChevronDown className="h-3 w-3" />
              ) : (
                <ChevronRight className="h-3 w-3" />
              )}
              <Terminal className="h-3 w-3" />
              <span>{logs.length} step{logs.length !== 1 ? 's' : ''}</span>
            </button>
            {logsExpanded && (
              <div className="mt-2 space-y-2">
                {logs.map((log) => (
                  <div
                    key={log.id}
                    className="rounded-lg bg-muted/50 p-2.5 text-xs font-mono"
                  >
                    <div className="flex items-center gap-1.5 mb-1">
                      {getLogStatusIcon(log.status)}
                      <span className="font-medium text-foreground">
                        Step {log.stepNumber}
                      </span>
                    </div>
                    <div className="text-muted-foreground mb-1">
                      <span className="text-violet-500">$</span> {log.command}
                    </div>
                    {log.output && (
                      <pre className="whitespace-pre-wrap text-muted-foreground/80 max-h-32 overflow-y-auto">
                        {log.output}
                      </pre>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {/* Bundle Download and Environment Expiry */}
        <div className="flex items-center gap-3 flex-wrap">
          {bundleUrl && (
            <a
              href={bundleUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 text-xs text-violet-500 hover:text-violet-600 transition-colors"
            >
              <Download className="h-3 w-3" />
              <span>Download bundle</span>
            </a>
          )}
          {environmentExpiresAt && (
            <div className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
              <Clock className="h-3 w-3" />
              <span>
                Environment expires {new Date(environmentExpiresAt).toLocaleDateString()}
              </span>
            </div>
          )}
        </div>
      </CardContent>
    </Card>
  );
}
