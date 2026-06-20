-- db/migrations/030_bulk_email.down.sql
DROP TABLE IF EXISTS bulk_email_recipients;
DROP TABLE IF EXISTS bulk_email_campaigns;
DROP TABLE IF EXISTS bulk_email_settings;
