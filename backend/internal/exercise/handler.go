package exercise

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"boardoflife/backend/internal/auth"
	"boardoflife/backend/internal/calendar"
	"boardoflife/backend/internal/httpx"
)

const maxBody = 1 << 10 // 1 KiB

// Handler exposes the exercise log over HTTP.
type Handler struct {
	store       Store
	health      HealthAwarder
	requireAuth func(http.Handler) http.Handler
	now         func() time.Time
}

// NewHandler builds the HTTP handlers. requireAuth must reject anonymous
// requests and put the user in the context (auth.Service.RequireAuth).
// health is rewarded for every logged session.
func NewHandler(store Store, health HealthAwarder, requireAuth func(http.Handler) http.Handler) *Handler {
	return newHandler(store, health, requireAuth, time.Now)
}

func newHandler(store Store, health HealthAwarder, requireAuth func(http.Handler) http.Handler, now func() time.Time) *Handler {
	return &Handler{store: store, health: health, requireAuth: requireAuth, now: now}
}

// Routes registers the /exercise-sessions endpoints on r, which is expected
// to be mounted under /api.
func (h *Handler) Routes(r chi.Router) {
	r.Route("/exercise-sessions", func(r chi.Router) {
		r.Use(httpx.NoStore, h.requireAuth)
		r.Get("/", h.list)
		r.Post("/", h.create)
	})
}

// listResponse is the JSON body of GET /exercise-sessions.
type listResponse struct {
	Month string    `json:"month"`
	Items []Session `json:"items"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context()) // requireAuth guarantees presence.

	var in Input
	if !httpx.DecodeJSON(w, r, &in, maxBody) {
		return
	}
	draft, err := in.Validate(h.now())
	var fields FieldErrors
	if errors.As(err, &fields) {
		httpx.WriteValidationError(w, fields)
		return
	}

	session, err := h.store.Create(r.Context(), user.ID, draft)
	if err != nil {
		serverError(w, "create exercise session", err)
		return
	}
	h.award(r.Context(), user.ID)
	httpx.WriteJSON(w, http.StatusCreated, session)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFrom(r.Context())

	month := r.URL.Query().Get("month")
	from, to, problem := calendar.ParseMonth(month)
	if problem != "" {
		httpx.WriteValidationError(w, FieldErrors{"month": problem})
		return
	}

	items, err := h.store.ListRange(r.Context(), user.ID, from, to)
	if err != nil {
		serverError(w, "list exercise sessions", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, listResponse{Month: month, Items: items})
}

func serverError(w http.ResponseWriter, op string, err error) {
	slog.Error(op, "err", err)
	httpx.WriteError(w, http.StatusInternalServerError, "internal server error")
}
