import { useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Label } from "@/components/ui/label";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  TrendingUp,
  CheckCircle,
  DollarSign,
  ChevronRight,
  Package,
  Loader2,
} from "lucide-react";
import { useAccountContext } from "../AccountLayout";
import { api } from "@/api/client";
import { SalesforceLink } from "@/components/salesforce-link";
import type { OpportunityLineItem } from "@/api/types";

interface Opportunity {
  id: string;
  sourceId: string | null;
  name: string | null;
  stageName: string | null;
  arr: number | null;
  termStartDate: string | null;
  termEndDate: string | null;
  closeDate: string | null;
  termMonths: number | null;
  incrementalValue: number | null;
}

const stageConfig: Record<string, { label: string; className: string }> = {
  "Closed Won": {
    label: "Closed Won",
    className: "bg-green-100 text-green-800",
  },
  "Closed Lost": {
    label: "Closed Lost",
    className: "bg-red-100 text-red-800",
  },
  "Negotiation": {
    label: "Negotiation",
    className: "bg-purple-100 text-purple-800",
  },
  "Proposal": {
    label: "Proposal",
    className: "bg-blue-100 text-blue-800",
  },
  "Discovery": {
    label: "Discovery",
    className: "bg-yellow-100 text-yellow-800",
  },
};

function formatCurrency(value: number | null | undefined): string {
  if (value == null) return "-";
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
    minimumFractionDigits: 0,
    maximumFractionDigits: 0,
  }).format(value);
}

