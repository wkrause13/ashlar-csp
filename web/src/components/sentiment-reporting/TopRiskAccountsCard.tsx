import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { AlertTriangle, TrendingDown, ExternalLink } from "lucide-react";
import { useNavigate } from "react-router-dom";
import type { TopRiskAccount } from "@/api/types";

interface TopRiskAccountsCardProps {
  data: TopRiskAccount[];
  isLoading?: boolean;
}

export function TopRiskAccountsCard({
  data,
  isLoading,
}: TopRiskAccountsCardProps) {
  const navigate = useNavigate();

  if (isLoading) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Top At-Risk Accounts</CardTitle>
          <CardDescription>Highest composite risk scores</CardDescription>
        </CardHeader>
        <CardContent className="h-[200px] flex items-center justify-center">
          <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
        </CardContent>
      </Card>
    );
  }

  if (data.length === 0) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Top At-Risk Accounts</CardTitle>
          <CardDescription>Highest composite risk scores</CardDescription>
        </CardHeader>
        <CardContent className="h-[200px] flex items-center justify-center text-sm text-muted-foreground">
          No at-risk accounts found
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <AlertTriangle className="h-4 w-4 text-rose-500" />
          <CardTitle className="text-base">Top At-Risk Accounts</CardTitle>
        </div>
        <CardDescription>Highest composite risk scores</CardDescription>
      </CardHeader>
      <CardContent>
        <div className="space-y-3">
          {data.map((account) => (
            <div
              key={account.company_id}
              className="flex items-center justify-between p-2 rounded-md hover:bg-muted/50 transition-colors cursor-pointer group"
              onClick={() => navigate(`/accounts/${account.company_id}/sentiment`)}
            >
              <div className="flex-1 min-w-0">
                <p className="text-sm font-medium truncate">{account.company_name}</p>
                <div className="flex items-center gap-2 text-xs text-muted-foreground">
                  <span>{account.tier || "No tier"}</span>
                  <span>•</span>
                  <span className="text-rose-500">
                    Acct: {account.avg_account_sentiment.toFixed(2)}
                  </span>
                  <span className="text-orange-500">
                    Supp: {account.avg_support_sentiment.toFixed(2)}
                  </span>
                </div>
              </div>
              <div className="flex items-center gap-2">
                {account.account_slope_per_week < -0.05 && (
                  <TrendingDown className="h-3 w-3 text-rose-500" />
                )}
                <ExternalLink className="h-3 w-3 text-muted-foreground opacity-0 group-hover:opacity-100 transition-opacity" />
              </div>
            </div>
          ))}
        </div>
      </CardContent>
    </Card>
  );
}
