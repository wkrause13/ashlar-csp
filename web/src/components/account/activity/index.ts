// Main widget
export { ActivityWidget } from "./ActivityWidget";

// Components
export { ActivityTimeline } from "./ActivityTimeline";
export { ActivityToolbar } from "./ActivityToolbar";
export { ActivityFilterBar } from "./ActivityFilterBar";
export { ActivitySortSelect } from "./ActivitySortSelect";
export { ActiveFilterChips } from "./ActiveFilterChips";
export { TimelineItem } from "./TimelineItem";
export { TimelineDateHeader } from "./TimelineDateHeader";

// Hooks
export { useActivityTimelineState } from "./useActivityTimelineState";
export { useInfiniteActivities } from "./useInfiniteActivities";

// Utils
export { groupActivities, type TimelineGroup } from "./groupActivities";

// Constants
export {
  TIMELINE_X,
  ICON_SIZE,
  ITEM_GAP_Y,
  DEFAULT_LIMIT,
  MAX_RENDERED_BEFORE_VIRTUAL,
  ACTIVITY_COLORS,
  PINNED_COLOR,
  DATE_PRESET_LABELS,
  SORT_OPTIONS,
  ACTIVITY_TYPE_LABELS,
  TYPE_PRIORITY,
} from "./constants";
