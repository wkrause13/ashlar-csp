import { useState, useEffect } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { SalesforceLink } from "@/components/salesforce-link";
import {
  ChevronLeft,
  ChevronRight,
  User,
  Globe,
  Activity,
  Link as LinkIcon,
  Calendar,
  ExternalLink,
  DollarSign,
  Package,
  RefreshCw,
  Heart,
} from "lucide-react";
import { useAccountContext } from "./AccountLayout";
import { api } from "@/api/client";
import { useQueryClient } from "@tanstack/react-query";

// CSM Health Score labels and colors
const CSM_HEALTH_LABELS: Record<number, { label: string; color: string; bgColor: string }> = {
  1: { label: "Very Bad", color: "text-red-700", bgColor: "bg-red-100" },
  2: { label: "Bad", color: "text-orange-700", bgColor: "bg-orange-100" },
  3: { label: "Neutral", color: "text-yellow-700", bgColor: "bg-yellow-100" },
  4: { label: "Good", color: "text-green-600", bgColor: "bg-green-100" },
  5: { label: "Very Good", color: "text-emerald-700", bgColor: "bg-emerald-100" },
};

const COLLAPSED_KEY = "account-rail-collapsed";

interface RailField {
  key: string;
  label: string;
  icon: React.ElementType;
  getValue: (company: Record<string, unknown>) => string | null;
  isLink?: boolean;
  hideWhenEmpty?: boolean;
}

// Fields to render before ARR, CSM Health Score, Assets, Renewals
const ownerFields: RailField[] = [
  {
    key: "ownerName",
    label: "Account Owner",
    icon: User,
    getValue: (c) => (c.ownerName as string) || null,
  },
  {
    key: "csmOwner",
    label: "CSM Owner",
    icon: User,
    getValue: (c) => (c.csmOwner as string) || null,
  },
  {
    key: "csaOwner",
    label: "CSA Owner",
    icon: User,
    getValue: (c) => (c.csaOwner as string) || null,
    hideWhenEmpty: true,
  },
  {
    key: "cseOwner",
    label: "CSE Owner",
    icon: User,
    getValue: (c) => (c.cseOwner as string) || null,
    hideWhenEmpty: true,
  },
];

// Fields to render after ARR, CSM Health Score, Assets, Renewals
const otherFields: RailField[] = [
  {
    key: "region",
    label: "Region",
    icon: Globe,
    getValue: (c) =>
      (c.territoryRegion as string) || (c.region as string) || null,
  },
  {
    key: "productionStatus",
    label: "Production Status",
    icon: Activity,
    getValue: (c) => (c.productionStatus as string) || null,
  },
  {
    key: "successPlanUrl",
    label: "Success Plan",
    icon: LinkIcon,
    getValue: (c) => (c.successPlanUrl as string) || null,
    isLink: true,
  },
  {
    key: "lastTouch",
    label: "Last Touch",
    icon: Calendar,
    getValue: () => null, // Placeholder - will be derived from activity feed
  },
  {
    key: "nextTouch",
    label: "Next Touch",
    icon: Calendar,
    getValue: () => null, // Placeholder - will be derived from planned work
  },
];

function formatCurrency(value: number | null | undefined): string {
  if (value == null) return "-";
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
  }).format(value);
}

