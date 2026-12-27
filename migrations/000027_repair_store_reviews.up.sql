-- Some databases applied migration 25 before migration 24 was published.
-- Recreate the migration-24 schema only where that table was skipped.
DO $$
BEGIN
    IF to_regclass('store_reviews') IS NULL THEN
        CREATE TABLE store_reviews (
            order_id   BIGINT      PRIMARY KEY,
            store_id   BIGINT      NOT NULL,
            public_id  UUID        NOT NULL UNIQUE DEFAULT gen_random_uuid(),
            rating     SMALLINT    NOT NULL CHECK (rating BETWEEN 1 AND 5),
            body       TEXT        NOT NULL DEFAULT '' CHECK (char_length(body) <= 2000),
            created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
            updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
            CONSTRAINT store_reviews_order_fkey
                FOREIGN KEY (order_id, store_id) REFERENCES orders (id, store_id) ON DELETE CASCADE
        );

        CREATE INDEX idx_store_reviews_listing ON store_reviews (store_id, created_at DESC, public_id DESC);

        CREATE TRIGGER trg_store_reviews_updated
            BEFORE UPDATE ON store_reviews
            FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();
    END IF;
END;
$$;
