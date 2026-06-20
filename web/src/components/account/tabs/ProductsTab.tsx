import { useMemo, useState } from "react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import {
  Package,
  Server,
  Clock,
  CheckCircle,
  AlertTriangle,
  Pencil,
  Check,
  X,
} from "lucide-react";
import { useAccountContext } from "../AccountLayout";
import type { Product, SyncDirection, FieldMapping } from "@/api/types";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";

const PRODUCTION_STATUS_OPTIONS = [
  "Not in Production",
  "In-Production(MVP or single LOB)",
  "Production(Full-Scale)",
] as const;

const OUTBOUND_DIRECTIONS: ReadonlySet<SyncDirection> = new Set([
  "send",
  "bidirectional",
]);

type EditableAssetField =
  | "production_status"
  | "production_mvp_date"
  | "production_full_scale_date";

function buildEditableAssetFieldSet(
  mappings: FieldMapping[] | undefined
): Set<EditableAssetField> {
  if (!mappings) return new Set();

  const editable = new Set<EditableAssetField>();
  const directionByLocal = new Map<string, SyncDirection>();
  for (const m of mappings) {
    directionByLocal.set(m.localFieldName, m.direction);
  }

  const candidates: EditableAssetField[] = [
    "production_status",
    "production_mvp_date",
    "production_full_scale_date",
  ];

  for (const field of candidates) {
    const dir = directionByLocal.get(field);
    // Editable if no mapping (local-only) or direction is outbound
    if (!dir || OUTBOUND_DIRECTIONS.has(dir)) {
      editable.add(field);
    }
  }

  return editable;
}

