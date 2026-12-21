package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"go.uber.org/zap"

	"maach/services/api/internal/platform/httpx"
)

type bindTarget struct {
	Phone   string `json:"phone" validate:"required,in_mobile"`
	Pincode string `json:"pincode" validate:"omitempty,pincode"`
	Code    string `json:"code" validate:"omitempty,len=6,numeric"`
	Role    string `json:"role" validate:"omitempty,oneof=customer vendor"`
}

func bind(t *testing.T, body string) (*httptest.ResponseRecorder, bindTarget, bool) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	var dst bindTarget
	ok := httpx.Bind(rec, req, &dst)
	return rec, dst, ok
}

func TestBind(t *testing.T) {
	t.Run("valid body", func(t *testing.T) {
		rec, dst, ok := bind(t, `{"phone":"+919830012345","pincode":"700019","code":"123456","role":"vendor"}`)
		if !ok {
			t.Fatalf("Bind rejected a valid body: %d %s", rec.Code, rec.Body)
		}
		if dst.Phone != "+919830012345" || dst.Pincode != "700019" || dst.Code != "123456" || dst.Role != "vendor" {
			t.Fatalf("dst = %+v", dst)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("Bind wrote a response on success: %s", rec.Body)
		}
	})

	malformed := []struct {
		name, body string
		status     int
		code       string
	}{
		{"not json", `phone=1`, http.StatusBadRequest, "invalid_json"},
		{"empty body", ``, http.StatusBadRequest, "invalid_json"},
		{"unknown field", `{"phone":"+919830012345","admin":true}`, http.StatusBadRequest, "invalid_json"},
		{"wrong type", `{"phone":9830012345}`, http.StatusBadRequest, "invalid_json"},
		{"trailing data", `{"phone":"+919830012345"}{"phone":"x"}`, http.StatusBadRequest, "invalid_json"},
		{"too large", `{"phone":"` + strings.Repeat("9", 1<<20) + `"}`, http.StatusRequestEntityTooLarge, "body_too_large"},
	}
	for _, tt := range malformed {
		t.Run(tt.name, func(t *testing.T) {
			rec, _, ok := bind(t, tt.body)
			if ok {
				t.Fatal("Bind accepted the body")
			}
			body := decode[httpx.ErrorBody](t, rec)
			if rec.Code != tt.status || body.Error.Code != tt.code {
				t.Fatalf("got %d %q, want %d %q", rec.Code, body.Error.Code, tt.status, tt.code)
			}
		})
	}

	t.Run("validation errors are reported per JSON field", func(t *testing.T) {
		rec, _, ok := bind(t, `{"phone":"9830012345","pincode":"0700019","code":"12a","role":"admin"}`)
		if ok {
			t.Fatal("Bind accepted an invalid body")
		}
		body := decode[httpx.ErrorBody](t, rec)
		if rec.Code != http.StatusUnprocessableEntity || body.Error.Code != "validation_failed" {
			t.Fatalf("got %d %q", rec.Code, body.Error.Code)
		}
		want := map[string]string{
			"phone":   "+91XXXXXXXXXX",
			"pincode": "6-digit",
			"code":    "exactly 6",
			"role":    "customer, vendor",
		}
		for field, fragment := range want {
			if !strings.Contains(body.Error.Fields[field], fragment) {
				t.Errorf("fields[%s] = %q, want it to mention %q", field, body.Error.Fields[field], fragment)
			}
		}
	})

	t.Run("required fields", func(t *testing.T) {
		rec, _, _ := bind(t, `{}`)
		body := decode[httpx.ErrorBody](t, rec)
		if body.Error.Fields["phone"] != "is required" {
			t.Fatalf("fields = %v", body.Error.Fields)
		}
	})

	for _, phone := range []string{"+915830012345", "+91983001234", "+9198300123456", "+14155550100", " +919830012345"} {
		t.Run("rejects phone "+phone, func(t *testing.T) {
			if _, _, ok := bind(t, `{"phone":"`+phone+`"}`); ok {
				t.Fatal("accepted")
			}
		})
	}
}

