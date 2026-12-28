ALTER TABLE store_comment_reports
    ADD COLUMN status      TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'reviewed', 'rejected')),
    ADD COLUMN review_note TEXT        NOT NULL DEFAULT '' CHECK (char_length(review_note) <= 2000),
    ADD COLUMN reviewed_by BIGINT      REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN reviewed_at TIMESTAMPTZ;

CREATE INDEX idx_store_comment_reports_status_created
    ON store_comment_reports (status, created_at DESC, public_id DESC);

CREATE INDEX idx_store_comment_reports_store_created
    ON store_comment_reports (store_public_id, created_at DESC, public_id DESC);

CREATE TABLE user_preferences (
    user_id                         BIGINT      PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    notifications_enabled           BOOLEAN     NOT NULL DEFAULT true,
    new_order_notifications_enabled BOOLEAN     NOT NULL DEFAULT true,
    pickup_reminders_enabled        BOOLEAN     NOT NULL DEFAULT true,
    updated_at                      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER trg_user_preferences_updated
    BEFORE UPDATE ON user_preferences
    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
