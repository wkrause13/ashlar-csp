import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Switch } from "@/components/ui/switch";
import { AlertTriangle, ExternalLink } from "lucide-react";
import { useNavigate } from "react-router-dom";
import type { HighImpactAccount } from "@/api/types";
import { getSeverityLabel } from "./sentiment-utils";

interface SeverityOverviewCardProps {
  data: HighImpactAccount[];
  count: number;
  isLoading?: boolean;
  includeZendesk?: boolean;
  onIncludeZendeskChange?: (value: boolean) => void;
}

export function SeverityOverviewCard({
  data,
  count,
  isLoading,
  includeZendesk = false,
  onIncludeZendeskChange,
}: SeverityOverviewCardProps) {
  const navigate = useNavigate();

  if (isLoading) {
    return (
      <Card className="border-rose-500/30 bg-rose-500/5">
        <CardHeader>
          <CardTitle className="text-base">High Impact</CardTitle>
          <CardDescription>Severe issues with strong affect</CardDescription>
        </CardHeader>
        <CardContent className="h-[200px] flex items-center justify-center">
          <div className="h-8 w-8 animate-spin rounded-full border-4 border-rose-500 border-t-transparent" />
        </CardContent>
      </Card>
    );
  }

  if (data.length === 0) {
    return (
      <Card className="border-rose-500/30 bg-rose-500/5">
        <CardHeader>
          <div className="flex items-center gap-2">
            <AlertTriangle className="h-4 w-4 text-rose-500" />
            <CardTitle className="text-base">High Impact</CardTitle>
          </div>
          <div className="flex items-center justify-between">
            <CardDescription>Severe issues with strong affect</CardDescription>
            {onIncludeZendeskChange && (
              <label className="flex items-center gap-1.5 text-xs text-muted-foreground cursor-pointer">
                <Switch
                  checked={includeZendesk}
                  onCheckedChange={onIncludeZendeskChange}
                  className="h-4 w-7 data-[state=checked]:bg-rose-500"
                />
                <span>Zendesk</span>
              </label>
            )}
          </div>
        </CardHeader>
        <CardContent className="h-[200px] flex items-center justify-center text-sm text-muted-foreground">
          No high impact accounts found
        </CardContent>
      </Card>
    );
  }

  return (
    <Card className="border-rose-500/30 bg-rose-500/5">
      <CardHeader>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <AlertTriangle className="h-4 w-4 text-rose-500" />
            <CardTitle className="text-base">High Impact</CardTitle>
          </div>
          <span className="text-sm font-medium text-rose-600">{count} accounts</span>
        </div>
        <div className="flex items-center justify-between">
          <CardDescription>Severity ≥0.5 and affect ≥0.5</CardDescription>
          {onIncludeZendeskChange && (
            <label className="flex items-center gap-1.5 text-xs text-muted-foreground cursor-pointer">
              <Switch
                checked={includeZendesk}
                onCheckedChange={onIncludeZendeskChange}
                className="h-4 w-7 data-[state=checked]:bg-rose-500"
              />
              <span>Zendesk</span>
            </label>
          )}
        </div>
      </CardHeader>
      <CardContent>
        <div className="space-y-3">
          {data.slice(0, 5).map((account) => (
            <div
              key={account.company_id}
              className="flex items-center justify-between p-2 rounded-md hover:bg-rose-500/10 transition-colors cursor-pointer group"
              onClick={() => navigate(`/accounts/${account.company_id}/sentiment`)}
            >
              <div className="flex-1 min-w-0">
                <p className="text-sm font-medium truncate">{account.company_name}</p>
                <span className="text-xs text-rose-600">
                  {getSeverityLabel(account.max_severity_score)}
                </span>
              </div>
              <ExternalLink className="h-3 w-3 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity" />
            </div>
          ))}
        </div>
      </CardContent>
    </Card>
  );
}
