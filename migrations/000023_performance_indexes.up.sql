-- Targeted partial and composite indexes for hot catalogue, vendor dashboard, and admin activity queries.

CREATE INDEX IF NOT EXISTS idx_offers_store_active_pickup
    ON offers (store_id, pickup_end)
    WHERE deleted_at IS NULL AND status = 'active' AND quantity_available > 0;

CREATE INDEX IF NOT EXISTS idx_stores_approved_accepting
    ON stores (id)
    WHERE deleted_at IS NULL AND status = 'approved' AND accepts_orders;

CREATE INDEX IF NOT EXISTS idx_orders_store_created_at
    ON orders (store_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_orders_created_at_desc
    ON orders (created_at DESC, public_id DESC);

CREATE INDEX IF NOT EXISTS idx_store_status_history_created_at_desc
    ON store_status_history (created_at DESC);
