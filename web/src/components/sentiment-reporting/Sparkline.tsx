import { memo } from "react";
import { LineChart, Line, ResponsiveContainer, YAxis } from "recharts";
import { getTrendColorHex } from "./sentiment-utils";

interface SparklineProps {
  data: number[];
  /** Slope per week - determines the sparkline color based on trend direction */
  slope?: number;
  width?: number;
  height?: number;
  /** Override color - takes precedence over slope-based coloring */
  color?: string;
}

export const Sparkline = memo(function Sparkline({
  data,
  slope = 0,
  width = 60,
  height = 24,
  color,
}: SparklineProps) {
  if (!data || data.length === 0) {
    return (
      <div
        style={{ width, height }}
        className="flex items-center justify-center"
      >
        <div className="w-full h-px bg-muted" />
      </div>
    );
  }

  // Color based on trend direction (slope), not absolute sentiment value
  const trendColor = getTrendColorHex(slope);

  const chartData = data.map((value) => ({ value }));

  return (
    <ResponsiveContainer width={width} height={height}>
      <LineChart data={chartData} margin={{ top: 2, right: 2, bottom: 2, left: 2 }}>
        <YAxis domain={[-1, 1]} hide />
        <Line
          type="monotone"
          dataKey="value"
          stroke={color || trendColor}
          strokeWidth={2}
          dot={false}
        />
      </LineChart>
    </ResponsiveContainer>
  );
});
