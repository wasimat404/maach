package orders

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"maach/services/api/internal/platform/httpx"
)

const (
	// streamCheckEvery is how often an idle stream looks for events it was not
	// nudged about, and sends a line so that proxies keep the connection open.
	streamCheckEvery = 15 * time.Second
	// streamWriteTimeout is how long one write to a watcher may take. A client
	// that cannot take a few hundred bytes in this time has gone.
	streamWriteTimeout = 10 * time.Second
	// streamMaxAge ends a stream that has run this long. The client reconnects
	// and carries on from the last event it saw; a fresh connection is how it
	// also picks up a new access token.
	streamMaxAge = 10 * time.Minute
)

// stream answers GET /v1/orders/{id}/events with the order's history as
// server-sent events: everything so far, then each new step as it happens.
// It ends when the order reaches a final status.
//
// A client that reconnects sends the id of the last event it saw, in the
// Last-Event-ID header as browsers do or in ?after=, and gets only what
// followed.
func (h *Handler) stream(w http.ResponseWriter, r *http.Request) {
	who, id, ok := h.actorAndOrder(w, r, customer)
	if !ok {
		return
	}
	lastSeen, ok := lastEventID(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_event_id", "Last-Event-ID must be an event id from this stream")
		return
	}
	order, err := h.svc.GetFor(r.Context(), id, who)
	if err != nil {
		h.fail(w, r, "open order stream", err)
		return
	}

	// Start listening before reading, so that a step taken between the read
	// and the wait still produces a nudge.
	nudges, stop, ok := h.hub.Watch(who.UserID, id)
	if !ok {
		httpx.WriteError(w, r, http.StatusTooManyRequests, "too_many_streams", "this account is already following as many orders as it can at once")
		return
	}
	defer stop()

	out := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	// Tells nginx-style proxies not to hold the stream back in a buffer.
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	write := func(format string, args ...any) error {
		// The server's own write timeout is for ordinary responses; a stream
		// extends its deadline one write at a time instead.
		if err := out.SetWriteDeadline(time.Now().Add(streamWriteTimeout)); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return err
		}
		return out.Flush()
	}

	status := order.Status
	// sendNew writes the events after lastSeen and reports whether the order
	// has reached a final status.
	sendNew := func() (final bool, err error) {
		events, err := h.svc.Events(r.Context(), id, lastSeen)
		if err != nil {
			return false, err
		}
		for _, e := range events {
			payload, err := json.Marshal(NewEventResponse(e))
			if err != nil {
				return false, err
			}
			if err := write("id: %d\nevent: status\ndata: %s\n\n", e.ID, payload); err != nil {
				return false, err
			}
			lastSeen, status = e.ID, e.ToStatus
		}
		return IsFinal(status), nil
	}

	check := time.NewTicker(streamCheckEvery)
	defer check.Stop()
	end := time.NewTimer(streamMaxAge)
	defer end.Stop()

	for {
		final, err := sendNew()
		if err != nil {
			// The client went away, or the read failed; either way the stream
			// is over and the client will reconnect if it still cares.
			return
		}
		if final {
			return
		}
		select {
		case <-nudges:
		case <-check.C:
			// A comment line: ignored by clients, enough to keep proxies from
			// closing an idle connection.
			if err := write(": waiting\n\n"); err != nil {
				return
			}
		case <-end.C:
			return
		case <-h.hub.Closed():
			return
		case <-r.Context().Done():
			return
		}
	}
}

// lastEventID reads where a reconnecting client left off. No header and no
// parameter means from the beginning.
func lastEventID(r *http.Request) (int64, bool) {
	raw := r.Header.Get("Last-Event-ID")
	if raw == "" {
		raw = r.URL.Query().Get("after")
	}
	if raw == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	return id, err == nil && id >= 0
}
