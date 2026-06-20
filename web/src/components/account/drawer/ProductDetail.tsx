import { Badge } from "@/components/ui/badge";
import { Package, Server, Calendar, Clock, CheckCircle, AlertTriangle, XCircle } from "lucide-react";
import type { Product } from "@/api/types";

const statusConfig: Record<
  string,
  { label: string; icon: React.ElementType; className: string }
> = {
  active: {
    label: "Active",
    icon: CheckCircle,
    className: "bg-green-100 text-green-800",
  },
  trial: {
    label: "Trial",
    icon: Clock,
    className: "bg-blue-100 text-blue-800",
  },
  expired: {
    label: "Expired",
    icon: AlertTriangle,
    className: "bg-orange-100 text-orange-800",
  },
  cancelled: {
    label: "Cancelled",
    icon: XCircle,
    className: "bg-red-100 text-red-800",
  },
};

interface ProductDetailProps {
  product: Product;
}

export function ProductDetail({ product }: ProductDetailProps) {
  const config = statusConfig[product.status];
  const StatusIcon = config?.icon || Package;

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex items-start gap-4">
        <div className="h-12 w-12 rounded bg-muted flex items-center justify-center">
          <Package className="h-6 w-6 text-muted-foreground" />
        </div>
        <div className="flex-1">
          <h3 className="font-semibold text-lg">{product.name}</h3>
          <Badge className={`mt-1 gap-1 ${config?.className || ""}`}>
            <StatusIcon className="h-3 w-3" />
            {config?.label || product.status}
          </Badge>
        </div>
      </div>

      {/* Details */}
      <div className="space-y-4">
        <h4 className="text-sm font-medium text-muted-foreground">
          Deployment Information
        </h4>

        {product.environment && (
          <div className="flex items-start gap-3">
            <Server className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Environment</p>
              <p className="text-sm">{product.environment}</p>
            </div>
          </div>
        )}

        {product.version && (
          <div className="flex items-start gap-3">
            <Package className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Version</p>
              <code className="text-sm bg-muted px-1.5 py-0.5 rounded">
                v{product.version}
              </code>
            </div>
          </div>
        )}

        {product.deployedAt && (
          <div className="flex items-start gap-3">
            <Calendar className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Deployed</p>
              <p className="text-sm">
                {new Date(product.deployedAt).toLocaleDateString()}
              </p>
            </div>
          </div>
        )}

        {product.expiresAt && (
          <div className="flex items-start gap-3">
            <Clock className="h-4 w-4 text-muted-foreground mt-0.5" />
            <div>
              <p className="text-xs text-muted-foreground">Expires</p>
              <p className="text-sm">
                {new Date(product.expiresAt).toLocaleDateString()}
              </p>
            </div>
          </div>
        )}
      </div>

      {/* Metadata */}
      <div className="pt-4 border-t space-y-2">
        <p className="text-xs text-muted-foreground">
          Created: {new Date(product.createdAt).toLocaleDateString()}
        </p>
        <p className="text-xs text-muted-foreground">
          Updated: {new Date(product.updatedAt).toLocaleDateString()}
        </p>
      </div>
    </div>
  );
}
