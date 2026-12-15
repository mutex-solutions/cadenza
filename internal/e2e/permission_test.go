package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// call sends a request with token and returns the status, decoding a
// success into out.
func (s *system) call(token, method, path string, in, out any) int {
	s.t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, s.url+path, body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode < 300 && out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			s.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return res.StatusCode
}

// pair pairs a machine the way `cadenza login` does and returns its key.
func (s *system) pair(name string) string {
	s.t.Helper()
	var start spec.PairStartOutput
	s.api("POST", "/v1/pair", spec.PairStartInput{Hostname: name}, &start)
	s.api("POST", "/v1/pair/approve", spec.PairApproveInput{Code: start.Code, Name: name}, nil)
	var poll spec.PairPollOutput
	s.api("POST", "/v1/pair/"+start.PairID+"/poll", spec.PairPollInput{Secret: start.Secret}, &poll)
	return poll.MachineKey
}

// session starts an agent session on a machine and returns its key.
func (s *system) session(machineKey, external string) string {
	key, _ := s.sessionWithID(machineKey, external)
	return key
}

// sessionWithID starts an agent session and returns its key and id.
func (s *system) sessionWithID(machineKey, external string) (key, id string) {
	s.t.Helper()
	var out spec.SessionKeyOutput
	if code := s.call(machineKey, "POST", "/v1/sessions", spec.SessionKeyInput{Agent: "claude-code", AgentSessionID: external}, &out); code != 200 {
		s.t.Fatalf("session key: %d", code)
	}
	return out.SessionKey, out.SessionID
}

// postFile uploads data by signed link and posts it as a new thread.
func (s *system) postFile(key, title string, data []byte) (thread, sha string) {
	s.t.Helper()
	ref := s.uploadAs(key, "page.html", data)
	var out spec.ShowOutput
	in := spec.ShowInput{Title: title, NewThread: true, RetryID: title, Attachments: []spec.Attachment{{File: &ref}}}
	if code := s.call(key, "POST", "/v1/posts", in, &out); code != http.StatusCreated {
		s.t.Fatalf("post: %d", code)
	}
	return out.ThreadID, ref.SHA256
}

// uploadAs uploads an HTML file by signed link as agent key, as the CLI does.
func (s *system) uploadAs(key, name string, data []byte) media.FileRef {
	s.t.Helper()
	sum := sha256.Sum256(data)
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: media.TypeHTML, Name: name}
	var up spec.UploadResponse
	s.call(key, "POST", "/v1/uploads", spec.UploadRequest{Files: []media.FileRef{ref}}, &up)
	for _, u := range up.Uploads {
		req, _ := http.NewRequest(u.Method, u.URL, bytes.NewReader(data))
		for k, v := range u.Headers {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode >= 300 {
			s.t.Fatalf("upload: %v %v", res, err)
		}
		res.Body.Close()
	}
	return ref
}

// canReadArtifact reports whether the agent may read the artifact, and that
// a refusal is the expected one.
func (s *system) canRead(key, id string) bool {
	s.t.Helper()
	switch code := s.call(key, "GET", "/v1/artifacts/"+id, nil, nil); code {
	case http.StatusOK:
		return true
	case http.StatusForbidden, http.StatusNotFound:
		return false
	default:
		s.t.Fatalf("read %s: %d", id, code)
		return false
	}
}

func (s *system) setLevel(level int) {
	s.t.Helper()
	s.api("POST", "/v1/access/level", spec.AccessLevelInput{Level: level}, nil)
}

// Row 1 of the build: what agents can read at each level, Hidden, grants
// that outlive the level, and file links, through the real server.
func TestAccessLevelsEndToEnd(t *testing.T) {
	s := start(t)
	vm0, mac := s.pair("vm0"), s.pair("macbook")
	a1, a2, b := s.session(vm0, "vm0-a"), s.session(vm0, "vm0-b"), s.session(mac, "mac-a")
	thread, file := s.postFile(a1, "Checkout", []byte("<p>checkout"))

	// Level 2 (default): vm0's other session reads it, macbook can't.
	if !s.canRead(a2, thread) || s.canRead(b, thread) {
		t.Fatal("level 2: the same machine reads, another machine doesn't")
	}
	if s.call(b, "GET", "/v1/files/"+file, nil, nil) != http.StatusNotFound || s.call(a2, "GET", "/v1/files/"+file, nil, nil) != 200 {
		t.Fatal("level 2: file links only for those who can read the thread")
	}

	// Level 1: only the session's own work.
	s.setLevel(spec.LevelOwnWork)
	if !s.canRead(a1, thread) || s.canRead(a2, thread) {
		t.Fatal("level 1: another session on the same machine must not read it")
	}
	if s.call(a2, "GET", "/v1/files/"+file, nil, nil) != http.StatusNotFound {
		t.Fatal("level 1: no file link outside the level")
	}

	// A grant survives narrowing and widening the level.
	var g spec.GrantOutput
	s.api("POST", "/v1/grants", spec.GrantInput{ArtifactID: thread, Scope: spec.ScopeMachine, SubjectID: machineOf(t, s, "macbook")}, &g)
	for _, l := range []int{spec.LevelOwnWork, spec.LevelAllAgents, spec.LevelSameMachine, spec.LevelOwnWork} {
		s.setLevel(l)
		if !s.canRead(b, thread) {
			t.Fatalf("level %d: the grant must keep working", l)
		}
	}
	s.api("DELETE", "/v1/grants/"+g.GrantID, nil, nil)
	if s.canRead(b, thread) {
		t.Fatal("a removed grant stops reads at once")
	}
}

