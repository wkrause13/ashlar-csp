# Frontend Architecture Guide

> **Generated:** 2026-01-05 | **Framework:** React 19 + TypeScript

## Overview

The Customer360 frontend is a single-page application (SPA) built with React 19, TypeScript, and modern tooling. It provides a comprehensive CRM interface for customer success teams.

## Technology Stack

| Technology | Version | Purpose |
|------------|---------|---------|
| React | 19.2.0 | UI framework |
| TypeScript | ~5.9.3 | Type safety |
| Vite | 7.2.4 | Build tool |
| TanStack Query | 5.90.12 | Server state management |
| React Router | 7.10.1 | Client-side routing |
| Tailwind CSS | 4.1.18 | Styling |
| Radix UI | various | Accessible UI primitives |
| Lucide React | 0.465.0 | Icons |
| Recharts | 3.6.0 | Charts |

## Project Structure

```
web/src/
├── api/
│   ├── client.ts         # API client with fetchJson helper
│   └── types.ts          # TypeScript type definitions
├── components/
│   ├── ui/               # Radix-based UI primitives
│   ├── account/          # Account detail components
│   │   ├── tabs/         # Tab content (Overview, People, etc.)
│   │   ├── drawer/       # Side drawer views
│   │   └── activity/     # Timeline components
│   ├── data-table/       # Generic data table system
│   ├── sentiment-reporting/  # Analytics components
│   ├── home/             # Dashboard widgets
│   ├── integrations/     # Integration cards
│   ├── settings/         # Settings components
│   └── sync/             # Sync status components
├── context/
│   ├── AuthContext.tsx   # Authentication state
│   └── ThemeContext.tsx  # Dark/light mode
├── hooks/
│   ├── useSync.ts        # Sync status hook
│   ├── useModalDeepLink.ts  # URL-based modals
│   └── useAnimateOnce.ts # Animation helper
├── lib/
│   └── utils.ts          # Utility functions (cn)
├── pages/                # Route-level components
├── App.tsx               # Application root
├── main.tsx              # Entry point
└── index.css             # Global styles + Tailwind
```

## Routing

### Route Structure

```tsx
// App.tsx
<Routes>
  {/* Public routes */}
  <Route path="/login" element={<LoginPage />} />
  <Route path="/pending" element={<PendingApprovalPage />} />
  <Route path="/server-down" element={<ServerDownPage />} />

  {/* Protected routes */}
  <Route path="/" element={<ProtectedLayout />}>
    <Route index element={<HomePage />} />

    {/* Account detail with nested tabs */}
    <Route path="accounts/:id/*" element={<AccountLayout />}>
      <Route path="overview" element={<OverviewTab />} />
      <Route path="contacts" element={<PeopleTab />} />
      <Route path="assets" element={<ProductsTab />} />
      <Route path="support" element={<SupportTab />} />
      <Route path="opportunities" element={<OpportunitiesTab />} />
      <Route path="sentiment" element={<SentimentTab />} />
      <Route path="github_issues" element={<GithubIssuesTab />} />
      <Route path="details" element={<DetailsTab />} />
    </Route>

    {/* Data tables */}
    <Route path="data/:entityType" element={<DataTablePage />} />

    {/* Detail pages */}
    <Route path="data/opportunities/:id" element={<OpportunityDetailPage />} />
    <Route path="contacts/:id" element={<ContactDetailPage />} />

    {/* Admin routes */}
    <Route path="admin/sync-status" element={<SyncStatusPage />} />
    <Route path="admin/users" element={<AdminUsersPage />} />
    <Route path="admin/activity-types" element={<AdminActivityTypesPage />} />
    <Route path="admin/field-mappings" element={<FieldMappingsPage />} />

    {/* Other */}
    <Route path="settings" element={<SettingsPage />} />
    <Route path="sentiment" element={<SentimentReportingPage />} />
    <Route path="audit-logs" element={<AuditLogsPage />} />
  </Route>
</Routes>
```