function formatDate(dateStr: string | null | undefined): string {
  if (!dateStr) return "-";
  return new Date(dateStr).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

export function OpportunitiesTab() {
  const navigate = useNavigate();
  const { company } = useAccountContext();
  const [stageFilter, setStageFilter] = useState<string>("Closed Won");
  const [activeOnly, setActiveOnly] = useState(true);
  const [expandedRows, setExpandedRows] = useState<Set<string>>(new Set());

  const handleStageFilterChange = (value: string) => {
    setStageFilter(value);
    if (value !== "all") {
      setActiveOnly(false);
    }
  };

  const toggleRow = (id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    setExpandedRows((prev) => {
      const newSet = new Set(prev);
      if (newSet.has(id)) {
        newSet.delete(id);
      } else {
        newSet.add(id);
      }
      return newSet;
    });
  };

  const { data: opportunitiesData } = useQuery({
    queryKey: ["opportunities", company.id],
    queryFn: () =>
      api.queryEntities<any>("opportunities", {
        filters: {
          id: "opportunities-filter",
          logic: "AND",
          conditions: [
            {
              id: "company-id-cond",
              field: "company_id",
              operator: "eq",
              value: company.id,
            },
          ],
        },
        sort: [{ field: "close_date", direction: "desc" }],
        limit: 100,
      }),
  });

  const opportunities = useMemo(() => {
    if (!opportunitiesData?.data) return [];

    const getString = (val: any): string | null => {
      if (val === null || val === undefined) return null;
      if (typeof val === "string") return val;
      if (typeof val === "object" && val.String) return val.String;
      return String(val);
    };

    const getNumber = (val: any): number | null => {
      if (val === null || val === undefined) return null;
      if (typeof val === "number") return val;
      if (typeof val === "object" && val.Float64 !== undefined) return val.Float64;
      const num = parseFloat(val);
      return isNaN(num) ? null : num;
    };

    const getDate = (val: any): string | null => {
      if (!val) return null;
      if (typeof val === "string") return val;
      if (typeof val === "object" && val.Time) return val.Time;
      return null;
    };

    return opportunitiesData.data.map((o: any): Opportunity => ({
      id: o.id,
      sourceId: getString(o.source_id),
      name: getString(o.name),
      stageName: getString(o.stage_name),
      arr: getNumber(o.arr),
      termStartDate: getDate(o.term_start_date),
      termEndDate: getDate(o.term_end_date),
      closeDate: getDate(o.close_date),
      termMonths: getNumber(o.term_months),
      incrementalValue: getNumber(o.incremental_value),
    }));
  }, [opportunitiesData]);

  // Stats
  const openOpps = opportunities.filter(
    (o) => o.stageName && !["Closed Won", "Closed Lost"].includes(o.stageName)
  );

  // Calculate days until next renewal (Closed Won opportunities only)
  const daysUntilNextRenewal = useMemo(() => {
    const today = new Date();
    today.setHours(0, 0, 0, 0);

    const futureEndDates = opportunities
      .filter((o) => o.stageName === "Closed Won" && o.termEndDate)
      .map((o) => {
        const endDate = new Date(o.termEndDate!);
        endDate.setHours(0, 0, 0, 0);
        return endDate;
      })
      .filter((date) => date >= today)
      .sort((a, b) => a.getTime() - b.getTime());

    if (futureEndDates.length === 0) return null;

    const nextRenewal = futureEndDates[0];
    const diffTime = nextRenewal.getTime() - today.getTime();
    const diffDays = Math.ceil(diffTime / (1000 * 60 * 60 * 24));
    return diffDays;
  }, [opportunities]);

  const filteredOpportunities = useMemo(() => {
    let result = opportunities;

    // Apply active filter if enabled (active or future opportunities)
    if (activeOnly) {
      const today = new Date();
      today.setHours(0, 0, 0, 0);
      result = result.filter((o) => {
        if (!o.termEndDate) return false;
        const endDate = new Date(o.termEndDate);
        endDate.setHours(0, 0, 0, 0);
        // Include if end date is today or in the future
        return endDate >= today;
      });
    }

    // Apply stage filter
    if (stageFilter === "all") return result;
    if (stageFilter === "open") {
      return result.filter(
        (o) => o.stageName && !["Closed Won", "Closed Lost"].includes(o.stageName)
      );
    }
    return result.filter((o) => o.stageName === stageFilter);
  }, [opportunities, stageFilter, activeOnly]);

  const handleRowClick = (id: string) => {
    navigate(`/data/opportunities/${id}`);
  };

  return (
    <div className="space-y-6">
      {/* Stats cards */}
      <div className="grid gap-4 md:grid-cols-3">
        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <TrendingUp className="h-3.5 w-3.5 text-blue-600" />
              Open Opportunities
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{openOpps.length}</div>
            <p className="text-xs text-muted-foreground">
              {openOpps.length > 0
                ? formatCurrency(openOpps.reduce((sum, o) => sum + (o.arr || 0), 0)) + " potential"
                : "No open opportunities"}
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <DollarSign className="h-3.5 w-3.5 text-green-600" />
              Current ARR
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{formatCurrency(company.closedWonArr)}</div>
            <p className="text-xs text-muted-foreground">
              Active subscriptions
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <CheckCircle className="h-3.5 w-3.5 text-blue-600" />
              Next Renewal
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">
              {daysUntilNextRenewal !== null ? `${daysUntilNextRenewal} Days` : "-"}
            </div>
            <p className="text-xs text-muted-foreground">
              {daysUntilNextRenewal !== null
                ? daysUntilNextRenewal <= 30
                  ? "Renewal approaching"
                  : "Until next renewal"
                : "No upcoming renewals"}
            </p>
          </CardContent>
        </Card>
      </div>

      {/* Opportunities table */}
      <Card>
        <CardHeader>
          <div className="flex items-center justify-between">
            <div>
              <CardTitle className="text-base">Opportunities</CardTitle>
              <CardDescription>
                {opportunities.length} opportunit{opportunities.length !== 1 ? "ies" : "y"} for this account
              </CardDescription>
            </div>
            <div className="flex items-center gap-4">
              <div className="flex items-center gap-2">
                <Switch
                  id="active-filter"
                  checked={activeOnly}
                  onCheckedChange={setActiveOnly}
                />
                <Label htmlFor="active-filter" className="text-sm cursor-pointer">
                  Active Only
                </Label>
              </div>
              <Select value={stageFilter} onValueChange={handleStageFilterChange}>
                <SelectTrigger className="w-36">
                  <SelectValue placeholder="Filter" />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">All Stages</SelectItem>
                  <SelectItem value="open">Open Only</SelectItem>
                  <SelectItem value="Closed Won">Closed Won</SelectItem>
                  <SelectItem value="Closed Lost">Closed Lost</SelectItem>
                </SelectContent>
              </Select>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-8"></TableHead>
                <TableHead>Name</TableHead>
                <TableHead>Stage</TableHead>
                <TableHead className="text-right">ARR</TableHead>
                <TableHead>Close Date</TableHead>
                <TableHead>Term</TableHead>
                <TableHead></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filteredOpportunities.map((opp) => (
                <OpportunityRow
                  key={opp.id}
                  opportunity={opp}
                  isExpanded={expandedRows.has(opp.id)}
                  onToggle={toggleRow}
                  onNavigate={handleRowClick}
                />
              ))}
              {filteredOpportunities.length === 0 && (
                <TableRow>
                  <TableCell
                    colSpan={7}
                    className="text-center text-muted-foreground py-8"
                  >
                    No opportunities found
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </CardContent>
      </Card>
    </div>
  );
}

interface OpportunityRowProps {
  opportunity: Opportunity;
  isExpanded: boolean;
  onToggle: (id: string, e: React.MouseEvent) => void;
  onNavigate: (id: string) => void;
}

function OpportunityRow({ opportunity, isExpanded, onToggle, onNavigate }: OpportunityRowProps) {
  const opp = opportunity;

  const { data: lineItems, isLoading: lineItemsLoading } = useQuery({
    queryKey: ["opportunity-line-items", opp.id],
    queryFn: () => api.getOpportunityLineItems(opp.id),
    enabled: isExpanded,
    staleTime: 5 * 60 * 1000,
  });

  return (
    <>
      <TableRow
        className="cursor-pointer hover:bg-muted/50 group"
        onClick={() => onNavigate(opp.id)}
      >
        <TableCell className="w-8 p-0 pl-2">
          <button
            onClick={(e) => onToggle(opp.id, e)}
            className="p-1.5 rounded hover:bg-muted transition-colors"
            aria-label={isExpanded ? "Collapse line items" : "Expand line items"}
          >
            <ChevronRight
              className={`h-4 w-4 text-muted-foreground transition-transform duration-200 ${
                isExpanded ? "rotate-90" : ""
              }`}
            />
          </button>
        </TableCell>
        <TableCell>
          <span className="font-medium">{opp.name || "Unnamed"}</span>
        </TableCell>
        <TableCell>
          <StageBadge stage={opp.stageName} />
        </TableCell>
        <TableCell className="text-right font-medium">
          {formatCurrency(opp.arr)}
        </TableCell>
        <TableCell className="text-muted-foreground">
          {formatDate(opp.closeDate)}
        </TableCell>
        <TableCell className="text-muted-foreground">
          {opp.termStartDate && opp.termEndDate ? (
            <span className="text-xs">
              {formatDate(opp.termStartDate)} - {formatDate(opp.termEndDate)}
            </span>
          ) : opp.termMonths ? (
            <span>{opp.termMonths} months</span>
          ) : (
            "-"
          )}
        </TableCell>
        <TableCell onClick={(e) => e.stopPropagation()}>
          {opp.sourceId && (
            <SalesforceLink id={opp.sourceId} type="Opportunity" size="icon" />
          )}
        </TableCell>
      </TableRow>

      {/* Expandable line items section */}
      {isExpanded && (
        <TableRow className="bg-muted/30 hover:bg-muted/30">
          <TableCell colSpan={7} className="p-0">
            <div
              className="overflow-y-auto transition-all duration-200 ease-in-out"
              style={{
                maxHeight: "400px",
              }}
            >
              <div className="px-6 py-4 border-l-2 border-primary/20 ml-4">
                <div className="flex items-center gap-2 mb-3">
                  <Package className="h-4 w-4 text-muted-foreground" />
                  <span className="text-sm font-medium text-muted-foreground">
                    Line Items
                  </span>
                  {lineItems && (
                    <Badge variant="secondary" className="text-xs">
                      {lineItems.filter(item => item.arrAmount && item.arrAmount > 0).length}
                    </Badge>
                  )}
                </div>

                {lineItemsLoading ? (
                  <div className="flex items-center justify-center py-6">
                    <Loader2 className="h-5 w-5 animate-spin text-muted-foreground" />
                  </div>
                ) : lineItems && lineItems.filter(item => item.arrAmount && item.arrAmount > 0).length > 0 ? (
                  <div className="rounded-md border bg-background">
                    <Table>
                      <TableHeader>
                        <TableRow className="hover:bg-transparent">
                          <TableHead className="text-xs font-medium h-9">Product Family</TableHead>
                          <TableHead className="text-xs font-medium h-9">Sales Type</TableHead>
                          <TableHead className="text-xs font-medium h-9 text-right">ARR</TableHead>
                          <TableHead className="text-xs font-medium h-9 text-right">Qty</TableHead>
                          <TableHead className="text-xs font-medium h-9">Start Date</TableHead>
                          <TableHead className="text-xs font-medium h-9">End Date</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {lineItems
                          .filter(item => item.arrAmount && item.arrAmount > 0)
                          .sort((a, b) => {
                            // Sort by product family first
                            const familyA = (a.familyName || '').toLowerCase();
                            const familyB = (b.familyName || '').toLowerCase();
                            if (familyA !== familyB) {
                              return familyA.localeCompare(familyB);
                            }
                            // Then by start date (older first)
                            const dateA = a.serviceDate ? new Date(a.serviceDate).getTime() : 0;
                            const dateB = b.serviceDate ? new Date(b.serviceDate).getTime() : 0;
                            return dateA - dateB;
                          })
                          .map((item: OpportunityLineItem) => {
                            const today = new Date();
                            today.setHours(0, 0, 0, 0);
                            const serviceDate = item.serviceDate ? new Date(item.serviceDate) : null;
                            const endDate = item.endDate ? new Date(item.endDate) : null;
                            if (serviceDate) serviceDate.setHours(0, 0, 0, 0);
                            if (endDate) endDate.setHours(0, 0, 0, 0);
                            const isActive = serviceDate && endDate && serviceDate <= today && endDate >= today;

                            return (
                              <TableRow
                                key={item.id}
                                className={`hover:bg-muted/50 ${isActive ? "bg-green-50 dark:bg-green-950/30" : ""}`}
                              >
                                <TableCell className="py-2">
                                  <div className="flex items-center gap-2">
                                    {isActive && (
                                      <span className="w-1.5 h-1.5 rounded-full bg-green-500 flex-shrink-0" />
                                    )}
                                    <span className={`font-medium text-sm ${isActive ? "text-green-700 dark:text-green-400" : ""}`}>
                                      {item.familyName || "-"}
                                    </span>
                                  </div>
                                </TableCell>
                                <TableCell className="py-2">
                                  {item.salesType ? (
                                    <Badge variant="outline" className="text-xs font-normal">
                                      {item.salesType}
                                    </Badge>
                                  ) : (
                                    <span className="text-muted-foreground text-sm">-</span>
                                  )}
                                </TableCell>
                                <TableCell className="py-2 text-right">
                                  <span className={`font-medium text-sm tabular-nums ${isActive ? "text-green-700 dark:text-green-400" : ""}`}>
                                    {formatCurrency(item.arrAmount)}
                                  </span>
                                </TableCell>
                                <TableCell className="py-2 text-right">
                                  <span className="text-sm tabular-nums text-muted-foreground">
                                    {item.quantity != null ? item.quantity : "-"}
                                  </span>
                                </TableCell>
                                <TableCell className="py-2">
                                  <span className="text-sm text-muted-foreground">
                                    {formatDate(item.serviceDate)}
                                  </span>
                                </TableCell>
                                <TableCell className="py-2">
                                  <span className="text-sm text-muted-foreground">
                                    {formatDate(item.endDate)}
                                  </span>
                                </TableCell>
                              </TableRow>
                            );
                          })}
                      </TableBody>
                    </Table>
                  </div>
                ) : (
                  <div className="text-center py-6 text-sm text-muted-foreground">
                    No line items for this opportunity
                  </div>
                )}
              </div>
            </div>
          </TableCell>
        </TableRow>
      )}
    </>
  );
}

function StageBadge({ stage }: { stage: string | null }) {
  if (!stage) return <span className="text-muted-foreground">-</span>;

  const config = stageConfig[stage] || {
    label: stage,
    className: "bg-gray-100 text-gray-800",
  };

  return <Badge className={config.className}>{config.label}</Badge>;
}
