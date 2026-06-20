import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  PieChart,
  Pie,
  Cell,
  ResponsiveContainer,
  Tooltip as RechartsTooltip,
} from "recharts";
import type { SentimentDistribution, RiskCategory } from "@/api/types";
import { RISK_CATEGORY_COLORS, RISK_CATEGORY_LABELS } from "@/api/types";

interface SentimentDistributionCardProps {
  data: SentimentDistribution;
  isLoading?: boolean;
  onSegmentClick?: (category: string) => void;
  selectedCategory?: RiskCategory | null;
}

export function SentimentDistributionCard({
  data,
  isLoading,
  onSegmentClick,
  selectedCategory,
}: SentimentDistributionCardProps) {
  if (isLoading) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Sentiment Distribution</CardTitle>
          <CardDescription>Accounts by risk category</CardDescription>
        </CardHeader>
        <CardContent className="h-[200px] flex items-center justify-center">
          <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
        </CardContent>
      </Card>
    );
  }

  const chartData = [
    { name: "critical", value: data.critical_count },
    { name: "at_risk", value: data.at_risk_count },
    { name: "healthy", value: data.healthy_count },
    { name: "neutral", value: data.neutral_count },
  ].filter((d) => d.value > 0);

  const getSegmentOpacity = (name: string): number => {
    if (!selectedCategory) return 1;
    return name === selectedCategory ? 1 : 0.3;
  };

  const getSegmentStroke = (name: string): string => {
    if (!selectedCategory) return "none";
    return name === selectedCategory ? RISK_CATEGORY_COLORS[name as keyof typeof RISK_CATEGORY_COLORS] : "none";
  };

  const getSegmentStrokeWidth = (name: string): number => {
    if (!selectedCategory) return 0;
    return name === selectedCategory ? 2 : 0;
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Sentiment Distribution</CardTitle>
        <CardDescription>Accounts by risk category</CardDescription>
      </CardHeader>
      <CardContent>
        <div className="h-[200px]">
          <ResponsiveContainer width="100%" height="100%">
            <PieChart>
              <Pie
                data={chartData}
                cx="50%"
                cy="50%"
                innerRadius={40}
                outerRadius={70}
                paddingAngle={2}
                dataKey="value"
                cursor={onSegmentClick ? "pointer" : "default"}
                onClick={(data) => onSegmentClick?.(data.name)}
              >
                {chartData.map((entry) => (
                  <Cell
                    key={entry.name}
                    fill={RISK_CATEGORY_COLORS[entry.name as keyof typeof RISK_CATEGORY_COLORS]}
                    fillOpacity={getSegmentOpacity(entry.name)}
                    stroke={getSegmentStroke(entry.name)}
                    strokeWidth={getSegmentStrokeWidth(entry.name)}
                  />
                ))}
              </Pie>
              <RechartsTooltip
                formatter={(value: number | undefined, name: string | undefined) => [
                  value ?? 0,
                  name ? RISK_CATEGORY_LABELS[name as keyof typeof RISK_CATEGORY_LABELS] ?? name : name,
                ]}
              />
            </PieChart>
          </ResponsiveContainer>
        </div>
        <div className="text-center mt-2">
          <span className="text-3xl font-bold">{data.total_count}</span>
          <p className="text-xs text-muted-foreground">Total Accounts</p>
        </div>
      </CardContent>
    </Card>
  );
}