### Protected Routes

```tsx
function ProtectedRoute({ children }: { children: React.ReactNode }) {
  const { isAuthenticated, isPending, isLoading, isServerDown } = useAuth();

  if (isLoading) return <Loader />;
  if (isServerDown) return <Navigate to="/server-down" />;
  if (!isAuthenticated) return <Navigate to="/login" />;
  if (isPending) return <Navigate to="/pending" />;

  return <>{children}</>;
}
```

## State Management

### Server State (TanStack Query)

```tsx
// Query configuration
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 1000 * 60, // 1 minute
      retry: 1,
    },
  },
});

// Usage example
function CompanyList() {
  const { data, isLoading, error } = useQuery({
    queryKey: ['companies', { search, limit, offset }],
    queryFn: () => api.listCompanies(limit, offset, search),
  });

  // Mutations with cache invalidation
  const queryClient = useQueryClient();
  const mutation = useMutation({
    mutationFn: (data) => api.updateCompany(id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['companies'] });
    },
  });
}
```

### Auth Context

```tsx
// context/AuthContext.tsx
interface AuthContextType {
  user: User | null;
  isAuthenticated: boolean;
  isPending: boolean;
  isAdmin: boolean;
  isLoading: boolean;
  isServerDown: boolean;
  logout: () => void;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  // Fetches /api/auth/me on mount
  // Manages auth state and provides context
}

export function useAuth() {
  const context = useContext(AuthContext);
  if (!context) throw new Error('useAuth must be used within AuthProvider');
  return context;
}
```

### Theme Context

```tsx
// context/ThemeContext.tsx
interface ThemeContextType {
  theme: 'light' | 'dark' | 'system';
  setTheme: (theme: 'light' | 'dark' | 'system') => void;
}

// Persists to localStorage, applies class to <html>
```

## Components

### UI Primitives (`components/ui/`)

Radix-based accessible components:

| Component | File | Base |
|-----------|------|------|
| Button | `button.tsx` | Radix Slot |
| Dialog | `dialog.tsx` | Radix Dialog |
| DropdownMenu | `dropdown-menu.tsx` | Radix DropdownMenu |
| Sheet | `sheet.tsx` | Radix Dialog (side panel) |
| Tabs | `tabs.tsx` | Radix Tabs |
| Select | `select.tsx` | Radix Select |
| Popover | `popover.tsx` | Radix Popover |
| Command | `command.tsx` | cmdk |
| Badge | `badge.tsx` | - |
| Card | `card.tsx` | - |
| Input | `input.tsx` | - |
| Table | `table.tsx` | - |

### Account Components (`components/account/`)

| Component | Purpose |
|-----------|---------|
| `AccountLayout.tsx` | Account page shell with tabs |
| `AccountHeader.tsx` | Company name, health score, actions |
| `AccountTabs.tsx` | Tab navigation |
| `AccountDrawer.tsx` | Side drawer for details |
| `SummaryRail.tsx` | Right sidebar with key info |
| `ActivityWidget.tsx` | Activity timeline container |

### Tab Components (`components/account/tabs/`)

| Component | Route | Content |
|-----------|-------|---------|
| `OverviewTab` | `/overview` | Timeline, summary, AI chat |
| `PeopleTab` | `/contacts` | Contact list |
| `ProductsTab` | `/assets` | Asset/license cards |
| `SupportTab` | `/support` | Zendesk tickets |
| `OpportunitiesTab` | `/opportunities` | Deal pipeline |
| `SentimentTab` | `/sentiment` | Sentiment trends |
| `GithubIssuesTab` | `/github_issues` | Asana tasks |
| `DetailsTab` | `/details` | All company fields |

### Activity Timeline (`components/account/activity/`)

