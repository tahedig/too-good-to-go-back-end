DROP TABLE IF EXISTS user_preferences;

DROP INDEX IF EXISTS idx_store_comment_reports_store_created;
DROP INDEX IF EXISTS idx_store_comment_reports_status_created;

ALTER TABLE store_comment_reports
    DROP COLUMN IF EXISTS reviewed_at,
    DROP COLUMN IF EXISTS reviewed_by,
    DROP COLUMN IF EXISTS review_note,
    DROP COLUMN IF EXISTS status;
