import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  Tooltip as RechartsTooltip,
  ResponsiveContainer,
  Cell,
  ReferenceLine,
} from "recharts";
import { Info } from "lucide-react";
import type { SegmentSentiment } from "@/api/types";

interface BySegmentCardProps {
  data: SegmentSentiment[];
  segmentType: string;
  isLoading?: boolean;
  onSegmentTypeChange: (type: string) => void;
  onSegmentClick?: (segment: string) => void;
  selectedSegment?: string | null;
}

const getBarColor = (
  sentiment: number,
  isSelected?: boolean,
  hasSelection?: boolean
) => {
  if (hasSelection && !isSelected) return "#e5e7eb"; // muted if not selected but selection exists
  if (sentiment > 0.2) return "#10b981"; // emerald-500
  if (sentiment < -0.2) return "#ef4444"; // red-500
  if (sentiment > 0) return "#84cc16"; // lime-500
  if (sentiment < 0) return "#f97316"; // orange-500
  return "#a3a3a3"; // neutral-400
};

// Custom tick component to make labels clickable
interface CustomYAxisTickProps {
  x: number;
  y: number;
  payload: { value: string };
  onClick?: (value: string) => void;
  chartData: Array<{ name: string; fullName: string }>;
}

const CustomYAxisTick = ({
  x,
  y,
  payload,
  onClick,
  chartData,
}: CustomYAxisTickProps) => {
  const data = chartData.find((d) => d.name === payload.value);

  return (
    <g transform={`translate(${x},${y})`}>
      <text
        x={0}
        y={0}
        dy={4}
        textAnchor="end"
        fill="currentColor"
        opacity={0.7}
        fontSize={11}
        cursor="pointer"
        className="hover:text-primary hover:opacity-100 transition-colors"
        onClick={() => {
          if (data && onClick) {
            onClick(data.fullName);
          }
        }}
      >
        {payload.value}
      </text>
    </g>
  );
};

// Custom background component to make the full row area clickable
interface CustomBarBackgroundProps {
  x: number;
  y: number;
  width: number;
  height: number;
  index: number;
  onBarClick?: (entry: any) => void;
  chartData: any[]; // Using any[] for chartData as the entry type is dynamic from rechart
}

const CustomBarBackground = (props: CustomBarBackgroundProps) => {
  const { x, y, width, height, index, onBarClick, chartData } = props;

  return (
    <rect
      x={x}
      y={y}
      width={width}
      height={height}
      fill="transparent"
      className="cursor-pointer hover:bg-muted/30 transition-colors"
      rx={4}
      ry={4}
      onClick={() => {
        if (onBarClick && chartData && chartData[index]) {
          onBarClick(chartData[index]);
        }
      }}
    />
  );
};

