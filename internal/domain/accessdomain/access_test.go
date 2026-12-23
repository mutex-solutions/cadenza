package accessdomain

import (
	"strings"
	"testing"
	"time"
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

func TestLongCodeFormat(t *testing.T) {
	for range 200 {
		c := NewCode(LongCode)
		if len(c) != 9 || c[4] != '-' {
			t.Fatalf("bad code %q", c)
		}
		if NormalizeCode(strings.ToLower(strings.ReplaceAll(c, "-", ""))) != c {
			t.Fatalf("%q does not survive being typed", c)
		}
	}
}

func TestNormalizeCode(t *testing.T) {
	for in, want := range map[string]string{"kq7-4xm": "KQ7-4XM", "KQ74XM": "KQ7-4XM", " kq7 4xm ": "KQ7-4XM", "ab": "AB",
		"kq7m4xrt": "KQ7M-4XRT", "KQ7M - 4XRT": "KQ7M-4XRT", "KQ7-M4XRT": "KQ7M-4XRT"} {
		if got := NormalizeCode(in); got != want {
			t.Errorf("NormalizeCode(%q) = %q, want %q", in, got, want)
		}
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
	if AgentLabel("claude-code") != "Claude Code" || AgentLabel("opencode") != "OpenCode" || AgentLabel("dsh") != "DeepSeek Harness" || AgentLabel("aider") != "aider" || AgentLabel("") != "Agent" {
		t.Fatal("AgentLabel wrong")
	}
}

// A request's client is the signed-in device, or the device approved in
// Local mode; the console and agents' keys have none.
func TestPrincipalClient(t *testing.T) {
	for _, c := range []struct {
		p        Principal
		id, name string
	}{
		{Principal{Role: RoleOwner, DeviceID: "d_1", ClientName: "Pixel 9"}, "d_1", "Pixel 9"},
		{Principal{Role: RoleOwner, WebSession: "h", WebDevice: "dv_1", ClientName: "iPad"}, "dv_1", "iPad"},
		{Principal{Role: RoleOwner, WebSession: "h"}, "", ""},
		{Principal{Role: RoleOwner}, "", ""},
	} {
		if id, name := c.p.Client(); id != c.id || name != c.name {
			t.Errorf("%+v: client %q %q, want %q %q", c.p, id, name, c.id, c.name)
		}
	}
}
