ALTER TABLE sync_cursors
ADD COLUMN status TEXT NOT NULL DEFAULT 'success',
ADD COLUMN error_message TEXT;
