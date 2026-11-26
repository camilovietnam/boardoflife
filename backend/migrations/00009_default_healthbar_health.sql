-- +goose Up
-- New health bars start at 5.0 of 10.
--
-- Unit reminder: healthbars.health is stored in HALF-POINTS (0..20), so
-- 10 half-points are 5.0 on the visible bar. The column DEFAULT is the single
-- source of truth for the starting value: the Go code inserts rows without a
-- health value and lets the database fill it in.
ALTER TABLE healthbars ALTER COLUMN health SET DEFAULT 10;

-- Give every existing user a bar for every section at the new default
-- (10 half-points = 5.0). DO NOTHING guarantees that bars which already
-- exist keep their current health and last_updated untouched. Keep the
-- section list in sync with the whitelist in internal/healthbars.
INSERT INTO healthbars (user_id, section, health, last_updated)
SELECT u.id, s.section, 10, now()
FROM users u
CROSS JOIN (VALUES ('books'), ('exercise'), ('learning'), ('mindfulness')) AS s (section)
ON CONFLICT (user_id, section) DO NOTHING;

-- +goose Down
-- Restores the previous column default (20 half-points = 10.0, full health).
--
-- The rows seeded by Up are deliberately left in place: once created they are
-- indistinguishable from bars users created or changed afterwards, and
-- deleting any of them could destroy real data. They are valid rows either way.
ALTER TABLE healthbars ALTER COLUMN health SET DEFAULT 20;
