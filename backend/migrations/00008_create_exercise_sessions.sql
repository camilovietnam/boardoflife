-- +goose Up
-- One row per logged exercise session. Several sessions on the same day are
-- allowed (weights and swimming, or two of the same type).
--
-- session_date is the calendar day the USER says the session happened, in
-- THEIR local time, as sent by the client. created_at is only the server
-- timestamp of the insert (UTC instant): deriving the day from it would put
-- an evening session in Tokyo or California on the wrong calendar day.
--
-- The allowed types are a CHECK constraint here and a whitelist in Go; a new
-- type needs a migration that widens the constraint.
CREATE TABLE exercise_sessions (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type         TEXT        NOT NULL CHECK (type IN ('weight_training', 'swimming')),
    session_date DATE        NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX exercise_sessions_user_date_idx ON exercise_sessions (user_id, session_date);

-- +goose Down
DROP TABLE exercise_sessions;
