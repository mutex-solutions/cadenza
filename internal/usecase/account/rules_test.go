package account

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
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
		"a reply grant's reply":    {{Name: "reply_grants", Rows: rows(`[{"reply_id":"r_missing","grant_id":"g1"}]`)}, {Name: "grants", Rows: rows(`[{"id":"g1"}]`)}},
		"a reply grant's grant":    {{Name: "reply_grants", Rows: rows(`[{"reply_id":"r1","grant_id":"g_missing"}]`)}, {Name: "replies", Rows: rows(`[{"id":"r1"}]`)}},
	}
	for name, tables := range bad {
		if err := CheckRefs(tables); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
}

func TestAccountLabelAndRoles(t *testing.T) {
	if got := (&Account{ID: "o_owner", Role: RoleOwner}).Label(); got != "Owner" {
		t.Fatalf("unnamed owner's label = %q", got)
	}
	a := &Account{ID: "o_1"}
	if a.Label() != "o_1" || a.Admin() {
		t.Fatalf("label %q admin %v", a.Label(), a.Admin())
	}
	a.Email, a.Role = "mai@acme.dev", RoleAdmin
	if a.Label() != "mai@acme.dev" || !a.Admin() {
		t.Fatal("email label, admin")
	}
	a.Name = "Mai"
	if a.Label() != "Mai" || validRole(RoleOwner) || !validRole(RoleMember) {
		t.Fatal("name label; the owner role is never given")
	}
	a.Name = "Mai\nTran"
	if a.Label() != "Mai Tran" {
		t.Fatalf("a stored name with a line break: %q", a.Label())
	}
}

func TestIndexPageNamesTheImportControlAndTheArtifacts(t *testing.T) {
	page := indexPage([]string{"Plan <draft>"}, []string{"a <b>.png"})
	if !strings.Contains(page, "Settings → Account → Export and import → Import an export") {
		t.Fatal("the page does not say where the import is: ", page)
	}
	if !strings.Contains(page, "Missing files") || !strings.Contains(page, "<li>a &lt;b&gt;.png</li>") {
		t.Fatal("the page does not list the missing file, escaped: ", page)
	}
	if strings.Contains(indexPage(nil, nil), "Missing") {
		t.Fatal("a complete export speaks of missing files")
	}
	if !strings.Contains(page, "<li>Plan &lt;draft&gt;</li>") {
		t.Fatal("the page does not list the artifact, escaped: ", page)
	}
}
