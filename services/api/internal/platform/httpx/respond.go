// Package httpx holds the HTTP plumbing shared by every handler: JSON responses,
// the error envelope, middleware and the health endpoints.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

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
// help. Two are not. A request that ran out of time, or whose statement the
// database gave up on while it waited for a lock or its turn, met a service
// that is busy, and is told so with a 503 and when to come back; nothing it
// was doing has been kept. And a client that hung up is not answered at all.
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
	case outOfTime(err):
		log.Warn("request ran out of time",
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

// outOfTime reports whether err is the request, or a database statement
// inside it, having been given up on for taking too long: the request's own
// deadline, Postgres's statement timeout (query_canceled) or a lock it could
// not get in time (lock_not_available).
func outOfTime(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "57014" || pgErr.Code == "55P03")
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
