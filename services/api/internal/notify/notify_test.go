package notify_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"maach/services/api/internal/notify"
)

func TestMSG91SendOTP(t *testing.T) {
	const phone, code = "+919830012345", "481516"

	t.Run("sends the documented request", func(t *testing.T) {
		var (
			gotMethod, gotPath, gotKey, gotQuery string
			gotBody                              map[string]any
		)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod, gotPath, gotKey, gotQuery = r.Method, r.URL.Path, r.Header.Get("authkey"), r.URL.RawQuery
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			_, _ = io.WriteString(w, `{"type":"success","request_id":"3168766b4a53"}`)
		}))
		defer srv.Close()

		sender := notify.NewMSG91(srv.URL+"/", "secret-key", "tmpl-42", 5*time.Minute)
		if err := sender.SendOTP(context.Background(), phone, code); err != nil {
			t.Fatalf("SendOTP: %v", err)
		}
		if gotMethod != http.MethodPost || gotPath != "/api/v5/otp" || gotKey != "secret-key" {
			t.Fatalf("request = %s %s authkey=%q", gotMethod, gotPath, gotKey)
		}
		if gotQuery != "" {
			t.Fatalf("nothing may travel in the query string (it ends up in error messages), got %q", gotQuery)
		}
		want := map[string]any{"template_id": "tmpl-42", "mobile": "919830012345", "otp": code, "otp_expiry": float64(5)}
		for k, v := range want {
			if gotBody[k] != v {
				t.Errorf("body[%s] = %v, want %v", k, gotBody[k], v)
			}
		}
	})

	failures := []struct {
		name   string
		status int
		body   string
	}{
		{"error reported with HTTP 200", http.StatusOK, `{"type":"error","message":"Template ID Missing or Invalid for 481516"}`},
		{"http error", http.StatusUnauthorized, `{"type":"error","message":"Authentication failure"}`},
		{"non-json body", http.StatusBadGateway, `<html>bad gateway</html>`},
		{"success status without success type", http.StatusOK, `{}`},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()

			err := notify.NewMSG91(srv.URL, "k", "t", 5*time.Minute).SendOTP(context.Background(), phone, code)
			if err == nil {
				t.Fatal("expected an error")
			}
			if strings.Contains(err.Error(), code) {
				t.Fatalf("error leaks the code: %v", err)
			}
		})
	}

	// A provider that quotes the request back in its error would otherwise put
	// a customer's number into our logs, in whichever way it writes numbers.
	t.Run("a provider error that quotes the number or the code is logged without them", func(t *testing.T) {
		digits := strings.TrimPrefix(phone, "+")
		for _, echo := range []string{phone, digits, strings.TrimPrefix(digits, "91"), code} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, `{"type":"error","message":"Invalid request for `+echo+`"}`)
			}))
			err := notify.NewMSG91(srv.URL, "k", "t", 5*time.Minute).SendOTP(context.Background(), phone, code)
			srv.Close()
			if err == nil || strings.Contains(err.Error(), echo) || !strings.Contains(err.Error(), "[redacted]") {
				t.Errorf("provider echoed %q; the error is %v", echo, err)
			}
		}
	})

	t.Run("transport errors do not leak the code or the key", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close() // connection refused from here on

		err := notify.NewMSG91(srv.URL, "secret-key", "t", 5*time.Minute).SendOTP(context.Background(), phone, code)
		if err == nil {
			t.Fatal("expected an error")
		}
		if strings.Contains(err.Error(), code) || strings.Contains(err.Error(), "secret-key") {
			t.Fatalf("error leaks a secret: %v", err)
		}
	})

	t.Run("honours context cancellation", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			// The server only notices a vanished client once the body is drained.
			_, _ = io.Copy(io.Discard, r.Body)
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}))
		defer srv.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		if err := notify.NewMSG91(srv.URL, "k", "t", 5*time.Minute).SendOTP(ctx, phone, code); err == nil {
			t.Fatal("expected a timeout error")
		}
	})
}

// smtpSink is a minimal SMTP server that records one message, standing in for
// the mail catcher from docker-compose.
func smtpSink(t *testing.T) (addr string, message <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	out := make(chan string, 1)

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		r := bufio.NewReader(conn)
		say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
		say("220 sink ESMTP")
		var envelope, data strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					say("250 OK")
					continue
				}
				data.WriteString(line)
				continue
			}
			envelope.WriteString(line)
			switch cmd := strings.ToUpper(line); {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				say("250 sink")
			case strings.HasPrefix(cmd, "DATA"):
				inData = true
				say("354 go ahead")
			case strings.HasPrefix(cmd, "QUIT"):
				say("221 bye")
				out <- envelope.String() + data.String()
				return
			default:
				say("250 OK")
			}
		}
	}()
	return ln.Addr().String(), out
}

func TestSMTPCatcherSendOTP(t *testing.T) {
	addr, message := smtpSink(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := notify.NewSMTPCatcher(addr).SendOTP(ctx, "+919830012345", "271828"); err != nil {
		t.Fatalf("SendOTP: %v", err)
	}

	select {
	case got := <-message:
		for _, want := range []string{
			"RCPT TO:<919830012345@sms.maach.local>",
			"Subject: MAACH sign-in code for +919830012345",
			"271828 is your MAACH sign-in code.",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("message does not contain %q:\n%s", want, got)
			}
		}
	case <-ctx.Done():
		t.Fatal("no message received")
	}
}

func TestSMTPCatcherUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := notify.NewSMTPCatcher("127.0.0.1:1").SendOTP(ctx, "+919830012345", "271828")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "271828") {
		t.Fatalf("error leaks the code: %v", err)
	}
}
