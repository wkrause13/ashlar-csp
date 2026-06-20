-- Capacity and load metrics on environment_clusters
ALTER TABLE environment_clusters
    ADD COLUMN cpu_cores            INT,
    ADD COLUMN memory_gib           INT,
    ADD COLUMN pod_count            INT,
    ADD COLUMN namespace_count      INT,
    ADD COLUMN call_volume_estimate TEXT;