// A page on another website can make a browser POST to us without asking,
// but only with one of the three content types a form can have. Bind takes
// none of them, however well the body parses.
func TestBindTakesOnlyJSON(t *testing.T) {
	const body = `{"phone":"+919830012345"}`
	tests := []struct {
		contentType string
		ok          bool
	}{
		{"application/json", true},
		{"application/json; charset=utf-8", true},
		{"Application/JSON", true},
		{"", false},
		{"text/plain", false},
		{"text/plain;charset=UTF-8", false},
		{"application/x-www-form-urlencoded", false},
		{"multipart/form-data; boundary=x", false},
		{"application/json; charset", false},
	}
	for _, tc := range tests {
		t.Run(tc.contentType, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			rec := httptest.NewRecorder()
			var dst bindTarget
			ok := httpx.Bind(rec, req, &dst)
			if ok != tc.ok {
				t.Fatalf("Bind = %v, want %v (%d %s)", ok, tc.ok, rec.Code, rec.Body)
			}
			if !ok {
				if rec.Code != http.StatusUnsupportedMediaType {
					t.Fatalf("status = %d, want 415", rec.Code)
				}
				if got := decode[httpx.ErrorBody](t, rec); got.Error.Code != "unsupported_media_type" {
					t.Errorf("error code = %q", got.Error.Code)
				}
				if dst.Phone != "" {
					t.Error("the body was read although it was refused")
				}
			}
		})
	}
}

// JSON can spell a NUL; Postgres cannot store one in text. Wherever in the
// body it hides, it is the caller's mistake and is answered as one.
func TestBindRefusesNUL(t *testing.T) {
	type nested struct {
		Name  string            `json:"name"`
		Note  *string           `json:"note"`
		Tags  []string          `json:"tags"`
		Names map[string]string `json:"names"`
		Lines []struct {
			Cut string `json:"cut"`
		} `json:"lines"`
	}
	for name, body := range map[string]string{
		"a field":          `{"name":"ro\u0000hu"}`,
		"behind a pointer": `{"note":"\u0000"}`,
		"in a list":        `{"tags":["fresh","\u0000"]}`,
		"a map's value":    `{"names":{"en":"a\u0000"}}`,
		"a map's key":      `{"names":{"e\u0000n":"a"}}`,
		"a nested object":  `{"lines":[{"cut":"whole"},{"cut":"\u0000"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			var dst nested
			if httpx.Bind(rec, req, &dst) || rec.Code != http.StatusBadRequest {
				t.Fatalf("Bind accepted a NUL: %d %s", rec.Code, rec.Body)
			}
		})
	}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"রুই","tags":["a"],"names":{"en":"Rohu"}}`))
	req.Header.Set("Content-Type", "application/json")
	var dst nested
	if rec := httptest.NewRecorder(); !httpx.Bind(rec, req, &dst) {
		t.Fatalf("Bind refused ordinary text: %d %s", rec.Code, rec.Body)
	}
}

