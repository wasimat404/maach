package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// MSG91 sends OTP messages through MSG91's v5 OTP API using a DLT-approved
// template. We generate and verify the code ourselves; MSG91 only delivers it.
type MSG91 struct {
	baseURL       string
	authKey       string
	templateID    string
	expiryMinutes int
	client        *http.Client
}

// NewMSG91 returns a sender. expiry is shown to the user through the template's
// expiry variable and should match how long we accept the code.
func NewMSG91(baseURL, authKey, templateID string, expiry time.Duration) *MSG91 {
	return &MSG91{
		baseURL:       strings.TrimRight(baseURL, "/"),
		authKey:       authKey,
		templateID:    templateID,
		expiryMinutes: int(expiry / time.Minute),
		client:        &http.Client{Timeout: 10 * time.Second},
	}
}

type msg91OTPRequest struct {
	TemplateID string `json:"template_id"`
	Mobile     string `json:"mobile"`
	OTP        string `json:"otp"`
	OTPExpiry  int    `json:"otp_expiry"`
}

type msg91Response struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// SendOTP implements OTPSender. The code travels in the JSON body, never in the
// URL, so that transport errors (which include the URL) cannot leak it.
func (m *MSG91) SendOTP(ctx context.Context, phone, code string) error {
	body, err := json.Marshal(msg91OTPRequest{
		TemplateID: m.templateID,
		Mobile:     strings.TrimPrefix(phone, "+"), // MSG91 wants country code + number, no plus
		OTP:        code,
		OTPExpiry:  m.expiryMinutes,
	})
	if err != nil {
		return fmt.Errorf("msg91: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.baseURL+"/api/v5/otp", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("msg91: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("authkey", m.authKey)

	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("msg91: send: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("msg91: read response: %w", err)
	}
	// MSG91 reports many failures as HTTP 200 with {"type":"error"}, so both the
	// status and the body decide success.
	var parsed msg91Response
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("msg91: status %d with a non-JSON body", resp.StatusCode)
	}
	if resp.StatusCode/100 != 2 || parsed.Type != "success" {
		return fmt.Errorf("msg91: status %d: %w", resp.StatusCode, errors.New(sanitize(parsed.Message, code, phone)))
	}
	return nil
}

// sanitize keeps provider messages short and guarantees that neither the code
// nor the number is echoed back into our logs, in any of the forms the number
// may be written in: with the plus, with the country code alone, or bare.
func sanitize(message, code, phone string) string {
	digits := strings.TrimPrefix(phone, "+")
	for _, secret := range []string{code, phone, digits, strings.TrimPrefix(digits, "91")} {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "[redacted]")
		}
	}
	if len(message) > 200 {
		message = message[:200]
	}
	if message == "" {
		return "no message"
	}
	return message
}
