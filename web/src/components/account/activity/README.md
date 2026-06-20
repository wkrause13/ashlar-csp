# Activity Widget

Timeline-based activity widget for the account overview page. Displays interactions and events in a scrollable timeline with advanced filtering, sorting, and infinite scroll pagination.

## Features

- **Timeline UI** - Vertical line with type-colored icons for visual scanning
- **Multi-select Filters** - Filter by activity types, contacts, users, and date range
- **4 Sorting Modes** - Newest, oldest, most relevant, or by contact
- **Cursor-based Pagination** - Infinite scroll with Intersection Observer
- **URL State Sync** - Shareable links with filter/sort state in query params
- **LocalStorage Persistence** - Saves sort preference across sessions
- **Responsive Design** - Works on desktop and mobile
- **Activity Details** - Click any activity to open its detail modal

## Usage

### Basic Example

```tsx
import { ActivityWidget } from "@/components/account/activity";

function AccountOverview() {
  return (
    <ActivityWidget
      companyId={company.id}
      onActivityClick={(activity) => {
        // Open activity detail modal based on activity type
        openModal(activity);
      }}
    />
  );
}
```

### With Custom Styling

```tsx
<ActivityWidget
  companyId={company.id}
  onActivityClick={handleActivityClick}
  className="h-[600px]" // Set fixed height
/>
```

## Architecture

### Component Tree

```
ActivityWidget (container)
├── ActivityToolbar (filter + sort controls)
│   └── ActivitySortSelect
└── ActivityTimeline (scrollable list)
    ├── TimelineDateHeader (per time group)
    ├── TimelineItem (per activity)
    └── ActiveFilterChips (filter display)
```

### Data Flow

```
User Action
  ↓
useActivityTimelineState (URL + LocalStorage)
  ↓
apiParams (computed query params)
  ↓
useInfiniteActivities (TanStack Query)
  ↓
ActivityTimeline (render)
```

## State Management

### useActivityTimelineState

Manages filter and sort state with dual persistence:

**URL Query Params** (shareable links):
- `type` - CSV of activity types (e.g., "call,email,meeting")
- `contactId` - CSV of contact IDs
- `userId` - CSV of user IDs
- `date` - Date preset key or "custom"
- `from` - Custom date from (ISO datetime)
- `to` - Custom date to (ISO datetime)
- `sort` - Sort mode (defaults to "newest")

**LocalStorage** (user preferences):
- `activityWidget.v1.defaultSort` - Last selected sort option

### useInfiniteActivities

Manages infinite query with TanStack Query:

- **Query Key:** `["activities", companyId, types, contactIds, userIds, dateFrom, dateTo, sortBy]`
- **Page Size:** 20 activities (configurable)
- **Pagination:** Cursor-based via `nextCursor`
- **Prefetch:** Intersection Observer triggers 200px before bottom

## API

### Endpoint

```
GET /api/companies/{id}/activities
```

### Query Parameters

| Parameter | Type | Description |
|-----------|------|-------------|
| `types` | string | CSV of activity types to include (optional) |
| `contactIds` | string | CSV of contact IDs to filter (optional) |
| `userIds` | string | CSV of user IDs to filter (optional) |
| `dateFrom` | string | ISO datetime string (optional) |
| `dateTo` | string | ISO datetime string (optional) |
| `sortBy` | string | "newest" \| "oldest" \| "relevant" \| "contact" |
| `cursor` | string | Opaque cursor for pagination (optional) |
| `limit` | number | Page size (default: 20, max: 100) |

### Response

```typescript
{
  activities: ExtendedActivity[],  // Array of activities
  nextCursor: string | null,       // Cursor for next page
  totalCount: number,              // Total matching activities
  hasMore: boolean                 // Whether more pages exist
}
```

### Activity Types

| Type | Icon | Color |
|------|------|-------|
| `call` | Phone | green |
| `email` | Mail | blue |
| `meeting` | Calendar | purple |
| `ticket` | Ticket | red |
| `note` | FileText | yellow |
| `slack` | MessageSquare | pink |
| `deploy` | Rocket | gray |

## Sorting Options

| Mode | Behavior |
|------|----------|
| `newest` | Most recent activities first (default) |
| `oldest` | Chronological order |
| `relevant` | Pinned first, then by type priority |
| `contact` | Grouped by contact, newest within each |

Type priority (for "relevant" mode):
1. meeting
2. call
3. email
4. ticket
5. slack
6. note
7. deploy

## Date Presets

| Preset | Description |
|--------|-------------|
| `today` | Today starting at midnight |
| `this-week` | Current week starting Monday |
| `this-month` | Current month starting 1st |
| `last-30-days` | Last 30 days up to now |
| `last-90-days` | Last 90 days up to now |
| `custom` | User-defined date range |

## Performance

### Optimizations

- **Intersection Observer** - Efficient scroll detection
- **React.memo** - Prevents unnecessary TimelineItem re-renders
- **CSV Encoding** - Compact URL parameters for filter arrays
- **Debounced Filters** - Prevents excessive API calls
- **Flat Array Rendering** - Avoids deep nested component structures

### Limits

