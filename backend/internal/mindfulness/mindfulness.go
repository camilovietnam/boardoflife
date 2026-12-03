// Package mindfulness implements the per-user mindfulness area: editable
// event types (positive or negative) and a log of events, together with the
// validation rules, the persistence port and the HTTP handlers.
package mindfulness

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"boardoflife/backend/internal/calendar"
)

// Kinds of event type.
const (
	KindPositive = "positive"
	KindNegative = "negative"
)

const (
	dateLayout = calendar.DateLayout

	maxNameLen  = 60
	maxNoteLen  = 500
	maxTypes    = 50
	defaultIcon = "heart"
)

// icons is the whitelist of icon keys; the frontend draws one SVG per key.
// It is the single source of truth: the database does not constrain icons.
var icons = []string{
	"lotus", "phone_off", "mountain", "people", "flame", "heart",
	"sun", "moon", "leaf", "water", "music", "cloud",
}

// ValidKind reports whether k is a known kind.
func ValidKind(k string) bool { return k == KindPositive || k == KindNegative }

// ValidIcon reports whether i is a whitelisted icon key.
func ValidIcon(i string) bool { return slices.Contains(icons, i) }

// DefaultTypes are given to every user exactly once, on first access. Keep
// them in sync with the seeding INSERT in migration 00010.
var DefaultTypes = []TypeDraft{
	{Name: "Meditation", Kind: KindPositive, Icon: "lotus"},
	{Name: "Phone downtime", Kind: KindPositive, Icon: "phone_off"},
	{Name: "Hiking in nature", Kind: KindPositive, Icon: "mountain"},
	{Name: "Socializing", Kind: KindPositive, Icon: "people"},
	{Name: "Fit of anger", Kind: KindNegative, Icon: "flame"},
}

// Type is an event type as exposed over the API.
type Type struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Kind         string    `json:"kind"`
	Icon         string    `json:"icon"`
	SessionCount int       `json:"session_count"`
	CreatedAt    time.Time `json:"created_at"`
}

// Session is a logged event as exposed over the API, with its type's fields.
type Session struct {
	ID       int64  `json:"id"`
	TypeID   int64  `json:"type_id"`
	TypeName string `json:"type_name"`
	Kind     string `json:"kind"`
	Icon     string `json:"icon"`
	// Date is the calendar day (YYYY-MM-DD) the event happened, in the
	// user's own local time. It is not derived from CreatedAt.
	Date      string    `json:"date"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// TypeDraft is a validated type ready to be stored.
type TypeDraft struct {
	Name string
	Kind string
	Icon string
}

// SessionDraft is a validated session ready to be stored. Date is midnight
// UTC of the calendar day; only its year, month and day are meaningful.
type SessionDraft struct {
	TypeID int64
	Date   time.Time
	Note   *string
}

// Errors reported by a Store.
var (
	ErrNotFound      = errors.New("not found")
	ErrDuplicateName = errors.New("a type with this name already exists")
	ErrTypeLimit     = errors.New("type limit reached")
	// ErrUnknownType means the session's type does not exist for this user.
	ErrUnknownType = errors.New("unknown type")
)

// InUseError means a type cannot be deleted, or have its kind changed,
// because SessionCount sessions use it.
type InUseError struct{ SessionCount int }

func (e *InUseError) Error() string {
	return fmt.Sprintf("type is used by %d sessions", e.SessionCount)
}

// Store is the persistence port of the mindfulness package. Every method is
// scoped to userID: another user's rows behave as if they did not exist.
type Store interface {
	// SeedDefaults gives the user the DefaultTypes the first time it is
	// called for that user and does nothing ever after, even when the user
	// has deleted some or all of them. It is safe to call concurrently.
	SeedDefaults(ctx context.Context, userID int64) error
	// ListTypes returns the user's types ordered by id. Never a nil slice.
	ListTypes(ctx context.Context, userID int64) ([]Type, error)
	// CreateType returns ErrDuplicateName (case-insensitive) or ErrTypeLimit.
	CreateType(ctx context.Context, userID int64, d TypeDraft) (Type, error)
	// UpdateType replaces name, kind and icon. It returns ErrNotFound,
	// ErrDuplicateName, or *InUseError when the kind would change on a type
	// that has sessions.
	UpdateType(ctx context.Context, userID, id int64, d TypeDraft) (Type, error)
	// DeleteType returns ErrNotFound or *InUseError when sessions use it.
	DeleteType(ctx context.Context, userID, id int64) error
	// CreateSession returns ErrUnknownType when the type is missing or
	// belongs to someone else.
	CreateSession(ctx context.Context, userID int64, d SessionDraft) (Session, error)
	// ListSessions returns the user's sessions with from <= date < to,
	// ordered by date and then id, both ascending. Never a nil slice.
	ListSessions(ctx context.Context, userID int64, from, to time.Time) ([]Session, error)
}

// FieldErrors maps a JSON field (or query parameter) name to a human
// readable problem.
type FieldErrors map[string]string

func (e FieldErrors) Error() string { return "validation failed" }

// TypeInput is the body of POST and PUT /mindfulness-types. A missing icon
// defaults to "heart".
type TypeInput struct {
	Name string  `json:"name"`
	Kind string  `json:"kind"`
	Icon *string `json:"icon"`
}

// Validate returns the TypeDraft to store. On failure the returned error is
// a non-empty FieldErrors.
func (in TypeInput) Validate() (TypeDraft, error) {
	errs := FieldErrors{}
	d := TypeDraft{Name: strings.TrimSpace(in.Name), Kind: in.Kind, Icon: defaultIcon}

	if n := utf8.RuneCountInString(d.Name); n < 1 || n > maxNameLen {
		errs["name"] = fmt.Sprintf("is required and must be between 1 and %d characters", maxNameLen)
	}
	if !ValidKind(d.Kind) {
		errs["kind"] = "must be one of positive, negative"
	}
	if in.Icon != nil {
		d.Icon = *in.Icon
	}
	if !ValidIcon(d.Icon) {
		errs["icon"] = "must be one of " + strings.Join(icons, ", ")
	}

	if len(errs) > 0 {
		return TypeDraft{}, errs
	}
	return d, nil
}

// SessionInput is the body of POST /mindfulness-sessions.
type SessionInput struct {
	TypeID *int64  `json:"type_id"`
	Date   *string `json:"date"`
	Note   *string `json:"note"`
}

// Validate checks the input against now (the server clock) and returns the
// SessionDraft to store. A missing date means today in UTC; a blank note is
// stored as no note. Whether the type exists is for the Store to decide. On
// failure the returned error is a non-empty FieldErrors.
func (in SessionInput) Validate(now time.Time) (SessionDraft, error) {
	errs := FieldErrors{}
	d := SessionDraft{Date: calendar.UTCMidnight(now)}

	if in.TypeID == nil {
		errs["type_id"] = "is required"
	} else {
		d.TypeID = *in.TypeID
	}

	if in.Date != nil {
		date, problem := calendar.ParseDate(*in.Date, now)
		if problem != "" {
			errs["date"] = problem
		} else {
			d.Date = date
		}
	}

	if in.Note != nil {
		note := strings.TrimSpace(*in.Note)
		switch {
		case utf8.RuneCountInString(note) > maxNoteLen:
			errs["note"] = fmt.Sprintf("must be at most %d characters", maxNoteLen)
		case note != "":
			d.Note = &note
		}
	}

	if len(errs) > 0 {
		return SessionDraft{}, errs
	}
	return d, nil
}
