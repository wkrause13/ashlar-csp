DROP TRIGGER IF EXISTS update_goal_activity_links_updated_at ON goal_activity_links;

ALTER TABLE goal_activity_links
    DROP CONSTRAINT IF EXISTS goal_activity_links_evidence_strength_check,
    DROP COLUMN IF EXISTS rationale,
    DROP COLUMN IF EXISTS evidence_strength,
    DROP COLUMN IF EXISTS created_by_user_id,
    DROP COLUMN IF EXISTS updated_at;
