import { useState, useEffect } from "react";
import { Link, Outlet, useLocation } from "react-router-dom";
import { cn } from "@/lib/utils";
import { getMainContentContainerClass } from "@/components/layout-content-width";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import {
  Database,
  Settings,
  Building2,
  Table2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Users,
  DollarSign,
  Package,
  CheckSquare,
  ClipboardList,
  Search,
  Home,
  RefreshCw,
  Shield,
  Menu,
  BarChart3,
  MessageSquare,
  BookOpen,
  Lightbulb,
  CalendarClock,
  Zap,
  Webhook,
  Key,
  Mail,
  LayoutDashboard,
} from "lucide-react";
import { GlobalSearch } from "@/components/GlobalSearch";
import { ThemeToggle } from "@/components/ThemeToggle";
import { useAuth } from "@/context/AuthContext";

const COLLAPSED_KEY = "nav-collapsed";

interface NavItem {
  name: string;
  href: string;
  icon: React.ElementType;
  children?: NavItem[];
}

const docsNavItem: NavItem = { name: "Docs", href: "/docs/getting-started", icon: BookOpen };

const navigation: NavItem[] = [
  { name: "Home", href: "/", icon: Home },
  { name: "Insights", href: "/insights", icon: Lightbulb },
  { name: "Tasks", href: "/tasks", icon: CheckSquare },
  { name: "Renewals", href: "/renewals", icon: CalendarClock },
  { name: "Triggers", href: "/triggers", icon: Zap },
  { name: "Account360", href: "/account360", icon: LayoutDashboard },
  {
    name: "Data Explorer",
    href: "/data",
    icon: Table2,
    children: [
      { name: "Companies", href: "/data/companies", icon: Building2 },
      { name: "Contacts", href: "/data/end_users", icon: Users },
      { name: "Opportunities", href: "/data/opportunities", icon: DollarSign },
      { name: "Assets", href: "/data/assets", icon: Package },
      { name: "Tasks", href: "/data/tasks", icon: CheckSquare },
    ],
  },
  { name: "Sentiment Reporting", href: "/sentiment", icon: BarChart3 },
  {
    name: "Admin",
    href: "/admin",
    icon: Shield,
    children: [
      { name: "Users", href: "/admin/users", icon: Users },
      { name: "API Keys", href: "/admin/api-keys", icon: Key },
      { name: "Sync Status", href: "/admin/sync-status", icon: RefreshCw },
      { name: "Field Mappings", href: "/admin/field-mappings", icon: Database },
      { name: "Slack Webhooks", href: "/admin/slack-webhooks", icon: Webhook },
      { name: "Audit Logs", href: "/audit-logs", icon: ClipboardList },
      { name: "Activity Types", href: "/admin/activity-types", icon: MessageSquare },
      { name: "Email", href: "/admin/email", icon: Mail },
    ],
  },
  { name: "Settings", href: "/settings", icon: Settings },
];

const mobileNavigation: NavItem[] = navigation;

