-- Repair goal_activity_links rows where source_type='gmail_email' but
-- conversation_key was stored as the interactions.id (UUID) instead of the
-- gmail thread_id (hex string). These rows fail the LATERAL join in
-- ListGoalLinkedActivitiesByCompany because gmail_emails.thread_id is a hex
-- string, never a UUID — so titles render as 'Activity' and dates fall
-- through to gal.created_at.
--
-- Migration 062 only fixed gmail rows where the bad value lived in
-- source_record_id; rows where the agent passed the wrapper id directly as
-- conversation_key were missed. This migration closes that gap.
--
-- Idempotent: only touches rows whose conversation_key parses as a UUID and
-- maps to an interactions wrapper id. Already-correct hex thread_ids don't
-- match the UUID regex.

-- Step 1: drop bad rows that would conflict after translation. Two cases:
--   (a) within the bad set, multiple rows on the same goal would translate
--       to the same thread_id (multiple individual emails in one thread were
--       attributed separately) — keep one survivor per (goal, thread)
--   (b) a correct counterpart already exists on the same goal+thread —
--       drop the bad row entirely
WITH bad_with_target AS (
  SELECT
    gal.goal_id,
    gal.conversation_key AS bad_key,
    gal.created_at,
    i.conversation_key AS would_be_key,
    ROW_NUMBER() OVER (
      PARTITION BY gal.goal_id, i.conversation_key
      ORDER BY gal.created_at, gal.conversation_key
    ) AS rn
  FROM goal_activity_links gal
  JOIN interactions i ON i.id::text = gal.conversation_key
  WHERE gal.source_type = 'gmail_email'
    AND gal.conversation_key ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
    AND i.source_type = 'gmail_email'
    AND i.conversation_key IS NOT NULL
),
to_delete AS (
  SELECT goal_id, bad_key
  FROM bad_with_target b
  WHERE rn > 1
     OR EXISTS (
        SELECT 1 FROM goal_activity_links gal2
        WHERE gal2.goal_id = b.goal_id
          AND gal2.source_type = 'gmail_email'
          AND gal2.conversation_key = b.would_be_key
     )
)
DELETE FROM goal_activity_links gal
USING to_delete
WHERE gal.goal_id = to_delete.goal_id
  AND gal.source_type = 'gmail_email'
  AND gal.conversation_key = to_delete.bad_key;

-- Step 2: translate the survivors from interactions.id to the real thread_id.
UPDATE goal_activity_links gal
SET conversation_key = i.conversation_key
FROM interactions i
WHERE gal.source_type = 'gmail_email'
  AND gal.conversation_key ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
  AND i.id::text = gal.conversation_key
  AND i.source_type = 'gmail_email'
  AND i.conversation_key IS NOT NULL;
