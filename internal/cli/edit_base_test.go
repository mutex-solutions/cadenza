package cli

// A post must name the work its own session opened successfully, not
// merely the last version number returned to a process in the folder.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

type editServer struct {
	version, postedBase int
	withFile            bool
	acks                int
}

func (s *editServer) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	w := httptest.NewRecorder()
	w.Header().Set("Content-Type", "application/json")
	switch r.Method + " " + r.URL.Path {
	case "GET " + openPath:
		post := spec.PostView{ID: fmt.Sprintf("p_%d", s.version), Seq: s.version, Summary: "Plan"}
		if s.withFile {
			post.Attachments = []spec.AttachmentView{{File: &media.FileRef{SHA256: shaA, Name: "plan.pdf"}}}
		}
		if err := json.NewEncoder(w).Encode(spec.ArtifactContent{Artifact: spec.ArtifactEntry{ID: openID, Access: spec.AccessRead},
			Version: s.version, Posts: []spec.PostView{post}}); err != nil {
			return nil, err
		}
	case "GET /api/v1/files/" + shaA:
		writeFakeError(w, http.StatusNotFound, "not_found", "file missing", "try later")
	case "POST /api/v1/responses/ack":
		s.acks++
		fmt.Fprint(w, `{}`)
	case "POST /api/v1/posts":
		var in struct {
			Base int `json:"base_version"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		s.postedBase = in.Base
		fmt.Fprintf(w, `{"thread":%q,"post":"p_3","version":3}`, openID)
	default:
		return nil, fmt.Errorf("unexpected call %s %s", r.Method, r.URL.Path)
	}
	return w.Result(), nil
}

func (s *editServer) run(h *cliHarness, success bool, args ...string) {
	h.t.Helper()
	var stderr bytes.Buffer
	a := h.app(io.Discard, &stderr)
	a.HTTP = &http.Client{Transport: s}
	if code := a.Run(args); (code == spec.ExitOK) != success {
		h.t.Fatalf("%s exited %d: %s", args[0], code, &stderr)
	}
}

func TestEditorsInOneFolderKeepSeparateBases(t *testing.T) {
	h := newCLIHarness(t)
	const server = "https://cadenza.test"
	h.pair(server)
	if err := h.app(io.Discard, io.Discard).saveSessionKey(server, "claude-code", "sess-2", "second-session-key"); err != nil {
		t.Fatal(err)
	}
	s := &editServer{version: 1}
	s.run(h, true, "open", openID)
	h.env["CLAUDE_CODE_SESSION_ID"] = "sess-2"
	s.version = 2
	s.run(h, true, "open", openID)
	h.env["CLAUDE_CODE_SESSION_ID"] = "sess-1"
	s.run(h, true, "post", "--artifact", openID, "--title", "Plan", "--template", "note", "--data", `{"body":"my draft"}`)
	if s.acks != 2 || s.postedBase != 1 {
		t.Fatalf("%d acknowledgements, first session posted from v%d; only the second session opened v2", s.acks, s.postedBase)
	}
}

func TestFailedOpenKeepsLastReadBase(t *testing.T) {
	h := newCLIHarness(t)
	h.pair("https://cadenza.test")
	s := &editServer{version: 1}
	s.run(h, true, "open", openID)
	s.version, s.withFile = 2, true
	s.run(h, false, "open", openID)
	s.run(h, true, "post", "--artifact", openID, "--title", "Plan", "--template", "note", "--data", `{"body":"my edit"}`)
	if s.acks != 1 || s.postedBase != 1 {
		t.Fatalf("%d acknowledgements, post names v%d; only v1 opened successfully", s.acks, s.postedBase)
	}
}
