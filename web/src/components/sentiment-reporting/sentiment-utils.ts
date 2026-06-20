/**
 * Sentiment score ranges from -1 (strongly negative) to 1 (strongly positive).
 *
 * Threshold categories:
 * - < -0.3: Critical (deep red)
 * - -0.3 to -0.1: At Risk (orange)
 * - -0.1 to 0.1: Neutral/Negative-leaning (amber)
 * - 0.1 to 0.3: Neutral/Positive-leaning (lime)
 * - >= 0.3: Healthy (green)
 */

/**
 * Get Tailwind CSS classes for sentiment badge styling
 */
export function getSentimentBadgeColor(score: number): string {
  if (score < -0.3) return "text-rose-600 bg-rose-500/10";
  if (score < -0.1) return "text-orange-600 bg-orange-500/10";
  if (score < 0.1) return "text-amber-600 bg-amber-500/10";
  if (score < 0.3) return "text-lime-600 bg-lime-500/10";
  return "text-emerald-600 bg-emerald-500/10";
}

/**
 * Get hex color code for sentiment sparkline
 */
export function getSentimentColorHex(avg: number): string {
  if (avg < -0.3) return "#dc2627"; // rose-600
  if (avg < -0.1) return "#f97316"; // orange-600
  if (avg < 0.1) return "#d97706"; // amber-600
  if (avg < 0.3) return "#84cc16"; // lime-600
  return "#10b981"; // emerald-600
}

/**
 * Get sentiment category label
 */
export function getSentimentLabel(score: number): string {
  if (score < -0.3) return "critical";
  if (score < -0.1) return "at_risk";
  if (score < 0.1) return "neutral";
  if (score < 0.3) return "positive";
  return "healthy";
}

/**
 * Trend (slope) thresholds for sparkline coloring:
 * - slope > 0.05: Improving (green) - sentiment trending up
 * - slope < -0.05: Declining (red) - sentiment trending down
 * - -0.05 to 0.05: Stable (amber) - no significant trend
 */

/**
 * Get hex color code for trend/slope-based sparkline coloring
 * This colors based on whether sentiment is improving or declining,
 * rather than the absolute sentiment value.
 */
export function getTrendColorHex(slope: number): string {
  if (slope > 0.05) return "#10b981"; // emerald-500 - improving
  if (slope < -0.05) return "#ef4444"; // red-500 - declining
  return "#f59e0b"; // amber-500 - stable
}

/**
 * Get Tailwind CSS classes for trend badge styling
 */
export function getTrendBadgeColor(slope: number): string {
  if (slope > 0.05) return "text-emerald-600 bg-emerald-500/10";
  if (slope < -0.05) return "text-rose-600 bg-rose-500/10";
  return "text-amber-600 bg-amber-500/10";
}

/**
 * Get trend label
 */
export function getTrendLabel(slope: number): string {
  if (slope > 0.05) return "improving";
  if (slope < -0.05) return "declining";
  return "stable";
}

/**
 * Severity score ranges from 0 to 1.
 *
 * Threshold categories:
 * - >= 0.75: Critical (deep red)
 * - >= 0.5: High (orange)
 * - >= 0.25: Medium (amber)
 * - < 0.25: Low (slate)
 */

/**
 * Get Tailwind CSS classes for severity badge styling
 */
export function getSeverityBadgeColor(score: number): string {
  if (score >= 0.75) return "text-rose-600 bg-rose-500/10";
  if (score >= 0.5) return "text-orange-600 bg-orange-500/10";
  if (score >= 0.25) return "text-amber-600 bg-amber-500/10";
  return "text-slate-600 bg-slate-500/10";
}

/**
 * Get severity category label
 */
export function getSeverityLabel(score: number): string {
  if (score >= 0.75) return "critical";
  if (score >= 0.5) return "high";
  if (score >= 0.25) return "medium";
  return "low";
}

/**
 * Affect strength ranges from 0 to 1.
 *
 * Threshold categories:
 * - >= 0.66: Intense (lightning bolt)
 * - >= 0.33: Moderate (wave)
 * - < 0.33: Calm (dash)
 */

/**
 * Get icon for affect strength
 */
export function getAffectIcon(strength: number): string {
  if (strength >= 0.66) return "\u26A1";
  if (strength >= 0.33) return "\u301C";
  return "\u2014";
}

/**
 * Get affect strength label
 */
export function getAffectLabel(strength: number): string {
  if (strength >= 0.66) return "intense";
  if (strength >= 0.33) return "moderate";
  return "calm";
}

/**
 * Get Tailwind CSS classes for affect badge styling
 */
export function getAffectBadgeColor(strength: number): string {
  if (strength >= 0.66) return "text-purple-600 bg-purple-500/10";
  if (strength >= 0.33) return "text-blue-600 bg-blue-500/10";
  return "text-slate-500 bg-slate-500/10";
}

/**
 * Determine if an account is a "silent risk" - high severity issues
 * but overall sentiment appears neutral or positive.
 */
export function isSilentRisk(avgSentiment: number, maxSeverity: number): boolean {
  return maxSeverity >= 0.5 && avgSentiment >= -0.1;
}

/**
 * Determine the primary risk driver for an account based on
 * sentiment, severity, and affect metrics.
 */
export function getPrimaryRiskDriver(
  avgSentiment: number,
  maxSeverity: number,
  maxAffect: number
): "sentiment" | "severity" | "affect" {
  const sentimentRisk = (1 - avgSentiment) / 2;
  const severityRisk = maxSeverity;
  const affectRisk = maxAffect * 0.8;

  if (severityRisk >= sentimentRisk && severityRisk >= affectRisk) return "severity";
  if (affectRisk >= sentimentRisk && affectRisk >= severityRisk) return "affect";
  return "sentiment";
}
