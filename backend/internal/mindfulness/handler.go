package mindfulness

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"boardoflife/backend/internal/auth"
	"boardoflife/backend/internal/calendar"
	"boardoflife/backend/internal/httpx"
)

const (
	maxTypeBody    = 2 << 10 // 2 KiB
	maxSessionBody = 4 << 10 // 4 KiB: a 500-character note may need 6 bytes per character escaped
)

// Handler exposes the mindfulness types and sessions over HTTP.
type Handler struct {
	store       Store
	health      HealthAdjuster
	requireAuth func(http.Handler) http.Handler
	now         func() time.Time
}

// NewHandler builds the HTTP handlers. requireAuth must reject anonymous
// requests and put the user in the context (auth.Service.RequireAuth).
// health is adjusted for every logged session.
func NewHandler(store Store, health HealthAdjuster, requireAuth func(http.Handler) http.Handler) *Handler {
	return newHandler(store, health, requireAuth, time.Now)
}

func newHandler(store Store, health HealthAdjuster, requireAuth func(http.Handler) http.Handler, now func() time.Time) *Handler {
	return &Handler{store: store, health: health, requireAuth: requireAuth, now: now}
}

// Routes registers the /mindfulness-types and /mindfulness-sessions
// endpoints on r, which is expected to be mounted under /api.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/mindfulness-types", func(r chi.Router) {
		r.Use(httpx.NoStore, h.requireAuth)
		r.Get("/", h.listTypes)
		r.Post("/", h.createType)
		r.Put("/{id}", h.replaceType)
		r.Delete("/{id}", h.deleteType)
	})
	r.Route("/mindfulness-sessions", func(r chi.Router) {
		r.Use(httpx.NoStore, h.requireAuth)
		r.Get("/", h.listSessions)
		r.Post("/", h.createSession)
	})
}

// typeListResponse is the JSON body of GET /mindfulness-types.
type typeListResponse struct {
	Items []Type `json:"items"`
}

// sessionListResponse is the JSON body of GET /mindfulness-sessions.
type sessionListResponse struct {
	Month string    `json:"month"`
	Items []Session `json:"items"`
}

// conflictBody is the JSON body of every 409.
type conflictBody struct {
	Error        string            `json:"error"`
	Fields       map[string]string `json:"fields,omitzero"`
	SessionCount *int              `json:"session_count,omitzero"`
}

func (h *Handler) listTypes(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context()) // requireAuth guarantees presence.

	if err := h.store.SeedDefaults(r.Context(), user.ID); err != nil {
		serverError(w, "seed mindfulness types", err)
		return
	}
	items, err := h.store.ListTypes(r.Context(), user.ID)
	if err != nil {
		serverError(w, "list mindfulness types", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, typeListResponse{Items: items})
}

func (h *Handler) createType(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context())

	draft, ok := decodeTypeDraft(w, r)
	if !ok {
		return
	}
	// Seed first, so the defaults count towards the cap and a user whose
	// first call is this one still gets them (once).
	if err := h.store.SeedDefaults(r.Context(), user.ID); err != nil {
		serverError(w, "seed mindfulness types", err)
		return
	}
	t, err := h.store.CreateType(r.Context(), user.ID, draft)
	if err != nil {
		writeTypeError(w, err, "create mindfulness type")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, t)
}

func (h *Handler) replaceType(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context())

	id, ok := typeID(w, r)
	if !ok {
		return
	}
	draft, ok := decodeTypeDraft(w, r)
	if !ok {
		return
	}
	t, err := h.store.UpdateType(r.Context(), user.ID, id, draft)
	if err != nil {
		writeTypeError(w, err, "update mindfulness type")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, t)
}

func (h *Handler) deleteType(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context())

	id, ok := typeID(w, r)
	if !ok {
		return
	}
	err := h.store.DeleteType(r.Context(), user.ID, id)
	var inUse *InUseError
	switch {
	case errors.As(err, &inUse):
		httpx.WriteJSON(w, http.StatusConflict, conflictBody{
			Error:        "cannot delete a type that has sessions",
			SessionCount: &inUse.SessionCount,
		})
	case err != nil:
		writeTypeError(w, err, "delete mindfulness type")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) createSession(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context())

	var in SessionInput
	if !httpx.DecodeJSON(w, r, &in, maxSessionBody) {
		return
	}
	draft, err := in.Validate(h.now())
	var fields FieldErrors
	if errors.As(err, &fields) {
		httpx.WriteValidationError(w, fields)
		return
	}

	session, err := h.store.CreateSession(r.Context(), user.ID, draft)
	switch {
	case errors.Is(err, ErrUnknownType):
		httpx.WriteValidationError(w, FieldErrors{"type_id": "unknown type"})
		return
	case err != nil:
		serverError(w, "create mindfulness session", err)
		return
	}
	h.adjust(r.Context(), user.ID, session)
	httpx.WriteJSON(w, http.StatusCreated, session)
}

func (h *Handler) listSessions(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context())

	month := r.URL.Query().Get("month")
	from, to, problem := calendar.ParseMonth(month)
	if problem != "" {
		httpx.WriteValidationError(w, FieldErrors{"month": problem})
		return
	}

	items, err := h.store.ListSessions(r.Context(), user.ID, from, to)
	if err != nil {
		serverError(w, "list mindfulness sessions", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sessionListResponse{Month: month, Items: items})
}

// decodeTypeDraft reads and validates a type body. On failure it has already
// written the 400/413 response and returns false.
func decodeTypeDraft(w http.ResponseWriter, r *http.Request) (TypeDraft, bool) {
	var in TypeInput
	if !httpx.DecodeJSON(w, r, &in, maxTypeBody) {
		return TypeDraft{}, false
	}
	draft, err := in.Validate()
	var fields FieldErrors
	if errors.As(err, &fields) {
		httpx.WriteValidationError(w, fields)
		return TypeDraft{}, false
	}
	return draft, true
}

// typeID parses the {id} path parameter. A malformed id cannot match any
// type, so it is answered with 404.
func typeID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		httpx.WriteError(w, http.StatusNotFound, "type not found")
		return 0, false
	}
	return id, true
}

// writeTypeError answers a failed type write with the matching 404, 409 or
// 500 response. An *InUseError is read as a refused kind change; deleteType
// answers its own in-use conflict before calling this.
func writeTypeError(w http.ResponseWriter, err error, op string) {
	var inUse *InUseError
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "type not found")
	case errors.Is(err, ErrDuplicateName):
		httpx.WriteJSON(w, http.StatusConflict, conflictBody{
			Error:  "a type with this name already exists",
			Fields: map[string]string{"name": "already exists"},
		})
	case errors.Is(err, ErrTypeLimit):
		httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("at most %d types per user", maxTypes))
	case errors.As(err, &inUse):
		const msg = "cannot change the kind of a type that has sessions"
		httpx.WriteJSON(w, http.StatusConflict, conflictBody{
			Error:        msg,
			Fields:       map[string]string{"kind": msg},
			SessionCount: &inUse.SessionCount,
		})
	default:
		serverError(w, op, err)
	}
}

func serverError(w http.ResponseWriter, op string, err error) {
	slog.Error(op, "err", err)
	httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
}