// Hidden never opens without a grant, at any level, and looks missing.
func TestHiddenEndToEnd(t *testing.T) {
	s := start(t)
	vm0 := s.pair("vm0")
	a1 := s.session(vm0, "vm0-a")
	a2, a2ID := s.sessionWithID(vm0, "vm0-b")
	thread, file := s.postFile(a1, "Secret", []byte("<p>secret"))
	s.api("POST", "/v1/artifacts/"+thread+"/access", spec.ArtifactAccessInput{Rule: spec.RuleFollow, Hidden: true}, nil)
	for l := spec.LevelOwnWork; l <= spec.LevelEverything; l++ {
		s.setLevel(l)
		if s.call(a2, "GET", "/v1/artifacts/"+thread, nil, nil) != http.StatusNotFound ||
			s.call(a2, "GET", "/v1/files/"+file, nil, nil) != http.StatusNotFound ||
			s.call(a2, "POST", "/v1/artifacts/"+thread+"/request", spec.OpenRequestInput{}, nil) != http.StatusNotFound {
			t.Fatalf("level %d: a hidden artifact must look missing", l)
		}
		var list spec.ArtifactList
		s.call(a2, "GET", "/v1/artifacts", nil, &list)
		for _, e := range list.Artifacts {
			if e.ID == thread {
				t.Fatalf("level %d: hidden artifacts are never listed", l)
			}
		}
	}
	s.api("POST", "/v1/grants", spec.GrantInput{ArtifactID: thread, Scope: spec.ScopeSession, SubjectID: a2ID}, nil)
	if !s.canRead(a2, thread) || s.call(a2, "GET", "/v1/files/"+file, nil, nil) != 200 {
		t.Fatal("a grant opens a hidden artifact")
	}
}

// At levels 1 to 3 no agent reads the owner's canvas; level 4 opens it.
func TestOwnerCanvasEndToEnd(t *testing.T) {
	s := start(t)
	a := s.session(s.pair("vm0"), "vm0-a")
	canvas := s.ownerCanvas()
	for l := spec.LevelOwnWork; l <= spec.LevelAllAgents; l++ {
		s.setLevel(l)
		if s.canRead(a, canvas) {
			t.Fatalf("level %d: an agent read the owner's canvas", l)
		}
	}
	s.setLevel(spec.LevelEverything)
	if !s.canRead(a, canvas) {
		t.Fatal("level 4: agents read the owner's work too")
	}
}

// ownerCanvas stores an owner's canvas the way build step 2 will make one
// (a thread whose author is the owner), straight in the server's database.
func (s *system) ownerCanvas() string {
	s.t.Helper()
	ctx := context.Background()
	st, err := sqlite.Open(ctx, filepath.Join(s.dir, "data", "cadenza.db"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer st.Close()
	var me spec.Me
	s.api("GET", "/v1/me", nil, &me)
	now := time.Now()
	th := &library.Thread{ID: kernel.NewID("t"), Owner: kernel.OwnerID(me.OwnerID), Author: spec.AuthorOwner, Title: "Copy rules",
		Status: spec.ThreadActive, NextSeq: 1, CreatedAt: now, UpdatedAt: now}
	if err := st.Library().CreateThread(ctx, th); err != nil {
		s.t.Fatal(err)
	}
	return th.ID
}

func machineOf(t *testing.T, s *system, name string) string {
	t.Helper()
	var ms spec.MachineList
	s.api("GET", "/v1/machines", nil, &ms)
	for _, m := range ms.Machines {
		if m.Name == name {
			return m.ID
		}
	}
	t.Fatalf("no machine %s", name)
	return ""
}