| Component | Purpose |
|-----------|---------|
| `ActivityTimeline.tsx` | Virtual list of activities |
| `TimelineItem.tsx` | Individual activity card |
| `TimelineDateHeader.tsx` | Date grouping headers |
| `ActivityFilterBar.tsx` | Type/date/contact filters |
| `ActivityToolbar.tsx` | Search, sort, actions |
| `ActivitySortSelect.tsx` | Sort dropdown |
| `ActiveFilterChips.tsx` | Active filter badges |

### Data Table (`components/data-table/`)

Generic, configurable data table system:

| Component | Purpose |
|-----------|---------|
| `DataTable.tsx` | Main table component |
| `GroupedDataTable.tsx` | Grouped row variant |
| `ColumnManager.tsx` | Column visibility toggle |
| `FilterBuilder.tsx` | Filter rule builder |
| `FilterRule.tsx` | Individual filter row |
| `Pagination.tsx` | Page navigation |
| `ViewSelector.tsx` | Saved view dropdown |
| `SavedFiltersSidebar.tsx` | View management sidebar |
| `SaveFilterDialog.tsx` | Save view modal |

### Modals

| Component | Trigger |
|-----------|---------|
| `EmailModal.tsx` | Click email in timeline |
| `GongCallModal.tsx` | Click call in timeline |
| `TicketModal.tsx` | Click ticket in timeline |
| `CalendarEventModal.tsx` | Click meeting in timeline |
| `LogActivityModal.tsx` | "Log Activity" button |
| `CreateTaskModal.tsx` | "Create Task" button |
| `TaskDetailModal.tsx` | Click task |
| `GithubIssueModal.tsx` | Click GitHub issue |

## API Client

### Client Structure

```typescript
// api/client.ts
const API_BASE = "/api";

async function fetchJson<T>(url: string, options?: RequestInit): Promise<T> {
  const response = await fetch(url, {
    ...options,
    credentials: "include", // Include cookies
    headers: {
      "Content-Type": "application/json",
      ...options?.headers,
    },
  });

  // Handle 401 → redirect to login
  // Handle 5xx → server down detection
  // Handle errors → throw with message

  return response.json();
}

export const api = {
  // Organized by domain
  health: () => fetchJson(`${API_BASE}/health`),

  // Companies
  listCompanies: (limit, offset, search) => ...,
  getCompany: (id) => ...,
  updateCompany: (id, data) => ...,

  // etc.
};
```

### Type Definitions

```typescript
// api/types.ts
export interface Company {
  id: string;
  name: string;
  csmOwner: string | null;
  csmHealthScore: number | null;
  website: string | null;
  customFields: Record<string, unknown>;
}

export interface Activity {
  id: string;
  type: 'call' | 'email' | 'meeting' | 'ticket' | 'activity_log';
  title: string;
  preview: string;
  occurredAt: string;
  sentiment: number | null;
  isPinned: boolean;
  // ... type-specific fields
}

export type SortBy = 'date_asc' | 'date_desc' | 'relevance';
export type SearchMode = 'hybrid' | 'exact' | 'semantic';
```

## Styling

### Tailwind CSS v4

```css
/* index.css */
@import "tailwindcss";

@theme {
  --color-background: oklch(100% 0 0);
  --color-foreground: oklch(14.9% 0.028 261.69);
  /* ... CSS variables for theming */
}

@layer base {
  html {
    @apply antialiased;
  }
  body {
    @apply bg-background text-foreground;
  }
}
```

### Class Name Utility

```typescript
// lib/utils.ts
import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

// Usage
<div className={cn(
  "base-classes",
  condition && "conditional-classes",
  className
)} />
```

### Dark Mode

```tsx
// ThemeContext handles:
// 1. Reading system preference
// 2. Persisting to localStorage
// 3. Applying 'dark' class to <html>
// 4. CSS variables switch themes automatically
```

## Custom Hooks

### useSync

