package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestPostArgs(t *testing.T) {
	tpl := Artifact{Title: "Checkout redesign", Template: "ui-change", Rounds: []Round{{}, {Summary: "Round two"}}}
	got := postArgs(tpl, 0, "", `{"summary":"x"}`, false)
	want := []string{"post", "--title", "Checkout redesign", "--template", "ui-change", "--data", `{"summary":"x"}`, "--new"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("first round:\n got %q\nwant %q", got, want)
	}
	got = postArgs(tpl, 1, "t_1", "", true)
	want = []string{"post", "--title", "Checkout redesign", "--template", "ui-change", "--summary", "Round two", "--thread", "t_1", "--review"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("second round:\n got %q\nwant %q", got, want)
	}
	files := Artifact{Title: "Export", Rounds: []Round{{Files: []string{"a.csv", "b.html"}}}}
	got = postArgs(files, 0, "", "", false)
	want = []string{"post", "./.mock-files/a.csv", "./.mock-files/b.html", "--title", "Export", "--new"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("files:\n got %q\nwant %q", got, want)
	}
}

func TestAskAndShareArgs(t *testing.T) {
	got := askArgs(Ask{Text: "Which?", Choices: []string{"A", "B"}, Waiting: true}, "t_1", "p_1")
	want := []string{"ask", "Which?", "--thread", "t_1", "--about", "p_1", "--choice", "A", "--choice", "B", "--waiting"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ask:\n got %q\nwant %q", got, want)
	}
	if got := agentShareArgs(AgentShare{Host: "Mutex"}, "t_1"); !reflect.DeepEqual(got, []string{"share", "t_1", "--to", "Mutex"}) {
		t.Errorf("share to host: %q", got)
	}
	if got := agentShareArgs(AgentShare{ToPerson: "@alex"}, "t_1"); !reflect.DeepEqual(got, []string{"share", "t_1", "--to-person", "@alex"}) {
		t.Errorf("share to person: %q", got)
	}
}

func TestLocalFilesRewritesEveryReference(t *testing.T) {
	data := json.RawMessage(`{"summary":"s","after":{"file":"after.png"},"shots":[{"file":"a.png","caption":"A"}],"n":[1,2]}`)
	out, names, err := localFiles(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"after.png", "a.png"}) && !reflect.DeepEqual(names, []string{"a.png", "after.png"}) {
		t.Errorf("names %q", names)
	}
	for _, want := range []string{`"file":"./.mock-files/after.png"`, `"caption":"A"`, `"file":"./.mock-files/a.png"`, `"n":[1,2]`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("%s does not contain %s", out, want)
		}
	}
	if out, names, err := localFiles(nil); err != nil || out != nil || names != nil {
		t.Errorf("no data: %s %v %v", out, names, err)
	}
}

