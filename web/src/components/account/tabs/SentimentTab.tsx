import { useQuery } from "@tanstack/react-query";
import { useModalDeepLink } from "@/hooks/useModalDeepLink";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip as RechartsTooltip,
  ResponsiveContainer,
  AreaChart,
  Area,
} from "recharts";
import {
  AlertTriangle,
  BarChart3,
  TrendingUp,
  TrendingDown,
  ExternalLink,
  Flame,
  Shield,
  Activity,
} from "lucide-react";
import { api } from "@/api/client";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useAccountContext } from "../AccountLayout";
import { format } from "date-fns";
import { TicketModal } from "../TicketModal";
import { GongCallModal } from "../GongCallModal";
import { TranscriptActivityLogModal } from "../TranscriptActivityLogModal";
import { EmailModal } from "../EmailModal";
import { CalendarEventModal } from "../CalendarEventModal";
import { LoggedActivityModal } from "../LoggedActivityModal";
import { AtRiskContactsCard } from "../AtRiskContactsCard";
import type { ZendeskTicket, SentimentDriver } from "@/api/types";

import { useState, useEffect } from "react";
import { useLocation } from "react-router-dom";

export function SentimentTab() {
  const { company, askAIAboutSurface } = useAccountContext();
  const location = useLocation();
  const [timeWindow, setTimeWindow] = useState("90");
  const [granularity, setGranularity] = useState<"day" | "week" | "month">(
    "week"
  );
  const [selectedSources, setSelectedSources] = useState<string[]>([]);
  const [selectedContactEmail, setSelectedContactEmail] = useState<string | null>(
    (location.state as any)?.selectedContactEmail || null
  );

  // If selectedContactEmail is set via navigation state, keep it
  useEffect(() => {
    if ((location.state as any)?.selectedContactEmail) {
      setSelectedContactEmail((location.state as any).selectedContactEmail);
    }
  }, [location.state]);
  const [selectedSeverity, setSelectedSeverity] = useState<string | null>(null);
  const [selectedAffect, setSelectedAffect] = useState<string | null>(null);

  // Modal state via deep linking
  const { modalType, itemId, commentId, highlightText, highlightTimeMs, openModal, closeModal } = useModalDeepLink();

  // Fetch activity data when a modal is open with an itemId
  const { data: selectedActivity, isLoading: isActivityLoading } = useQuery({
    queryKey: ["driverActivity", itemId],
    queryFn: () => api.getActivityById(company.id, itemId!),
    enabled: !!itemId && !!modalType,
  });

  // Convert activity to ticket for Zendesk modals
  const selectedTicket: ZendeskTicket | null = selectedActivity && (modalType === "ticket")
    ? (() => {
        const metadata = selectedActivity.metadata as {
          ticketId?: string;
          ticket_id?: string;
          status?: string;
          priority?: string;
          url?: string;
          assignee?: string;
          tags?: string[];
        };
        return {
          id: selectedActivity.sourceRecordId || selectedActivity.id,
          ticketId: metadata.ticketId || metadata.ticket_id || "",
          subject: selectedActivity.title,
          description: selectedActivity.description,
          status: metadata.status || "open",
          priority: (metadata.priority as "low" | "normal" | "high" | "urgent") || null,
          requesterEmail: null,
          requesterName: selectedActivity.contactName || null,
          assigneeName: metadata.assignee || null,
          organizationName: null,
          url: metadata.url || null,
          tags: metadata.tags || [],
          createdAt: selectedActivity.timestamp,
          updatedAt: selectedActivity.timestamp,
        };
      })()
    : null;

  // For logged activities, we need to fetch the full log data
  const { data: selectedLogData, isLoading: isLogLoading } = useQuery({
    queryKey: ["activityLog", itemId],
    queryFn: () => api.getActivityLog(company.id, itemId!),
    enabled: !!itemId && modalType === "logged",
  });

  const isTranscriptLoggedActivity = selectedLogData?.systemType === "transcript";

  const toggleSource = (source: string) => {
    setSelectedSources((prev) =>
      prev.includes(source)
        ? prev.filter((s) => s !== source)
        : [...prev, source]
    );
  };

  const { data, isLoading } = useQuery({
    queryKey: [
      "sentimentTrendsDetail",
      company.id,
      timeWindow,
      granularity,
      selectedSources,
      selectedContactEmail,
      selectedSeverity,
      selectedAffect,
    ],
    queryFn: () =>
      api.getSentimentTrends(company.id, {
        window: parseInt(timeWindow),
        granularity,
        source_types: selectedSources.length > 0 ? selectedSources : undefined,
        include_drivers: true,
        drivers_limit: 20,
        contact_email: selectedContactEmail || undefined,
        severity_labels: selectedSeverity ? [selectedSeverity] : undefined,
        affect_labels: selectedAffect ? [selectedAffect] : undefined,
      }),
  });

  if (isLoading) {
    return (
      <div className="flex items-center justify-center py-20">
        <div className="flex flex-col items-center gap-2">
          <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
          <p className="text-sm text-muted-foreground">
            Analyzing sentiment history...
          </p>
        </div>
      </div>
    );
  }

  const timeseries = data?.timeseries || [];
  const drivers = data?.drivers || [];
  const coverage = data?.coverage;

  const chartData = timeseries.map(
    (t: import("@/api/types").SentimentBucket) => ({
      name: format(new Date(t.bucket), "MMM d"),
      accountSentiment: t.avg_account_sentiment,
      supportSentiment: t.avg_support_sentiment,
      volatility: t.volatility,
      negRate: t.neg_rate * 100,
      accountCount: t.account_interaction_count,
      supportCount: t.support_interaction_count,
    })
  );

  const avgAccountSentiment =
    timeseries.length > 0
      ? timeseries.reduce(
          (acc: number, t: import("@/api/types").SentimentBucket) =>
            acc + t.avg_account_sentiment,
          0
        ) / timeseries.length
      : 0;

  const avgSupportSentiment =
    timeseries.length > 0
      ? timeseries.reduce(
          (acc: number, t: import("@/api/types").SentimentBucket) =>
            acc + t.avg_support_sentiment,
          0
        ) / timeseries.length
      : 0;

  // When a contact is selected, the API returns only that contact's negative interactions
  // No client-side filtering needed - the server handles it via the contact_email parameter

  return (
    <div className="space-y-6">
      {/* Header & Controls */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 bg-muted/30 p-4 rounded-lg border border-border/50">
        <div className="flex items-center gap-3">
          <div className="p-2 bg-indigo-500/10 rounded-lg">
            <BarChart3 className="h-5 w-5 text-indigo-500" />
          </div>
          <div>
            <h2 className="text-lg font-semibold">Sentiment Analysis</h2>
            <p className="text-sm text-muted-foreground">
              AI-driven insights from interactions over the last {timeWindow}{" "}
              days
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {coverage?.sources_present && coverage.sources_present.length > 0 && (
            <div className="flex items-center gap-2 mr-2 pr-2 border-r border-border/50">
              <span className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                Sources:
              </span>
              <div className="flex flex-wrap gap-1">
                {coverage.sources_present.map((source: string) => {
                  const isActive = selectedSources.includes(source);
                  const label =
                    source === "zendesk_comment"
                      ? "Tickets"
                      : source === "gong_call"
                      ? "Calls"
                      : source === "gmail_email"
                      ? "Emails"
                      : source === "calendar_event"
                      ? "Meetings"
                      : source === "activity_log"
                      ? "Notes"
                      : source;

                  return (
                    <Badge
                      key={source}
                      variant={isActive ? "default" : "outline"}
                      className={`cursor-pointer transition-all hover:scale-105 ${
                        !isActive ? "opacity-60 hover:opacity-100" : ""
                      }`}
                      onClick={() => toggleSource(source)}
                    >
                      {label}
                    </Badge>
                  );
                })}
              </div>
            </div>
          )}
          <Select value={timeWindow} onValueChange={setTimeWindow}>
            <SelectTrigger className="w-[120px] h-9">
              <SelectValue placeholder="Window" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="30">Last 30 days</SelectItem>
              <SelectItem value="90">Last 90 days</SelectItem>
              <SelectItem value="180">Last 6 months</SelectItem>
              <SelectItem value="365">Last year</SelectItem>
            </SelectContent>
          </Select>
          <Select
            value={granularity}
            onValueChange={(v: any) => setGranularity(v)}
          >
            <SelectTrigger className="w-[120px] h-9">
              <SelectValue placeholder="Granularity" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="day">Daily</SelectItem>
              <SelectItem value="week">Weekly</SelectItem>
              <SelectItem value="month">Monthly</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>

      <div className="grid gap-6 grid-cols-1 lg:grid-cols-3">
        {/* Sentiment Trend Card */}
        <Card className="lg:col-span-2">
          <CardHeader className="pb-2">
            <div className="flex items-center justify-between">
              <CardTitle className="text-base font-medium">
                Sentiment Trend
              </CardTitle>
              <div className="flex items-center gap-2">
                <Badge
                  variant="outline"
                  className="bg-indigo-500/5 text-indigo-600 border-indigo-500/20"
                >
                  Acct: {avgAccountSentiment.toFixed(2)}
                </Badge>
                <Badge
                  variant="outline"
                  className="bg-orange-500/5 text-orange-600 border-orange-500/20"
                >
                  Supp: {avgSupportSentiment.toFixed(2)}
                </Badge>
                {data && data.slope_per_week !== 0 && (
                  <Badge
                    variant="outline"
                    className={
                      data.slope_per_week > 0
                        ? "bg-emerald-500/5 text-emerald-600 border-emerald-500/20"
                        : "bg-rose-500/5 text-rose-600 border-rose-500/20"
                    }
                  >
                    {data.slope_per_week > 0 ? (
                      <TrendingUp className="h-3 w-3 mr-1" />
                    ) : (
                      <TrendingDown className="h-3 w-3 mr-1" />
                    )}
                    {Math.abs(data.slope_per_week).toFixed(2)}/wk
                  </Badge>
                )}
              </div>
            </div>
          </CardHeader>
          <CardContent>
            <div className="h-[300px] mt-4">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={chartData}>
                  <defs>
                    <linearGradient
                      id="colorAccountSentiment"
                      x1="0"
                      y1="0"
                      x2="0"
                      y2="1"
                    >
                      <stop offset="5%" stopColor="#6366f1" stopOpacity={0.3} />
                      <stop offset="95%" stopColor="#6366f1" stopOpacity={0} />
                    </linearGradient>
                    <linearGradient
                      id="colorSupportSentiment"
                      x1="0"
                      y1="0"
                      x2="0"
                      y2="1"
                    >
                      <stop offset="5%" stopColor="#f97316" stopOpacity={0.2} />
                      <stop offset="95%" stopColor="#f97316" stopOpacity={0} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid
                    strokeDasharray="3 3"
                    vertical={false}
                    stroke="#e2e8f0"
                  />
                  <XAxis
                    dataKey="name"
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "#64748b", fontSize: 12 }}
                    dy={10}
                  />
                  <YAxis
                    domain={[-1, 1]}
                    axisLine={false}
                    tickLine={false}
                    tick={{ fill: "#64748b", fontSize: 12 }}
                    ticks={[-1, -0.5, 0, 0.5, 1]}
                  />
                  <RechartsTooltip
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
                  <Area
                    type="monotone"
                    dataKey="accountSentiment"
                    name="Account"
                    stroke="#6366f1"
                    strokeWidth={3}
                    fillOpacity={1}
                    fill="url(#colorAccountSentiment)"
                  />
                  <Area
                    type="monotone"
                    dataKey="supportSentiment"
                    name="Support"
                    stroke="#f97316"
                    strokeWidth={2}
                    strokeDasharray="4 4"
                    fillOpacity={1}
                    fill="url(#colorSupportSentiment)"
                  />
                </AreaChart>
              </ResponsiveContainer>
            </div>
            <div className="flex items-center justify-center gap-4 mt-2 text-xs text-muted-foreground">
              <div className="flex items-center gap-1.5">
                <div className="w-3 h-0.5 bg-indigo-500 rounded" />
                <span>Account</span>
              </div>
              <div className="flex items-center gap-1.5">
                <div className="w-3 h-0.5 bg-orange-500 rounded" style={{ borderStyle: 'dashed' }} />
                <span>Support</span>
              </div>
            </div>
          </CardContent>
        </Card>

        {/* Account Health Summary Card */}
        <div className="space-y-6">
          {data?.summary && (
            <Card>
              <CardHeader className="pb-2">
                <div className="flex items-center justify-between">
                  <CardTitle className="text-base font-medium flex items-center gap-2">
                    <Activity className="h-4 w-4 text-slate-500" />
                    Health Summary
                  </CardTitle>
                  {data.summary.is_high_impact && (
                    <Badge className="bg-red-500 hover:bg-red-600 text-white text-[10px] font-semibold">
                      <Flame className="h-3 w-3 mr-1" />
                      HIGH IMPACT
                    </Badge>
                  )}
                </div>
                {coverage && (
                  <CardDescription className="text-xs">
                    Based on {coverage.with_sentiment} of {coverage.total_interactions} interactions analyzed
                  </CardDescription>
                )}
              </CardHeader>
              <CardContent className="space-y-3">
                {/* Peak Metrics */}
                <div className="grid grid-cols-2 gap-2">
                  <div className="bg-muted/50 p-2 rounded-md border border-border/50">
                    <p className="text-[10px] text-muted-foreground uppercase font-bold tracking-wider flex items-center gap-1">
                      <Shield className="h-3 w-3" /> Max Severity
                    </p>
                    <p className="text-sm font-semibold">
                      {(data.summary.max_severity_score * 100).toFixed(0)}%
                    </p>
                    <Badge
                      variant="outline"
                      className={`text-[9px] h-4 mt-0.5 ${
                        data.summary.max_severity_label === "critical"
                          ? "bg-red-500/10 text-red-600 border-red-500/30"
                          : data.summary.max_severity_label === "high"
                          ? "bg-orange-500/10 text-orange-600 border-orange-500/30"
                          : data.summary.max_severity_label === "moderate"
                          ? "bg-amber-500/10 text-amber-600 border-amber-500/30"
                          : "bg-slate-500/10 text-slate-600 border-slate-500/30"
                      }`}
                    >
                      {data.summary.max_severity_label || "none"}
                    </Badge>
                  </div>
                  <div className="bg-muted/50 p-2 rounded-md border border-border/50">
                    <p className="text-[10px] text-muted-foreground uppercase font-bold tracking-wider flex items-center gap-1">
                      <Activity className="h-3 w-3" /> Max Affect
                    </p>
                    <p className="text-sm font-semibold">
                      {(data.summary.max_affect_strength * 100).toFixed(0)}%
                    </p>
                    <Badge
                      variant="outline"
                      className="text-[9px] h-4 mt-0.5 bg-purple-500/10 text-purple-600 border-purple-500/30"
                    >
                      {data.summary.max_affect_label || "none"}
                    </Badge>
                  </div>
                </div>

                {/* Sentiment Floor */}
                <div className="bg-muted/50 p-2 rounded-md border border-border/50">
                  <p className="text-[10px] text-muted-foreground uppercase font-bold tracking-wider mb-1">
                    Sentiment Floor
                  </p>
                  <div className="flex items-center justify-between text-xs">
                    <span className="text-muted-foreground">Worst Moment</span>
                    <span className={`font-semibold ${data.summary.sentiment_min < -0.3 ? "text-rose-600" : "text-amber-600"}`}>
                      {data.summary.sentiment_min.toFixed(2)}
                    </span>
                  </div>
                  <div className="flex items-center justify-between text-xs mt-0.5">
                    <span className="text-muted-foreground">P10 (Bottom 10%)</span>
                    <span className={`font-semibold ${data.summary.sentiment_p10 < -0.2 ? "text-rose-600" : "text-amber-600"}`}>
                      {data.summary.sentiment_p10.toFixed(2)}
                    </span>
                  </div>
                </div>

                {/* Negative Interaction Count */}
                <div className="flex items-center justify-between text-xs bg-rose-500/5 p-2 rounded-md border border-rose-500/10">
                  <span className="text-muted-foreground font-medium">Negative Interactions</span>
                  <span className="font-bold text-rose-600">
                    {data.summary.negative_interaction_count} / {data.summary.total_interaction_count}
                  </span>
                </div>

                {/* Severity Distribution */}
                {data.summary.severity_distribution && (
                  <div className="space-y-1">
                    <p className="text-[10px] text-muted-foreground uppercase font-bold tracking-wider">
                      Severity Distribution
                    </p>
                    <div className="flex gap-1 h-2">
                      {data.summary.severity_distribution.critical > 0 && (
                        <div
                          className="bg-red-500 rounded-sm"
                          style={{
                            flex: data.summary.severity_distribution.critical,
                          }}
                          title={`Critical: ${data.summary.severity_distribution.critical}`}
                        />
                      )}
                      {data.summary.severity_distribution.high > 0 && (
                        <div
                          className="bg-orange-500 rounded-sm"
                          style={{
                            flex: data.summary.severity_distribution.high,
                          }}
                          title={`High: ${data.summary.severity_distribution.high}`}
                        />
                      )}
                      {data.summary.severity_distribution.moderate > 0 && (
                        <div
                          className="bg-amber-500 rounded-sm"
                          style={{
                            flex: data.summary.severity_distribution.moderate,
                          }}
                          title={`Moderate: ${data.summary.severity_distribution.moderate}`}
                        />
                      )}
                      {data.summary.severity_distribution.low > 0 && (
                        <div
                          className="bg-slate-400 rounded-sm"
                          style={{
                            flex: data.summary.severity_distribution.low,
                          }}
                          title={`Low: ${data.summary.severity_distribution.low}`}
                        />
                      )}
                    </div>
                    <div className="flex gap-2 text-[9px] text-muted-foreground">
                      <span className="flex items-center gap-1">
                        <span className="w-2 h-2 bg-red-500 rounded-sm" />
                        {data.summary.severity_distribution.critical}
                      </span>
                      <span className="flex items-center gap-1">
                        <span className="w-2 h-2 bg-orange-500 rounded-sm" />
                        {data.summary.severity_distribution.high}
                      </span>
                      <span className="flex items-center gap-1">
                        <span className="w-2 h-2 bg-amber-500 rounded-sm" />
                        {data.summary.severity_distribution.moderate}
                      </span>
                      <span className="flex items-center gap-1">
                        <span className="w-2 h-2 bg-slate-400 rounded-sm" />
                        {data.summary.severity_distribution.low}
                      </span>
                    </div>
                  </div>
                )}

                {/* Affect Distribution */}
                {data.summary.affect_distribution && (
                  <div className="space-y-1">
                    <p className="text-[10px] text-muted-foreground uppercase font-bold tracking-wider">
                      Affect Distribution
                    </p>
                    <div className="flex gap-1 h-2">
                      {data.summary.affect_distribution.intense > 0 && (
                        <div
                          className="bg-purple-600 rounded-sm"
                          style={{
                            flex: data.summary.affect_distribution.intense,
                          }}
                          title={`Intense: ${data.summary.affect_distribution.intense}`}
                        />
                      )}
                      {data.summary.affect_distribution.moderate > 0 && (
                        <div
                          className="bg-purple-400 rounded-sm"
                          style={{
                            flex: data.summary.affect_distribution.moderate,
                          }}
                          title={`Moderate: ${data.summary.affect_distribution.moderate}`}
                        />
                      )}
                      {data.summary.affect_distribution.calm > 0 && (
                        <div
                          className="bg-purple-200 rounded-sm"
                          style={{
                            flex: data.summary.affect_distribution.calm,
                          }}
                          title={`Calm: ${data.summary.affect_distribution.calm}`}
                        />
                      )}
                    </div>
                    <div className="flex gap-2 text-[9px] text-muted-foreground">
                      <span className="flex items-center gap-1">
                        <span className="w-2 h-2 bg-purple-600 rounded-sm" />
                        {data.summary.affect_distribution.intense}
                      </span>
                      <span className="flex items-center gap-1">
                        <span className="w-2 h-2 bg-purple-400 rounded-sm" />
                        {data.summary.affect_distribution.moderate}
                      </span>
                      <span className="flex items-center gap-1">
                        <span className="w-2 h-2 bg-purple-200 rounded-sm" />
                        {data.summary.affect_distribution.calm}
                      </span>
                    </div>
                  </div>
                )}
              </CardContent>
            </Card>
          )}

        </div>
      </div>

      {/* Negative Drivers */}
      <div className="grid gap-6 grid-cols-1 md:grid-cols-2">
        <Card>
          <CardHeader>
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <AlertTriangle className="h-5 w-5 text-rose-500" />
                <CardTitle className="text-base font-medium">
                  Top Negative Drivers
                </CardTitle>
                {(selectedContactEmail || selectedSeverity || selectedAffect) && (
                  <Badge variant="outline" className="ml-2 bg-rose-50 text-rose-600 border-rose-200">
                    Filtered
                  </Badge>
                )}
              </div>
              {/* Severity and Affect Filters */}
              <div className="flex items-center gap-2">
                <Select
                  value={selectedSeverity || "all"}
                  onValueChange={(value) => setSelectedSeverity(value === "all" ? null : value)}
                >
                  <SelectTrigger className="w-[100px] h-7 text-xs">
                    <SelectValue placeholder="Severity" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all">All Severity</SelectItem>
                    <SelectItem value="critical">Critical</SelectItem>
                    <SelectItem value="high">High</SelectItem>
                    <SelectItem value="moderate">Moderate</SelectItem>
                    <SelectItem value="low">Low</SelectItem>
                  </SelectContent>
                </Select>
                <Select
                  value={selectedAffect || "all"}
                  onValueChange={(value) => setSelectedAffect(value === "all" ? null : value)}
                >
                  <SelectTrigger className="w-[100px] h-7 text-xs">
                    <SelectValue placeholder="Affect" />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all">All Affect</SelectItem>
                    <SelectItem value="intense">Intense</SelectItem>
                    <SelectItem value="moderate">Moderate</SelectItem>
                    <SelectItem value="calm">Calm</SelectItem>
                  </SelectContent>
                </Select>
              </div>
            </div>
            <CardDescription>
              {selectedContactEmail
                ? `Showing interactions from ${data?.contacts_at_risk?.find(c => c.contact_email === selectedContactEmail)?.contact_name || selectedContactEmail}`
                : "Interactions with the lowest sentiment scores"}
            </CardDescription>
          </CardHeader>
          <CardContent className="p-0">
            <div className="divide-y divide-border max-h-[500px] overflow-y-auto">
              {drivers.length > 0 ? (
                drivers.map((driver: SentimentDriver) => (
                  <div
                    key={driver.chunk_id}
                    className="p-4 hover:bg-muted/30 transition-colors group"
                  >
                    <div className="flex items-start justify-between gap-4">
                      <div className="space-y-1">
                        <div className="flex items-center gap-2">
                          <Badge
                            variant="outline"
                            className="text-[10px] h-4 font-normal uppercase tracking-wide"
                          >
                            {driver.source_type.replace("_", " ")}
                          </Badge>
                          <span className="text-[10px] text-muted-foreground">
                            {format(
                              new Date(driver.occurred_at),
                              "MMM d, yyyy"
                            )}
                          </span>
                        </div>
                        <p className="text-sm font-medium line-clamp-2">
                          {/* Show ticket subject for Zendesk, otherwise generic title */}
                          {driver.ticket_subject
                            ? driver.ticket_subject
                            : driver.source_type === "gong_call"
                            ? ((driver.metadata?.title as string) || "Sales Call")
                            : driver.source_type === "gmail_email"
                            ? ((driver.metadata?.subject as string) || "Email Interaction")
                            : driver.source_type === "calendar_event"
                            ? ((driver.metadata?.title as string) || "Meeting")
                            : driver.source_type === "activity_log"
                            ? "Activity Note"
                            : "Customer Interaction"}
                        </p>
                        {driver.zendesk_ticket_id && (
                          <span className="text-[10px] text-muted-foreground">
                            Ticket #{driver.zendesk_ticket_id}
                          </span>
                        )}
                        {/* Show comment snippet or quote */}
                        {(driver.comment_snippet || driver.quote) && (
                          <div className="relative mt-2 pl-3 border-l-2 border-rose-200 dark:border-rose-900/50 italic text-muted-foreground text-xs py-1 line-clamp-3 break-all">
                            "{driver.comment_snippet || driver.quote}"
                          </div>
                        )}
                        {/* V4 severity/affect badges */}
                        {(driver.severity_label || driver.affect_label) && (
                          <div className="flex items-center gap-1.5 mt-1.5">
                            {driver.severity_label && (
                              <Badge
                                variant="outline"
                                className={`text-[10px] h-4 font-medium ${
                                  driver.severity_label === "critical"
                                    ? "bg-red-500/10 text-red-600 border-red-500/30"
                                    : driver.severity_label === "high"
                                    ? "bg-orange-500/10 text-orange-600 border-orange-500/30"
                                    : driver.severity_label === "moderate"
                                    ? "bg-amber-500/10 text-amber-600 border-amber-500/30"
                                    : "bg-slate-500/10 text-slate-600 border-slate-500/30"
                                }`}
                              >
                                {driver.severity_label}
                              </Badge>
                            )}
                            {driver.affect_label && (
                              <Badge
                                variant="outline"
                                className="text-[10px] h-4 font-medium bg-purple-500/10 text-purple-600 border-purple-500/30"
                              >
                                {driver.affect_label}
                              </Badge>
                            )}
                          </div>
                        )}
                      </div>
                      <div className="flex flex-col items-end gap-2">
                        <div
                          className={`text-sm font-bold ${
                            driver.interaction_score >= 0.3
                              ? "text-emerald-600"
                              : driver.interaction_score <= -0.3
                              ? "text-rose-600"
                              : "text-amber-600"
                          }`}
                        >
                          {driver.interaction_score.toFixed(2)}
                        </div>
                        {/* V4 severity score indicator */}
                        {driver.severity_score != null && driver.severity_score > 0.5 && (
                          <div className="text-[10px] text-orange-600 font-medium">
                            Sev: {(driver.severity_score * 100).toFixed(0)}%
                          </div>
                        )}
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-6 w-6 opacity-0 group-hover:opacity-100 transition-opacity"
                          onClick={() => {
                            // Open modal for known types, fall back to URL for unknown
                            const quote = driver.quote || driver.comment_snippet;
                            if (driver.source_type === "zendesk_ticket" || driver.source_type === "zendesk_comment") {
                              openModal("ticket", {
                                id: driver.interaction_id,
                                commentId: driver.source_record_id,
                              });
                            } else if (driver.source_type === "gong_call") {
                              // Use timestamp-based matching (start_ms) for Gong calls
                              openModal("call", {
                                id: driver.interaction_id,
                                highlightTimeMs: driver.start_ms,
                              });
                            } else if (driver.source_type === "gmail_email") {
                              openModal("email", { id: driver.interaction_id, highlightText: quote });
                            } else if (driver.source_type === "calendar_event") {
                              openModal("meeting", { id: driver.interaction_id });
                            } else if (driver.source_type === "activity_log") {
                              // For activity logs, source_record_id is the actual log ID
                              openModal("logged", { id: driver.source_record_id || driver.interaction_id });
                            } else if (driver.metadata?.url) {
                              // Unknown type with URL - open externally
                              window.open(driver.metadata.url as string, "_blank");
                            }
                          }}
                        >
                          <ExternalLink className="h-3.5 w-3.5" />
                        </Button>
                      </div>
                    </div>
                  </div>
                ))
              ) : (
                <div className="py-8 text-center text-sm text-muted-foreground">
                  {selectedContactEmail || selectedSeverity || selectedAffect
                    ? "No negative interactions found matching your filters"
                    : "No negative interactions found"}
                </div>
              )}
            </div>
          </CardContent>
        </Card>

        <AtRiskContactsCard
          contacts={data?.contacts_at_risk || []}
          selectedContactEmail={selectedContactEmail}
          onSelectContact={setSelectedContactEmail}
        />
      </div>

      {/* Modals for viewing drivers */}
      <TicketModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        ticket={selectedTicket}
        open={modalType === "ticket"}
        onOpenChange={(open) => !open && closeModal()}
        isLoading={isActivityLoading}
        highlightCommentId={commentId ?? undefined}
      />

      <GongCallModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        activity={selectedActivity ?? null}
        open={modalType === "call"}
        onOpenChange={(open) => !open && closeModal()}
        isLoading={isActivityLoading}
        highlightTimeMs={highlightTimeMs ?? undefined}
      />

      <EmailModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        activity={selectedActivity ?? null}
        open={modalType === "email"}
        onOpenChange={(open) => !open && closeModal()}
        isLoading={isActivityLoading}
        highlightText={highlightText ?? undefined}
      />

      <CalendarEventModal
        companyId={company.id}
        onAskAIAboutSurface={askAIAboutSurface}
        activity={selectedActivity ?? null}
        open={modalType === "meeting"}
        onOpenChange={(open) => !open && closeModal()}
        isLoading={isActivityLoading}
      />

      <TranscriptActivityLogModal
        onAskAIAboutSurface={askAIAboutSurface}
        log={isTranscriptLoggedActivity ? selectedLogData ?? null : null}
        open={modalType === "logged" && (isTranscriptLoggedActivity || isLogLoading)}
        onOpenChange={(open) => !open && closeModal()}
        isLoading={modalType === "logged" && isLogLoading && !selectedLogData}
      />

      <LoggedActivityModal
        onAskAIAboutSurface={askAIAboutSurface}
        log={!isTranscriptLoggedActivity ? selectedLogData ?? null : null}
        open={modalType === "logged" && !!selectedLogData && !isTranscriptLoggedActivity}
        onOpenChange={(open) => !open && closeModal()}
        activityId={itemId ?? undefined}
        isLoading={isLogLoading}
      />
    </div>
  );
}
