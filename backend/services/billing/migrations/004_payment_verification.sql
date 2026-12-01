-- How each purchase was confirmed, so a payment can be traced to the YooMoney operation.
ALTER TABLE purchases ADD COLUMN IF NOT EXISTS provider_operation_id text NOT NULL DEFAULT '';
ALTER TABLE purchases ADD COLUMN IF NOT EXISTS paid_kopecks int;
ALTER TABLE purchases ADD COLUMN IF NOT EXISTS received_kopecks int;
ALTER TABLE purchases ADD COLUMN IF NOT EXISTS confirmed_by text NOT NULL DEFAULT '';
-- One incoming transfer can never pay for two purchases.
CREATE UNIQUE INDEX IF NOT EXISTS purchases_operation_idx
    ON purchases (provider, provider_operation_id) WHERE provider_operation_id <> '';
CREATE INDEX IF NOT EXISTS purchases_pending_idx ON purchases (provider, created_at) WHERE status = 'pending';

-- The HTTP-notification secret can be entered in the admin panel (stored sealed).
ALTER TABLE settings ADD COLUMN IF NOT EXISTS yoomoney_notification_secret text NOT NULL DEFAULT '';

-- Journal of notifications, automatic checks and wallet changes for the admin panel.
CREATE TABLE IF NOT EXISTS payment_events (
    id             bigserial PRIMARY KEY,
    provider       text        NOT NULL,
    kind           text        NOT NULL,
    result         text        NOT NULL,
    purchase_id    uuid,
    operation_id   text        NOT NULL DEFAULT '',
    amount_kopecks int,
    message        text        NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS payment_events_created_idx ON payment_events (created_at DESC);
CREATE INDEX IF NOT EXISTS payment_events_kind_idx ON payment_events (kind, created_at DESC);
