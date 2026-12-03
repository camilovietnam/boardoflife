package healthbars

import (
	"context"
	"database/sql"
	"time"
)

// SQLStore is the database/sql implementation of Store.
type SQLStore struct {
	db *sql.DB
}

func NewSQLStore(db *sql.DB) *SQLStore { return &SQLStore{db: db} }

// ensureBar creates the bar when missing. It leaves out the health column on
// purpose: the column DEFAULT is the single source of the starting value.
func (s *SQLStore) ensureBar(ctx context.Context, userID int64, section string) error {
	const q = `
		INSERT INTO healthbars (user_id, section)
		VALUES ($1, $2)
		ON CONFLICT (user_id, section) DO NOTHING`
	_, err := s.db.ExecContext(ctx, q, userID, section)
	return err
}

func (s *SQLStore) Get(ctx context.Context, userID int64, section string) (Record, error) {
	if err := s.ensureBar(ctx, userID, section); err != nil {
		return Record{}, err
	}

	const query = `SELECT health, last_updated FROM healthbars WHERE user_id = $1 AND section = $2`
	var r Record
	err := s.db.QueryRowContext(ctx, query, userID, section).Scan(&r.HalfPoints, &r.LastUpdated)
	return r, err
}

func (s *SQLStore) Set(ctx context.Context, userID int64, section string, halfPoints int) (Record, error) {
	const q = `
		INSERT INTO healthbars (user_id, section, health)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, section)
		DO UPDATE SET health = EXCLUDED.health, last_updated = now()
		RETURNING health, last_updated`
	var r Record
	err := s.db.QueryRowContext(ctx, q, userID, section, halfPoints).Scan(&r.HalfPoints, &r.LastUpdated)
	return r, err
}

func (s *SQLStore) AddHealth(ctx context.Context, userID int64, section string, delta int) (Record, error) {
	// A missing bar is first created at the default and the delta is applied
	// on top of it, so the gain is never lost nor does it jump to full health.
	if err := s.ensureBar(ctx, userID, section); err != nil {
		return Record{}, err
	}

	const q = `
		UPDATE healthbars
		SET health       = GREATEST(0, LEAST($3::int, health + $4::int)),
		    last_updated = CASE WHEN $4::int > 0 THEN now() ELSE last_updated END
		WHERE user_id = $1 AND section = $2
		RETURNING health, last_updated`
	var r Record
	err := s.db.QueryRowContext(ctx, q, userID, section, maxHalfPoints, delta).
		Scan(&r.HalfPoints, &r.LastUpdated)
	return r, err
}

// decaySteps is the SQL twin of DecaySteps: whole timeouts elapsed between
// last_updated and $1, with $2 being the timeout in microseconds. It is
// repeated inline (rather than computed in a CTE) so that a concurrent
// instance blocked on the same row re-evaluates it against the freshly
// committed last_updated and finds nothing left to do.
const decaySteps = `floor(extract(epoch FROM ($1::timestamptz - last_updated)) * 1000000 / $2::bigint)`

func (s *SQLStore) Decay(ctx context.Context, now time.Time, timeout time.Duration) (int, error) {
	const q = `
		UPDATE healthbars
		SET health       = GREATEST(0, health - ` + decaySteps + `),
		    last_updated = last_updated + (` + decaySteps + ` * $2::bigint) * interval '1 microsecond'
		WHERE health > 0
		  AND last_updated <= $1::timestamptz - $2::bigint * interval '1 microsecond'`
	res, err := s.db.ExecContext(ctx, q, now, timeout.Microseconds())
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
