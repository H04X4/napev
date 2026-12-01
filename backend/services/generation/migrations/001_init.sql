-- Occasions, genres, voices and moods shown in the app; edited from the admin panel.
CREATE TABLE catalog_items (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind        text        NOT NULL CHECK (kind IN ('occasion', 'genre', 'voice', 'mood')),
    slug        text        NOT NULL CHECK (slug ~ '^[a-z0-9_]{2,40}$'),
    title       text        NOT NULL,
    subtitle    text        NOT NULL DEFAULT '',
    emoji       text        NOT NULL DEFAULT '',
    prompt_hint text        NOT NULL DEFAULT '',
    color_from  text        NOT NULL DEFAULT '#8E8E93',
    color_to    text        NOT NULL DEFAULT '#636366',
    sort        int         NOT NULL DEFAULT 0,
    active      boolean     NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (kind, slug)
);

CREATE TABLE songs (
    id              uuid PRIMARY KEY,
    user_id         uuid        NOT NULL,
    status          text        NOT NULL CHECK (status IN ('queued', 'writing_lyrics', 'composing', 'ready', 'failed')),

    -- What the person asked for.
    occasion        text        NOT NULL,
    recipient_name  text        NOT NULL,
    relation        text        NOT NULL DEFAULT '',
    details         text        NOT NULL DEFAULT '',
    genre           text        NOT NULL,
    voice           text        NOT NULL,
    mood            text        NOT NULL,
    lyrics_source   text        NOT NULL DEFAULT 'ai' CHECK (lyrics_source IN ('ai', 'user')),

    -- What we made.
    title           text        NOT NULL DEFAULT '',
    lyrics          text        NOT NULL DEFAULT '',
    music_prompt    text        NOT NULL DEFAULT '',
    provider        text        NOT NULL DEFAULT '',
    provider_job_id text        NOT NULL DEFAULT '',
    audio_path      text        NOT NULL DEFAULT '',
    duration_sec    int         NOT NULL DEFAULT 0,
    color_from      text        NOT NULL DEFAULT '',
    color_to        text        NOT NULL DEFAULT '',
    quota_source    text        NOT NULL DEFAULT '',
    error           text        NOT NULL DEFAULT '',
    is_favorite     boolean     NOT NULL DEFAULT false,

    -- Worker bookkeeping.
    attempts        int         NOT NULL DEFAULT 0,
    locked_until    timestamptz,
    next_run_at     timestamptz NOT NULL DEFAULT now(),

    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    completed_at    timestamptz,
    deleted_at      timestamptz
);
CREATE INDEX songs_user_idx ON songs (user_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX songs_work_idx ON songs (next_run_at) WHERE status IN ('queued', 'writing_lyrics', 'composing');
CREATE INDEX songs_created_idx ON songs (created_at DESC);
