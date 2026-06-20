import { useState } from "react";
import { useAuth } from "@/context/AuthContext";
import type { Company, UpdateCompanyRequest } from "@/api/types";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { ExternalLink, Search } from "lucide-react";
import { useAccountContext } from "../AccountLayout";

// CSM Health Score labels and colors
const CSM_HEALTH_OPTIONS: { value: number; label: string; color: string }[] = [
  { value: 1, label: "1 - Very Bad", color: "text-red-700" },
  { value: 2, label: "2 - Bad", color: "text-orange-700" },
  { value: 3, label: "3 - Neutral", color: "text-yellow-700" },
  { value: 4, label: "4 - Good", color: "text-green-600" },
  { value: 5, label: "5 - Very Good", color: "text-emerald-700" },
];

function getHealthScoreLabel(score: number | null): string {
  if (!score) return "-";
  const option = CSM_HEALTH_OPTIONS.find((o) => o.value === score);
  return option ? option.label : "-";
}

function getHealthScoreColor(score: number | null): string {
  if (!score) return "";
  const option = CSM_HEALTH_OPTIONS.find((o) => o.value === score);
  return option ? option.color : "";
}

interface FieldConfig {
  key: keyof Company;
  label: string;
  editable: boolean;
  type?: "text" | "textarea" | "boolean" | "url" | "healthScore";
  section: string;
}

const fieldConfigs: FieldConfig[] = [
  // Core (4 fields)
  { key: "name", label: "Company Name", editable: false, section: "Core" },
  { key: "website", label: "Website", editable: false, type: "url", section: "Core" },
  { key: "description", label: "Description", editable: false, type: "textarea", section: "Core" },
  { key: "sourceId", label: "Salesforce ID", editable: false, section: "Core" },

  // Ownership (5 fields)
  { key: "csmOwner", label: "CSM Owner", editable: false, section: "Ownership" },
  { key: "cseOwner", label: "CSE Owner", editable: true, section: "Ownership" },
  { key: "csaOwner", label: "CSA Owner", editable: false, section: "Ownership" },
  { key: "ownerEmail", label: "Owner Email", editable: false, section: "Ownership" },
  { key: "ownerName", label: "Owner Name", editable: false, section: "Ownership" },

  // Customer Success (9 fields)
  { key: "csmHealthScore", label: "CSM Health Score", editable: true, type: "healthScore", section: "Customer Success" },
  { key: "csComments", label: "CS Comments", editable: true, type: "textarea", section: "Customer Success" },
  { key: "syncCadence", label: "Sync Cadence", editable: true, section: "Customer Success" },
  { key: "csTop30", label: "CS Top 30", editable: true, type: "boolean", section: "Customer Success" },
  { key: "successPlanUrl", label: "Success Plan URL", editable: true, type: "url", section: "Customer Success" },
  { key: "enhancedSupportPresent", label: "Enhanced Support", editable: false, type: "boolean", section: "Customer Success" },
  { key: "csmRenewalNotes", label: "Latest Renewal Update", editable: false, type: "textarea", section: "Customer Success" },
  { key: "implementationOwnerRole", label: "Implementation Owner Role", editable: false, section: "Customer Success" },

  // Status (3 fields)
  { key: "productionStatus", label: "Production Status", editable: true, section: "Status" },
  { key: "productionStatusNotes", label: "Production Status Notes", editable: true, type: "textarea", section: "Status" },
  { key: "lifecyclePhase", label: "Lifecycle Phase", editable: true, section: "Status" },

  // Technical (7 fields)
  { key: "architectureNotesProfileLink", label: "Architecture Notes", editable: false, type: "url", section: "Technical" },
  { key: "cloudProviders", label: "Cloud Providers", editable: true, section: "Technical" },
  { key: "productsInProduction", label: "Products in Production", editable: false, section: "Technical" },
  { key: "featuresUtilized", label: "Features Utilized", editable: true, section: "Technical" },
  { key: "businessUseCases", label: "Business Use Cases", editable: true, type: "textarea", section: "Technical" },
  { key: "observabilitySolutions", label: "Observability Solutions", editable: true, section: "Technical" },
  { key: "clusterPoolSizeCores", label: "Cluster Pool Size (Cores)", editable: false, section: "Technical" },

  // ICP & Scoring (7 fields)
  { key: "icpFireLabel", label: "ICP Fire Label", editable: false, section: "ICP & Scoring" },
  { key: "icpIntentLabel", label: "ICP Intent Label", editable: false, section: "ICP & Scoring" },
  { key: "icpEngagementLabel", label: "ICP Engagement Label", editable: false, section: "ICP & Scoring" },
  { key: "propensityType", label: "Propensity Type", editable: false, section: "ICP & Scoring" },
  { key: "churn", label: "Churn Flag", editable: false, type: "boolean", section: "ICP & Scoring" },
  { key: "accountRating", label: "Account Rating", editable: false, section: "ICP & Scoring" },

  // Communication (2 fields)
  { key: "corpSlackChannels", label: "Corporate Slack Channels", editable: false, type: "textarea", section: "Communication" },
  { key: "publicSlackChannels", label: "Public Slack Channels", editable: false, type: "textarea", section: "Communication" },

  // Reference & Legal (6 fields)
  { key: "referenceAssetsStatus", label: "Reference Assets Status", editable: false, section: "Reference & Legal" },
  { key: "assetNotes", label: "Asset Notes", editable: false, type: "textarea", section: "Reference & Legal" },
  { key: "logoUsage", label: "Logo Usage", editable: false, section: "Reference & Legal" },
  { key: "legalNotes", label: "Legal Notes", editable: false, type: "textarea", section: "Reference & Legal" },

  // Territory (5 fields)
  { key: "territoryName", label: "Territory Name", editable: false, section: "Territory" },
  { key: "territoryRegion", label: "Territory Region", editable: false, section: "Territory" },
  { key: "region", label: "Region", editable: false, section: "Territory" },
  { key: "billingState", label: "Billing State", editable: false, section: "Territory" },
  { key: "geoAreaPuddle", label: "Geo Area / Puddle", editable: false, section: "Territory" },

  // AI Exclusion (2 fields - admin only)
  { key: "aiExcluded", label: "AI Exclusion List", editable: true, type: "boolean", section: "AI Exclusion" },
  { key: "aiExclusionRestrictions", label: "AI Restriction Details", editable: true, type: "textarea", section: "AI Exclusion" },
];