```tsx
// hooks/useSync.ts
export function useSync() {
  const { data, isLoading } = useQuery({
    queryKey: ['sync-status'],
    queryFn: () => api.getSyncStatus(),
    refetchInterval: 30000, // Poll every 30s
  });

  return {
    status: data,
    isLoading,
    lastSync: data?.lastSync,
    isRunning: data?.isRunning,
  };
}
```

### useModalDeepLink

```tsx
// hooks/useModalDeepLink.ts
// Enables URL-based modal state for sharing/bookmarking
// e.g., /accounts/123/overview?modal=email&id=456

export function useModalDeepLink() {
  const [searchParams, setSearchParams] = useSearchParams();

  const openModal = (type: string, id: string) => {
    setSearchParams({ modal: type, id });
  };

  const closeModal = () => {
    searchParams.delete('modal');
    searchParams.delete('id');
    setSearchParams(searchParams);
  };

  return {
    modalType: searchParams.get('modal'),
    modalId: searchParams.get('id'),
    openModal,
    closeModal,
  };
}
```

## Key Patterns

### Data Fetching in Pages

```tsx
function AccountOverview() {
  const { id } = useParams<{ id: string }>();

  // Company data
  const { data: company, isLoading } = useQuery({
    queryKey: ['company', id],
    queryFn: () => api.getCompany(id!),
    enabled: !!id,
  });

  // Activities with filtering
  const [filters, setFilters] = useState({ types: [], search: '' });
  const { data: activities } = useQuery({
    queryKey: ['company-activities', id, filters],
    queryFn: () => api.getCompanyActivities(id!, filters),
    enabled: !!id,
  });

  if (isLoading) return <Skeleton />;
  if (!company) return <NotFound />;

  return <ActivityTimeline activities={activities} />;
}
```

### Form Handling

```tsx
function EditCompanyForm({ company, onSuccess }: Props) {
  const queryClient = useQueryClient();

  const mutation = useMutation({
    mutationFn: (data: UpdateCompanyRequest) =>
      api.updateCompany(company.id, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['company', company.id] });
      onSuccess?.();
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    mutation.mutate(formData);
  };

  return (
    <form onSubmit={handleSubmit}>
      {/* Form fields */}
      <Button disabled={mutation.isPending}>
        {mutation.isPending ? 'Saving...' : 'Save'}
      </Button>
    </form>
  );
}
```

### Optimistic Updates

```tsx
const mutation = useMutation({
  mutationFn: (data) => api.updateTask(id, data),
  onMutate: async (newData) => {
    // Cancel outgoing refetches
    await queryClient.cancelQueries({ queryKey: ['task', id] });

    // Snapshot previous value
    const previous = queryClient.getQueryData(['task', id]);

    // Optimistically update
    queryClient.setQueryData(['task', id], (old) => ({ ...old, ...newData }));

    return { previous };
  },
  onError: (err, newData, context) => {
    // Rollback on error
    queryClient.setQueryData(['task', id], context?.previous);
  },
  onSettled: () => {
    queryClient.invalidateQueries({ queryKey: ['task', id] });
  },
});
```

## Testing

```bash
cd web
npm run test        # Run Vitest
npm run test:watch  # Watch mode
```

### Test Structure

```tsx
// components/sync/SyncSourceCard.test.tsx
import { render, screen } from '@testing-library/react';
import { SyncSourceCard } from './SyncSourceCard';

describe('SyncSourceCard', () => {
  it('renders source name', () => {
    render(<SyncSourceCard source="salesforce" status="syncing" />);
    expect(screen.getByText('Salesforce')).toBeInTheDocument();
  });
});
```

## Development

```bash
# Start dev server (port 5173, proxies /api to :8080)
cd web && npm run dev

# Build for production
npm run build

# Preview production build
npm run preview

# Type check
npm run typecheck

# Lint
npm run lint
```

### Vite Configuration

```typescript
// vite.config.ts
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
});
```
