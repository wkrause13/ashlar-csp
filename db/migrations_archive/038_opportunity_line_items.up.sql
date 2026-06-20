-- Opportunity Line Items (products/SKUs on an opportunity)
CREATE TABLE opportunity_line_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source TEXT NOT NULL DEFAULT 'salesforce',
    source_id TEXT NOT NULL,
    sf_last_modified TIMESTAMPTZ,
    sf_is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    raw JSONB NOT NULL DEFAULT '{}'::jsonb,

    -- Parent opportunity link
    opportunity_id UUID REFERENCES opportunities(id) ON DELETE CASCADE,
    opportunity_source_id TEXT,

    -- Product reference
    product_source_id TEXT,
    product_code TEXT,
    product_name TEXT,

    -- Pricing
    quantity NUMERIC,
    unit_price NUMERIC,
    total_price NUMERIC,
    list_price NUMERIC,
    discount NUMERIC,

    -- Other fields
    description TEXT,
    service_date DATE,

    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT opportunity_line_items_source_unique UNIQUE (source, source_id)
);

CREATE INDEX idx_opportunity_line_items_source_id ON opportunity_line_items(source, source_id);
CREATE INDEX idx_opportunity_line_items_opportunity_id ON opportunity_line_items(opportunity_id);
CREATE INDEX idx_opportunity_line_items_opportunity_source_id ON opportunity_line_items(opportunity_source_id);

-- Trigger to update updated_at
CREATE TRIGGER update_opportunity_line_items_updated_at
    BEFORE UPDATE ON opportunity_line_items
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
