import type { Activity, GoalActivityLinkTarget } from "@/api/types";

interface ThreadMetadata {
  thread_id?: string;
  threadId?: string;
}

export function buildGoalActivityLinkTarget(activity: Activity | null): GoalActivityLinkTarget | null {
  if (!activity) return null;

  const metadata = activity.metadata as ThreadMetadata | undefined;
  const activityType = activity.sourceType ?? activity.type;
  const sourceRecordId = activity.sourceRecordId ?? activity.id;
  const conversationKey =
    activity.conversationKey || metadata?.thread_id || metadata?.threadId;

  switch (activityType) {
    case "email":
    case "gmail_email":
      if (!conversationKey) return null;
      return {
        sourceType: "gmail_email",
        conversationKey,
      };
    case "meeting":
    case "calendar_event":
      return { sourceType: "calendar_event", sourceRecordId };
    case "call":
    case "gong_call":
      return { sourceType: "gong_call", sourceRecordId };
    case "ticket":
    case "zendesk_ticket":
    case "zendesk_comment":
      return { sourceType: "zendesk_ticket", sourceRecordId };
    case "note":
    case "activity_log":
      return { sourceType: "activity_log", sourceRecordId };
    default:
      return null;
  }
}
