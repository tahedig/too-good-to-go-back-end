-- Idempotently ensure hybrid semantic search schema exists even on databases
-- that previously recorded version 17 from 000017_admin_panel before renumbering.
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE OR REPLACE FUNCTION fn_normalize_persian(input text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT lower(trim(regexp_replace(
        replace(
            translate(input, U&'\064A\0649\0643\0629\200C', U&'\06CC\06CC\06A9\0647 '),
            U&'\200D', ''
        ),
        '\s+', ' ', 'g'
    )));
$$;

ALTER TABLE offers
    ADD COLUMN IF NOT EXISTS embedding vector(1536),
    ADD COLUMN IF NOT EXISTS embedding_model text;

ALTER TABLE stores
    ADD COLUMN IF NOT EXISTS embedding vector(1536),
    ADD COLUMN IF NOT EXISTS embedding_model text;

CREATE INDEX IF NOT EXISTS idx_offers_embedding_hnsw
    ON offers USING hnsw (embedding vector_cosine_ops)
    WHERE deleted_at IS NULL AND status = 'active' AND embedding IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_stores_embedding_hnsw
    ON stores USING hnsw (embedding vector_cosine_ops)
    WHERE deleted_at IS NULL AND embedding IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_offers_title_trgm
    ON offers USING gin (fn_normalize_persian(title) gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_stores_name_trgm
    ON stores USING gin (fn_normalize_persian(name) gin_trgm_ops);

CREATE OR REPLACE VIEW eligible_offers AS
SELECT o.id, o.public_id, o.store_id, COALESCE(o.category_id, s.category_id) AS category_id,
       c.name_fa AS category_name, c.slug AS category_slug, c.kind AS category_kind,
       o.title, o.description, o.image_url,
       o.original_price, o.discount_price AS price, o.currency, o.quantity_available,
       o.pickup_start, o.pickup_end, o.cancellation_deadline, o.created_at,
       o.discount_percent::int AS discount_percent,
       s.public_id AS store_public_id, s.name AS store_name, s.logo_url AS store_logo_url,
       s.district  AS store_district,
       ST_Y(s.location::geometry) AS store_lat,
       ST_X(s.location::geometry) AS store_lng,
       o.embedding,
       o.embedding_model
FROM offers o
JOIN stores s     ON s.id = o.store_id
JOIN categories c ON c.id = COALESCE(o.category_id, s.category_id)
WHERE o.deleted_at IS NULL
  AND o.status = 'active'
  AND o.quantity_available > 0
  AND o.pickup_end > now()
  AND s.deleted_at IS NULL
  AND s.status = 'approved'
  AND s.accepts_orders
  AND c.is_active;
