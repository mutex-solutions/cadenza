package account

import (
	"encoding/json"
	"net/netip"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestNormalizeEmail(t *testing.T) {
	cases := map[string]string{
		" Mai@Acme.DEV ":           "mai@acme.dev",
		"mai@acme":                 "",
		"@acme.dev":                "",
		"mai@":                     "",
		"mai acme@x.dev":           "",
		"mai@x.dev\r\nBcc: a@b.co": "",
		"a<b>@x.dev":               "",
	}
	for in, want := range cases {
		if got := NormalizeEmail(in); got != want {
			t.Errorf("NormalizeEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

// Local mode answers this computer and private networks, never the internet (R34).
func TestLocalAllows(t *testing.T) {
	local := []string{"127.0.0.1", "::1", "10.1.2.3", "192.168.1.20", "172.17.0.2", "100.101.102.103", "fd7a:115c:a1e0::1",
		"fe80::1", "::ffff:192.168.0.5", "192.0.2.1"}
	public := []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111", "172.32.0.1", "100.128.0.1", "::ffff:8.8.8.8"}
	for _, a := range local {
		if !LocalAllows(netip.MustParseAddr(a)) {
			t.Errorf("%s is local", a)
		}
	}
	for _, a := range public {
		if LocalAllows(netip.MustParseAddr(a)) {
			t.Errorf("%s is on the internet", a)
		}
	}
}

func rows(js string) []Row {
	var out []Row
	if err := json.Unmarshal([]byte(js), &out); err != nil {
		panic(err)
	}
	return out
}

// An import may only point at what it brings, never at another account's rows.
func TestCheckRefs(t *testing.T) {
	good := []Table{
		{Name: "machines", Rows: rows(`[{"id":"m1"}]`)},
		{Name: "agent_sessions", Rows: rows(`[{"id":"s1","machine_id":"m1"}]`)},
		{Name: "threads", Rows: rows(`[{"id":"t1","session_id":"s1","machine_id":"m1"},{"id":"t2","session_id":"","machine_id":""}]`)},
		{Name: "posts", Rows: rows(`[{"id":"p1","thread_id":"t1","session_id":"s1"}]`)},
		{Name: "attachments", Rows: rows(`[{"post_id":"p1","idx":0}]`)},
		{Name: "files", Rows: rows(`[{"sha256":"aa"}]`)},
		{Name: "artifact_files", Rows: rows(`[{"sha256":"aa","thread_id":"t1"}]`)},
		{Name: "stars", Rows: rows(`[{"artifact_id":"t2"}]`)},
	}
	if err := CheckRefs(good); err != nil {
		t.Fatalf("a whole export: %v", err)
	}
	bad := map[string][]Table{
		"another account's thread": {{Name: "threads", Rows: rows(`[{"id":"t1"}]`)}, {Name: "posts", Rows: rows(`[{"id":"p1","thread_id":"t_theirs"}]`)}},
		"another account's post":   {{Name: "attachments", Rows: rows(`[{"post_id":"p_theirs"}]`)}},
		"a file it doesn't bring":  {{Name: "artifact_files", Rows: rows(`[{"sha256":"bb","thread_id":""}]`)}},
		"a number for an id":       {{Name: "stars", Rows: rows(`[{"artifact_id":7}]`)}},
	}
	for name, tables := range bad {
		if err := CheckRefs(tables); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
}

func TestAccountLabelAndRoles(t *testing.T) {
	a := &Account{ID: "o_1"}
	if a.Label() != "o_1" || a.Admin() {
		t.Fatalf("label %q admin %v", a.Label(), a.Admin())
	}
	a.Email, a.Role = "mai@acme.dev", spec.RoleAdmin
	if a.Label() != "mai@acme.dev" || !a.Admin() {
		t.Fatal("email label, admin")
	}
	a.Name = "Mai"
	if a.Label() != "Mai" || validRole(spec.RoleOwner) || !validRole(spec.RoleMember) {
		t.Fatal("name label; the owner role is never given")
	}
}
