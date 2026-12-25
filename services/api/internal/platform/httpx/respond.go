// Package httpx holds the HTTP plumbing shared by every handler: JSON responses,
// the error envelope, middleware and the health endpoints.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"
)

// ErrorBody is the envelope every non-2xx response uses.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail carries a stable machine-readable code and a human-readable message.
type ErrorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
	// Fields maps a request field to what is wrong with it (validation errors only).
	Fields map[string]string `json:"fields,omitempty"`
}

// WriteJSON writes v as a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// The status line is already sent; an encode failure here means the client
	// went away, which the access log records as a short write.
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes the standard error envelope.
func WriteError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	WriteJSON(w, status, ErrorBody{Error: ErrorDetail{
		Code:      code,
		Message:   message,
		RequestID: RequestIDFrom(r.Context()),
	}})
}

// WriteInvalidField answers 422 for a field that passed the `validate` tags but
// broke a rule only the service could check (an unknown fish, a location
// outside the launch area). The shape is the same one Bind produces, so a form
// can show both kinds of error beside the field without telling them apart.
func WriteInvalidField(w http.ResponseWriter, r *http.Request, field, message string) {
	WriteJSON(w, http.StatusUnprocessableEntity, ErrorBody{Error: ErrorDetail{
		Code:      "validation_failed",
		Message:   "one or more fields are invalid",
		RequestID: RequestIDFrom(r.Context()),
		Fields:    map[string]string{field: message},
	}})
}

// WriteFieldErrors answers 422 with a code of its own and a message per field,
// for failures that are about particular parts of a request but are not
// validation: the lines of a cart that have sold out, for one.
func WriteFieldErrors(w http.ResponseWriter, r *http.Request, code, message string, fields map[string]string) {
	WriteJSON(w, http.StatusUnprocessableEntity, ErrorBody{Error: ErrorDetail{
		Code:      code,
		Message:   message,
		RequestID: RequestIDFrom(r.Context()),
		Fields:    fields,
	}})
}

// WriteInternal answers for a failure the handler did not expect, and logs the
// cause. The client gets no detail beyond the request id, which is what ties
// their report to this log line. op says what was being attempted.
//
// Most such failures are a 500: something is wrong and trying again will not
// help. Two kinds are not. A request that ran out of time, whose statement
// the database gave up on while it waited for a lock or its turn, or that
// found the database or Redis not answering at all, met a service that
// cannot serve it just now; it is told so with a 503 and when to come back,
// and nothing it was doing has been kept. And a client that hung up is not
// answered at all.
func WriteInternal(w http.ResponseWriter, r *http.Request, log *zap.Logger, op string, err error) {
	switch {
	case errors.Is(r.Context().Err(), context.Canceled):
		log.Info("client went away",
			zap.String("request_id", RequestIDFrom(r.Context())),
			zap.String("op", op),
		)
		// Nobody is there to read it. 499 is what the access log will say,
		// the number proxies use for a request the client abandoned.
		w.WriteHeader(StatusClientClosedRequest)
		return
	case unavailable(err):
		log.Warn("request could not be served just now",
			zap.String("request_id", RequestIDFrom(r.Context())),
			zap.String("op", op),
			zap.Error(err),
		)
		w.Header().Set("Retry-After", strconv.Itoa(busyRetryAfterSeconds))
		WriteError(w, r, http.StatusServiceUnavailable, "busy", "the service is busy; try again in a moment")
		return
	}
	log.Error("request failed",
		zap.String("request_id", RequestIDFrom(r.Context())),
		zap.String("op", op),
		zap.Error(err),
	)
	WriteError(w, r, http.StatusInternalServerError, "internal", "internal server error")
}

// StatusClientClosedRequest is recorded for a request whose client hung up
// before it was answered.
const StatusClientClosedRequest = 499

// busyRetryAfterSeconds is how long a client told "busy" is asked to wait.
const busyRetryAfterSeconds = 2

// unavailable reports whether err is the service being unable to serve the
// request for now, as opposed to the request or the code being wrong:
//
//   - it ran out of time: the request's own deadline, Postgres's statement
//     timeout (57014) or a lock it could not get in time (55P03);
//   - Postgres could not be reached or would not take another connection:
//     a failed connect, a connection that dropped, and the SQLSTATEs Postgres
//     itself uses for these (class 08, 53300 too many connections, 57P01 to
//     57P03 shutting down or starting up);
//   - a dependency that says of its own error that it is of this kind, as
//     the Redis client does while it has given up on Redis.
//
// A failover, a restart or a full pool is each of these for a few seconds,
// and "try again in a moment" is then both true and what the app's retry
// already does. Answering 500 for them told monitoring the code was broken.
func unavailable(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "57014", pgErr.Code == "55P03", pgErr.Code == "53300",
			strings.HasPrefix(pgErr.Code, "08"), strings.HasPrefix(pgErr.Code, "57P0"):
			return true
		}
		return false
	}
	var connect *pgconn.ConnectError
	var network net.Error
	var says interface{ Unavailable() bool }
	return errors.As(err, &connect) || errors.As(err, &network) || (errors.As(err, &says) && says.Unavailable())
}

// WriteOutsideServiceArea answers 422 for a location MAACH does not deliver to.
// served names the places it does, for the message. It has its own error code,
// rather than being a validation failure, because the client shows it
// differently: the location is well formed, we are just not there yet.
func WriteOutsideServiceArea(w http.ResponseWriter, r *http.Request, served string) {
	WriteError(w, r, http.StatusUnprocessableEntity, "outside_service_area",
		"that location is outside the area MAACH serves ("+served+")")
}

// NotFound is the router's fallback for unknown paths.
func NotFound(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, http.StatusNotFound, "not_found", "resource not found")
}

// MethodNotAllowed is the router's fallback for known paths with the wrong method.
func MethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
}
