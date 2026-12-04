ALTER TABLE payout_requests
    ADD COLUMN IF NOT EXISTS account_holder TEXT;