export function BySegmentCard({
  data,
  segmentType,
  isLoading,
  onSegmentTypeChange,
  onSegmentClick,
  selectedSegment,
}: BySegmentCardProps) {
  if (isLoading) {
    return (
      <Card className="glass-card">
        <CardHeader>
          <CardTitle>By Segment</CardTitle>
          <CardDescription>Sentiment grouped by segment</CardDescription>
        </CardHeader>
        <CardContent className="h-[200px] flex items-center justify-center">
          <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
        </CardContent>
      </Card>
    );
  }

  // Sort data by account size order when segment type is account_size
  const accountSizeOrder: Record<string, number> = {
    "Small": 0,
    "Medium": 1,
    "Large": 2,
    "Extra Large": 3,
  };

  const sortedData = segmentType === "account_size"
    ? [...data].sort((a, b) => {
        const orderA = accountSizeOrder[a.segment_value || ""] ?? 99;
        const orderB = accountSizeOrder[b.segment_value || ""] ?? 99;
        return orderA - orderB;
      })
    : data;

  const chartData = sortedData.slice(0, 8).map((d) => ({
    name: truncateName(d.segment_value || "Unknown"),
    fullName: d.segment_value || "Unknown",
    accountSentiment: d.avg_account_sentiment,
    supportSentiment: d.avg_support_sentiment,
    count: d.account_count,
  }));

  // If no data, show empty state
  if (chartData.length === 0) {
    return (
      <Card className="glass-card">
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="text-base">By Segment</CardTitle>
              <CardDescription>
                Sentiment grouped by {segmentType}
              </CardDescription>
            </div>
            <div className="flex items-center gap-1">
              <select
                value={segmentType}
                onChange={(e) => onSegmentTypeChange(e.target.value)}
                className="text-xs bg-secondary/50 border border-border/50 rounded-md px-2 py-1 text-foreground"
              >
                <option value="account_size">Account Size</option>
                <option value="region">Region</option>
                <option value="csm_owner">CSM Owner</option>
              </select>
              {segmentType === "account_size" && (
                <TooltipProvider>
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Info className="h-3.5 w-3.5 text-muted-foreground cursor-help" />
                    </TooltipTrigger>
                    <TooltipContent side="bottom" className="max-w-xs">
                      <p className="font-medium mb-1">Account Size by ARR</p>
                      <ul className="text-xs space-y-0.5">
                        <li><span className="font-medium">Small:</span> &lt; $100k</li>
                        <li><span className="font-medium">Medium:</span> $100k - $500k</li>
                        <li><span className="font-medium">Large:</span> $500k - $1M</li>
                        <li><span className="font-medium">Extra Large:</span> &gt; $1M</li>
                      </ul>
                    </TooltipContent>
                  </Tooltip>
                </TooltipProvider>
              )}
            </div>
          </div>
        </CardHeader>
        <CardContent className="h-[200px] flex items-center justify-center">
          <p className="text-sm text-muted-foreground">
            No segment data available
          </p>
        </CardContent>
      </Card>
    );
  }

  const handleBarClick = (entry: any) => {
    if (onSegmentClick && entry && entry.fullName) {
      onSegmentClick(entry.fullName);
    }
  };

  return (
    <Card className="glass-card">
      <CardHeader>
        <div className="flex items-center justify-between">
          <div>
            <CardTitle className="text-base">By Segment</CardTitle>
            <CardDescription>
              Sentiment grouped by {segmentType}
            </CardDescription>
          </div>
          <div className="flex items-center gap-1">
            <select
              value={segmentType}
              onChange={(e) => onSegmentTypeChange(e.target.value)}
              className="text-xs bg-secondary/50 border border-border/50 rounded-md px-2 py-1 text-foreground"
            >
              <option value="account_size">Account Size</option>
              <option value="region">Region</option>
              <option value="csm_owner">CSM Owner</option>
            </select>
            {segmentType === "account_size" && (
              <TooltipProvider>
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Info className="h-3.5 w-3.5 text-muted-foreground cursor-help" />
                  </TooltipTrigger>
                  <TooltipContent side="bottom" className="max-w-xs">
                    <p className="font-medium mb-1">Account Size by ARR</p>
                    <ul className="text-xs space-y-0.5">
                      <li><span className="font-medium">Small:</span> &lt; $100k</li>
                      <li><span className="font-medium">Medium:</span> $100k - $500k</li>
                      <li><span className="font-medium">Large:</span> $500k - $1M</li>
                      <li><span className="font-medium">Extra Large:</span> &gt; $1M</li>
                    </ul>
                  </TooltipContent>
                </Tooltip>
              </TooltipProvider>
            )}
          </div>
        </div>
      </CardHeader>
      <CardContent>
        <div className="h-[200px]">
          <ResponsiveContainer width="100%" height="100%">
            <BarChart
              data={chartData}
              layout="vertical"
              margin={{ top: 5, right: 30, left: 5, bottom: 5 }}
            >
              <XAxis
                type="number"
                domain={[-1, 1]}
                axisLine={false}
                tickLine={false}
                tick={{ fontSize: 10, fill: "currentColor", opacity: 0.5 }}
                tickFormatter={(v) => v.toFixed(1)}
              />
              <YAxis
                type="category"
                dataKey="name"
                width={70}
                axisLine={false}
                tickLine={false}
                tick={(props: any) => (
                  <CustomYAxisTick
                    {...props}
                    onClick={onSegmentClick}
                    chartData={chartData}
                  />
                )}
              />
              <RechartsTooltip
                cursor={{ fill: "transparent" }} // handled by background
                contentStyle={{
                  borderRadius: "8px",
                  border: "1px solid hsl(var(--border))",
                  backgroundColor: "hsl(var(--popover))",
                  color: "hsl(var(--popover-foreground))",
                  boxShadow: "0 4px 12px rgba(0,0,0,0.15)",
                }}
                labelStyle={{ fontWeight: 600, marginBottom: 4 }}
                content={({ payload }) => {
                  if (payload && payload[0]) {
                    const data = payload[0].payload;
                    return (
                      <div className="bg-popover border rounded-lg p-2 shadow-lg">
                        <p className="font-semibold mb-1">{data.fullName} ({data.count} accounts)</p>
                        <p className="text-xs">Account: {data.accountSentiment.toFixed(2)}</p>
                        <p className="text-xs">Support: {data.supportSentiment.toFixed(2)}</p>
                      </div>
                    );
                  }
                  return null;
                }}
              />
              <ReferenceLine x={0} stroke="currentColor" strokeOpacity={0.2} />
              <Bar
                dataKey="accountSentiment"
                radius={[0, 4, 4, 0]}
                maxBarSize={24}
                onClick={handleBarClick}
                cursor="pointer"
                background={(props: any) => (
                  <CustomBarBackground
                    {...props}
                    onBarClick={handleBarClick}
                    chartData={chartData}
                  />
                )}
              >
                {chartData.map((entry, index) => (
                  <Cell
                    key={`cell-${index}`}
                    fill={getBarColor(
                      entry.accountSentiment,
                      selectedSegment === entry.fullName,
                      !!selectedSegment
                    )}
                    style={{
                      opacity:
                        selectedSegment && selectedSegment !== entry.fullName
                          ? 0.3
                          : 1,
                      transition: "all 0.3s ease",
                    }}
                  />
                ))}
              </Bar>
            </BarChart>
          </ResponsiveContainer>
        </div>
      </CardContent>
    </Card>
  );
}

function truncateName(name: string, maxLength = 12): string {
  if (name.length <= maxLength) return name;
  return name.slice(0, maxLength - 1) + "…";
}
