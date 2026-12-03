-- +goose Up
-- Mindfulness: user-managed event types and a log of events.

-- Event types belong to one user and are freely editable.
--
-- kind is a CHECK (the whole logic of the health bar hangs on it and a new
-- kind would need new code anyway). icon is deliberately NOT a CHECK: the Go
-- whitelist (internal/mindfulness) is the single source of truth, like the
-- healthbars sections, so adding an icon the frontend can draw needs no
-- migration. Names are unique per user regardless of case.
CREATE TABLE mindfulness_types (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 60),
    kind       TEXT        NOT NULL CHECK (kind IN ('positive', 'negative')),
    icon       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX mindfulness_types_user_name_idx ON mindfulness_types (user_id, lower(name));

-- One row per logged event.
--
-- session_date is the calendar day the USER says the event happened, in
-- THEIR local time, as sent by the client. created_at is only the server
-- timestamp of the insert (UTC instant): deriving the day from it would put
-- an evening event in Tokyo or California on the wrong calendar day.
--
-- A type that has sessions can never be deleted (RESTRICT): history and the
-- health points it already granted or removed must stay explainable.
CREATE TABLE mindfulness_sessions (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type_id      BIGINT      NOT NULL REFERENCES mindfulness_types (id) ON DELETE RESTRICT,
    session_date DATE        NOT NULL,
    note         TEXT        CHECK (char_length(note) <= 500),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX mindfulness_sessions_user_date_idx ON mindfulness_sessions (user_id, session_date);
CREATE INDEX mindfulness_sessions_type_idx ON mindfulness_sessions (type_id);

-- Default types are seeded EXACTLY ONCE per user, and never again.
--
-- "Seed when the user has no types" would resurrect the defaults for someone
-- who deliberately deleted every type, and "seed when a default is missing"
-- would resurrect each deleted one. So the fact that a user was seeded is
-- recorded in its own row: the backend seeds on the first access to the
-- types (list or create) inside one transaction that first runs
--   INSERT INTO mindfulness_seeded_users ... ON CONFLICT DO NOTHING
-- and only inserts the defaults when that insert actually added the row.
-- A concurrent first access blocks on the primary key until the first
-- transaction commits, then inserts nothing, so the defaults cannot be
-- doubled. Users created after this migration (including the bootstrap
-- admin on a fresh database) are handled by the same code path, since
-- there is no user-creation hook to rely on.
CREATE TABLE mindfulness_seeded_users (
    user_id   BIGINT      PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    seeded_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Seed every user that exists right now and mark them as seeded. Keep the
-- list in sync with DefaultTypes in internal/mindfulness. ON CONFLICT makes
-- it safe to re-run.
INSERT INTO mindfulness_types (user_id, name, kind, icon)
SELECT u.id, d.name, d.kind, d.icon
FROM users u
CROSS JOIN (VALUES
    (1, 'Meditation',        'positive', 'lotus'),
    (2, 'Phone downtime',    'positive', 'phone_off'),
    (3, 'Hiking in nature',  'positive', 'mountain'),
    (4, 'Socializing',       'positive', 'people'),
    (5, 'Fit of anger',      'negative', 'flame')
) AS d (position, name, kind, icon)
ORDER BY u.id, d.position
ON CONFLICT (user_id, lower(name)) DO NOTHING;

INSERT INTO mindfulness_seeded_users (user_id)
SELECT id FROM users
ON CONFLICT (user_id) DO NOTHING;

-- +goose Down
-- Destructive by nature: drops every mindfulness type and logged event.
DROP TABLE mindfulness_seeded_users;
DROP TABLE mindfulness_sessions;
DROP TABLE mindfulness_types;
