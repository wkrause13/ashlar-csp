import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip as RechartsTooltip,
  ResponsiveContainer,
} from "recharts";
import { TrendingUp, TrendingDown, Minus } from "lucide-react";
import type { PortfolioTrendBucket } from "@/api/types";

interface PortfolioTrendCardProps {
  data: PortfolioTrendBucket[];
  isLoading?: boolean;
}

export function PortfolioTrendCard({ data, isLoading }: PortfolioTrendCardProps) {
  if (isLoading) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Portfolio Trend</CardTitle>
          <CardDescription>Aggregate sentiment over time</CardDescription>
        </CardHeader>
        <CardContent className="h-[200px] flex items-center justify-center">
          <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
        </CardContent>
      </Card>
    );
  }

  const chartData = data.map((d) => ({
    date: new Date(d.bucket).toLocaleDateString("en-US", {
      month: "short",
      day: "numeric",
    }),
    accountSentiment: d.avg_account_sentiment,
    supportSentiment: d.avg_support_sentiment,
  }));

  const avgAccount =
    data.reduce((sum, d) => sum + d.avg_account_sentiment, 0) / (data.length || 1);

  // Calculate slope from last 8 points (using Account Sentiment)
  const recentData = data.slice(-8);
  let slope = 0;
  if (recentData.length >= 2) {
    const n = recentData.length;
    let sumX = 0,
      sumY = 0,
      sumXY = 0,
      sumX2 = 0;
    recentData.forEach((d, i) => {
      sumX += i;
      sumY += d.avg_account_sentiment;
      sumXY += i * d.avg_account_sentiment;
      sumX2 += i * i;
    });
    const denom = n * sumX2 - sumX * sumX;
    if (denom !== 0) {
      slope = (n * sumXY - sumX * sumY) / denom;
    }
  }

  const TrendIcon =
    slope > 0.05 ? TrendingUp : slope < -0.05 ? TrendingDown : Minus;

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center justify-between">
          <div>
            <CardTitle className="text-base">Portfolio Trend</CardTitle>
            <CardDescription>Aggregate sentiment over time</CardDescription>
          </div>
          <div className="flex items-center gap-2">
            <span className="text-2xl font-bold">{avgAccount.toFixed(2)}</span>
            <TrendIcon
              className={`h-4 w-4 ${
                slope > 0.05
                  ? "text-emerald-500"
                  : slope < -0.05
                  ? "text-rose-500"
                  : "text-muted-foreground"
              }`}
            />
          </div>
        </div>
      </CardHeader>
      <CardContent>
        <div className="h-[200px]">
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={chartData}>
              <CartesianGrid strokeDasharray="3 3" vertical={false} />
              <XAxis
                dataKey="date"
                axisLine={false}
                tickLine={false}
                tick={{ fill: "#64748b", fontSize: 11 }}
              />
              <YAxis
                domain={[-1, 1]}
                axisLine={false}
                tickLine={false}
                tick={{ fill: "#64748b", fontSize: 11 }}
              />
              <RechartsTooltip
                contentStyle={{
                  borderRadius: "8px",
                  border: "none",
                  boxShadow: "0 4px 12px rgba(0,0,0,0.1)",
                }}
                content={({ active, payload, label }) => {
                  if (active && payload && payload.length) {
                    return (
                      <div className="bg-popover border rounded-lg p-2 shadow-lg">
                        <p className="font-semibold mb-1">{label}</p>
                        <p className="text-xs text-indigo-500">Account: {(payload[0]?.value as number)?.toFixed(2) ?? '-'}</p>
                        <p className="text-xs text-orange-500">Support: {(payload[1]?.value as number)?.toFixed(2) ?? '-'}</p>
                      </div>
                    );
                  }
                  return null;
                }}
              />
              <Line
                type="monotone"
                dataKey="accountSentiment"
                name="Account"
                stroke="#6366f1"
                strokeWidth={2}
                dot={false}
              />
              <Line
                type="monotone"
                dataKey="supportSentiment"
                name="Support"
                stroke="#f97316"
                strokeWidth={2}
                strokeDasharray="4 4"
                dot={false}
              />
            </LineChart>
          </ResponsiveContainer>
        </div>
        <div className="flex items-center justify-center gap-4 mt-2 text-xs text-muted-foreground">
          <div className="flex items-center gap-1.5">
            <div className="w-3 h-0.5 bg-indigo-500 rounded" />
            <span>Account</span>
          </div>
          <div className="flex items-center gap-1.5">
            <div className="w-3 h-0.5 bg-orange-500 rounded border-dashed" style={{ borderStyle: 'dashed', borderWidth: 1, borderColor: '#f97316' }} />
            <span>Support</span>
          </div>
        </div>
      </CardContent>
    </Card>
  );
}
