import { useNavigate, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/api/client";
import type { FieldMetadata } from "@/api/types";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { ArrowLeft, Loader2 } from "lucide-react";

type OpportunityRecord = Record<string, unknown>;

// Fields to hide from the detail view (internal/system fields)
const HIDDEN_FIELDS = new Set([
  "id",
  "custom_fields",
  "company_id",
]);

// Fields that represent currency values
const CURRENCY_FIELDS = new Set([
  "arr",
  "incremental_value",
]);

// Assign fields to display sections based on their name
function getSection(field: FieldMetadata): string {
  if (["name", "stage_name", "source_id", "company_name", "owner_source_id"].includes(field.name)) {
    return "Core";
  }
  if (CURRENCY_FIELDS.has(field.name)) {
    return "Financials";
  }
  if (field.type === "date") {
    return "Timeline";
  }
  if (["created_at", "updated_at", "sf_last_modified"].includes(field.name)) {
    return "System Metadata";
  }
  return "Details";
}

// Order sections for display
const SECTION_ORDER = ["Core", "Financials", "Timeline", "Details", "System Metadata"];

function formatValue(value: unknown, field: FieldMetadata): string {
  if (value === null || value === undefined || value === "") return "-";

  if (CURRENCY_FIELDS.has(field.name)) {
    return new Intl.NumberFormat("en-US", {
      style: "currency",
      currency: "USD",
      minimumFractionDigits: 0,
      maximumFractionDigits: 0,
    }).format(Number(value));
  }

  if (field.type === "number") {
    const num = Number(value);
    if (!isNaN(num)) return num.toLocaleString();
  }

  if (field.type === "date") {
    const date = new Date(String(value));
    if (!isNaN(date.getTime())) {
      // Include time for timestamp-like fields
      if (["created_at", "updated_at", "sf_last_modified"].includes(field.name)) {
        return date.toLocaleString();
      }
      return date.toLocaleDateString();
    }
  }

  if (field.type === "boolean") {
    return value ? "Yes" : "No";
  }

  if (field.type === "array" && Array.isArray(value)) {
    return value.length > 0 ? value.join(", ") : "-";
  }

  return String(value);
}

export function OpportunityDetailPage() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();

  const { data: metadata = [], isLoading: metadataLoading } = useQuery({
    queryKey: ["entityMetadata", "opportunities"],
    queryFn: () => api.getEntityMetadata("opportunities"),
    staleTime: 5 * 60 * 1000,
  });

  const { data: opportunity, isLoading: entityLoading } = useQuery({
    queryKey: ["entity", "opportunities", id],
    queryFn: () => api.getEntity<OpportunityRecord>("opportunities", id!),
    enabled: !!id,
  });

  const isLoading = metadataLoading || entityLoading;

  if (isLoading) {
    return (
      <div className="flex items-center gap-2 text-muted-foreground p-6">
        <Loader2 className="h-4 w-4 animate-spin" />
        Loading...
      </div>
    );
  }

  if (!opportunity) {
    return (
      <div className="text-muted-foreground p-6">Opportunity not found</div>
    );
  }

  // Filter visible fields and group by section
  const visibleFields = metadata.filter((f) => !HIDDEN_FIELDS.has(f.name));

  const sections: Record<string, FieldMetadata[]> = {};
  for (const field of visibleFields) {
    const section = getSection(field);
    if (!sections[section]) sections[section] = [];
    sections[section].push(field);
  }

  // Sort sections by defined order
  const orderedSections = SECTION_ORDER.filter((s) => sections[s]);

  const displayName =
    (opportunity.name as string) || "Unnamed Opportunity";
  const sourceId = opportunity.source_id as string | undefined;

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-4">
        <Button
          variant="ghost"
          size="icon"
          onClick={() => navigate("/data/opportunities")}
        >
          <ArrowLeft className="h-4 w-4" />
        </Button>
        <div>
          <h2 className="text-3xl font-bold tracking-tight">{displayName}</h2>
          {sourceId && (
            <p className="text-muted-foreground">
              Salesforce ID: {sourceId}
            </p>
          )}
        </div>
      </div>

      <div className="grid gap-6 md:grid-cols-2">
        {orderedSections.map((section) => (
          <Card key={section}>
            <CardHeader>
              <CardTitle>{section}</CardTitle>
              {section === "System Metadata" && (
                <CardDescription>Sync and audit information</CardDescription>
              )}
            </CardHeader>
            <CardContent>
              <div className="grid gap-4 md:grid-cols-2">
                {sections[section].map((field) => (
                  <div key={field.name} className="space-y-1">
                    <label className="text-sm font-medium text-muted-foreground">
                      {field.label}
                    </label>
                    <p className="text-sm">
                      {formatValue(opportunity[field.name], field)}
                    </p>
                  </div>
                ))}
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}