export function Layout() {
  const location = useLocation();
  const contentContainerClass = getMainContentContainerClass(location.pathname);
  const { isAdmin } = useAuth();
  const [expandedItems, setExpandedItems] = useState<string[]>([
    "Data Explorer",
  ]);

  // Filter navigation to hide admin section for non-admin users
  const filteredNavigation = navigation.filter(
    (item) => item.name !== "Admin" || isAdmin
  );
  const filteredMobileNavigation = mobileNavigation.filter(
    (item) => item.name !== "Admin" || isAdmin
  );
  const [isCollapsed, setIsCollapsed] = useState(() => {
    const stored = localStorage.getItem(COLLAPSED_KEY);
    return stored === "true";
  });
  const [searchOpen, setSearchOpen] = useState(false);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);

  useEffect(() => {
    localStorage.setItem(COLLAPSED_KEY, String(isCollapsed));
  }, [isCollapsed]);

  // Close mobile nav when route changes
  useEffect(() => {
    setMobileNavOpen(false);
  }, [location.pathname]);

  // Global keyboard shortcut for search (Cmd+K / Ctrl+K)
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === "k") {
        e.preventDefault();
        setSearchOpen(true);
      }
    };
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, []);

  const toggleExpanded = (name: string) => {
    setExpandedItems((prev) =>
      prev.includes(name) ? prev.filter((n) => n !== name) : [...prev, name]
    );
  };

  // Mobile navigation item renderer (always expanded style)
  const renderMobileNavItem = (item: NavItem, depth = 0) => {
    const isActive =
      location.pathname === item.href ||
      (item.href !== "/" && location.pathname.startsWith(item.href));
    const hasChildren = item.children && item.children.length > 0;
    const isExpanded = expandedItems.includes(item.name);

    if (hasChildren) {
      return (
        <div key={item.name}>
          <button
            onClick={() => toggleExpanded(item.name)}
            className={cn(
              "w-full group flex items-center px-3 py-3 text-base font-medium rounded-lg transition-all duration-200",
              isActive
                ? "text-foreground"
                : "text-muted-foreground hover:bg-secondary hover:text-foreground"
            )}
          >
            <item.icon className="mr-3 h-5 w-5" />
            {item.name}
            <ChevronDown
              className={cn(
                "ml-auto h-4 w-4 transition-transform duration-200",
                isExpanded ? "rotate-180" : ""
              )}
            />
          </button>
          <div className={cn(
            "ml-4 mt-1 space-y-1 overflow-hidden transition-all duration-200",
            isExpanded ? "max-h-96 opacity-100" : "max-h-0 opacity-0"
          )}>
            {item.children!.map((child) => renderMobileNavItem(child, depth + 1))}
          </div>
        </div>
      );
    }

    return (
      <Link
        key={item.name}
        to={item.href}
        className={cn(
          "group flex items-center px-3 py-3 text-base font-medium rounded-lg transition-all duration-200",
          isActive
            ? "bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/30"
            : "text-muted-foreground hover:bg-secondary hover:text-foreground"
        )}
      >
        <item.icon className="mr-3 h-5 w-5" />
        {item.name}
      </Link>
    );
  };

  const renderNavItem = (item: NavItem, depth = 0) => {
    const isActive =
      location.pathname === item.href ||
      (item.href !== "/" && location.pathname.startsWith(item.href));
    const hasChildren = item.children && item.children.length > 0;
    const isExpanded = expandedItems.includes(item.name);

    if (isCollapsed) {
      // Collapsed mode: show only icons with tooltips
      if (hasChildren) {
        return (
          <div key={item.name}>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <button
                  className={cn(
                    "flex items-center justify-center p-2 rounded-lg w-full transition-all duration-200",
                    isActive
                      ? "bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/30"
                      : "text-muted-foreground hover:bg-secondary hover:text-foreground"
                  )}
                >
                  <item.icon className="h-5 w-5" />
                </button>
              </DropdownMenuTrigger>
              <DropdownMenuContent side="right" align="start" sideOffset={8} className="glass-card border-border/50">
                <DropdownMenuLabel className="text-xs uppercase tracking-wider text-muted-foreground">{item.name}</DropdownMenuLabel>
                <DropdownMenuSeparator className="bg-border/50" />
                {item.children!.map((child) => (
                  <DropdownMenuItem key={child.name} asChild>
                    <Link to={child.href} className="w-full cursor-pointer">
                      <child.icon className="mr-2 h-4 w-4" />
                      {child.name}
                    </Link>
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        );
      }

      return (
        <Tooltip key={item.name}>
          <TooltipTrigger asChild>
            <Link
              to={item.href}
              className={cn(
                "flex items-center justify-center p-2 rounded-lg transition-all duration-200",
                isActive
                  ? "bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/30"
                  : "text-muted-foreground hover:bg-secondary hover:text-foreground"
              )}
            >
              <item.icon className="h-5 w-5" />
            </Link>
          </TooltipTrigger>
          <TooltipContent side="right" className="glass-card border-border/50">
            <p>{item.name}</p>
          </TooltipContent>
        </Tooltip>
      );
    }

    // Expanded mode: show full items
    if (hasChildren) {
      return (
        <div key={item.name}>
          <button
            onClick={() => toggleExpanded(item.name)}
            className={cn(
              "w-full group flex items-center px-3 py-2.5 text-sm font-medium rounded-lg transition-all duration-200",
              isActive
                ? "text-foreground"
                : "text-muted-foreground hover:bg-secondary hover:text-foreground"
            )}
          >
            <item.icon className="mr-3 h-5 w-5" />
            {item.name}
            <ChevronDown
              className={cn(
                "ml-auto h-4 w-4 transition-transform duration-200",
                isExpanded ? "rotate-180" : ""
              )}
            />
          </button>
          <div className={cn(
            "ml-4 mt-1 space-y-1 overflow-hidden transition-all duration-200",
            isExpanded ? "max-h-96 opacity-100" : "max-h-0 opacity-0"
          )}>
            {item.children!.map((child) => renderNavItem(child, depth + 1))}
          </div>
        </div>
      );
    }

    return (
      <Link
        key={item.name}
        to={item.href}
        className={cn(
          "group flex items-center px-3 py-2.5 text-sm font-medium rounded-lg transition-all duration-200",
          isActive
            ? "bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/30"
            : "text-muted-foreground hover:bg-secondary hover:text-foreground"
        )}
      >
        <item.icon className="mr-3 h-5 w-5" />
        {item.name}
      </Link>
    );
  };

  const docsActive =
    location.pathname === docsNavItem.href ||
    location.pathname.startsWith("/docs/");
  const isAccount360Route = location.pathname === "/account360" || location.pathname.startsWith("/account360/");

  return (
    <TooltipProvider delayDuration={0}>
      <div className="h-screen bg-background overflow-hidden flex flex-col">
        {/* Mobile Header - visible only below md breakpoint */}
        <header className="md:hidden flex items-center justify-between px-4 py-3 border-b border-border/50 bg-card/80 backdrop-blur-sm shrink-0">
          <div className="flex items-center gap-3">
            <Button
              variant="ghost"
              size="icon"
              onClick={() => setMobileNavOpen(true)}
              className="h-9 w-9 text-muted-foreground hover:text-foreground"
            >
              <Menu className="h-5 w-5" />
              <span className="sr-only">Open navigation</span>
            </Button>
            <Link to="/" className="flex items-center gap-2">
              <div className="h-8 w-8 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center ring-1 ring-violet-400/30 shadow-lg shadow-violet-500/20">
                <span className="text-background font-bold text-xs font-display">
                  C3
                </span>
              </div>
              <h1 className="text-base font-display font-semibold tracking-tight">Customer360</h1>
            </Link>
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="ghost"
              size="icon"
              onClick={() => setSearchOpen(true)}
              className="h-9 w-9 text-muted-foreground hover:text-foreground"
            >
              <Search className="h-5 w-5" />
              <span className="sr-only">Search</span>
            </Button>
            <ThemeToggle collapsed={true} />
          </div>
        </header>

        {/* Mobile Navigation Sheet */}
        <Sheet open={mobileNavOpen} onOpenChange={setMobileNavOpen}>
          <SheetContent side="left" className="w-72 p-0 bg-card border-border/50">
            <SheetHeader className="px-4 pt-5 pb-3 border-b border-border/50">
              <SheetTitle asChild>
                <Link to="/" className="flex items-center gap-3" onClick={() => setMobileNavOpen(false)}>
                  <div className="h-9 w-9 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center ring-1 ring-violet-400/30 shadow-lg shadow-violet-500/20">
                    <span className="text-background font-bold text-sm font-display">
                      C3
                    </span>
                  </div>
                  <span className="text-lg font-display font-semibold tracking-tight">Customer360</span>
                </Link>
              </SheetTitle>
            </SheetHeader>

            {/* Mobile Search */}
            <div className="px-3 py-3 border-b border-border/50">
              <button
                onClick={() => {
                  setMobileNavOpen(false);
                  setSearchOpen(true);
                }}
                className="w-full flex items-center gap-2 px-3 py-2.5 text-sm text-muted-foreground bg-secondary/50 hover:bg-secondary rounded-lg border border-border/50 hover:border-violet-500/30 transition-all duration-200"
              >
                <Search className="h-4 w-4" />
                <span className="flex-1 text-left">Search...</span>
              </button>
            </div>

            {/* Mobile Navigation */}
            <nav className="flex-1 overflow-y-auto px-3 py-4 space-y-1">
              {filteredMobileNavigation.map((item) => renderMobileNavItem(item))}
            </nav>

            {/* Mobile Footer */}
            <div className="shrink-0 p-3 border-t border-border/50 space-y-2">
              <Link
                to={docsNavItem.href}
                className={cn(
                  "group flex items-center px-3 py-3 text-base font-medium rounded-lg transition-all duration-200",
                  docsActive
                    ? "bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/30"
                    : "text-muted-foreground hover:bg-secondary hover:text-foreground"
                )}
              >
                <docsNavItem.icon className="mr-3 h-5 w-5" />
                {docsNavItem.name}
              </Link>
              <ThemeToggle collapsed={false} />
            </div>
          </SheetContent>
        </Sheet>

        <div className="flex flex-1 min-h-0">
          {/* Sidebar - Fixed to viewport height, hidden on mobile */}
          <aside
            className={cn(
              "hidden md:flex md:flex-col h-full transition-all duration-300 ease-out shrink-0",
              isCollapsed ? "w-16" : "w-64"
            )}
          >
            <div className="flex flex-col h-full bg-card/50 border-r border-border/50 backdrop-blur-sm">
              {/* Header - Fixed */}
              <div className="flex items-center shrink-0 px-4 pt-5 pb-2">
                {isCollapsed ? (
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Link
                        to="/"
                        className="flex items-center justify-center w-full"
                      >
                        <div className="h-9 w-9 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center ring-1 ring-violet-400/30 shadow-lg shadow-violet-500/20">
                          <span className="text-background font-bold text-sm font-display">
                            C3
                          </span>
                        </div>
                      </Link>
                    </TooltipTrigger>
                    <TooltipContent side="right" className="glass-card border-border/50">
                      <p>Customer360</p>
                    </TooltipContent>
                  </Tooltip>
                ) : (
                  <Link to="/" className="flex items-center gap-3 group">
                    <div className="h-9 w-9 rounded-lg bg-gradient-to-br from-violet-500 to-violet-600 flex items-center justify-center ring-1 ring-violet-400/30 shadow-lg shadow-violet-500/20 transition-transform group-hover:scale-105">
                      <span className="text-background font-bold text-sm font-display">
                        C3
                      </span>
                    </div>
                    <h1 className="text-lg font-display font-semibold tracking-tight">Customer360</h1>
                  </Link>
                )}
              </div>

              {/* Search - Fixed */}
              <div className="px-3 py-2 shrink-0">
                {isCollapsed ? (
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        variant="outline"
                        size="icon"
                        className="w-full h-9 border-border/50 hover:bg-secondary hover:border-violet-500/30"
                        onClick={() => setSearchOpen(true)}
                      >
                        <Search className="h-4 w-4" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent side="right" className="glass-card border-border/50">
                      <p>Search (⌘K)</p>
                    </TooltipContent>
                  </Tooltip>
                ) : (
                  <button
                    onClick={() => setSearchOpen(true)}
                    className="w-full flex items-center gap-2 px-3 py-2.5 text-sm text-muted-foreground bg-secondary/50 hover:bg-secondary rounded-lg border border-border/50 hover:border-violet-500/30 transition-all duration-200"
                  >
                    <Search className="h-4 w-4" />
                    <span className="flex-1 text-left">Search...</span>
                    <kbd className="pointer-events-none hidden h-5 select-none items-center gap-1 rounded border border-border/50 bg-secondary/50 px-1.5 font-mono text-[10px] font-medium sm:flex">
                      <span className="text-xs">⌘</span>K
                    </kbd>
                  </button>
                )}
              </div>

              {/* Navigation - Scrollable */}
              <div className="flex-1 overflow-y-auto mt-4 min-h-0">
                <nav
                  className={cn(
                    "space-y-1 pb-4",
                    isCollapsed ? "px-2" : "px-3"
                  )}
                >
                  {filteredNavigation.map((item) => renderNavItem(item))}
                </nav>
              </div>

              {/* Footer: Theme Toggle + Collapse - Fixed at bottom */}
              <div className="shrink-0 p-3 border-t border-border/50 space-y-2">
                {/* Docs shortcut */}
                {isCollapsed ? (
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Link
                        to={docsNavItem.href}
                        className={cn(
                          "flex items-center justify-center p-2 rounded-lg w-full transition-all duration-200",
                          docsActive
                            ? "bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/30"
                            : "text-muted-foreground hover:bg-secondary hover:text-foreground"
                        )}
                      >
                        <docsNavItem.icon className="h-5 w-5" />
                      </Link>
                    </TooltipTrigger>
                    <TooltipContent side="right" className="glass-card border-border/50">
                      <p>{docsNavItem.name}</p>
                    </TooltipContent>
                  </Tooltip>
                ) : (
                  <Link
                    to={docsNavItem.href}
                    className={cn(
                      "group flex items-center px-3 py-2.5 text-sm font-medium rounded-lg transition-all duration-200",
                      docsActive
                        ? "bg-violet-500/15 text-violet-400 ring-1 ring-violet-500/30"
                        : "text-muted-foreground hover:bg-secondary hover:text-foreground"
                    )}
                  >
                    <docsNavItem.icon className="mr-3 h-5 w-5" />
                    {docsNavItem.name}
                  </Link>
                )}

                {/* Theme Toggle */}
                <ThemeToggle collapsed={isCollapsed} />

                {/* Collapse Toggle */}
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setIsCollapsed(!isCollapsed)}
                  className={cn(
                    "w-full text-muted-foreground hover:text-foreground hover:bg-secondary",
                    isCollapsed ? "justify-center" : "justify-start"
                  )}
                >
                  {isCollapsed ? (
                    <ChevronRight className="h-4 w-4" />
                  ) : (
                    <>
                      <ChevronLeft className="h-4 w-4 mr-2" />
                      <span className="text-xs">Collapse</span>
                    </>
                  )}
                </Button>
              </div>
            </div>
          </aside>

          {/* Main content - Scrollable independently */}
          <div className="flex flex-col flex-1 min-w-0 h-full overflow-hidden">
            <main className="flex-1 overflow-y-auto" data-app-scroll-container>
              <div className={cn("py-6 lg:py-8", isAccount360Route && "py-0 lg:py-0 h-full")}>
                <div className={contentContainerClass}>
                  <Outlet />
                </div>
              </div>
            </main>
          </div>
        </div>

        {/* Global Search */}
        <GlobalSearch open={searchOpen} onOpenChange={setSearchOpen} />
      </div>
    </TooltipProvider>
  );
}
