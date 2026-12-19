package app

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// On a server set up by email with no owner yet, the command line can't
// make a password owner: setup is finished with the emailed proof first.
// Without the setting it makes the owner as before.
func TestResetPasswordWaitsForEmailSetup(t *testing.T) {
	s, _ := startLog(t, smtpEnv(t, map[string]string{"CADENZA_OWNER_EMAIL": "owner@example.com"}))
	if err := s.ResetPassword(context.Background(), "correct horse battery"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("reset before email setup: %v", err)
	}
	plain, _ := startLog(t, smtpEnv(t, nil))
	if err := plain.ResetPassword(context.Background(), "correct horse battery"); err != nil {
		t.Fatalf("reset on a token server: %v", err)
	}
}
