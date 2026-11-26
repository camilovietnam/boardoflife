package exercise

import (
	"context"
	"database/sql"
	"time"
)

const sessionColumns = `id, type, session_date, created_at`

// SQLStore is the database/sql implementation of Store.
type SQLStore struct {
	db *sql.DB
}

func NewSQLStore(db *sql.DB) *SQLStore { return &SQLStore{db: db} }

func (s *SQLStore) Create(ctx context.Context, userID int64, d Draft) (Session, error) {
	const q = `
		INSERT INTO exercise_sessions (user_id, type, session_date)
		VALUES ($1, $2, $3)
		RETURNING ` + sessionColumns

	return scanSession(s.db.QueryRowContext(ctx, q, userID, d.Type, d.Date))
}

func (s *SQLStore) ListRange(ctx context.Context, userID int64, from, to time.Time) ([]Session, error) {
	const q = `
		SELECT ` + sessionColumns + `
		FROM exercise_sessions
		WHERE user_id = $1 AND session_date >= $2 AND session_date < $3
		ORDER BY session_date ASC, id ASC`

	rows, err := s.db.QueryContext(ctx, q, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := []Session{}
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

type rowScanner interface{ Scan(dest ...any) error }

func scanSession(row rowScanner) (Session, error) {
	var (
		s    Session
		date time.Time
	)
	if err := row.Scan(&s.ID, &s.Type, &date, &s.CreatedAt); err != nil {
		return Session{}, err
	}
	s.Date = date.Format(dateLayout)
	return s, nil
}
