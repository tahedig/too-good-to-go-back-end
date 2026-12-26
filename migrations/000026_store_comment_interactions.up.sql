CREATE TABLE store_comment_likes (
    comment_id UUID   NOT NULL REFERENCES store_comments(public_id) ON DELETE CASCADE,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (comment_id, user_id)
);

CREATE INDEX idx_store_comment_likes_user ON store_comment_likes (user_id);

CREATE TABLE store_comment_replies (
    comment_id UUID        PRIMARY KEY REFERENCES store_comments(public_id) ON DELETE CASCADE,
    body       TEXT        NOT NULL CHECK (char_length(btrim(body)) BETWEEN 1 AND 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER trg_store_comment_replies_updated
    BEFORE UPDATE ON store_comment_replies
    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();

-- A moderation record retains the comment as it appeared when the report was filed.
CREATE TABLE store_comment_reports (
    public_id       UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    comment_id      UUID        NOT NULL,
    store_public_id UUID        NOT NULL,
    reporter_id     UUID        NOT NULL,
    comment_body    TEXT        NOT NULL,
    reason          TEXT        NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (comment_id, reporter_id)
);
