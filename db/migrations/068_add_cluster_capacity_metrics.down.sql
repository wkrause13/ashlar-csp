ALTER TABLE environment_clusters
    DROP COLUMN IF EXISTS cpu_cores,
    DROP COLUMN IF EXISTS memory_gib,
    DROP COLUMN IF EXISTS pod_count,
    DROP COLUMN IF EXISTS namespace_count,
    DROP COLUMN IF EXISTS call_volume_estimate;
