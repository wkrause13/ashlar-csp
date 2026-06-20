-- name: GetOpportunityLineItemBySourceID :one
SELECT * FROM opportunity_line_items
WHERE source = $1 AND source_id = $2
LIMIT 1;

-- name: GetOpportunityLineItemByID :one
SELECT * FROM opportunity_line_items
WHERE id = $1
LIMIT 1;

-- name: ListOpportunityLineItems :many
SELECT * FROM opportunity_line_items
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: ListOpportunityLineItemsByOpportunity :many
SELECT * FROM opportunity_line_items
WHERE opportunity_id = $1
ORDER BY sort_order ASC NULLS LAST, product_name ASC;

-- name: ListOpportunityLineItemsByOpportunitySourceID :many
SELECT * FROM opportunity_line_items
WHERE opportunity_source_id = $1
ORDER BY sort_order ASC NULLS LAST, product_name ASC;

-- name: UpsertOpportunityLineItem :one
INSERT INTO opportunity_line_items (
    source, source_id, sf_last_modified, sf_is_deleted, raw,
    opportunity_id, opportunity_source_id,
    product_source_id, product_code, product_name,
    quantity, unit_price, total_price, list_price,
    description, service_date,
    sort_order, pricebook_entry_id, created_date, created_by_id, last_modified_by_id,
    sales_type, book_price_backend, book_price_arr, contract_year, offered_discount,
    order_form_price, arr_amount, end_date, churn_date, use_start_date, use_end_date,
    finance_arr_override, arr_used, start_date_override, is_won, account_id,
    opportunity_close_date, family_name, active_arr, preexisting_arr, license_add_on,
    special_product, license_type, license_is_enterprise, non_prod, flagged_non_recurrent,
    undiscounted_price, environment, is_services, preexisting_quantity,
    line_approval_level_required, preexisting_buffer, custom_fields
)
VALUES (
    $1, $2, $3, $4, $5,
    $6, $7,
    $8, $9, $10,
    $11, $12, $13, $14,
    $15, $16,
    $17, $18, $19, $20, $21,
    $22, $23, $24, $25, $26,
    $27, $28, $29, $30, $31, $32,
    $33, $34, $35, $36, $37,
    $38, $39, $40, $41, $42,
    $43, $44, $45, $46, $47,
    $48, $49, $50, $51,
    $52, $53, $54
)
ON CONFLICT (source, source_id)
DO UPDATE SET
    sf_last_modified = EXCLUDED.sf_last_modified,
    sf_is_deleted = EXCLUDED.sf_is_deleted,
    raw = EXCLUDED.raw,
    opportunity_id = EXCLUDED.opportunity_id,
    opportunity_source_id = EXCLUDED.opportunity_source_id,
    product_source_id = EXCLUDED.product_source_id,
    product_code = EXCLUDED.product_code,
    product_name = EXCLUDED.product_name,
    quantity = EXCLUDED.quantity,
    unit_price = EXCLUDED.unit_price,
    total_price = EXCLUDED.total_price,
    list_price = EXCLUDED.list_price,
    description = EXCLUDED.description,
    service_date = EXCLUDED.service_date,
    sort_order = EXCLUDED.sort_order,
    pricebook_entry_id = EXCLUDED.pricebook_entry_id,
    created_date = EXCLUDED.created_date,
    created_by_id = EXCLUDED.created_by_id,
    last_modified_by_id = EXCLUDED.last_modified_by_id,
    sales_type = EXCLUDED.sales_type,
    book_price_backend = EXCLUDED.book_price_backend,
    book_price_arr = EXCLUDED.book_price_arr,
    contract_year = EXCLUDED.contract_year,
    offered_discount = EXCLUDED.offered_discount,
    order_form_price = EXCLUDED.order_form_price,
    arr_amount = EXCLUDED.arr_amount,
    end_date = EXCLUDED.end_date,
    churn_date = EXCLUDED.churn_date,
    use_start_date = EXCLUDED.use_start_date,
    use_end_date = EXCLUDED.use_end_date,
    finance_arr_override = EXCLUDED.finance_arr_override,
    arr_used = EXCLUDED.arr_used,
    start_date_override = EXCLUDED.start_date_override,
    is_won = EXCLUDED.is_won,
    account_id = EXCLUDED.account_id,
    opportunity_close_date = EXCLUDED.opportunity_close_date,
    family_name = EXCLUDED.family_name,
    active_arr = EXCLUDED.active_arr,
    preexisting_arr = EXCLUDED.preexisting_arr,
    license_add_on = EXCLUDED.license_add_on,
    special_product = EXCLUDED.special_product,
    license_type = EXCLUDED.license_type,
    license_is_enterprise = EXCLUDED.license_is_enterprise,
    non_prod = EXCLUDED.non_prod,
    flagged_non_recurrent = EXCLUDED.flagged_non_recurrent,
    undiscounted_price = EXCLUDED.undiscounted_price,
    environment = EXCLUDED.environment,
    is_services = EXCLUDED.is_services,
    preexisting_quantity = EXCLUDED.preexisting_quantity,
    line_approval_level_required = EXCLUDED.line_approval_level_required,
    preexisting_buffer = EXCLUDED.preexisting_buffer,
    custom_fields = EXCLUDED.custom_fields,
    updated_at = NOW()
RETURNING *;

-- name: UpdateOpportunityLineItemCustomFields :one
-- Update custom_fields for an opportunity line item using deep merge
UPDATE opportunity_line_items
SET custom_fields = custom_fields || $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: LinkOpportunityLineItemToOpportunity :exec
UPDATE opportunity_line_items
SET opportunity_id = $1
WHERE opportunity_source_id = $2 AND opportunity_id IS NULL;

-- name: CountOpportunityLineItems :one
SELECT COUNT(*) FROM opportunity_line_items;

-- name: GetOpportunityLineItemsByCompany :many
-- Get all line items for opportunities belonging to a company
SELECT oli.*
FROM opportunity_line_items oli
JOIN opportunities o ON oli.opportunity_id = o.id
WHERE o.company_id = $1
ORDER BY o.close_date DESC, oli.sort_order ASC NULLS LAST, oli.product_name ASC;

-- name: GetActiveLineItemsByCompany :many
-- Get line items from active (Closed Won, within term) opportunities
SELECT oli.*
FROM opportunity_line_items oli
JOIN opportunities o ON oli.opportunity_id = o.id
WHERE o.company_id = $1
  AND o.stage_name = 'Closed Won'
  AND o.term_start_date <= CURRENT_DATE
  AND o.term_end_date >= CURRENT_DATE
ORDER BY oli.family_name, oli.product_name;
