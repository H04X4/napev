-- Everything here is editable from the admin panel.
CREATE TABLE settings (
    id               smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    free_daily_limit int         NOT NULL DEFAULT 2 CHECK (free_daily_limit BETWEEN 0 AND 50),
    timezone         text        NOT NULL DEFAULT 'Europe/Moscow',
    updated_at       timestamptz NOT NULL DEFAULT now()
);
INSERT INTO settings (id) VALUES (1);

CREATE TABLE packages (
    id            uuid PRIMARY KEY,
    title         text        NOT NULL,
    description   text        NOT NULL DEFAULT '',
    generations   int         NOT NULL CHECK (generations > 0),
    price_kopecks int         NOT NULL CHECK (price_kopecks >= 100),
    badge         text        NOT NULL DEFAULT '',
    active        boolean     NOT NULL DEFAULT true,
    sort          int         NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
INSERT INTO packages (id, title, description, generations, price_kopecks, sort)
VALUES ('019290a0-0000-7000-8000-000000000003', '3 песни', 'Когда бесплатные на сегодня закончились', 3, 2500, 10);

-- Purchased generations never expire.
CREATE TABLE wallets (
    user_id      uuid PRIMARY KEY,
    paid_credits int         NOT NULL DEFAULT 0 CHECK (paid_credits >= 0),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Free generations are counted per calendar day in settings.timezone.
CREATE TABLE daily_usage (
    user_id   uuid NOT NULL,
    day       date NOT NULL,
    free_used int  NOT NULL DEFAULT 0 CHECK (free_used >= 0),
    PRIMARY KEY (user_id, day)
);

-- A reservation is taken when a song is queued and released if generation fails.
CREATE TABLE reservations (
    generation_id uuid PRIMARY KEY,
    user_id       uuid        NOT NULL,
    source        text        NOT NULL CHECK (source IN ('free', 'paid')),
    day           date        NOT NULL,
    status        text        NOT NULL DEFAULT 'held' CHECK (status IN ('held', 'committed', 'released')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reservations_user_idx ON reservations (user_id, created_at DESC);

CREATE TABLE purchases (
    id                  uuid PRIMARY KEY,
    user_id             uuid        NOT NULL,
    package_id          uuid        NOT NULL REFERENCES packages (id),
    title               text        NOT NULL,
    generations         int         NOT NULL,
    amount_kopecks      int         NOT NULL,
    status              text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'succeeded', 'canceled')),
    provider            text        NOT NULL,
    provider_payment_id text        NOT NULL DEFAULT '',
    confirmation_url    text        NOT NULL DEFAULT '',
    created_at          timestamptz NOT NULL DEFAULT now(),
    paid_at             timestamptz
);
CREATE INDEX purchases_user_idx ON purchases (user_id, created_at DESC);
CREATE INDEX purchases_created_idx ON purchases (created_at DESC);
CREATE UNIQUE INDEX purchases_provider_payment_idx ON purchases (provider, provider_payment_id) WHERE provider_payment_id <> '';

-- Audit trail of every paid-credit change.
CREATE TABLE ledger (
    id         bigserial PRIMARY KEY,
    user_id    uuid        NOT NULL,
    delta      int         NOT NULL,
    reason     text        NOT NULL,
    ref        text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ledger_user_idx ON ledger (user_id, created_at DESC);
