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
       ST_X(s.location::geometry) AS store_lng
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

DROP INDEX IF EXISTS idx_stores_name_trgm;
DROP INDEX IF EXISTS idx_offers_title_trgm;
DROP INDEX IF EXISTS idx_stores_embedding_hnsw;
DROP INDEX IF EXISTS idx_offers_embedding_hnsw;

ALTER TABLE stores DROP COLUMN IF EXISTS embedding_model;
ALTER TABLE stores DROP COLUMN IF EXISTS embedding;
ALTER TABLE offers DROP COLUMN IF EXISTS embedding_model;
ALTER TABLE offers DROP COLUMN IF EXISTS embedding;

DROP FUNCTION IF EXISTS fn_normalize_persian(text);
DROP EXTENSION IF EXISTS pg_trgm;
DROP EXTENSION IF EXISTS vector;
