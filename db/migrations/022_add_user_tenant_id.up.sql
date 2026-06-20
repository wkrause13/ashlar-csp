-- Add tenant_id to users table for multi-tenancy support
ALTER TABLE users ADD COLUMN tenant_id TEXT NOT NULL DEFAULT 'solo-io';

-- Create index for tenant lookups
CREATE INDEX idx_users_tenant_id ON users(tenant_id);

-- Add comment explaining the field
COMMENT ON COLUMN users.tenant_id IS 'Tenant/customer identifier for multi-tenancy. Matches customer_id in field_mappings.';
