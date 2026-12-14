package access

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestPairingCodeFormat(t *testing.T) {
	seen := map[string]bool{}
	for range 500 {
		c := NewPairingCode()
		if len(c) != 7 || c[3] != '-' {
			t.Fatalf("bad code %q", c)
		}
		for i, r := range c {
			if i != 3 && !strings.ContainsRune(codeAlphabet, r) {
				t.Fatalf("code %q has %q outside the alphabet", c, r)
			}
		}
		seen[c] = true
	}
	if len(seen) < 490 {
		t.Fatalf("codes repeat too often: %d unique of 500", len(seen))
	}
}

func TestNormalizeCode(t *testing.T) {
	for in, want := range map[string]string{"kq7-4xm": "KQ7-4XM", "KQ74XM": "KQ7-4XM", " kq7 4xm ": "KQ7-4XM", "ab": "AB"} {
		if got := NormalizeCode(in); got != want {
			t.Errorf("NormalizeCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPasswordHashing(t *testing.T) {
	h := HashPassword("correct horse battery")
	if !strings.HasPrefix(h, "argon2id$v=19$") {
		t.Fatalf("unexpected encoding %q", h)
	}
	if !VerifyPassword("correct horse battery", h) {
		t.Fatal("right password rejected")
	}
	if VerifyPassword("wrong horse battery", h) {
		t.Fatal("wrong password accepted")
	}
	if HashPassword("correct horse battery") == h {
		t.Fatal("hashes must be salted")
	}
	for _, bad := range []string{"", "argon2id$v=19$x$y$z", "bcrypt$...", "argon2id$v=19$m=1,t=1,p=1$!!$!!", "argon2id$v=19$m=1,t=1,p=1$c2FsdA$"} {
		if VerifyPassword("x", bad) {
			t.Errorf("VerifyPassword accepted malformed hash %q", bad)
		}
	}
}

// storedHash builds an encoded hash with chosen parameters and key length,
// derived from pw, as a corrupt or planted row could hold.
func storedHash(pw, params string, keyLen uint32) string {
	salt := []byte("0123456789abcdef")
	var m, tc uint32
	var p uint8
	if _, err := fmt.Sscanf(params, "m=%d,t=%d,p=%d", &m, &tc, &p); err != nil {
		panic(err)
	}
	key := argon2.IDKey([]byte(pw), salt, tc, m, p, keyLen)
	return "argon2id$v=19$" + params + "$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key)
}

func TestVerifyPasswordBoundsStoredParameters(t *testing.T) {
	const pw = "correct horse battery"
	if !VerifyPassword(pw, storedHash(pw, "m=64,t=1,p=1", 32)) {
		t.Fatal("a valid hash with small parameters must verify")
	}
	if !VerifyPassword(pw, storedHash(pw, "m=64,t=1,p=1", maxHashLen)) {
		t.Fatal("a key of exactly maxHashLen bytes must verify")
	}
	cases := map[string]string{
		"key over 1 KB":    storedHash(pw, "m=64,t=1,p=1", maxHashLen+1),
		"zero time":        "argon2id$v=19$m=64,t=0,p=1$c2FsdHNhbHQ$a2V5a2V5",
		"zero threads":     "argon2id$v=19$m=64,t=1,p=0$c2FsdHNhbHQ$a2V5a2V5",
		"zero memory":      "argon2id$v=19$m=0,t=1,p=1$c2FsdHNhbHQ$a2V5a2V5",
		"absurd memory":    "argon2id$v=19$m=4294967295,t=1,p=1$c2FsdHNhbHQ$a2V5a2V5",
		"absurd time":      "argon2id$v=19$m=64,t=1000000,p=1$c2FsdHNhbHQ$a2V5a2V5",
		"too many threads": "argon2id$v=19$m=64,t=1,p=255$c2FsdHNhbHQ$a2V5a2V5",
	}
	for name, h := range cases {
		if VerifyPassword(pw, h) {
			t.Errorf("%s: accepted %q", name, h)
		}
	}
}

func TestPasswordRules(t *testing.T) {
	if err := CheckPasswordRules("short"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("short password allowed")
	}
	if err := CheckPasswordRules(strings.Repeat("a", MaxPassword+1)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatal("huge password allowed")
	}
	if err := CheckPasswordRules("long enough password"); err != nil {
		t.Fatal(err)
	}
}

func TestSessionUsable(t *testing.T) {
	now := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	s := &AgentSession{LastUsedAt: now.Add(-6 * 24 * time.Hour)}
	if !s.Usable(now) {
		t.Fatal("6 days idle should be usable")
	}
	s.LastUsedAt = now.Add(-SessionKeyIdleTTL)
	if s.Usable(now) {
		t.Fatal("7 days idle should be expired")
	}
	s.LastUsedAt = now
	s.RevokedAt = &now
	if s.Usable(now) {
		t.Fatal("revoked session usable")
	}
}

func TestPairingExpired(t *testing.T) {
	now := time.Now()
	p := &Pairing{ExpiresAt: now.Add(time.Second)}
	if p.Expired(now) || !p.Expired(now.Add(time.Second)) {
		t.Fatal("Expired wrong")
	}
}

func TestAgentLabel(t *testing.T) {
	if AgentLabel("claude-code") != "Claude Code" || AgentLabel("aider") != "aider" || AgentLabel("") != "Agent" {
		t.Fatal("AgentLabel wrong")
	}
}

func TestClipKeepsRunes(t *testing.T) {
	if clip("héllo", 2) != "h" { // é is 2 bytes; cutting inside it backs off
		t.Fatalf("clip cut a rune: %q", clip("héllo", 2))
	}
	if clip("abc", 5) != "abc" || clip("abcdef", 3) != "abc" {
		t.Fatal("clip wrong")
	}
}