export function ProductsTab() {
  const { company } = useAccountContext();
  const queryClient = useQueryClient();

  const { data: assetsData } = useQuery({
    queryKey: ["assets", company.id],
    queryFn: () =>
      api.queryEntities<any>("assets", {
        filters: {
          id: "assets-filter",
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
        limit: 100,
      }),
  });

  const { data: assetMappings } = useQuery({
    queryKey: ["field-mappings", "Asset"],
    queryFn: () => api.listFields("Asset"),
  });

  const editableFields = useMemo(
    () => buildEditableAssetFieldSet(assetMappings),
    [assetMappings]
  );

  const assets = useMemo((): Asset[] => {
    if (!assetsData?.data) return [];

    return assetsData.data.map((a: any) => ({
      id: a.id,
      family_name: a.family_name || null,
      production_status: a.production_status || null,
      production_mvp_date: a.production_mvp_date || null,
      production_full_scale_date: a.production_full_scale_date || null,
      non_production_days: a.non_production_days ?? null,
      licenses_entitled: a.licenses_entitled ?? null,
    }));
  }, [assetsData]);

  // For backward compatibility with stats (map to Product-like for counting)
  const products = useMemo(() => {
    return assets.map((a) => {
      const statusRaw = a.production_status?.toLowerCase() || "active";
      let status: Product["status"] = "active";
      if (statusRaw.includes("trial") || statusRaw.includes("eval"))
        status = "trial";
      else if (statusRaw.includes("expired")) status = "expired";
      else if (statusRaw.includes("cancel")) status = "cancelled";

      return {
        id: a.id,
        name: a.family_name || "Unknown Product",
        status,
        companyId: company.id,
        environment: null,
        version: null,
        deployedAt: a.production_mvp_date,
        expiresAt: null,
        createdAt: "",
        updatedAt: "",
      };
    }) as Product[];
  }, [assets, company.id]);

  // Stats
  const activeProducts = products.filter((p) => p.status === "active");
  const trialProducts = products.filter((p) => p.status === "trial");
  const expiredProducts = products.filter((p) => p.status === "expired");

  return (
    <div className="space-y-6">
      {/* Stats cards */}
      <div className="grid gap-4 md:grid-cols-3">
        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <CheckCircle className="h-3.5 w-3.5 text-green-600" />
              Active Products
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{activeProducts.length}</div>
            <p className="text-xs text-muted-foreground">
              {activeProducts.map((p) => p.name).join(", ") || "None"}
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <Clock className="h-3.5 w-3.5 text-blue-600" />
              In Trial
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{trialProducts.length}</div>
            <p className="text-xs text-muted-foreground">
              {trialProducts.length > 0
                ? `${trialProducts.length} product${
                    trialProducts.length > 1 ? "s" : ""
                  } in trial`
                : "No active trials"}
            </p>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="pb-2">
            <CardDescription className="flex items-center gap-1">
              <AlertTriangle className="h-3.5 w-3.5 text-orange-600" />
              Expired
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div className="text-2xl font-bold">{expiredProducts.length}</div>
            <p className="text-xs text-muted-foreground">
              {expiredProducts.length > 0
                ? "May need renewal"
                : "All products current"}
            </p>
          </CardContent>
        </Card>
      </div>

      {/* Assets table */}
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Assets</CardTitle>
          <CardDescription>
            {assets.length} asset{assets.length !== 1 ? "s" : ""} at this
            account
          </CardDescription>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Family Name</TableHead>
                <TableHead>Production Status</TableHead>
                <TableHead>MVP Date</TableHead>
                <TableHead>Full Scale Date</TableHead>
                <TableHead>Non-Production Days</TableHead>
                <TableHead>Licenses Entitled</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {assets.map((asset) => (
                <AssetRow
                  key={asset.id}
                  asset={asset}
                  editableFields={editableFields}
                  onSaved={() =>
                    queryClient.invalidateQueries({
                      queryKey: ["assets", company.id],
                    })
                  }
                />
              ))}
              {assets.length === 0 && (
                <TableRow>
                  <TableCell
                    colSpan={6}
                    className="text-center text-muted-foreground py-8"
                  >
                    No assets found
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      {/* Cloud Providers from company data */}
      {company.cloudProviders && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Infrastructure</CardTitle>
            <CardDescription>Cloud providers and environments</CardDescription>
          </CardHeader>
          <CardContent>
            <div className="flex flex-wrap gap-2">
              {company.cloudProviders.split(",").map((provider, i) => (
                <Badge key={i} variant="outline" className="gap-1">
                  <Server className="h-3 w-3" />
                  {provider.trim()}
                </Badge>
              ))}
            </div>
          </CardContent>
        </Card>
      )}
    </div>
  );
}

// Asset type for this table
interface Asset {
  id: string;
  family_name: string | null;
  production_status: string | null;
  production_mvp_date: string | null;
  production_full_scale_date: string | null;
  non_production_days: number | null;
  licenses_entitled: number | null;
}

function formatDate(dateStr: string | null) {
  if (!dateStr) return "-";
  return new Date(dateStr).toLocaleDateString();
}

/** Convert "2025-03-15T00:00:00Z" or "2025-03-15" to "2025-03-15" for date input */
function toDateInputValue(dateStr: string | null): string {
  if (!dateStr) return "";
  return dateStr.slice(0, 10);
}

interface AssetRowProps {
  asset: Asset;
  editableFields: Set<EditableAssetField>;
  onSaved: () => void;
}

function AssetRow({ asset, editableFields, onSaved }: AssetRowProps) {
  const [editingField, setEditingField] = useState<EditableAssetField | null>(
    null
  );
  const [editValue, setEditValue] = useState("");

  const mutation = useMutation({
    mutationFn: (data: Record<string, string>) =>
      api.updateAsset(asset.id, data),
    onSuccess: () => {
      setEditingField(null);
      onSaved();
    },
  });

  const startEdit = (field: EditableAssetField, currentValue: string) => {
    setEditingField(field);
    setEditValue(currentValue);
  };

  const cancelEdit = () => {
    setEditingField(null);
    setEditValue("");
  };

  const saveEdit = () => {
    if (!editingField) return;
    const fieldKeyMap: Record<EditableAssetField, string> = {
      production_status: "productionStatus",
      production_mvp_date: "productionMvpDate",
      production_full_scale_date: "productionFullScaleDate",
    };
    mutation.mutate({ [fieldKeyMap[editingField]]: editValue });
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Enter") saveEdit();
    if (e.key === "Escape") cancelEdit();
  };

  const isEditable = (field: EditableAssetField) => editableFields.has(field);

  const renderSelectCell = (
    field: EditableAssetField,
    displayValue: React.ReactNode,
    options: readonly string[],
    currentRaw: string
  ) => {
    if (editingField === field) {
      return (
        <div className="flex items-center gap-1">
          <Select
            value={editValue}
            onValueChange={(v) => {
              setEditValue(v);
              // Auto-save on selection
              const fieldKeyMap: Record<EditableAssetField, string> = {
                production_status: "productionStatus",
                production_mvp_date: "productionMvpDate",
                production_full_scale_date: "productionFullScaleDate",
              };
              mutation.mutate({ [fieldKeyMap[field]]: v });
            }}
          >
            <SelectTrigger className="h-7 text-sm w-auto min-w-[200px]">
              <SelectValue placeholder="Select status..." />
            </SelectTrigger>
            <SelectContent>
              {options.map((opt) => (
                <SelectItem key={opt} value={opt}>
                  {opt}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <button
            onClick={cancelEdit}
            className="p-0.5 rounded hover:bg-muted text-muted-foreground"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      );
    }

    if (isEditable(field)) {
      return (
        <button
          onClick={() => startEdit(field, currentRaw)}
          className="group/edit flex items-center gap-1.5 text-left hover:text-primary transition-colors"
        >
          {displayValue}
          <Pencil className="h-3 w-3 opacity-0 group-hover/edit:opacity-60 transition-opacity" />
        </button>
      );
    }

    return displayValue;
  };

  const renderEditableCell = (
    field: EditableAssetField,
    displayValue: React.ReactNode,
    inputType: "text" | "date",
    currentRaw: string
  ) => {
    if (editingField === field) {
      return (
        <div className="flex items-center gap-1">
          <Input
            type={inputType}
            value={editValue}
            onChange={(e) => setEditValue(e.target.value)}
            onKeyDown={handleKeyDown}
            className="h-7 text-sm w-auto min-w-[120px]"
            autoFocus
          />
          <button
            onClick={saveEdit}
            disabled={mutation.isPending}
            className="p-0.5 rounded hover:bg-muted text-green-600"
          >
            <Check className="h-3.5 w-3.5" />
          </button>
          <button
            onClick={cancelEdit}
            className="p-0.5 rounded hover:bg-muted text-muted-foreground"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      );
    }

    if (isEditable(field)) {
      return (
        <button
          onClick={() => startEdit(field, currentRaw)}
          className="group/edit flex items-center gap-1.5 text-left hover:text-primary transition-colors"
        >
          {displayValue}
          <Pencil className="h-3 w-3 opacity-0 group-hover/edit:opacity-60 transition-opacity" />
        </button>
      );
    }

    return displayValue;
  };

  return (
    <TableRow className="hover:bg-muted/50">
      <TableCell>
        <div className="flex items-center gap-3">
          <div className="h-8 w-8 rounded bg-muted flex items-center justify-center">
            <Package className="h-4 w-4 text-muted-foreground" />
          </div>
          <span className="font-medium">{asset.family_name || "-"}</span>
        </div>
      </TableCell>
      <TableCell>
        {renderSelectCell(
          "production_status",
          asset.production_status ? (
            <Badge variant="outline">{asset.production_status}</Badge>
          ) : (
            <span className="text-muted-foreground">-</span>
          ),
          PRODUCTION_STATUS_OPTIONS,
          asset.production_status || ""
        )}
      </TableCell>
      <TableCell className="text-muted-foreground">
        {renderEditableCell(
          "production_mvp_date",
          <span>{formatDate(asset.production_mvp_date)}</span>,
          "date",
          toDateInputValue(asset.production_mvp_date)
        )}
      </TableCell>
      <TableCell className="text-muted-foreground">
        {renderEditableCell(
          "production_full_scale_date",
          <span>{formatDate(asset.production_full_scale_date)}</span>,
          "date",
          toDateInputValue(asset.production_full_scale_date)
        )}
      </TableCell>
      <TableCell className="text-muted-foreground">
        {asset.non_production_days !== null ? asset.non_production_days : "-"}
      </TableCell>
      <TableCell className="text-muted-foreground">
        {asset.licenses_entitled !== null ? asset.licenses_entitled : "-"}
      </TableCell>
    </TableRow>
  );
}
