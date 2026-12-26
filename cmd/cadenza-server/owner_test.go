package main

import (
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// The command runs on the installed server's data and says how to sign in now.
func TestOwnerRemovePasskeys(t *testing.T) {
	consoleHome(t)
	t.Setenv("CADENZA_DATA_DIR", t.TempDir())
	cfg, err := loadConfig("owner")
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(t.Context(), cfg, "test", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(t.Context(), "initial test password"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var reset strings.Builder
	if err := runOwner(cfg, []string{"reset-password"}, strings.NewReader("another test password"), &reset); err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"new recovery codes", "Settings → Account", "email", "owner remove-passkeys"} {
		if !strings.Contains(reset.String(), word) {
			t.Errorf("reset guidance missing %s", word)
		}
	}
	if !strings.Contains(reset.String(), "signed out") || !strings.Contains(reset.String(), "cadenza login") {
		t.Errorf("reset said %q", reset.String())
	}
	var out strings.Builder
	if err := runOwner(cfg, []string{"remove-passkeys"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "The owner has no passkeys.") || !strings.Contains(out.String(), "owner's password") {
		t.Fatalf("said %q", out.String())
	}
}

func TestOwnerCommandRefusesWhatItDoesNotKnow(t *testing.T) {
	for _, args := range [][]string{nil, {"remove-passkey"}, {"remove-passkeys", "now"}} {
		if err := runOwner(app.Config{}, args, strings.NewReader(""), io.Discard); err == nil || err.Error() != ownerUsage {
			t.Errorf("%q: %v", args, err)
		}
	}
}

func TestPasskeysRemovedText(t *testing.T) {
	for name, c := range map[string]struct {
		in     access.OwnerPasskeysRemoved
		want   []string
		unsaid []string
	}{
		"password": {access.OwnerPasskeysRemoved{Removed: 1, Password: true, CanAddPasskey: true},
			[]string{"Removed the owner's passkey.", "then sign in with the owner's password", "owner reset-password", "add a new passkey"},
			[]string{"emailed", "Signed the owner out", "Owner sign-in"}},
		"email": {access.OwnerPasskeysRemoved{Removed: 2, Email: "me@example.com", EmailCodeTurnedOn: true},
			[]string{"the owner's 2 passkeys", "Turned Email code on", "the code emailed to me@example.com"},
			[]string{"password"}},
		"signed in elsewhere": {access.OwnerPasskeysRemoved{Password: true, SignedOut: true},
			[]string{"Signed the owner out on every browser and phone."}, nil},
		"company sign-in only": {access.OwnerPasskeysRemoved{Password: true, BehindSSO: true},
			[]string{"press Owner sign-in on the sign-in page and sign in with the owner's password"}, nil},
		"passkeys off": {access.OwnerPasskeysRemoved{Password: true},
			nil, []string{"add a new passkey"}},
	} {
		got := passkeysRemovedText(c.in)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q lacks %q", name, got, w)
			}
		}
		for _, u := range c.unsaid {
			if strings.Contains(got, u) {
				t.Errorf("%s: %q says %q", name, got, u)
			}
		}
	}
}

func TestResetWarning(t *testing.T) {
	doc, err := os.ReadFile("../../docs/reference/server-commands.md")
	if err != nil {
		t.Fatal(err)
	}
	for source, text := range map[string]string{"usage": usage, "owner": strings.TrimPrefix(ownerHelp, ownerUsage), "docs": string(doc)} {
		_, reset, _ := strings.Cut(text, "reset-password")
		reset, _, _ = strings.Cut(reset, "remove-passkeys")
		for _, word := range []string{"devices", "agents", "unpairs", "recovery codes", "keeps passkeys"} {
			if !strings.Contains(reset, word) {
				t.Errorf("%s: missing %s", source, word)
				break
			}
		}
	}
}
