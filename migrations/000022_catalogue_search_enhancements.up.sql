-- Expand fn_normalize_persian to also normalize Persian (۰-۹) and Arabic-Indic (٠-٩) digits
-- to ASCII 0-9, and expose store_biography on eligible_offers for catalogue search.

CREATE OR REPLACE FUNCTION fn_normalize_persian(input text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT lower(trim(regexp_replace(
        replace(
            translate(
                input,
                U&'\064A\0649\0643\0629\200C\06F0\06F1\06F2\06F3\06F4\06F5\06F6\06F7\06F8\06F9\0660\0661\0662\0663\0664\0665\0666\0667\0668\0669',
                U&'\06CC\06CC\06A9\0647 01234567890123456789'
            ),
            U&'\200D', ''
        ),
        '\s+', ' ', 'g'
    )));
$$;

-- Append store_biography at the end of eligible_offers to preserve existing column order.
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
       o.embedding_model,
       s.biography AS store_biography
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
