import { Link, useParams, useNavigate, useSearchParams } from "react-router-dom";
import { cn } from "@/lib/utils";
import {
  LayoutDashboard,
  Building2,
  FileText,
  Layers,
  Target,
  ClipboardList,
  Sparkles,
  Users,
  BookOpen,
  BarChart3,
  TrendingUp,
  ChevronLeft,
  ChevronRight,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/api/client";
import { useAuth } from "@/context/AuthContext";
export type Account360View =
  | "overview"
  | "company"
  | "techstack"
  | "ppov"
  | "account-plan"
  | "plan"
  | "contacts"
  | "sources"
  | "hivemind"
  | "opportunity-sentiment";

const VIEW_CONFIG: { id: Account360View; label: string; icon: React.ElementType; requiresCompany?: boolean }[] = [
  { id: "overview", label: "Account Dashboard", icon: LayoutDashboard },
  { id: "company", label: "Company Overview", icon: FileText, requiresCompany: true },
  { id: "techstack", label: "Tech Stack", icon: Layers, requiresCompany: true },
  { id: "ppov", label: "Solo PPoV", icon: Target, requiresCompany: true },
  { id: "account-plan", label: "Account Plan", icon: ClipboardList, requiresCompany: true },
  { id: "plan", label: "Plan on a Page", icon: Sparkles },
  { id: "contacts", label: "Contacts & Influence Map", icon: Users, requiresCompany: true },
  { id: "sources", label: "Sources", icon: BookOpen },
  { id: "hivemind", label: "Hivemind Signals", icon: BarChart3 },
  { id: "opportunity-sentiment", label: "Opportunity & Sentiment", icon: TrendingUp, requiresCompany: true },
];

type Account360SidebarProps = {
  currentView: Account360View;
  onViewChange: (view: Account360View) => void;
  accountName: string | undefined;
  hasCompany: boolean;
  collapsed: boolean;
  onCollapsedChange: (v: boolean) => void;
};

export function Account360Sidebar({
  currentView,
  onViewChange,
  accountName,
  hasCompany,
  collapsed,
  onCollapsedChange,
}: Account360SidebarProps) {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const { user } = useAuth();
  const asUser = searchParams.get("as_user")?.trim() || searchParams.get("account_for")?.trim() || undefined;

  const { data: accountsData } = useQuery({
    queryKey: ["account360-accounts-picker", 1, 100, asUser ?? user?.email ?? ""],
    queryFn: () =>
      api.getAccount360Accounts(1, 100, {
        ownerEmail: asUser ?? user?.email ?? undefined,
        unscoped: !asUser && !user?.email,
      }),
    enabled: !!id,
  });

  const accounts = (accountsData?.records ?? []) as Array<{ id?: string; account_id?: string; name?: string }>;
  const currentId = id ?? "";

  return (
    <aside
      className={cn(
        "flex flex-col border-r border-border bg-card/50 shrink-0 transition-[width] duration-250 ease-out overflow-hidden",
        collapsed ? "w-14" : "w-52"
      )}
    >
      {/* Territory link */}
      <div className="p-2 border-b border-border/50">
        <Link
          to="/account360"
          className={cn(
            "flex items-center gap-2 rounded-lg px-2 py-2 text-sm font-medium text-muted-foreground hover:bg-accent hover:text-accent-foreground transition-colors",
            collapsed && "justify-center"
          )}
        >
          <LayoutDashboard className="h-5 w-5 shrink-0" />
          {!collapsed && <span>Territory</span>}
        </Link>
      </div>

      {/* Account picker */}
      {!collapsed && (
        <div className="p-2 border-b border-border/50">
          <div className="text-xs font-medium text-muted-foreground uppercase tracking-wider px-2 mb-1.5">
            Account
          </div>
          <Select
            value={currentId}
            onValueChange={(val) => val && navigate(`/account360/accounts/${val}`)}
          >
            <SelectTrigger className="h-9 text-sm font-medium">
              <Building2 className="h-4 w-4 shrink-0 text-muted-foreground" />
              <SelectValue placeholder="Select account">
                {accountName ?? "Select account"}
              </SelectValue>
            </SelectTrigger>
            <SelectContent>
              {accounts.map((acc) => {
                const accId = acc.id ?? acc.account_id ?? "";
                return (
                  <SelectItem key={accId} value={accId}>
                    <span className="truncate block max-w-[180px]">{acc.name ?? accId}</span>
                  </SelectItem>
                );
              })}
            </SelectContent>
          </Select>
        </div>
      )}

      {/* Nav items — Meridian views */}
      <nav className="flex-1 overflow-y-auto py-2 space-y-0.5 min-h-0">
        {VIEW_CONFIG.map(({ id: viewId, label, icon: Icon, requiresCompany }) => {
          const disabled = requiresCompany && !hasCompany;
          const isActive = currentView === viewId;
          return (
            <button
              key={viewId}
              type="button"
              onClick={() => !disabled && onViewChange(viewId)}
              disabled={disabled}
              className={cn(
                "w-full flex items-center gap-2 rounded-lg px-2 py-2 text-sm font-medium transition-colors",
                collapsed ? "justify-center" : "",
                isActive
                  ? "bg-primary/15 text-primary ring-1 ring-primary/30"
                  : disabled
                    ? "text-muted-foreground/60 cursor-not-allowed"
                    : "text-muted-foreground hover:bg-accent hover:text-accent-foreground"
              )}
            >
              <Icon className="h-4 w-4 shrink-0" />
              {!collapsed && <span className="truncate">{label}</span>}
            </button>
          );
        })}
      </nav>

      {/* Collapse toggle */}
      <div className="p-2 border-t border-border/50">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => onCollapsedChange(!collapsed)}
          className={cn("w-full text-muted-foreground hover:text-foreground", collapsed ? "justify-center" : "justify-start")}
        >
          {collapsed ? <ChevronRight className="h-4 w-4" /> : <><ChevronLeft className="h-4 w-4 mr-1" /> Collapse</>}
        </Button>
      </div>
    </aside>
  );
}
