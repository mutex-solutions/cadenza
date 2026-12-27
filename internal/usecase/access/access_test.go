package access

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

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
	// A server hashes with the full memory; only a test binary hashes with little.
	if hashMemory(false) != 64*1024 || hashMemory(true) >= hashMemory(false) {
		t.Fatalf("hash memory: server %d KiB, tests %d KiB", hashMemory(false), hashMemory(true))
	}
	if !strings.HasPrefix(h, "argon2id$v=19$m=64,t=3,p=1$") {
		t.Errorf("a test binary hashed with %q", h)
	}
	full := hashPassword("correct horse battery", hashMemory(false))
	if !strings.HasPrefix(full, "argon2id$v=19$m=65536,t=3,p=1$") || !VerifyPassword("correct horse battery", full) {
		t.Errorf("a full hash %q does not verify", full)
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

func TestClipKeepsRunes(t *testing.T) {
	if clip("héllo", 2) != "h" { // é is 2 bytes; cutting inside it backs off
		t.Fatalf("clip cut a rune: %q", clip("héllo", 2))
	}
	if clip("abc", 5) != "abc" || clip("abcdef", 3) != "abc" {
		t.Fatal("clip wrong")
	}
}

// Names of phones and browsers are cut after 64 characters, not 64 bytes.
func TestDeviceNamesAreCutByCharacters(t *testing.T) {
	name := strings.Repeat("ế", 64)
	if got := deviceName(" " + name + "ế"); got != name {
		t.Errorf("a trusted device is called %q", got)
	}
	if got := (Client{DeviceName: name + "ế"}).deviceName(); got != name {
		t.Errorf("a signed-in device is called %q", got)
	}
}

func TestComposedDeviceName(t *testing.T) {
	if got := deviceName(strings.Repeat("e\u0302\u0301", 64)); got != strings.Repeat("ế", 64) {
		t.Error("device name clipped before composition")
	}
}
