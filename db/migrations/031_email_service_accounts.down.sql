-- Revert email service accounts migration

DROP INDEX IF EXISTS idx_bulk_email_campaigns_service_account;
ALTER TABLE bulk_email_campaigns DROP COLUMN IF EXISTS service_account_id;

DROP TABLE IF EXISTS service_account_users;
DROP TRIGGER IF EXISTS update_email_service_accounts_updated_at ON email_service_accounts;
DROP TABLE IF EXISTS email_service_accounts;
