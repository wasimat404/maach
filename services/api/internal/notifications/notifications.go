// Package notifications is a person's inbox: what the platform has told them,
// newest first, and which of it they have read.
//
// Nothing here writes a notification. Each is written by the code that does
// the thing it reports, in that code's own transaction (see orders.notices),
// so that a notice exists exactly when what it says is true.
package notifications

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/platform/httpx"
)

// Service reads and updates inboxes.
type Service struct {
	q   *dbgen.Queries
	now func() time.Time
}

// NewService returns the notifications service.
func NewService(pool *pgxpool.Pool, now func() time.Time) *Service {
	return &Service{q: dbgen.New(pool), now: now}
}

// List returns up to limit of a person's notifications, newest first, from
// just after the one at before (nil for the top).
func (s *Service) List(ctx context.Context, userID uuid.UUID, before *httpx.Cursor, limit int32) ([]dbgen.Notification, error) {
	params := dbgen.ListNotificationsParams{UserID: userID, PageLimit: limit}
	if before != nil {
		params.BeforeCreatedAt = &before.CreatedAt
		params.BeforeID = uuid.NullUUID{UUID: before.ID, Valid: true}
	}
	rows, err := s.q.ListNotifications(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("notifications: list: %w", err)
	}
	return rows, nil
}

// Unread counts what a person has not read yet.
func (s *Service) Unread(ctx context.Context, userID uuid.UUID) (int32, error) {
	n, err := s.q.CountUnreadNotifications(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("notifications: count unread: %w", err)
	}
	return n, nil
}

// MarkRead marks the given notifications of this person read. Ids that are
// someone else's, unknown, or read already change nothing.
func (s *Service) MarkRead(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) error {
	readAt := s.now()
	err := s.q.MarkNotificationsRead(ctx, dbgen.MarkNotificationsReadParams{UserID: userID, ReadAt: &readAt, Ids: ids})
	if err != nil {
		return fmt.Errorf("notifications: mark read: %w", err)
	}
	return nil
}

// MarkAllRead marks read everything this person was sent up to the given
// moment. A client passes the time of the newest notification it has shown,
// so one that arrives while the person is looking stays unread.
func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID, upTo time.Time) error {
	readAt := s.now()
	err := s.q.MarkAllNotificationsRead(ctx, dbgen.MarkAllNotificationsReadParams{UserID: userID, ReadAt: &readAt, UpTo: upTo})
	if err != nil {
		return fmt.Errorf("notifications: mark all read: %w", err)
	}
	return nil
}

// Handler exposes the caller's inbox.
type Handler struct {
	svc *Service
	log *zap.Logger
}

// NewHandler returns the notifications HTTP handler.
func NewHandler(svc *Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Routes returns the router mounted at /v1/me/notifications, behind
// auth.Authenticate.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/read", h.markRead)
	return r
}

// Response is one notification as JSON.
type Response struct {
	ID        uuid.UUID       `json:"id"`
	Kind      string          `json:"kind"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	Data      json.RawMessage `json:"data"`
	ReadAt    *time.Time      `json:"read_at"`
	CreatedAt time.Time       `json:"created_at"`
}

// ListResponse is a page of the inbox with the count for the badge.
type ListResponse struct {
	httpx.Page[Response]
	UnreadCount int32 `json:"unread_count"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	limit, cursor, err := httpx.PageParams(r)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "limit must be 1 to 100 and cursor must come from next_cursor")
		return
	}
	// One row more than asked for says whether there is a next page.
	rows, err := h.svc.List(r.Context(), principal.UserID, cursor, int32(limit)+1) //nolint:gosec // limit is bounded by PageParams
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list notifications", err)
		return
	}
	unread, err := h.svc.Unread(r.Context(), principal.UserID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "count unread notifications", err)
		return
	}

	res := ListResponse{Page: httpx.Page[Response]{Items: make([]Response, 0, len(rows))}, UnreadCount: unread}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next := httpx.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}.Encode()
		res.NextCursor = &next
	}
	for _, n := range rows {
		res.Items = append(res.Items, Response{
			ID: n.ID, Kind: n.Kind, Title: n.Title, Body: n.Body, Data: json.RawMessage(n.Data),
			ReadAt: n.ReadAt, CreatedAt: n.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// readBody names what to mark read: up to a hundred notifications by id, or
// everything up to a moment. Exactly one of the two.
type readBody struct {
	IDs  []uuid.UUID `json:"ids" validate:"omitempty,min=1,max=100"`
	UpTo *time.Time  `json:"up_to"`
}

// ReadResponse says how many notifications are still unread afterwards.
type ReadResponse struct {
	UnreadCount int32 `json:"unread_count"`
}

func (h *Handler) markRead(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	var body readBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	var err error
	switch {
	case len(body.IDs) > 0 && body.UpTo == nil:
		err = h.svc.MarkRead(r.Context(), principal.UserID, body.IDs)
	case len(body.IDs) == 0 && body.UpTo != nil:
		err = h.svc.MarkAllRead(r.Context(), principal.UserID, *body.UpTo)
	default:
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "validation_failed", "send either ids or up_to")
		return
	}
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "mark notifications read", err)
		return
	}
	unread, err := h.svc.Unread(r.Context(), principal.UserID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "count unread notifications", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ReadResponse{UnreadCount: unread})
}
