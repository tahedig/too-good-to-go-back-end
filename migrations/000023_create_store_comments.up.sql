CREATE TABLE store_comments (
    public_id  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    store_id   BIGINT      NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    author_id  BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    body       TEXT        NOT NULL CHECK (char_length(btrim(body)) BETWEEN 1 AND 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_store_comments_listing ON store_comments (store_id, created_at DESC, public_id DESC);
CREATE INDEX idx_store_comments_author ON store_comments (author_id);

CREATE TRIGGER trg_store_comments_updated
    BEFORE UPDATE ON store_comments
    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
