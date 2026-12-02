DROP TABLE IF EXISTS admin_activity_log;
DROP TABLE IF EXISTS support_ticket_messages;
DROP TABLE IF EXISTS support_tickets;
DROP TYPE IF EXISTS ticket_status;

DROP INDEX IF EXISTS idx_offers_status_deleted;
DROP INDEX IF EXISTS idx_users_search;
DROP INDEX IF EXISTS idx_orders_completed_at;

DELETE FROM platform_settings WHERE key IN ('support_phone', 'cancel_window_hours', 'maintenance_mode');
DROP TABLE IF EXISTS category_commission_overrides;
ALTER TABLE vendors DROP CONSTRAINT IF EXISTS vendors_public_id_key;
ALTER TABLE vendors DROP COLUMN IF EXISTS public_id;
ALTER TABLE subscription_plans DROP COLUMN IF EXISTS description;
