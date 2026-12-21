package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-playground/validator/v10"
)

// maxBodyBytes bounds every JSON request body.
const maxBodyBytes = 1 << 20

var (
	indianMobile = regexp.MustCompile(`^\+91[6-9][0-9]{9}$`)
	pincode      = regexp.MustCompile(`^[1-9][0-9]{5}$`)

	validate = newValidator()
)

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	// Report fields by their JSON names, which is what the client sent.
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			return f.Name
		}
		return name
	})
	mustRegister(v, "in_mobile", func(fl validator.FieldLevel) bool { return indianMobile.MatchString(fl.Field().String()) })
	mustRegister(v, "pincode", func(fl validator.FieldLevel) bool { return pincode.MatchString(fl.Field().String()) })
	// `required` accepts a string of spaces; notblank does not.
	mustRegister(v, "notblank", func(fl validator.FieldLevel) bool { return strings.TrimSpace(fl.Field().String()) != "" })
	registerNullable(v)
	return v
}

func mustRegister(v *validator.Validate, tag string, fn validator.Func) {
	if err := v.RegisterValidation(tag, fn); err != nil {
		panic("httpx: register validation " + tag + ": " + err.Error())
	}
}

// Bind decodes the JSON request body into dst and validates it against dst's
// `validate` tags. On failure it writes the error response and returns false.
//
// The body must be declared as JSON. That is not fussiness: a page on any
// other website can make a visitor's browser POST text/plain to us without
// asking first, and the body may well parse as JSON. A JSON content type is
// one a browser will only send across origins after a preflight, and ours
// answers no origin but the web app's.
func Bind(w http.ResponseWriter, r *http.Request, dst any) bool {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != "application/json" {
		WriteError(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "send the body as application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			WriteError(w, r, http.StatusRequestEntityTooLarge, "body_too_large", "request body is too large")
			return false
		}
		WriteError(w, r, http.StatusBadRequest, "invalid_json", "request body must be a JSON object with known fields")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		WriteError(w, r, http.StatusBadRequest, "invalid_json", "request body must contain a single JSON object")
		return false
	}

	// JSON can spell a NUL character and Postgres cannot store one in text.
	// Refusing it here keeps it from surfacing later as a failed query.
	if holdsNUL(reflect.ValueOf(dst)) {
		WriteError(w, r, http.StatusBadRequest, "invalid_json", "text must not contain the NUL character")
		return false
	}

	if err := validate.Struct(dst); err != nil {
		var fieldErrs validator.ValidationErrors
		if !errors.As(err, &fieldErrs) {
			WriteError(w, r, http.StatusBadRequest, "invalid_json", "request body could not be validated")
			return false
		}
		fields := make(map[string]string, len(fieldErrs))
		for _, fe := range fieldErrs {
			fields[fieldPath(fe)] = fieldMessage(fe)
		}
		WriteJSON(w, http.StatusUnprocessableEntity, ErrorBody{Error: ErrorDetail{
			Code:      "validation_failed",
			Message:   "one or more fields are invalid",
			RequestID: RequestIDFrom(r.Context()),
			Fields:    fields,
		}})
		return false
	}
	return true
}

// holdsNUL reports whether any string reachable from v contains a NUL.
func holdsNUL(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String:
		return strings.IndexByte(v.String(), 0) >= 0
	case reflect.Pointer, reflect.Interface:
		return !v.IsNil() && holdsNUL(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			if holdsNUL(v.Field(i)) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			if holdsNUL(v.Index(i)) {
				return true
			}
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			if holdsNUL(it.Key()) || holdsNUL(it.Value()) {
				return true
			}
		}
	}
	return false
}

// CleanQuery refuses a request whose query string does not parse, or carries
// text Postgres cannot hold: invalid UTF-8, or a NUL. Search boxes and filters
// pass query values to the database, and such a value would come back as a
// failed query and a 500 rather than as the caller's mistake.
func CleanQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			values, err := url.ParseQuery(r.URL.RawQuery)
			if err != nil || !storable(values) {
				WriteError(w, r, http.StatusBadRequest, "invalid_query", "the query string is not valid text")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func storable(values url.Values) bool {
	for key, vs := range values {
		for _, text := range append(vs, key) {
			if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
				return false
			}
		}
	}
	return true
}

// fieldPath is where the invalid value sits in the request body, in the
// client's own terms: "phone", "cuts[1].code". The validator's namespace starts
// with the Go struct name, which means nothing to a client, so it is dropped.
func fieldPath(fe validator.FieldError) string {
	_, path, found := strings.Cut(fe.Namespace(), ".")
	if !found {
		return fe.Field()
	}
	return path
}

func fieldMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "in_mobile":
		return "must be an Indian mobile number in the form +91XXXXXXXXXX"
	case "pincode":
		return "must be a 6-digit pincode"
	case "notblank":
		return "must not be blank"
	case "oneof":
		return "must be one of: " + strings.ReplaceAll(fe.Param(), " ", ", ")
	case "len":
		return "must be exactly " + fe.Param() + " characters"
	case "numeric":
		return "must contain digits only"
	case "min":
		return "is too short or too small (minimum " + fe.Param() + ")"
	case "max":
		return "is too long or too large (maximum " + fe.Param() + ")"
	case "unique":
		return "must not repeat a value"
	case "uuid":
		return "must be an id"
	default:
		return "is invalid"
	}
}

// ClientIP returns the address of the client as seen by our own edge.
//
// trustedHops is the number of reverse proxies we operate in front of the API.
// Each appends the peer it saw to X-Forwarded-For, so the entry trustedHops from
// the right is the first one a client could not have forged. With zero hops the
// header is ignored entirely and the TCP peer is used.
func ClientIP(r *http.Request, trustedHops int) netip.Addr {
	if trustedHops > 0 {
		var hops []string
		for _, header := range r.Header.Values("X-Forwarded-For") {
			for _, part := range strings.Split(header, ",") {
				hops = append(hops, strings.TrimSpace(part))
			}
		}
		if len(hops) >= trustedHops {
			if addr, err := netip.ParseAddr(hops[len(hops)-trustedHops]); err == nil {
				return addr.Unmap()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return addr.Unmap()
}

// RateKey is what a client address is counted under by rate limits.
//
// An IPv4 address is counted as itself. An IPv6 one is counted as its /64:
// that is the smallest block a network hands to one customer, who can then use
// any of its 2^64 addresses, so a limit per exact address would be no limit.
func RateKey(addr netip.Addr) string {
	if addr.Is6() {
		if prefix, err := addr.Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return addr.String()
}
