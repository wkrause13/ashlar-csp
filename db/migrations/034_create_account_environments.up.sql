-- Account environments
CREATE TABLE account_environments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    cloud_provider TEXT,
    platform TEXT,
    kubernetes_version TEXT,
    node_count INT,
    mesh_size INT,
    call_volume_estimate TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by_user_id UUID REFERENCES users(id)
);

CREATE INDEX idx_account_environments_company ON account_environments(company_id);

-- Products within environments
CREATE TABLE environment_products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    product_name TEXT NOT NULL,
    product_version TEXT,
    distribution TEXT,
    is_solo_product BOOLEAN NOT NULL DEFAULT false,
    features TEXT[],
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by_user_id UUID REFERENCES users(id)
);

CREATE INDEX idx_environment_products_env ON environment_products(environment_id);

-- Clusters within environments
CREATE TABLE environment_clusters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    environment_id UUID NOT NULL REFERENCES account_environments(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    region TEXT,
    kubernetes_version TEXT,
    node_count INT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_environment_clusters_env ON environment_clusters(environment_id);
