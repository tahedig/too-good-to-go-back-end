-- Catalogue / store-offers / favorites-list query. pgx uses $n placeholders; here it is a PREPARE for testing.
-- $1 q (already normalized & escaped for LIKE and wrapped as %text%, or NULL)   $2 category ids smallint[]   $3 category kind
-- $4 price_min  $5 price_max  $6 pickup_from  $7 pickup_to  $8 excluded allergen codes text[]  $9 store public id
-- $10 lat  $11 lng  $12 sort: relevance|nearest|price_asc|price_desc|newest  $13 cursor sort_key  $14 cursor id
-- $15 user id (is_favorite)  $16 limit (service passes page size + 1 to detect "has more")  $17 radius km
-- $18 raw normalized query (for exact match & pg_trgm word_similarity, or NULL)  $19 query embedding vector(1536) (or NULL)
-- $20 query embedding model id ("provider:model", or NULL)  $21 prefix_like (normalized & escaped text%, or NULL)
-- $22 pickup_time_from (HH:MM in Asia/Tehran, or NULL)  $23 pickup_time_to (HH:MM in Asia/Tehran, or NULL)
PREPARE catalogue_search (text, smallint[], category_kind, bigint, bigint, timestamptz, timestamptz, text[], uuid,
                          float8, float8, text, bigint, bigint, bigint, int, float8, text, vector, text, text, time, time) AS
WITH vec_candidates AS (
    SELECT o.id, (1.0 - (o.embedding <=> $19)) AS vec_sim
    FROM offers o
    WHERE $19 IS NOT NULL
      AND o.deleted_at IS NULL
      AND o.status = 'active'
      AND o.embedding IS NOT NULL
      AND ($20 IS NULL OR o.embedding_model = $20)
    ORDER BY o.embedding <=> $19
    LIMIT 200
), base AS (
    SELECT e.*,
           fn_distance_m($10, $11, e.store_lat, e.store_lng) AS distance_m,
           (round(-(
               CASE
                   WHEN $18 IS NOT NULL AND fn_normalize_persian(e.title) = $18 THEN 1.00
                   WHEN $21 IS NOT NULL AND fn_normalize_persian(e.title) ILIKE $21 ESCAPE '\' THEN 0.75
                   WHEN $1  IS NOT NULL AND (fn_normalize_persian(e.category_name) ILIKE $1 ESCAPE '\' OR fn_normalize_persian(e.category_slug) ILIKE $1 ESCAPE '\') THEN 0.55
                   WHEN $1  IS NOT NULL AND fn_normalize_persian(e.store_name) ILIKE $1 ESCAPE '\' THEN 0.45
                   WHEN $1  IS NOT NULL AND (
                       fn_normalize_persian(e.title) ILIKE $1 ESCAPE '\'
                       OR fn_normalize_persian(COALESCE(e.description, '')) ILIKE $1 ESCAPE '\'
                       OR fn_normalize_persian(COALESCE(e.store_biography, '')) ILIKE $1 ESCAPE '\'
                   ) THEN 0.30
                   ELSE 0.0
               END
               + CASE WHEN $18 IS NOT NULL THEN
                   0.25 * GREATEST(
                       word_similarity($18, fn_normalize_persian(e.title)),
                       word_similarity($18, fn_normalize_persian(e.store_name)),
                       word_similarity($18, fn_normalize_persian(e.category_name)),
                       word_similarity($18, fn_normalize_persian(e.category_slug)),
                       word_similarity($18, fn_normalize_persian(COALESCE(e.description, ''))),
                       word_similarity($18, fn_normalize_persian(COALESCE(e.store_biography, '')))
                   )
                 ELSE 0.0 END
               + CASE WHEN vc.vec_sim IS NOT NULL THEN
                   0.35 * GREATEST(0.0, vc.vec_sim)
                 ELSE 0.0 END
           ) * 1000000))::bigint AS relevance_key
    FROM eligible_offers e
    LEFT JOIN vec_candidates vc ON vc.id = e.id
    WHERE ($1  IS NULL
           OR fn_normalize_persian(e.title) ILIKE $1 ESCAPE '\'
           OR fn_normalize_persian(e.store_name) ILIKE $1 ESCAPE '\'
           OR fn_normalize_persian(e.category_name) ILIKE $1 ESCAPE '\'
           OR fn_normalize_persian(e.category_slug) ILIKE $1 ESCAPE '\'
           OR fn_normalize_persian(COALESCE(e.description, '')) ILIKE $1 ESCAPE '\'
           OR fn_normalize_persian(COALESCE(e.store_biography, '')) ILIKE $1 ESCAPE '\'
           OR ($18 IS NOT NULL AND (
               word_similarity($18, fn_normalize_persian(e.title)) >= 0.30
               OR word_similarity($18, fn_normalize_persian(e.store_name)) >= 0.30
               OR word_similarity($18, fn_normalize_persian(e.category_name)) >= 0.30
               OR word_similarity($18, fn_normalize_persian(e.category_slug)) >= 0.30
               OR word_similarity($18, fn_normalize_persian(COALESCE(e.description, ''))) >= 0.25
               OR word_similarity($18, fn_normalize_persian(COALESCE(e.store_biography, ''))) >= 0.25
           ))
           OR (vc.id IS NOT NULL AND vc.vec_sim >= 0.25))
      AND ($2  IS NULL OR e.category_id = ANY($2))
      AND ($3  IS NULL OR e.category_kind = $3)
      AND ($4  IS NULL OR e.price >= $4)
      AND ($5  IS NULL OR e.price <= $5)
      AND ($6  IS NULL OR e.pickup_end   > $6)      -- delivery window overlaps the requested range
      AND ($7  IS NULL OR e.pickup_start < $7)
      AND ($22 IS NULL OR (e.pickup_end   AT TIME ZONE 'Asia/Tehran')::time > $22)
      AND ($23 IS NULL OR (e.pickup_start AT TIME ZONE 'Asia/Tehran')::time < $23)
      AND ($8  IS NULL OR NOT EXISTS (SELECT 1 FROM offer_allergens oa
                                      WHERE oa.offer_id = e.id AND oa.allergen_code = ANY($8)))
      AND ($9  IS NULL OR e.store_public_id = $9)
), keyed AS (
    SELECT b.*, CASE $12 WHEN 'nearest'    THEN b.distance_m
                         WHEN 'price_asc'  THEN b.price
                         WHEN 'price_desc' THEN -b.price
                         WHEN 'relevance'  THEN b.relevance_key
                         ELSE -b.id END AS sort_key           -- newest = highest id first
    FROM base b
    WHERE ($17 IS NULL OR b.distance_m <= $17 * 1000)
), counted AS (
    SELECT k.*, count(*) OVER ()::bigint AS total_count
    FROM keyed k
)
SELECT c.public_id, c.title, c.image_url, c.price, c.original_price, c.discount_percent, c.currency,
       c.quantity_available, c.pickup_start, c.pickup_end, c.category_slug, c.category_name,
       c.store_public_id, c.store_name, c.store_logo_url, c.distance_m, c.sort_key, c.id,
       EXISTS (SELECT 1 FROM favorite_offers f WHERE f.user_id = $15 AND f.offer_id = c.id) AS is_favorite,
       c.total_count
FROM counted c
WHERE ($13 IS NULL OR (c.sort_key, c.id) > ($13, $14))      -- keyset pagination: stable, no OFFSET
ORDER BY c.sort_key, c.id                                   -- id as final tie-breaker => stable order
LIMIT $16;
