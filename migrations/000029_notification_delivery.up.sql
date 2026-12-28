CREATE TABLE notification_jobs (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('new_order_notifications', 'pickup_reminders')),
    finished_at TIMESTAMPTZ,
    delivered BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, order_id, kind)
);
CREATE INDEX notification_jobs_pending ON notification_jobs(id) WHERE finished_at IS NULL;

CREATE TABLE account_notifications (
    public_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, order_id, kind)
);
CREATE INDEX account_notifications_listing ON account_notifications(user_id, created_at DESC, public_id DESC);

CREATE FUNCTION fn_enqueue_order_notification() RETURNS TRIGGER AS $$
BEGIN
    IF NEW.status NOT IN ('paid', 'ready') THEN
        RETURN NEW;
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF OLD.status <> 'pending_payment' THEN
            RETURN NEW;
        END IF;
    END IF;
    INSERT INTO notification_jobs (user_id, order_id, kind)
    SELECT v.owner_user_id, NEW.id, 'new_order_notifications'
    FROM stores s JOIN vendors v ON v.id = s.vendor_id
    WHERE s.id = NEW.store_id
    ON CONFLICT (user_id, order_id, kind) DO NOTHING;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_orders_notification
AFTER INSERT OR UPDATE OF status ON orders
FOR EACH ROW EXECUTE FUNCTION fn_enqueue_order_notification();
