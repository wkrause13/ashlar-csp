-- name: GetSyncCursor :one
SELECT * FROM sync_cursors
WHERE object_name = $1
LIMIT 1;

-- name: UpsertSyncCursor :one
INSERT INTO sync_cursors (object_name, last_modified_cursor, last_sync_at, records_synced, status, error_message)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (object_name)
DO UPDATE SET
    last_modified_cursor = EXCLUDED.last_modified_cursor,
    last_sync_at = EXCLUDED.last_sync_at,
    records_synced = sync_cursors.records_synced + EXCLUDED.records_synced,
    status = EXCLUDED.status,
    error_message = EXCLUDED.error_message
RETURNING *;

-- name: UpdateSyncStatus :one
INSERT INTO sync_cursors (object_name, last_modified_cursor, last_sync_at, records_synced, status, error_message)
VALUES ($1, '1970-01-01T00:00:00Z', $4, 0, $2, $3)
ON CONFLICT (object_name)
DO UPDATE SET
    status = EXCLUDED.status,
    error_message = EXCLUDED.error_message,
    last_sync_at = EXCLUDED.last_sync_at
RETURNING *;

-- name: ListSyncCursors :many
SELECT * FROM sync_cursors
ORDER BY object_name;

-- name: ResetSyncCursor :exec
UPDATE sync_cursors
SET last_modified_cursor = '1970-01-01T00:00:00Z',
    records_synced = 0,
    status = 'success',
    error_message = NULL
WHERE object_name = $1;

-- name: ResetAllSyncCursors :exec
UPDATE sync_cursors
SET last_modified_cursor = '1970-01-01T00:00:00Z',
    records_synced = 0,
    status = 'success',
    error_message = NULL;

-- name: SetSyncCursor :one
-- Sets the sync cursor with an absolute record count (not cumulative)
INSERT INTO sync_cursors (object_name, last_modified_cursor, last_sync_at, records_synced, status, error_message)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (object_name)
DO UPDATE SET
    last_modified_cursor = EXCLUDED.last_modified_cursor,
    last_sync_at = EXCLUDED.last_sync_at,
    records_synced = EXCLUDED.records_synced,
    status = EXCLUDED.status,
    error_message = EXCLUDED.error_message
RETURNING *;
