import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  BrowserRouter,
  Routes,
  Route,
  useParams,
  Navigate,
  useLocation,
} from "react-router-dom";
import { Layout } from "@/components/layout";
import { HomePage } from "@/pages/home";
import { SyncStatusPage } from "@/pages/admin/sync-status";
import { AdminUsersPage } from "@/pages/admin/users";
import { AdminAPIKeysPage } from "@/pages/admin/api-keys";
import { AdminActivityTypesPage } from "@/pages/admin/activity-types";
import { AccountLayout } from "@/components/account/AccountLayout";
import { OverviewTab } from "@/components/account/tabs/OverviewTab";
import { PeopleTab } from "@/components/account/tabs/PeopleTab";
import { ProductsTab } from "@/components/account/tabs/ProductsTab";
import { SupportTab } from "@/components/account/tabs/SupportTab";
import { GithubIssuesTab } from "@/components/account/tabs/GithubIssuesTab";
import { OpportunitiesTab } from "@/components/account/tabs/OpportunitiesTab";
import { SentimentTab } from "@/components/account/tabs/SentimentTab";
import { DetailsTab } from "@/components/account/tabs/DetailsTab";
import { ArchitectureTab } from "@/components/account/tabs/ArchitectureTab";
import { EnvironmentsTab } from "@/components/account/tabs/EnvironmentsTab";
import { DataTablePage } from "@/pages/data-table";
import { OpportunityDetailPage } from "@/pages/opportunity-detail";
import { FieldMappingsPage } from "@/pages/admin/field-mappings";
import { ObjectFieldsPage } from "@/pages/object-fields";
import { SettingsPage } from "@/pages/settings";
import { AuditLogsPage } from "@/pages/audit-logs";
import { LoginPage } from "@/pages/login";
import { ContactDetailPage } from "@/pages/contact-detail";
import { PendingApprovalPage } from "@/pages/pending-approval";
import { ServerDownPage } from "@/pages/server-down";
import { SentimentReportingPage } from "@/pages/sentiment-reporting";
import { InsightsPage } from "@/pages/insights";
import { TasksPage } from "@/pages/tasks";
import { RenewalsPage } from "@/pages/renewals";
import { TriggerDetailPage } from "@/pages/TriggerDetailPage";
import { TriggersPage } from "@/pages/TriggersPage";
import { DocsPage } from "@/pages/DocsPage";
import { Account360TerritoryPage } from "@/pages/account360-territory";
import { Account360AccountPage } from "@/pages/account360-account";
import { SlackWebhooksPage } from "@/pages/admin/slack-webhooks";
import { EmailAdminPage } from "@/pages/admin/email";
import { AuthProvider, useAuth } from "@/context/AuthContext";
import { ThemeProvider } from "@/context/ThemeContext";
import { Loader2 } from "lucide-react";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 1000 * 60, // 1 minute
      retry: 1,
    },
  },
});

// Wrapper to force remount when entity type changes
function DataTablePageWrapper() {
  const { entityType } = useParams<{ entityType: string }>();
  return <DataTablePage key={entityType} />;
}

// Protected route wrapper - redirects to login if not authenticated, or to pending if pending approval
function ProtectedRoute({ children }: { children: React.ReactNode }) {
  const { isAuthenticated, isPending, isLoading, isServerDown } = useAuth();
  const location = useLocation();

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Loader2 className="h-8 w-8 animate-spin text-muted-foreground" />
      </div>
    );
  }

  if (isServerDown) {
    // Save the current path so we can return after server is back
    const returnUrl = location.pathname + location.search;
    sessionStorage.setItem("server-down-return-url", returnUrl);
    return <Navigate to="/server-down" replace />;
  }

  if (!isAuthenticated) {
    return <Navigate to="/login" replace />;
  }

  if (isPending) {
    return <Navigate to="/pending" replace />;
  }

  return <>{children}</>;
}

// Protected layout that wraps all authenticated routes
function ProtectedLayout() {
  return (
    <ProtectedRoute>
      <Layout />
    </ProtectedRoute>
  );
}

function AppRoutes() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/pending" element={<PendingApprovalPage />} />
      <Route path="/server-down" element={<ServerDownPage />} />
      <Route path="/" element={<ProtectedLayout />}>
        <Route index element={<HomePage />} />
        <Route path="admin/sync-status" element={<SyncStatusPage />} />
        <Route path="admin/users" element={<AdminUsersPage />} />
        <Route path="admin/api-keys" element={<AdminAPIKeysPage />} />
        <Route path="admin/activity-types" element={<AdminActivityTypesPage />} />
        <Route path="admin/slack-webhooks" element={<SlackWebhooksPage />} />
        <Route path="admin/email" element={<EmailAdminPage />} />
        <Route path="accounts/:id/*" element={<AccountLayout />}>
          <Route path="overview" element={<OverviewTab />} />
          <Route path="contacts" element={<PeopleTab />} />
          <Route path="assets" element={<ProductsTab />} />
          <Route path="support" element={<SupportTab />} />
          <Route path="opportunities" element={<OpportunitiesTab />} />
          <Route path="sentiment" element={<SentimentTab />} />
          <Route path="github_issues" element={<GithubIssuesTab />} />
          <Route path="details" element={<DetailsTab />} />
          <Route path="environments" element={<EnvironmentsTab />} />
          <Route path="architecture" element={<ArchitectureTab />} />
        </Route>
        <Route
          path="data/opportunities/:id"
          element={<OpportunityDetailPage />}
        />
        <Route path="contacts/:id" element={<ContactDetailPage />} />
        <Route path="data/:entityType" element={<DataTablePageWrapper />} />
        <Route path="admin/field-mappings" element={<FieldMappingsPage />} />
        <Route path="mappings/:objectName" element={<ObjectFieldsPage />} />
        <Route path="settings" element={<SettingsPage />} />
        <Route path="sentiment" element={<SentimentReportingPage />} />
        <Route path="insights" element={<InsightsPage />} />
        <Route path="tasks" element={<TasksPage />} />
        <Route path="renewals" element={<RenewalsPage />} />
        <Route path="triggers" element={<TriggersPage />} />
        <Route path="triggers/:id" element={<TriggerDetailPage />} />
        <Route path="account360" element={<Account360TerritoryPage />} />
        <Route path="account360/accounts/:id/:tab?" element={<Account360AccountPage />} />
        <Route path="audit-logs" element={<AuditLogsPage />} />
        <Route path="docs" element={<DocsPage />} />
        <Route path="docs/*" element={<DocsPage />} />
      </Route>
    </Routes>
  );
}

function App() {
  return (
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <AuthProvider>
            <AppRoutes />
          </AuthProvider>
        </BrowserRouter>
      </QueryClientProvider>
    </ThemeProvider>
  );
}

export default App;
