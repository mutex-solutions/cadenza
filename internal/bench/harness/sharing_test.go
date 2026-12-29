// Sharing reads on a populated Public server, separate from the single-owner load mix.
package harness

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func BenchmarkSharingReads(b *testing.B) {
	h, reads := sharingReads(b)
	for _, a := range reads {
		b.Run(a.Name, func(b *testing.B) {
			ctx := b.Context()
			b.ReportAllocs()
			for b.Loop() {
				if err := serveDirect(ctx, h, a.Call); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestSharingReads(t *testing.T) {
	h, reads := sharingReads(t)
	want := map[string]string{"shared": "items", "people": "contacts", "person": "received", "artifact-copies": "copies", "share-hosts": "hosts"}
	for _, a := range reads {
		var out map[string]json.RawMessage
		sharingCall(t, h, a.Call, &out)
		var rows []json.RawMessage
		if err := json.Unmarshal(out[want[a.Name]], &rows); err != nil || len(rows) == 0 {
			t.Fatalf("%s: missing %s: %v", a.Name, want[a.Name], err)
		}
		delete(want, a.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing sharing reads: %v", want)
	}
}

type sharingRead struct {
	Name string
	Call Call
}

func sharingReads(t testing.TB) (http.Handler, []sharingRead) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "sharing.db")
	people := sharingAccounts(t, path)
	cfg, err := app.LoadConfig(func(k string) string {
		return map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_PUBLIC_URL": "https://bench.example.com", "CADENZA_MODE": "public", "CADENZA_DATABASE": "sqlite:" + path}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := app.New(t.Context(), cfg, "bench", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := s.Handler()
	post := func(token, path string, body, out any) {
		sharingCall(t, h, Call{Method: "POST", Token: token, Path: "/api/v1/" + path, Body: body}, out)
	}
	owner := people[0].token
	for _, p := range people {
		post(p.token, "people", spec.PeopleInput{Handle: &p.name, Name: &p.name}, nil)
	}
	person := "people/" + people[1].id
	post(owner, person+"/always", nil, nil)
	var host spec.ShareHost
	post(owner, "share-hosts/here", nil, &host)
	var artifact string
	for i, p := range people {
		var d spec.DraftOutput
		post(p.token, "drafts", spec.DraftInput{Title: "Reading list", Body: canvasBody}, &d)
		var pub spec.PublishOutput
		post(p.token, "drafts/"+d.ID+"/publish", nil, &pub)
		base := "artifacts/" + pub.ArtifactID
		if i == 0 {
			artifact = base
			post(owner, base+"/copies", spec.PublishInput{HostID: host.ID}, nil)
			post(owner, base+"/send", spec.SendInput{To: "@" + people[1].name}, nil)
		} else {
			post(p.token, base+"/send", spec.SendInput{To: "@" + people[0].name}, nil)
		}
	}
	get := func(name, path string) sharingRead {
		return sharingRead{name, Call{Method: "GET", Token: owner, Path: "/api/v1/" + path}}
	}
	return h, []sharingRead{get("shared", "shared"), get("people", "people"), get("person", person),
		get("artifact-copies", artifact+"/copies"), get("share-hosts", "share-hosts")}
}

type sharingAccount struct{ name, id, token string }

func sharingAccounts(t testing.TB, path string) []sharingAccount {
	t.Helper()
	ctx := t.Context()
	migrated.File(t, path)
	st, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	clock := kernel.SystemClock{}
	accounts := account.NewService(account.Deps{Store: st.Account(), Settings: st.Settings(), Clock: clock, Config: account.Config{DefaultMode: account.ModePublic}})
	signin := access.NewSignin(access.SigninDeps{Store: st.Access(), Clock: clock, Pub: eventlog.NewBus(0)})
	var people []sharingAccount
	for _, name := range []string{"reader", "contact", "visitor"} {
		a, err := accounts.Create(ctx, account.NewAccount{Email: name + "@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		g, err := signin.Open(ctx, access.Client{}, a.ID, access.MethodEmail)
		if err != nil {
			t.Fatal(err)
		}
		people = append(people, sharingAccount{name, string(a.ID), g.Token})
	}
	return people
}

func sharingCall(t testing.TB, h http.Handler, c Call, out any) {
	t.Helper()
	req, err := newRequest(t.Context(), "", c)
	if err != nil {
		t.Fatal(err)
	}
	req.RemoteAddr = "127.0.0.1:40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code >= 300 {
		t.Fatalf("%s: %d %s", c.Path, w.Code, w.Body.String())
	}
	if out != nil {
		if err := json.NewDecoder(w.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
}