func TestExampleDataSwapsFilesForGeneratedOnes(t *testing.T) {
	info := spec.TemplateInfo{Name: "feature-demo", Example: json.RawMessage(`{"walkthrough":{"file":"./demo/export.mp4"},"shot":{"file":"./demo/done.webp"},"summary":"x"}`)}
	out, err := exampleData(info)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"file":"export.mp4"`) || !strings.Contains(string(out), `"file":"done.png"`) {
		t.Errorf("example data %s", out)
	}
}

func TestOwnerRequests(t *testing.T) {
	ids := map[string]string{"vm0": "m_1"}
	if got := readersInput(nil, ids); got.Rule != spec.RuleFollow {
		t.Errorf("no readers: %+v", got)
	}
	got := readersInput(&Readers{Rule: "machine", Machine: "vm0", Hidden: true}, ids)
	if got != (spec.ArtifactAccessInput{Rule: "machine", MachineID: "m_1", Hidden: true}) {
		t.Errorf("machine readers: %+v", got)
	}
	refs := []media.FileRef{{Name: "a.pdf"}}
	up := uploadInput(Upload{Key: "u3", Title: "Guide", Readers: &Readers{Rule: "agents"}}, refs, ids)
	if up.Title != "Guide" || up.Rule != "agents" || up.RetryID != "mockdata-u3" || len(up.Files) != 1 {
		t.Errorf("upload input %+v", up)
	}
	if got := canvasBody("Hi ![a.png](a.png)", []string{"a.png", "b.pdf"}); got != "Hi ![a.png](a.png)\n\n![b.pdf](b.pdf)" {
		t.Errorf("canvas body %q", got)
	}
}

func TestSettingsAndAccountRequests(t *testing.T) {
	days := 30
	w := &World{Owner: Owner{Name: "Long", Handle: "long"}, Server: ServerSettings{AccessLevel: 3, RetentionDays: &days, Notifications: json.RawMessage(`{"question":true}`)}}
	var paths []string
	for _, r := range settingsRequests(w) {
		paths = append(paths, r.String())
	}
	want := []string{"POST /api/v1/people", "POST /api/v1/access/level", "POST /api/v1/notifications/settings", "POST /api/v1/retention"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("settings requests %q", paths)
	}
	if got := settingsRequests(&World{}); len(got) != 1 {
		t.Errorf("no settings: %d requests", len(got))
	}
	reqs := accountRequests(Member{Role: "admin", Suspended: true}, "a_1")
	if len(reqs) != 2 || reqs[0].Path != "/accounts/a_1/role" || reqs[1].Body != (spec.AccountSuspendInput{Suspended: true}) {
		t.Errorf("account requests %+v", reqs)
	}
	if reqs := accountRequests(Member{}, "a_1"); len(reqs) != 0 {
		t.Errorf("a plain member: %+v", reqs)
	}
}

func TestCopyRequest(t *testing.T) {
	s := &seeder{hosts: map[string]string{"home": "h_1"}, result: Result{Artifacts: map[string]string{"a8": "t_8"}}}
	r, err := s.copyRequest(Copy{Artifact: "a8", Host: "home", Sync: true})
	if err != nil || r.Path != "/artifacts/t_8/copies" || r.Body != (spec.PublishInput{HostID: "h_1", Sync: true}) {
		t.Errorf("publish copy: %+v %v", r, err)
	}
	r, err = s.copyRequest(Copy{Artifact: "a8", To: "@mai"})
	if err != nil || r.Path != "/artifacts/t_8/send" || r.Body != (spec.SendInput{To: "@mai"}) {
		t.Errorf("send copy: %+v %v", r, err)
	}
	if _, err := s.copyRequest(Copy{Artifact: "a8", Host: "gone"}); err == nil {
		t.Error("a copy to a host that wasn't added")
	}
	if _, err := s.copyRequest(Copy{Artifact: "zz", To: "@mai"}); err == nil {
		t.Error("a copy of an artifact that wasn't seeded")
	}
}

// A share that asks first has the host's agents ask while it is made, then the host's own setting is back.
func TestAsksFirst(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = append(sent, r.URL.Path+" "+strings.TrimSpace(string(b)))
		_, _ = io.WriteString(w, "{}")
	}))
	defer srv.Close()
	s := &seeder{
		world: &World{ShareHosts: []ShareHost{{Key: "home", Name: "Home", AgentsPublish: true}, {Key: "far", Name: "Far"}}},
		owner: newAPI(srv.URL, "tok"), hosts: map[string]string{"home": "h_1", "far": "h_2"},
	}
	for _, a := range []AgentShare{{Host: "Home"}, {ToPerson: "@alex"}, {Host: "Home", AsksFirst: true}, {Host: "Far", AsksFirst: true}} {
		for _, on := range []bool{true, false} {
			if err := s.asksFirst(t.Context(), a, on); err != nil {
				t.Fatal(err)
			}
		}
	}
	const home, far = "/api/v1/share-hosts/h_1 ", "/api/v1/share-hosts/h_2 "
	const may, ask = `{"agents_may_publish":true}`, `{"agents_may_publish":false}`
	if want := []string{home + ask, home + may, far + ask, far + ask}; !reflect.DeepEqual(sent, want) {
		t.Errorf("sent %q, want %q", sent, want)
	}
}

// The API client sends JSON with the token and the Origin, and reports errors with the server's words.
func TestAPIDo(t *testing.T) {
	var gotAuth, gotOrigin, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotOrigin = r.Header.Get("Authorization"), r.Header.Get("Origin")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		if r.URL.Path == "/api/v1/bad" {
			http.Error(w, `{"error":{"message":"nope"}}`, http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"level":3}`))
	}))
	defer srv.Close()
	a := newAPI(srv.URL+"/", "tok")
	var out spec.AccessLevelOutput
	if err := a.do(context.Background(), request{"POST", "/access/level", spec.AccessLevelInput{Level: 3}}, &out); err != nil {
		t.Fatal(err)
	}
	if out.Level != 3 || gotAuth != "Bearer tok" || gotOrigin != srv.URL || gotBody != `{"level":3}` {
		t.Errorf("out %+v auth %q origin %q body %q", out, gotAuth, gotOrigin, gotBody)
	}
	err := a.do(context.Background(), request{"GET", "/bad", nil}, nil)
	if err == nil || !strings.Contains(err.Error(), "GET /api/v1/bad: 400") || !strings.Contains(err.Error(), "nope") {
		t.Errorf("error %v", err)
	}
}
