-- name: CreateServiceAccount :one
INSERT INTO email_service_accounts (
    email,
    access_token,
    refresh_token,
    token_expiry,
    created_by_user_id
)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetServiceAccountByID :one
SELECT * FROM email_service_accounts
WHERE id = $1;

-- name: GetServiceAccountByEmail :one
SELECT * FROM email_service_accounts
WHERE email = $1;

-- name: ListServiceAccounts :many
SELECT * FROM email_service_accounts
ORDER BY email;

-- name: ListActiveServiceAccounts :many
SELECT * FROM email_service_accounts
WHERE is_active = true
ORDER BY email;

-- name: UpdateServiceAccountTokens :one
UPDATE email_service_accounts
SET
    access_token = $2,
    refresh_token = COALESCE(NULLIF(@refresh_token::text, ''), refresh_token),
    token_expiry = $3,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateServiceAccountStatus :exec
UPDATE email_service_accounts
SET is_active = $2, updated_at = NOW()
WHERE id = $1;

-- name: DeleteServiceAccount :exec
DELETE FROM email_service_accounts
WHERE id = $1;

-- name: GrantServiceAccountAccess :one
INSERT INTO service_account_users (
    service_account_id,
    user_id,
    granted_by_user_id
)
VALUES ($1, $2, $3)
ON CONFLICT (service_account_id, user_id) DO UPDATE SET
    service_account_id = EXCLUDED.service_account_id
RETURNING *;

-- name: RevokeServiceAccountAccess :exec
DELETE FROM service_account_users
WHERE service_account_id = $1 AND user_id = $2;

-- name: ListServiceAccountUsers :many
SELECT
    sau.id,
    sau.service_account_id,
    sau.user_id,
    sau.granted_by_user_id,
    sau.created_at,
    u.email AS user_email,
    u.name AS user_name,
    gb.email AS granted_by_email,
    gb.name AS granted_by_name
FROM service_account_users sau
JOIN users u ON sau.user_id = u.id
JOIN users gb ON sau.granted_by_user_id = gb.id
WHERE sau.service_account_id = $1
ORDER BY u.email;

-- name: ListUserServiceAccounts :many
SELECT esa.*
FROM email_service_accounts esa
JOIN service_account_users sau ON esa.id = sau.service_account_id
WHERE sau.user_id = $1 AND esa.is_active = true
ORDER BY esa.email;

-- name: CheckUserServiceAccountAccess :one
SELECT EXISTS(
    SELECT 1 FROM service_account_users
    WHERE service_account_id = $1 AND user_id = $2
) AS has_access;

-- name: CountServiceAccountCampaigns :one
SELECT COUNT(*) AS campaign_count
FROM bulk_email_campaigns
WHERE service_account_id = $1;
