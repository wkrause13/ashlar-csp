-- Add all OpportunityLineItem fields from Salesforce

-- Standard fields
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS sort_order INTEGER;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS pricebook_entry_id TEXT;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS list_price NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS service_date DATE;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS created_date TIMESTAMPTZ;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS created_by_id TEXT;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS last_modified_by_id TEXT;

-- Custom fields
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS sales_type TEXT;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS book_price_backend NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS book_price_arr NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS contract_year NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS offered_discount NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS order_form_price NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS arr_amount NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS end_date DATE;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS churn_date DATE;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS use_start_date DATE;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS use_end_date DATE;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS finance_arr_override NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS arr_used NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS start_date_override DATE;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS is_won BOOLEAN;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS account_id TEXT;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS opportunity_close_date DATE;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS family_name TEXT;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS active_arr NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS preexisting_arr NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS license_add_on TEXT;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS special_product BOOLEAN;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS license_type TEXT;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS license_is_enterprise BOOLEAN;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS non_prod BOOLEAN;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS flagged_non_recurrent BOOLEAN;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS undiscounted_price NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS environment TEXT;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS is_services BOOLEAN;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS preexisting_quantity NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS line_approval_level_required NUMERIC;
ALTER TABLE opportunity_line_items ADD COLUMN IF NOT EXISTS preexisting_buffer NUMERIC;
