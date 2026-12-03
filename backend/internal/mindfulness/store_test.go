package mindfulness

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestSQLStateClassifiers(t *testing.T) {
	fk := fmt.Errorf("delete: %w", &pgconn.PgError{Code: "23503"})
	unique := fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505"})

	for _, tc := range []struct {
		name         string
		err          error
		fk, isUnique bool
	}{
		{"foreign key", fk, true, false},
		{"unique", unique, false, true},
		{"other pg error", &pgconn.PgError{Code: "40001"}, false, false},
		{"plain error", errors.New("boom"), false, false},
		{"nil", nil, false, false},
	} {
		if got := isForeignKeyViolation(tc.err); got != tc.fk {
			t.Errorf("%s: isForeignKeyViolation = %v", tc.name, got)
		}
		if got := isUniqueViolation(tc.err); got != tc.isUnique {
			t.Errorf("%s: isUniqueViolation = %v", tc.name, got)
		}
	}
}

// The delete race: the count check saw no sessions, a session was logged,
// then the RESTRICT foreign key refused the delete. It must become the same
// 409 error as the count check, never a 500.
func TestMapDeleteErrorTurnsForeignKeyViolationIntoInUse(t *testing.T) {
	fk := &pgconn.PgError{Code: "23503"}

	err := mapDeleteError(fmt.Errorf("exec: %w", fk), func() (int, error) { return 2, nil })
	var inUse *InUseError
	if !errors.As(err, &inUse) || inUse.SessionCount != 2 {
		t.Fatalf("err = %v, want *InUseError with 2 sessions", err)
	}

	boom := errors.New("count failed")
	if err := mapDeleteError(fk, func() (int, error) { return 0, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the count error", err)
	}

	other := errors.New("connection reset")
	counted := false
	err = mapDeleteError(other, func() (int, error) { counted = true; return 0, nil })
	if !errors.Is(err, other) || counted {
		t.Fatalf("err = %v counted = %v, want the error untouched", err, counted)
	}
}

// The handler answers an *InUseError from the store with the 409 body, even
// when it was produced by the race path.
func TestRaceInUseErrorIsA409(t *testing.T) {
	env := newEnv(&fakeHealth{})
	racy := &racyStore{memStore: env.store}
	api := apiFor(racy, &fakeHealth{})
	ty := typeNamed(t, env.api, "1", "Meditation")

	rec := do(t, api, "1", "DELETE", fmt.Sprintf("%s/%d", typesPath, ty.ID), "")
	if rec.Code != 409 {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	body := decode[errorBody](t, rec)
	if body.SessionCount == nil || *body.SessionCount != 1 {
		t.Fatalf("body = %+v", body)
	}
}

// racyStore reports the FK-mapped error on delete, as SQLStore does when a
// session sneaks in between the count and the delete.
type racyStore struct{ *memStore }

func (racyStore) DeleteType(_ context.Context, _, _ int64) error {
	return mapDeleteError(&pgconn.PgError{Code: "23503"}, func() (int, error) { return 1, nil })
}