function formatDate(dateStr: string): string {
  const date = new Date(dateStr);
  return date.toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

function formatRelativeTime(dateStr: string): string {
  const date = new Date(dateStr);
  const now = new Date();
  const diffMs = now.getTime() - date.getTime();
  const diffMins = Math.floor(diffMs / 60000);
  const diffHours = Math.floor(diffMs / 3600000);
  const diffDays = Math.floor(diffMs / 86400000);

  if (diffMins < 1) return "just now";
  if (diffMins < 60) return `${diffMins}m ago`;
  if (diffHours < 24) return `${diffHours}h ago`;
  if (diffDays < 7) return `${diffDays}d ago`;
  return date.toLocaleDateString();
}

export function SummaryRail() {
  const navigate = useNavigate();
  const { id } = useParams<{ id: string }>();
  const { company } = useAccountContext();
  const queryClient = useQueryClient();
  const [userCollapsed, setUserCollapsed] = useState(() => {
    const stored = localStorage.getItem(COLLAPSED_KEY);
    return stored === "true";
  });
  const [isLgUp, setIsLgUp] = useState(() => {
    if (typeof window === "undefined") return true;
    return window.matchMedia("(min-width: 1024px)").matches;
  });
  const [isEditingHealthScore, setIsEditingHealthScore] = useState(false);
  const [isSavingHealthScore, setIsSavingHealthScore] = useState(false);

  // Below lg the rail stacks under the main content and renders in expanded form;
  // collapse only takes effect when the rail is in its sidebar position.
  const isCollapsed = isLgUp && userCollapsed;
  const setIsCollapsed = setUserCollapsed;

  useEffect(() => {
    const mq = window.matchMedia("(min-width: 1024px)");
    const handler = (e: MediaQueryListEvent) => setIsLgUp(e.matches);
    mq.addEventListener("change", handler);
    return () => mq.removeEventListener("change", handler);
  }, []);

  const handleHealthScoreSave = async (score: number) => {
    setIsSavingHealthScore(true);
    try {
      await api.updateCompany(company.id, { csmHealthScore: score });
      queryClient.invalidateQueries({ queryKey: ["company", company.id] });
      setIsEditingHealthScore(false);
    } catch (error) {
      console.error("Failed to update CSM Health Score:", error);
    } finally {
      setIsSavingHealthScore(false);
    }
  };

  useEffect(() => {
    localStorage.setItem(COLLAPSED_KEY, String(userCollapsed));
  }, [userCollapsed]);

  // Fetch renewals data
  const { data: renewalsData } = useQuery({
    queryKey: ["companyRenewals", id],
    queryFn: () => api.getCompanyRenewals(id!),
    enabled: !!id,
  });

  // Fetch activities for Last Touch and Next Touch (upcoming meetings)
  const { data: activitiesResponse } = useQuery({
    queryKey: ["companyActivities", company.id],
    queryFn: () => api.getCompanyActivities(company.id),
  });
  const activities = activitiesResponse?.activities || [];

  // Fetch logged activities for Last Touch
  const { data: activityLogsResponse } = useQuery({
    queryKey: ["activityLogs", company.id],
    queryFn: () => api.listActivityLogs(company.id, 50, 0),
  });
  const activityLogs = activityLogsResponse?.logs || [];

  // Fetch tasks for Next Touch
  const { data: tasks = [] } = useQuery({
    queryKey: ["companyTasks", company.id],
    queryFn: () => api.getCompanyTasks(company.id),
  });

  const companyRecord = company as unknown as Record<string, unknown>;

  // Custom render for ARR, Products, Renewals, and Last Touch
  const renderCustomField = (
    icon: React.ElementType,
    label: string,
    content: React.ReactNode,
    key: string
  ) => {
    const Icon = icon;
    if (isCollapsed) {
      return (
        <Tooltip key={key}>
          <TooltipTrigger asChild>
            <div className="flex items-center justify-center p-2 rounded-md hover:bg-muted cursor-default">
              <Icon className="h-4 w-4 text-muted-foreground" />
            </div>
          </TooltipTrigger>
          <TooltipContent side="right">
            <div className="text-xs">
              <p className="font-medium">{label}</p>
              <div className="text-muted-foreground">{content}</div>
            </div>
          </TooltipContent>
        </Tooltip>
      );
    }
    return (
      <div key={key} className="flex items-start gap-2 p-2 rounded-md hover:bg-muted/50">
        <Icon className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
        <div className="min-w-0 flex-1">
          <p className="text-xs text-muted-foreground">{label}</p>
          <div className="text-sm">{content}</div>
        </div>
      </div>
    );
  };

  return (
    <TooltipProvider>
      <div
        className={`flex flex-col border rounded-lg bg-card transition-all duration-200 ${
          isCollapsed ? "w-full lg:w-16" : "w-full lg:w-72"
        }`}
      >
        {/* Toggle button - only relevant when the rail is in sidebar position */}
        <div className="hidden lg:flex justify-end p-2 border-b">
          <Button
            variant="ghost"
            size="icon"
            className="h-6 w-6"
            onClick={() => setIsCollapsed(!isCollapsed)}
          >
            {isCollapsed ? (
              <ChevronLeft className="h-4 w-4" />
            ) : (
              <ChevronRight className="h-4 w-4" />
            )}
          </Button>
        </div>

        {/* Fields */}
        <div className="flex-1 overflow-y-auto p-2 space-y-1">
          {/* Owner fields first */}
          {ownerFields.map((field) => {
            const Icon = field.icon;
            const value = field.getValue(companyRecord);

            // Skip fields marked as hideWhenEmpty if they have no value
            if (field.hideWhenEmpty && !value) {
              return null;
            }

            if (isCollapsed) {
              return (
                <Tooltip key={field.key}>
                  <TooltipTrigger asChild>
                    <div
                      className={`flex items-center justify-center p-2 rounded-md hover:bg-muted cursor-default ${
                        value ? "" : "opacity-40"
                      }`}
                    >
                      <Icon className="h-4 w-4 text-muted-foreground" />
                    </div>
                  </TooltipTrigger>
                  <TooltipContent side="right">
                    <div className="text-xs">
                      <p className="font-medium">{field.label}</p>
                      <p className="text-muted-foreground">
                        {value || "Not set"}
                      </p>
                    </div>
                  </TooltipContent>
                </Tooltip>
              );
            }

            return (
              <div
                key={field.key}
                className="flex items-start gap-2 p-2 rounded-md hover:bg-muted/50"
              >
                <Icon className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div className="min-w-0 flex-1">
                  <p className="text-xs text-muted-foreground">{field.label}</p>
                  <p className="text-sm truncate">{value || "-"}</p>
                </div>
              </div>
            );
          })}

          {/* ARR */}
          {renderCustomField(
            DollarSign,
            "ARR",
            formatCurrency(company.closedWonArr),
            "arr"
          )}

          {/* CSM Health Score */}
          {isCollapsed ? (
            <Tooltip key="csmHealthScore">
              <TooltipTrigger asChild>
                <div
                  className="flex items-center justify-center p-2 rounded-md hover:bg-muted cursor-pointer"
                  onClick={() => setIsEditingHealthScore(true)}
                >
                  <Heart className={`h-4 w-4 ${company.csmHealthScore ? CSM_HEALTH_LABELS[company.csmHealthScore]?.color : "text-muted-foreground"}`} />
                </div>
              </TooltipTrigger>
              <TooltipContent side="right">
                <div className="text-xs">
                  <p className="font-medium">CSM Health Score</p>
                  <p className="text-muted-foreground">
                    {company.csmHealthScore
                      ? `${company.csmHealthScore} - ${CSM_HEALTH_LABELS[company.csmHealthScore]?.label}`
                      : "Not set"}
                  </p>
                </div>
              </TooltipContent>
            </Tooltip>
          ) : (
            <div key="csmHealthScore" className="flex items-start gap-2 p-2 rounded-md hover:bg-muted/50">
              <Heart className={`h-4 w-4 mt-0.5 shrink-0 ${company.csmHealthScore ? CSM_HEALTH_LABELS[company.csmHealthScore]?.color : "text-muted-foreground"}`} />
              <div className="min-w-0 flex-1">
                <p className="text-xs text-muted-foreground">CSM Health Score</p>
                {isEditingHealthScore ? (
                  <div className="flex gap-1 mt-1">
                    {[1, 2, 3, 4, 5].map((score) => {
                      const info = CSM_HEALTH_LABELS[score];
                      return (
                        <Tooltip key={score}>
                          <TooltipTrigger asChild>
                            <button
                              onClick={() => handleHealthScoreSave(score)}
                              disabled={isSavingHealthScore}
                              className={`w-6 h-6 rounded-full flex items-center justify-center text-xs font-bold transition-all ${
                                company.csmHealthScore === score
                                  ? `${info.bgColor} ${info.color} ring-2 ring-offset-1`
                                  : "bg-muted text-muted-foreground hover:bg-muted/80"
                              }`}
                            >
                              {score}
                            </button>
                          </TooltipTrigger>
                          <TooltipContent>
                            <p>{info.label}</p>
                          </TooltipContent>
                        </Tooltip>
                      );
                    })}
                  </div>
                ) : (
                  <p
                    className={`text-sm cursor-pointer hover:underline ${company.csmHealthScore ? CSM_HEALTH_LABELS[company.csmHealthScore]?.color : ""}`}
                    onClick={() => setIsEditingHealthScore(true)}
                  >
                    {company.csmHealthScore
                      ? `${company.csmHealthScore} - ${CSM_HEALTH_LABELS[company.csmHealthScore]?.label}`
                      : "Click to set"}
                  </p>
                )}
              </div>
            </div>
          )}

          {/* Assets */}
          {renewalsData && renewalsData.products.length > 0 && renderCustomField(
            Package,
            "Assets",
            <div className="space-y-0.5">
              {renewalsData.products.map((product, i) => (
                <p key={i} className="truncate">{product}</p>
              ))}
            </div>,
            "products"
          )}

          {/* Upcoming Renewals */}
          {renewalsData && renewalsData.renewals.length > 0 && renderCustomField(
            RefreshCw,
            "Upcoming Renewals",
            <div className="space-y-1">
              {renewalsData.renewals.map((renewal) => (
                <div key={renewal.id} className="text-xs">
                  <p className="truncate font-medium">{renewal.name}</p>
                  <p className="text-muted-foreground">
                    {formatDate(renewal.termEndDate)} • {formatCurrency(renewal.arr)}
                  </p>
                </div>
              ))}
            </div>,
            "renewals"
          )}

          {/* Other fields (Region, Production Status, etc.) */}
          {otherFields.map((field) => {
            const Icon = field.icon;

            // Handle Next Touch separately
            if (field.key === "nextTouch") {
              const now = new Date();
              const candidates: { date: Date; label: string }[] = [];

              // Add open tasks with due dates (not complete)
              tasks
                .filter((t) => t.status !== "complete")
                .forEach((task) => {
                  if (task.dueDate) {
                    const dueDate = new Date(task.dueDate);
                    if (dueDate >= now) {
                      candidates.push({ date: dueDate, label: task.title });
                    }
                  }
                });

              // Add upcoming meetings
              activities
                .filter((a) => a.type === "meeting" && new Date(a.timestamp) > now)
                .forEach((event) => {
                  candidates.push({ date: new Date(event.timestamp), label: event.title });
                });

              // Sort by date and get the closest
              candidates.sort((a, b) => a.date.getTime() - b.date.getTime());
              const nextTouch = candidates[0];

              let value = "-";
              if (nextTouch) {
                const diffMs = nextTouch.date.getTime() - now.getTime();
                const diffDays = Math.round(diffMs / 86400000);
                if (diffDays === 0) value = "Today";
                else if (diffDays === 1) value = "Tomorrow";
                else if (diffDays < 7) value = `In ${diffDays} days`;
                else value = nextTouch.date.toLocaleDateString("en-US", { month: "short", day: "numeric" });
              }

              return renderCustomField(
                Icon,
                field.label,
                <p className="truncate">{value}</p>,
                field.key
              );
            }

            // Handle Last Touch separately
            if (field.key === "lastTouch") {
              // Prepare simplified activity objects for comparison
              const validLogs = activityLogs
                .filter(
                  (log) => log.externalAttendees && log.externalAttendees.length > 0
                )
                .map((log) => ({
                  timestamp: log.activityDate,
                  title: log.subject || log.activityTypeName || "Logged Activity",
                }));

              // Merge with auto-captured activities (assuming these are all touches)
              const allItems = [
                ...activities.map((a) => ({
                  timestamp: a.timestamp,
                  title: a.title,
                })),
                ...validLogs,
              ].sort(
                (a, b) =>
                  new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime()
              );

              const lastActivity = allItems[0];
              const value = lastActivity
                ? formatRelativeTime(lastActivity.timestamp)
                : "-";
              
              return renderCustomField(
                Icon,
                field.label,
                <p className="truncate">{value}</p>,
                field.key
              );
            }

            const value = field.getValue(companyRecord);

            // Skip fields marked as hideWhenEmpty if they have no value
            if (field.hideWhenEmpty && !value) {
              return null;
            }

            if (isCollapsed) {
              return (
                <Tooltip key={field.key}>
                  <TooltipTrigger asChild>
                    <div
                      className={`flex items-center justify-center p-2 rounded-md hover:bg-muted cursor-default ${
                        value ? "" : "opacity-40"
                      }`}
                    >
                      <Icon className="h-4 w-4 text-muted-foreground" />
                    </div>
                  </TooltipTrigger>
                  <TooltipContent side="right">
                    <div className="text-xs">
                      <p className="font-medium">{field.label}</p>
                      <p className="text-muted-foreground">
                        {value || "Not set"}
                      </p>
                    </div>
                  </TooltipContent>
                </Tooltip>
              );
            }

            return (
              <div
                key={field.key}
                className="flex items-start gap-2 p-2 rounded-md hover:bg-muted/50"
              >
                <Icon className="h-4 w-4 text-muted-foreground mt-0.5 shrink-0" />
                <div className="min-w-0 flex-1">
                  <p className="text-xs text-muted-foreground">{field.label}</p>
                  {field.isLink && value ? (
                    <a
                      href={value}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="text-sm text-primary hover:underline flex items-center gap-1 truncate"
                    >
                      View
                      <ExternalLink className="h-3 w-3" />
                    </a>
                  ) : (
                    <p className="text-sm truncate">{value || "-"}</p>
                  )}
                </div>
              </div>
            );
          })}

          {/* Salesforce Link */}
          {isCollapsed ? (
            <div className="flex items-center justify-center p-2">
              <SalesforceLink id={company.sourceId} size="icon" />
            </div>
          ) : (
            <div className="flex items-start gap-2 p-2 rounded-md hover:bg-muted/50">
              <div className="h-4 w-4 shrink-0" /> {/* Spacer for alignment */}
              <div className="min-w-0 flex-1">
                <p className="text-xs text-muted-foreground">Salesforce</p>
                <div className="flex items-center gap-1">
                  <SalesforceLink id={company.sourceId} size="sm" />
                  <span className="text-xs text-muted-foreground truncate">
                    {company.sourceId}
                  </span>
                </div>
              </div>
            </div>
          )}
        </div>

        {/* View all fields link */}
        <div className="border-t p-2">
          {isCollapsed ? (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  className="w-full h-8"
                  onClick={() => navigate(`/accounts/${id}/details`)}
                >
                  <ExternalLink className="h-4 w-4" />
                </Button>
              </TooltipTrigger>
              <TooltipContent side="right">View all fields</TooltipContent>
            </Tooltip>
          ) : (
            <Button
              variant="ghost"
              size="sm"
              className="w-full justify-start text-xs"
              onClick={() => navigate(`/accounts/${id}/details`)}
            >
              <ExternalLink className="h-3 w-3 mr-2" />
              View all fields
            </Button>
          )}
        </div>
      </div>
    </TooltipProvider>
  );
}
