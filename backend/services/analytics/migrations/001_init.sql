-- Append-only product events from services and the app.
CREATE TABLE events (
    id          bigserial PRIMARY KEY,
    type        text        NOT NULL,
    user_id     uuid,
    device_id   text        NOT NULL DEFAULT '',
    props       jsonb       NOT NULL DEFAULT '{}',
    occurred_at timestamptz NOT NULL DEFAULT now(),
    received_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX events_type_time_idx ON events (type, occurred_at);
CREATE INDEX events_time_idx ON events (occurred_at);
CREATE INDEX events_user_time_idx ON events (user_id, occurred_at) WHERE user_id IS NOT NULL;
