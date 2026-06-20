-- Add icon and color columns to activity_types
ALTER TABLE activity_types ADD COLUMN icon TEXT DEFAULT 'message-square';
ALTER TABLE activity_types ADD COLUMN color TEXT DEFAULT 'blue';
