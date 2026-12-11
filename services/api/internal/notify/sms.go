// Package notify delivers messages to users: SMS now, Web Push in M5.
package notify

import "context"

// OTPSender delivers a one-time passcode to a phone number in E.164 form.
// Implementations must never write the code to logs or error messages.
type OTPSender interface {
	SendOTP(ctx context.Context, phone, code string) error
}
