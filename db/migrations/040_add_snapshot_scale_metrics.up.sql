ALTER TABLE account_environments
    ADD COLUMN service_count INT,
    ADD COLUMN deployment_count INT,
    ADD COLUMN namespace_count INT,
    ADD COLUMN workspace_count INT;
