import { useQuery } from "@tanstack/react-query";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
} from "@/components/ui/card";
import {
  LineChart,
  Line,
  ResponsiveContainer,
  YAxis,
  Tooltip as RechartsTooltip,
} from "recharts";
import {
  TrendingUp,
  TrendingDown,
  Minus,
  Smile,
  Loader2,
  Info,
} from "lucide-react";
import { api } from "@/api/client";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

interface SentimentTrendCardProps {
  companyId: string;
}

export function SentimentTrendCard({ companyId }: SentimentTrendCardProps) {
  const { data, isLoading } = useQuery({
    queryKey: ["sentimentTrends", companyId, "30d", "day"],
    queryFn: () =>
      api.getSentimentTrends(companyId, {
        window: 30,
        granularity: "day",
        include_drivers: false,
      }),
  });

  if (isLoading) {
    return (
      <Card>
        <CardHeader className="pb-2">
          <CardDescription className="flex items-center gap-1">
            <Smile className="h-3.5 w-3.5" />
            Sentiment
          </CardDescription>
        </CardHeader>
        <CardContent className="h-[60px] flex items-center justify-center">
          <Loader2 className="h-4 w-4 animate-spin text-muted-foreground" />
        </CardContent>
      </Card>
    );
  }

  const timeseries = data?.timeseries || [];
  const slope = data?.slope_per_week || 0;

  // Calculate current avg from last 7 days
  const recentBuckets = timeseries.slice(-7);
  const avgAccountSentiment =
    recentBuckets.length > 0
      ? recentBuckets.reduce((acc, b) => acc + b.avg_account_sentiment, 0) /
        recentBuckets.length
      : 0;
  const avgSupportSentiment =
    recentBuckets.length > 0
      ? recentBuckets.reduce((acc, b) => acc + b.avg_support_sentiment, 0) /
        recentBuckets.length
      : 0;

  const getSentimentColor = (score: number) => {
    if (score > 0.2) return "text-emerald-600";
    if (score < -0.2) return "text-rose-600";
    return "text-amber-600";
  };

  const getTrendIcon = (s: number) => {
    if (s > 0.05) return <TrendingUp className="h-3 w-3 text-emerald-500" />;
    if (s < -0.05) return <TrendingDown className="h-3 w-3 text-rose-500" />;
    return <Minus className="h-3 w-3 text-muted-foreground" />;
  };

  const chartData = timeseries.map((t) => ({
    accountValue: t.avg_account_sentiment,
    supportValue: t.avg_support_sentiment,
    date: t.bucket,
  }));

  return (
    <Card className="overflow-hidden">
      <CardHeader className="pb-2">
        <CardDescription className="flex items-center justify-between">
          <span className="flex items-center gap-1">
            <Smile className="h-3.5 w-3.5" />
            Sentiment
          </span>
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Info className="h-3 w-3 text-muted-foreground cursor-help" />
              </TooltipTrigger>
              <TooltipContent>
                <p className="text-xs">
                  Account: Gong, Email, Activity<br/>
                  Support: Zendesk tickets
                </p>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        </CardDescription>
      </CardHeader>
      <CardContent className="pb-2">
        <div className="flex items-start justify-between gap-4">
          <div>
            <div className="flex items-baseline gap-2">
              <span
                className={cn(
                  "text-2xl font-bold",
                  getSentimentColor(avgAccountSentiment)
                )}
              >
                {avgAccountSentiment > 0 ? "+" : ""}
                {avgAccountSentiment.toFixed(2)}
              </span>
              <span className="flex items-center gap-1 text-xs">
                {getTrendIcon(slope)}
                <span
                  className={cn(
                    slope > 0.05
                      ? "text-emerald-600"
                      : slope < -0.05
                      ? "text-rose-600"
                      : "text-muted-foreground"
                  )}
                >
                  {Math.abs(slope).toFixed(2)}/wk
                </span>
              </span>
            </div>
            <span className="text-[10px] text-muted-foreground uppercase">Account</span>
          </div>
          <div className="text-right">
            <div className={cn("text-lg font-semibold", getSentimentColor(avgSupportSentiment))}>
              {avgSupportSentiment > 0 ? "+" : ""}{avgSupportSentiment.toFixed(2)}
            </div>
            <span className="text-[10px] text-muted-foreground uppercase">Support</span>
          </div>
        </div>

        <div className="h-[40px] w-full mt-2 -mx-6 -mb-2">
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={chartData}>
              <YAxis domain={[-1, 1]} hide />
              <RechartsTooltip
                content={({ active, payload }) => {
                  if (active && payload && payload.length) {
                    return (
                      <div className="bg-background border rounded px-2 py-1 shadow-sm text-[10px]">
                        <div>Acct: {(payload[0]?.value as number)?.toFixed(2) ?? '-'}</div>
                        <div>Supp: {(payload[1]?.value as number)?.toFixed(2) ?? '-'}</div>
                      </div>
                    );
                  }
                  return null;
                }}
              />
              <Line
                type="monotone"
                dataKey="accountValue"
                stroke={
                  avgAccountSentiment > 0.2
                    ? "#10b981"
                    : avgAccountSentiment < -0.2
                    ? "#f43f5e"
                    : "#f59e0b"
                }
                strokeWidth={2}
                dot={false}
                animationDuration={1500}
              />
              <Line
                type="monotone"
                dataKey="supportValue"
                stroke="#f97316"
                strokeWidth={1}
                strokeDasharray="3 3"
                dot={false}
                animationDuration={1500}
              />
            </LineChart>
          </ResponsiveContainer>
        </div>
      </CardContent>
    </Card>
  );
}
