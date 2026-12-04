ALTER TABLE subscription_plans ADD COLUMN IF NOT EXISTS description TEXT;

ALTER TABLE vendors ADD COLUMN IF NOT EXISTS public_id UUID;
UPDATE vendors SET public_id=gen_random_uuid() WHERE public_id IS NULL;
ALTER TABLE vendors ALTER COLUMN public_id SET NOT NULL;
ALTER TABLE vendors ALTER COLUMN public_id SET DEFAULT gen_random_uuid();
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'vendors_public_id_key') THEN
        ALTER TABLE vendors ADD CONSTRAINT vendors_public_id_key UNIQUE (public_id);
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS category_commission_overrides (
    category_id SMALLINT PRIMARY KEY REFERENCES categories(id) ON DELETE CASCADE,
    commission_rate NUMERIC(5,2) NOT NULL,
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT category_commission_rate_chk CHECK (commission_rate BETWEEN 0 AND 100)
);

DROP TRIGGER IF EXISTS trg_category_commission_overrides_updated ON category_commission_overrides;
CREATE TRIGGER trg_category_commission_overrides_updated
    BEFORE UPDATE ON category_commission_overrides
    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();

DO $$ BEGIN
    CREATE TYPE ticket_status AS ENUM ('open', 'in_progress', 'resolved');
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS support_tickets (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT gen_random_uuid(),
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject TEXT NOT NULL,
    body TEXT NOT NULL,
    status ticket_status NOT NULL DEFAULT 'open',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ,
    CONSTRAINT support_tickets_public_id_key UNIQUE (public_id),
    CONSTRAINT support_tickets_subject_chk CHECK (length(btrim(subject)) > 0),
    CONSTRAINT support_tickets_body_chk CHECK (length(btrim(body)) > 0)
);
CREATE INDEX IF NOT EXISTS idx_support_tickets_status_created ON support_tickets(status, created_at DESC);

DROP TRIGGER IF EXISTS trg_support_tickets_updated ON support_tickets;
CREATE TRIGGER trg_support_tickets_updated
    BEFORE UPDATE ON support_tickets
    FOR EACH ROW EXECUTE FUNCTION fn_set_updated_at();

CREATE TABLE IF NOT EXISTS support_ticket_messages (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ticket_id BIGINT NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
    author_user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    author_type actor_type NOT NULL,
    body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT support_ticket_messages_body_chk CHECK (length(btrim(body)) > 0)
);
CREATE INDEX IF NOT EXISTS idx_support_ticket_messages_ticket ON support_ticket_messages(ticket_id, created_at);

CREATE TABLE IF NOT EXISTS admin_activity_log (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    public_id UUID NOT NULL DEFAULT gen_random_uuid(),
    admin_user_id BIGINT NOT NULL REFERENCES users(id),
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    details JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip TEXT,
    user_agent TEXT,
    request_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT admin_activity_log_public_id_key UNIQUE (public_id)
);
CREATE INDEX IF NOT EXISTS idx_admin_activity_created ON admin_activity_log(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_admin_activity_admin ON admin_activity_log(admin_user_id);

CREATE INDEX IF NOT EXISTS idx_orders_completed_at ON orders(completed_at) WHERE completed_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_users_search ON users(full_name, phone);
CREATE INDEX IF NOT EXISTS idx_offers_status_deleted ON offers(status, deleted_at);

INSERT INTO platform_settings (key, value, description) VALUES
    ('support_phone', '"+982100000000"', 'Admin support phone'),
    ('cancel_window_hours', '24', 'Reservation cancellation window in hours'),
    ('maintenance_mode', 'false', 'Store maintenance mode flag')
ON CONFLICT (key) DO NOTHING;