func TestRateKey(t *testing.T) {
	for addr, want := range map[string]string{
		"203.0.113.7":                   "203.0.113.7",
		"2001:db8:12:34:aaaa:bbbb:cc:1": "2001:db8:12:34::/64",
		"2001:db8:12:34::":              "2001:db8:12:34::/64",
		"::1":                           "::/64",
	} {
		if got := httpx.RateKey(netip.MustParseAddr(addr)); got != want {
			t.Errorf("RateKey(%s) = %q, want %q", addr, got, want)
		}
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name   string
		remote string
		xff    []string
		hops   int
		want   string
	}{
		{"no proxies: header is ignored", "203.0.113.7:4321", []string{"1.2.3.4"}, 0, "203.0.113.7"},
		{"one proxy: rightmost entry", "10.0.0.2:80", []string{"198.51.100.9"}, 1, "198.51.100.9"},
		{"one proxy: a forged left entry is skipped", "10.0.0.2:80", []string{"6.6.6.6, 198.51.100.9"}, 1, "198.51.100.9"},
		{"two proxies", "10.0.0.2:80", []string{"6.6.6.6, 198.51.100.9, 10.0.0.1"}, 2, "198.51.100.9"},
		{"split across header lines", "10.0.0.2:80", []string{"6.6.6.6", "198.51.100.9"}, 1, "198.51.100.9"},
		{"missing header falls back to the peer", "10.0.0.2:80", nil, 1, "10.0.0.2"},
		{"garbage falls back to the peer", "10.0.0.2:80", []string{"not-an-ip"}, 1, "10.0.0.2"},
		{"ipv6 peer", "[2001:db8::1]:443", nil, 0, "2001:db8::1"},
		{"ipv4-mapped ipv6 is unmapped", "[::ffff:203.0.113.7]:443", nil, 0, "203.0.113.7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remote
			for _, v := range tt.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			if got := httpx.ClientIP(req, tt.hops).String(); got != tt.want {
				t.Fatalf("ClientIP = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestAddLogFieldAppearsInAccessLog(t *testing.T) {
	log, logs := observedLogger()
	r := newTestRouter(log)
	r.Get("/whoami", func(w http.ResponseWriter, r *http.Request) {
		httpx.AddLogField(r.Context(), "user_id", "user-123")
		w.WriteHeader(http.StatusNoContent)
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/whoami", nil))

	entries := logs.FilterMessage("http request").All()
	if len(entries) != 1 || entries[0].ContextMap()["user_id"] != "user-123" {
		t.Fatalf("access log = %v", entries)
	}

	// Outside a request it is a no-op rather than a panic.
	httpx.AddLogField(httptest.NewRequest(http.MethodGet, "/", nil).Context(), "user_id", "x")
	_ = zap.NewNop()
}

type patchTarget struct {
	Grade httpx.Nullable[string] `json:"grade" validate:"omitempty,max=5"`
	Fee   httpx.Nullable[int32]  `json:"fee" validate:"omitempty,min=0"`
	Cuts  []struct {
		Code string `json:"code" validate:"required,oneof=whole fillet"`
	} `json:"cuts" validate:"omitempty,dive"`
}

func bindPatch(t *testing.T, body string) (*httptest.ResponseRecorder, patchTarget, bool) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	var dst patchTarget
	ok := httpx.Bind(rec, req, &dst)
	return rec, dst, ok
}

func TestNullableTellsAbsentFromNull(t *testing.T) {
	_, dst, ok := bindPatch(t, `{}`)
	if !ok || dst.Grade.Set || dst.Fee.Set {
		t.Fatalf("absent fields: ok=%v %+v", ok, dst)
	}

	_, dst, ok = bindPatch(t, `{"grade":null,"fee":null}`)
	if !ok || !dst.Grade.Set || dst.Grade.Value != nil || !dst.Fee.Set || dst.Fee.Value != nil {
		t.Fatalf("null fields: ok=%v %+v", ok, dst)
	}

	_, dst, ok = bindPatch(t, `{"grade":"A","fee":0}`)
	if !ok || dst.Grade.Value == nil || *dst.Grade.Value != "A" || dst.Fee.Value == nil || *dst.Fee.Value != 0 {
		t.Fatalf("given fields: ok=%v %+v", ok, dst)
	}
}

func TestNullableValuesAreValidated(t *testing.T) {
	rec, _, ok := bindPatch(t, `{"grade":"premium","fee":-1}`)
	if ok {
		t.Fatal("Bind accepted values that break the field rules")
	}
	fields := decode[httpx.ErrorBody](t, rec).Error.Fields
	if !strings.Contains(fields["grade"], "maximum 5") || !strings.Contains(fields["fee"], "minimum 0") {
		t.Fatalf("fields = %v", fields)
	}

	if rec, _, ok := bindPatch(t, `{"fee":"ten"}`); ok || rec.Code != http.StatusBadRequest {
		t.Fatalf("a string for a number: ok=%v status=%d", ok, rec.Code)
	}
}

func TestValidationErrorsNameNestedFieldsByPath(t *testing.T) {
	rec, _, ok := bindPatch(t, `{"cuts":[{"code":"whole"},{"code":"minced"}]}`)
	if ok {
		t.Fatal("Bind accepted an unknown cut")
	}
	fields := decode[httpx.ErrorBody](t, rec).Error.Fields
	if len(fields) != 1 || !strings.Contains(fields["cuts[1].code"], "whole, fillet") {
		t.Fatalf("fields = %v", fields)
	}
}