const sectionDescriptions: Record<string, string> = {
  Core: "Basic account information",
  Ownership: "Account ownership and assignments",
  "Customer Success": "Customer success management fields",
  Status: "Production and lifecycle status",
  Technical: "Technical details and architecture",
  "ICP & Scoring": "Ideal Customer Profile and propensity scoring",
  Communication: "Slack channels and communication",
  "Reference & Legal": "Reference assets and legal information",
  Territory: "Territory and region information",
  "AI Exclusion": "AI processing restrictions (admin only)",
};

const sectionOrder = [
  "Core",
  "Ownership",
  "Customer Success",
  "Status",
  "Technical",
  "ICP & Scoring",
  "Communication",
  "Reference & Legal",
  "Territory",
  "AI Exclusion",
];

export function DetailsTab() {
  const { company, isEditing, editValues, setEditValues } = useAccountContext();
  const { isAdmin } = useAuth();
  const [searchQuery, setSearchQuery] = useState("");
  const [activeSection, setActiveSection] = useState<string | null>(null);

  const getValue = (field: FieldConfig): string | boolean | number | null => {
    if (isEditing && field.editable && field.key in editValues) {
      return editValues[field.key as keyof UpdateCompanyRequest] ?? null;
    }
    return company[field.key] as string | boolean | number | null;
  };

  const setValue = (field: FieldConfig, value: string | boolean | number) => {
    setEditValues((prev) => ({
      ...prev,
      [field.key]: value,
    }));
  };

  // Filter fields by search query and admin access
  const availableFields = isAdmin
    ? fieldConfigs
    : fieldConfigs.filter(f => f.section !== "AI Exclusion");

  const filteredFields = searchQuery
    ? availableFields.filter(
        (f) =>
          f.label.toLowerCase().includes(searchQuery.toLowerCase()) ||
          f.key.toLowerCase().includes(searchQuery.toLowerCase())
      )
    : availableFields;

  // Group fields by section
  const sections = filteredFields.reduce(
    (acc, field) => {
      if (!acc[field.section]) acc[field.section] = [];
      acc[field.section].push(field);
      return acc;
    },
    {} as Record<string, FieldConfig[]>
  );

  const scrollToSection = (section: string) => {
    const element = document.getElementById(`section-${section}`);
    if (element) {
      element.scrollIntoView({ behavior: "smooth", block: "start" });
      setActiveSection(section);
    }
  };

  return (
    <div className="flex gap-6">
      {/* Left section navigation */}
      <div className="w-48 shrink-0">
        <div className="sticky top-4 space-y-1">
          <p className="text-xs font-medium text-muted-foreground mb-2 uppercase tracking-wider">
            Sections
          </p>
          {sectionOrder
            .filter((s) => sections[s] && (isAdmin || s !== "AI Exclusion"))
            .map((section) => (
              <button
                key={section}
                onClick={() => scrollToSection(section)}
                className={`w-full text-left px-3 py-1.5 text-sm rounded-md transition-colors ${
                  activeSection === section
                    ? "bg-primary text-primary-foreground"
                    : "hover:bg-muted"
                }`}
              >
                {section}
              </button>
            ))}
        </div>
      </div>

      {/* Main content */}
      <div className="flex-1 space-y-6">
        {/* Search */}
        <div className="relative">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
          <Input
            placeholder="Search fields..."
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            className="pl-10"
          />
        </div>

        {/* Field Sections */}
        {sectionOrder
          .filter((section) => sections[section] && (isAdmin || section !== "AI Exclusion"))
          .map((section) => (
            <Card key={section} id={`section-${section}`}>
              <CardHeader>
                <CardTitle>{section}</CardTitle>
                <CardDescription>
                  {sectionDescriptions[section]}
                </CardDescription>
              </CardHeader>
              <CardContent>
                <div className="grid gap-4 md:grid-cols-2">
                  {sections[section].map((field) => {
                    const value = getValue(field);

                    return (
                      <div key={field.key} className="space-y-1">
                        <label className="text-sm font-medium text-muted-foreground">
                          {field.label}
                          {field.editable && isEditing && (field.section !== "AI Exclusion" || isAdmin) && (
                            <span className="text-primary ml-1">(editable)</span>
                          )}
                        </label>

                        {field.type === "healthScore" ? (
                          isEditing && field.editable && (field.section !== "AI Exclusion" || isAdmin) ? (
                            <Select
                              value={value ? String(value) : ""}
                              onValueChange={(v) => setValue(field, parseInt(v, 10))}
                            >
                              <SelectTrigger className="w-full">
                                <SelectValue placeholder="Select health score..." />
                              </SelectTrigger>
                              <SelectContent>
                                {CSM_HEALTH_OPTIONS.map((option) => (
                                  <SelectItem
                                    key={option.value}
                                    value={String(option.value)}
                                    className={option.color}
                                  >
                                    {option.label}
                                  </SelectItem>
                                ))}
                              </SelectContent>
                            </Select>
                          ) : (
                            <p className={`text-sm ${getHealthScoreColor(value as number | null)}`}>
                              {getHealthScoreLabel(value as number | null)}
                            </p>
                          )
                        ) : field.type === "boolean" ? (
                          isEditing && field.editable && (field.section !== "AI Exclusion" || isAdmin) ? (
                            <div className="flex items-center gap-2">
                              <input
                                type="checkbox"
                                checked={(value as boolean) ?? false}
                                onChange={(e) =>
                                  setValue(field, e.target.checked)
                                }
                                className="h-4 w-4"
                              />
                              <span className="text-sm">
                                {value ? "Yes" : "No"}
                              </span>
                            </div>
                          ) : (
                            <p className="text-sm">
                              {value === true
                                ? "Yes"
                                : value === false
                                  ? "No"
                                  : "-"}
                            </p>
                          )
                        ) : field.type === "textarea" ? (
                          isEditing && field.editable && (field.section !== "AI Exclusion" || isAdmin) ? (
                            <textarea
                              value={(value as string) ?? ""}
                              onChange={(e) => setValue(field, e.target.value)}
                              className="w-full min-h-[80px] px-3 py-2 border rounded-md text-sm"
                              placeholder={`Enter ${field.label.toLowerCase()}...`}
                            />
                          ) : (
                            <p className="text-sm whitespace-pre-wrap">
                              {(value as string) || "-"}
                            </p>
                          )
                        ) : field.type === "url" ? (
                          isEditing && field.editable && (field.section !== "AI Exclusion" || isAdmin) ? (
                            <Input
                              value={(value as string) ?? ""}
                              onChange={(e) => setValue(field, e.target.value)}
                              placeholder={`Enter ${field.label.toLowerCase()} URL...`}
                            />
                          ) : value ? (
                            <a
                              href={value as string}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="text-sm text-primary hover:underline flex items-center gap-1 max-w-full"
                              title={value as string}
                            >
                              <span className="truncate">{value as string}</span>
                              <ExternalLink className="h-3 w-3 shrink-0" />
                            </a>
                          ) : (
                            <p className="text-sm">-</p>
                          )
                        ) : isEditing && field.editable && (field.section !== "AI Exclusion" || isAdmin) ? (
                          <Input
                            value={(value as string) ?? ""}
                            onChange={(e) => setValue(field, e.target.value)}
                            placeholder={`Enter ${field.label.toLowerCase()}...`}
                          />
                        ) : (
                          <p className="text-sm">{(value as string) || "-"}</p>
                        )}
                      </div>
                    );
                  })}
                </div>
              </CardContent>
            </Card>
          ))}

        {/* Metadata */}
        <Card>
          <CardHeader>
            <CardTitle>Metadata</CardTitle>
            <CardDescription>Sync and audit information</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="grid gap-4 md:grid-cols-2">
              <div className="space-y-1">
                <label className="text-sm font-medium text-muted-foreground">
                  Last Salesforce Sync
                </label>
                <p className="text-sm">
                  {company.sfLastModified
                    ? new Date(company.sfLastModified).toLocaleString()
                    : "-"}
                </p>
              </div>
              <div className="space-y-1">
                <label className="text-sm font-medium text-muted-foreground">
                  Last Local Modification
                </label>
                <p className="text-sm">
                  {company.localLastModified
                    ? new Date(company.localLastModified).toLocaleString()
                    : "No local changes"}
                </p>
              </div>
              <div className="space-y-1">
                <label className="text-sm font-medium text-muted-foreground">
                  Created
                </label>
                <p className="text-sm">
                  {new Date(company.createdAt).toLocaleString()}
                </p>
              </div>
              <div className="space-y-1">
                <label className="text-sm font-medium text-muted-foreground">
                  Updated
                </label>
                <p className="text-sm">
                  {new Date(company.updatedAt).toLocaleString()}
                </p>
              </div>
            </div>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
