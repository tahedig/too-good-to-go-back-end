DROP TRIGGER IF EXISTS trg_orders_notification ON orders;
DROP FUNCTION IF EXISTS fn_enqueue_order_notification();
DROP TABLE IF EXISTS account_notifications;
DROP TABLE IF EXISTS notification_jobs;
