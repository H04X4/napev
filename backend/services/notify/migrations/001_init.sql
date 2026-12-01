-- People who opened the app while signed in; broadcasts reach them.
CREATE TABLE subscribers (
    user_id       uuid PRIMARY KEY,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    push_enabled  boolean     NOT NULL DEFAULT false, -- system notifications allowed on the phone
    app_version   text        NOT NULL DEFAULT ''
);
CREATE INDEX subscribers_seen_idx ON subscribers (last_seen_at DESC);

-- Messages written in the admin panel for everyone.
CREATE TABLE broadcasts (
    id         uuid PRIMARY KEY,
    title      text        NOT NULL,
    body       text        NOT NULL,
    action     text        NOT NULL DEFAULT '',
    audience   int         NOT NULL DEFAULT 0, -- subscribers when it was sent
    created_by uuid,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX broadcasts_created_idx ON broadcasts (created_at DESC);

-- A person's inbox: automatic notifications and their copy of each broadcast.
CREATE TABLE notifications (
    id           uuid PRIMARY KEY,
    user_id      uuid        NOT NULL,
    kind         text        NOT NULL,
    title        text        NOT NULL,
    body         text        NOT NULL,
    action       text        NOT NULL DEFAULT '',
    ref          text        NOT NULL DEFAULT '',
    broadcast_id uuid REFERENCES broadcasts (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    delivered_at timestamptz,
    read_at      timestamptz
);
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC);
CREATE INDEX notifications_kind_idx ON notifications (kind, created_at DESC);
CREATE UNIQUE INDEX notifications_broadcast_idx ON notifications (broadcast_id, user_id) WHERE broadcast_id IS NOT NULL;
-- The same event (e.g. one payment) never notifies twice.
CREATE UNIQUE INDEX notifications_event_idx ON notifications (user_id, kind, ref) WHERE broadcast_id IS NULL AND ref <> '';