- **Default page size:** 20 activities
- **Max before "Load More" button:** 200 activities
- **Scroll trigger:** 200px from bottom
- **Initial load:** Single page (20 items)

## Component Props

### ActivityWidget

```typescript
interface ActivityWidgetProps {
  companyId: string;                // Company ID to fetch activities for
  onActivityClick: (activity: ExtendedActivity) => void;  // Click handler
  className?: string;               // Optional CSS classes
}
```

### ExtendedActivity

```typescript
interface ExtendedActivity {
  id: string;
  type: ActivityType;              // call, email, meeting, note, slack, ticket, deploy
  title: string;
  description: string | null;
  timestamp: string;               // ISO datetime
  contactId: string | null;
  contactName: string | null;
  userId: string | null;
  userName: string | null;
  metadata: Record<string, unknown>;
  pinned: boolean;
  isPinned?: boolean;              // Extended field
  isLogged?: boolean;              // Extended field
  logData?: ActivityLog;           // Extended field
  modalRef?: { kind: string; id: string };  // Extended field
}
```

## Styling

### Customization

The widget uses Tailwind CSS utility classes. Key styling constants:

```typescript
// Timeline positioning
TIMELINE_X = 24px;        // Distance from left edge
ICON_SIZE = 32px;         // Icon container size
ITEM_GAP_Y = 16px;        // Vertical spacing between items

// Infinite scroll
SCROLL_TRIGGER_OFFSET = 200px;  // Distance from bottom to trigger load
DEFAULT_LIMIT = 20;             // Activities per page
MAX_RENDERED_BEFORE_VIRTUAL = 200;  // Max items before "Load More" button
```

### Color Scheme

Activity types use a consistent color mapping:

- **Background:** `{type}-50` (e.g., `bg-green-50`)
- **Text/Icon:** `{type}-600` (e.g., `text-green-600`)
- **Border:** `{type}-200` (e.g., `border-green-200`)

## Testing

### Unit Tests

- `groupActivities.test.ts` - Tests activity grouping logic

Run tests:
```bash
cd web
npm test -- groupActivities
```

### Manual Testing Checklist

1. **Filtering**
   - [ ] Filter by single activity type
   - [ ] Filter by multiple activity types
   - [ ] Filter by contact
   - [ ] Filter by user
   - [ ] Filter by date preset
   - [ ] Filter by custom date range
   - [ ] Combine multiple filters
   - [ ] Clear individual filters
   - [ ] Clear all filters

2. **Sorting**
   - [ ] Sort by newest
   - [ ] Sort by oldest
   - [ ] Sort by relevance
   - [ ] Sort by contact
   - [ ] Sort preference persists in LocalStorage

3. **Pagination**
   - [ ] Initial load shows 20 activities
   - [ ] Scroll triggers load of next page
   - [ ] "All activities loaded" appears when done
   - [ ] "Load More" button appears for large sets
   - [ ] Loading spinner shows during fetch

4. **URL State**
   - [ ] URL params update when filters change
   - [ ] Filters restore from URL on page load
   - [ ] Copying URL with params shares filter state
   - [ ] Back/forward navigation works

5. **Activity Interactions**
   - [ ] Click activity triggers onActivityClick
   - [ ] All activity types render correctly
   - [ ] Pinned activities show amber color
   - [ ] Timeline line aligns with icons
   - [ ] Date headers group activities correctly

## Acceptance Criteria

From the design spec, the widget must satisfy:

1. **Timeline UI** - Renders vertical line with type-colored icons at 24px from left
2. **Multi-select Filters** - Supports filtering by multiple types, contacts, users, and dates
3. **4 Sort Modes** - Newest, oldest, relevant, and contact-based sorting
4. **Infinite Scroll** - Loads 20 items per page with Intersection Observer
5. **URL State** - Filters and sort mode persist in query parameters
6. **LocalStorage** - Sort preference saved across sessions
7. **Date Presets** - 6 preset ranges plus custom date picker
8. **Filter Chips** - Active filters shown as removable chips
9. **Empty State** - Helpful message when no activities match filters
10. **Error State** - Retry option when API fails
11. **Loading State** - Spinner at bottom during pagination
12. **End Indicator** - "All activities loaded" message
13. **Performance** - Smooth scrolling for 1000+ activities
14. **Mobile** - Responsive design for small screens

## Files

- `ActivityWidget.tsx` - Main container component
- `ActivityTimeline.tsx` - Timeline list with infinite scroll
- `TimelineItem.tsx` - Individual activity display
- `TimelineDateHeader.tsx` - Date grouping headers
- `ActivityToolbar.tsx` - Filter and sort controls
- `ActiveFilterChips.tsx` - Active filter display
- `useActivityTimelineState.ts` - State management hook
- `useInfiniteActivities.ts` - Infinite query hook
- `groupActivities.ts` - Activity grouping logic
- `constants.ts` - Type colors, labels, and layout constants

## Related

- Design Spec: `/docs/plans/2025-12-27-activity-widget-improvements-design.md`
- API Client: `/web/src/api/client.ts` - `getCompanyActivities()`
- API Types: `/web/src/api/types.ts` - `ExtendedActivity`, `ActivitiesResponse`
- Parent: `/web/src/components/account/tabs/OverviewTab.tsx`
