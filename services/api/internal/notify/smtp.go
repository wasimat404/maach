package notify

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// SMTPCatcher is the local development OTP transport. It "delivers" each code as
// an email to the mail catcher in docker-compose (web UI on :8025), so a
// developer can sign in without SMS credentials and without the code ever being
// written to the API logs. config.ValidateServe refuses it in production.
type SMTPCatcher struct {
	addr string
}

// NewSMTPCatcher returns a sender that talks plain SMTP to addr (host:port).
func NewSMTPCatcher(addr string) *SMTPCatcher {
	return &SMTPCatcher{addr: addr}
}

// SendOTP implements OTPSender.
func (s *SMTPCatcher) SendOTP(ctx context.Context, phone, code string) error {
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("smtp catcher: dial %s: %w", s.addr, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}
	host, _, _ := net.SplitHostPort(s.addr)
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp catcher: handshake: %w", err)
	}
	defer func() { _ = client.Close() }()

	from := "otp@maach.local"
	to := strings.TrimPrefix(phone, "+") + "@sms.maach.local"
	msg := strings.Join([]string{
		"From: MAACH OTP <" + from + ">",
		"To: " + to,
		"Subject: MAACH sign-in code for " + phone,
		"Content-Type: text/plain; charset=utf-8",
		"",
		code + " is your MAACH sign-in code.",
		"",
	}, "\r\n")

	if err := client.Mail(from); err != nil {
		return fmt.Errorf("smtp catcher: MAIL FROM: %w", err)
	}
	if err := client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp catcher: RCPT TO: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp catcher: DATA: %w", err)
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return fmt.Errorf("smtp catcher: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp catcher: finish: %w", err)
	}
	return client.Quit()
}
