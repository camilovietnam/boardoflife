package mindfulness

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// SQLSTATE codes the store translates into domain errors.
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

func hasPgCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

// isUniqueViolation: the case-insensitive (user_id, lower(name)) index fired.
func isUniqueViolation(err error) bool { return hasPgCode(err, pgUniqueViolation) }

// isForeignKeyViolation: a type was deleted while sessions reference it.
func isForeignKeyViolation(err error) bool { return hasPgCode(err, pgForeignKeyViolation) }

const (
	// sessionCountSQL counts the sessions of the type the query is about.
	sessionCountSQL = `(SELECT count(*) FROM mindfulness_sessions s WHERE s.type_id = mindfulness_types.id)`

	typeColumns = `id, name, kind, icon, ` + sessionCountSQL + `, created_at`
)

// SQLStore is the database/sql implementation of Store.
type SQLStore struct {
	db *sql.DB
}

func NewSQLStore(db *sql.DB) *SQLStore { return &SQLStore{db: db} }

func (s *SQLStore) SeedDefaults(ctx context.Context, userID int64) error {
	// Fast path for every call after the first.
	const seededQ = `SELECT EXISTS (SELECT 1 FROM mindfulness_seeded_users WHERE user_id = $1)`
	var seeded bool
	if err := s.db.QueryRowContext(ctx, seededQ, userID).Scan(&seeded); err != nil || seeded {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// The marker row is the lock: a concurrent first access waits here for
	// the other transaction to commit, then finds the row and seeds nothing.
	const markQ = `INSERT INTO mindfulness_seeded_users (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`
	res, err := tx.ExecContext(ctx, markQ, userID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return nil
	}

	// DO NOTHING keeps a type the user created with a default's name before
	// the first list (impossible through the handler, harmless here).
	const insertQ = `
		INSERT INTO mindfulness_types (user_id, name, kind, icon)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id, lower(name)) DO NOTHING`
	for _, d := range DefaultTypes {
		if _, err := tx.ExecContext(ctx, insertQ, userID, d.Name, d.Kind, d.Icon); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLStore) ListTypes(ctx context.Context, userID int64) ([]Type, error) {
	const q = `SELECT ` + typeColumns + ` FROM mindfulness_types WHERE user_id = $1 ORDER BY id ASC`

	rows, err := s.db.QueryContext(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	types := []Type{}
	for rows.Next() {
		t, err := scanType(rows)
		if err != nil {
			return nil, err
		}
		types = append(types, t)
	}
	return types, rows.Err()
}

func (s *SQLStore) CreateType(ctx context.Context, userID int64, d TypeDraft) (Type, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Type{}, err
	}
	defer tx.Rollback()

	// Serialize this user's creates so concurrent requests cannot slip past
	// the cap. NO KEY UPDATE does not block rows that merely reference the
	// user.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
		return Type{}, err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM mindfulness_types WHERE user_id = $1`, userID).Scan(&count); err != nil {
		return Type{}, err
	}
	if count >= maxTypes {
		return Type{}, ErrTypeLimit
	}

	const q = `
		INSERT INTO mindfulness_types (user_id, name, kind, icon)
		VALUES ($1, $2, $3, $4)
		RETURNING ` + typeColumns
	t, err := scanType(tx.QueryRowContext(ctx, q, userID, d.Name, d.Kind, d.Icon))
	if isUniqueViolation(err) {
		return Type{}, ErrDuplicateName
	}
	if err != nil {
		return Type{}, err
	}
	return t, tx.Commit()
}

func (s *SQLStore) UpdateType(ctx context.Context, userID, id int64, d TypeDraft) (Type, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Type{}, err
	}
	defer tx.Rollback()

	// The row lock conflicts with the key-share lock a concurrent session
	// insert takes on its type, so no session can appear between the count
	// below and the update.
	var kind string
	err = tx.QueryRowContext(ctx,
		`SELECT kind FROM mindfulness_types WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return Type{}, ErrNotFound
	}
	if err != nil {
		return Type{}, err
	}
	if kind != d.Kind {
		var n int
		err := tx.QueryRowContext(ctx,
			`SELECT count(*) FROM mindfulness_sessions WHERE type_id = $1`, id).Scan(&n)
		if err != nil {
			return Type{}, err
		}
		if n > 0 {
			return Type{}, &InUseError{SessionCount: n}
		}
	}

	const q = `
		UPDATE mindfulness_types
		SET name = $3, kind = $4, icon = $5
		WHERE id = $1 AND user_id = $2
		RETURNING ` + typeColumns
	t, err := scanType(tx.QueryRowContext(ctx, q, id, userID, d.Name, d.Kind, d.Icon))
	if isUniqueViolation(err) {
		return Type{}, ErrDuplicateName
	}
	if err != nil {
		return Type{}, err
	}
	return t, tx.Commit()
}

func (s *SQLStore) DeleteType(ctx context.Context, userID, id int64) error {
	// Count first: it distinguishes "not found" from "in use" and supplies
	// the session_count of the 409.
	const countQ = `
		SELECT (SELECT count(*) FROM mindfulness_sessions WHERE type_id = t.id)
		FROM mindfulness_types t WHERE t.id = $1 AND t.user_id = $2`
	var n int
	err := s.db.QueryRowContext(ctx, countQ, id, userID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if n > 0 {
		return &InUseError{SessionCount: n}
	}

	res, err := s.db.ExecContext(ctx, `DELETE FROM mindfulness_types WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return mapDeleteError(err, func() (int, error) {
			var n int
			err := s.db.QueryRowContext(ctx,
				`SELECT count(*) FROM mindfulness_sessions WHERE type_id = $1`, id).Scan(&n)
			return n, err
		})
	}
	if rows, err := res.RowsAffected(); err != nil {
		return err
	} else if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// mapDeleteError turns a foreign key violation of the delete (a session was
// logged between the count check and the delete; the RESTRICT key is the
// real guard) into the same *InUseError the count check returns, so a race
// can never surface as a 500. Any other error passes through unchanged.
func mapDeleteError(err error, countSessions func() (int, error)) error {
	if !isForeignKeyViolation(err) {
		return err
	}
	n, countErr := countSessions()
	if countErr != nil {
		return countErr
	}
	return &InUseError{SessionCount: n}
}

func (s *SQLStore) CreateSession(ctx context.Context, userID int64, d SessionDraft) (Session, error) {
	// FOR KEY SHARE locks the type for the insert and waits for a concurrent
	// kind change, so the kind returned (which decides the health effect) is
	// the one the session is stored under.
	const q = `
		WITH t AS (
			SELECT id, name, kind, icon FROM mindfulness_types
			WHERE id = $2 AND user_id = $1
			FOR KEY SHARE
		), ins AS (
			INSERT INTO mindfulness_sessions (user_id, type_id, session_date, note)
			SELECT $1, t.id, $3, $4 FROM t
			RETURNING id, type_id, session_date, note, created_at
		)
		SELECT ins.id, ins.type_id, t.name, t.kind, t.icon, ins.session_date, ins.note, ins.created_at
		FROM ins JOIN t ON t.id = ins.type_id`

	session, err := scanSession(s.db.QueryRowContext(ctx, q, userID, d.TypeID, d.Date, d.Note))
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrUnknownType
	}
	return session, err
}

func (s *SQLStore) ListSessions(ctx context.Context, userID int64, from, to time.Time) ([]Session, error) {
	const q = `
		SELECT s.id, s.type_id, t.name, t.kind, t.icon, s.session_date, s.note, s.created_at
		FROM mindfulness_sessions s
		JOIN mindfulness_types t ON t.id = s.type_id
		WHERE s.user_id = $1 AND s.session_date >= $2 AND s.session_date < $3
		ORDER BY s.session_date ASC, s.id ASC`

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

func scanType(row rowScanner) (Type, error) {
	var t Type
	err := row.Scan(&t.ID, &t.Name, &t.Kind, &t.Icon, &t.SessionCount, &t.CreatedAt)
	return t, err
}

func scanSession(row rowScanner) (Session, error) {
	var (
		s    Session
		date time.Time
		note sql.NullString
	)
	err := row.Scan(&s.ID, &s.TypeID, &s.TypeName, &s.Kind, &s.Icon, &date, &note, &s.CreatedAt)
	if err != nil {
		return Session{}, err
	}
	s.Date = date.Format(dateLayout)
	if note.Valid {
		s.Note = &note.String
	}
	return s, nil
}
