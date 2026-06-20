import { useQuery } from "@tanstack/react-query";
import { PortfolioTrendCard } from "./PortfolioTrendCard";
import { SentimentDistributionCard } from "./SentimentDistributionCard";
import { BySegmentCard } from "./BySegmentCard";
import { api } from "@/api/client";
import type { RiskCategory } from "@/api/types";

interface SummaryDashboardProps {
  timeWindow: number;
  sourceTypes: string[];
  segmentType: string;
  onSegmentTypeChange: (type: string) => void;
  onRiskCategoryClick?: (category: string) => void;
  selectedRiskCategory?: RiskCategory | null;
  onSegmentClick?: (segment: string) => void;
  selectedSegment?: string | null;
}

export function SummaryDashboard({
  timeWindow,
  sourceTypes,
  segmentType,
  onSegmentTypeChange,
  onRiskCategoryClick,
  selectedRiskCategory,
  onSegmentClick,
  selectedSegment,
}: SummaryDashboardProps) {
  const { data, isLoading } = useQuery({
    queryKey: [
      "portfolioSentiment",
      timeWindow,
      sourceTypes,
      segmentType,
      selectedRiskCategory,
      selectedSegment,
    ],
    queryFn: () =>
      api.getPortfolioSentiment({
        window: timeWindow,
        source_types: sourceTypes.length > 0 ? sourceTypes : undefined,
        segment_type: segmentType,
        risk_category: selectedRiskCategory ?? undefined,
        segment: selectedSegment ?? undefined,
      }),
  });

  return (
    <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
      <PortfolioTrendCard
        data={data?.aggregate_trend || []}
        isLoading={isLoading}
      />
      <SentimentDistributionCard
        data={
          data?.distribution || {
            critical_count: 0,
            at_risk_count: 0,
            healthy_count: 0,
            neutral_count: 0,
            total_count: 0,
          }
        }
        isLoading={isLoading}
        onSegmentClick={onRiskCategoryClick}
        selectedCategory={selectedRiskCategory}
      />
      <BySegmentCard
        data={data?.by_segment || []}
        segmentType={segmentType}
        isLoading={isLoading}
        onSegmentTypeChange={onSegmentTypeChange}
        onSegmentClick={onSegmentClick}
        selectedSegment={selectedSegment}
      />
    </div>
  );
}
