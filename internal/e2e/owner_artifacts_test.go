package e2e

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// ownerUpload uploads data by signed link as the owner and adds it as one
// artifact, the way the apps do.
func (s *system) ownerUpload(title, name string, data []byte) (artifact string, file media.FileRef) {
	s.t.Helper()
	ref := s.uploadAs(s.owner, name, data)
	var out spec.PublishOutput
	if code := s.call(s.owner, "POST", "/api/v1/artifacts/uploads", spec.UploadArtifactInput{Title: title, Files: []media.FileRef{ref}}, &out); code != http.StatusCreated {
		s.t.Fatalf("upload: %d", code)
	}
	return out.ArtifactID, ref
}

// ownerCanvas writes a canvas draft and publishes it as version 1, which follows the access level.
func (s *system) ownerCanvas() string {
	s.t.Helper()
	s.newNotesFollowLevel()
	var d spec.DraftOutput
	s.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Copy rules", Body: "Keep the promo field visible."}, &d)
	var out spec.PublishOutput
	s.api("POST", "/api/v1/drafts/"+d.ID+"/publish", nil, &out)
	return out.ArtifactID
}

// readVersion is the version an agent reads, or 0 if it can't read it.
func (s *system) readVersion(key, id string) int {
	s.t.Helper()
	var out spec.ArtifactContent
	if s.call(key, "GET", "/api/v1/artifacts/"+id, nil, &out) != http.StatusOK {
		return 0
	}
	if len(out.Posts) != 1 || out.Posts[0].Seq != out.Artifact.Version {
		s.t.Fatalf("an agent reads the latest version only: %+v", out)
	}
	return out.Artifact.Version
}

func (s *system) listed(key, id string) bool {
	s.t.Helper()
	var list spec.ArtifactList
	s.call(key, "GET", "/api/v1/artifacts", nil, &list)
	for _, e := range list.Artifacts {
		if e.ID == id {
			return true
		}
	}
	return false
}

// The owner uploads, an agent asks for it, the owner
// allows, the agent reads it and its file.
func TestOwnerUploadAskAllowRead(t *testing.T) {
	s := start(t)
	agent := s.session(s.pair("vm0"), "vm0-a")
	upload, file := s.ownerUpload("Brand guide", "guide.html", []byte("<p>brand guide"))
	if !s.listed(agent, upload) || s.canRead(agent, upload) {
		t.Fatal("at level 2 the agent sees the upload exists and must ask")
	}
	if s.call(agent, "GET", "/api/v1/files/"+file.SHA256, nil, nil) != http.StatusNotFound {
		t.Fatal("no file link before the owner allows")
	}
	var asked spec.OpenRequestOutput
	s.call(agent, "POST", "/api/v1/artifacts/"+upload+"/request", spec.OpenRequestInput{Reason: "to match the brand"}, &asked)
	if asked.Status != spec.OpenWaiting {
		t.Fatalf("request %+v", asked)
	}
	var reqs spec.AccessRequestList
	s.api("GET", "/api/v1/access-requests", nil, &reqs)
	if len(reqs.Requests) != 1 || reqs.Requests[0].ArtifactID != upload {
		t.Fatalf("the owner sees the request: %+v", reqs)
	}
	s.api("POST", "/api/v1/access-requests/"+asked.RequestID+"/decide", spec.DecideInput{Decision: spec.DecisionAllow}, nil)
	if s.readVersion(agent, upload) != 1 || s.call(agent, "GET", "/api/v1/files/"+file.SHA256, nil, nil) != http.StatusOK {
		t.Fatal("allowed, the agent reads the upload and downloads its file")
	}
}

// Drafts are never readable; publishing makes versions, and agents read
// the latest.
func TestDraftsAndVersionsEndToEnd(t *testing.T) {
	s := start(t)
	agent := s.session(s.pair("vm0"), "vm0-a")
	s.setLevel(spec.LevelEverything)
	s.newNotesFollowLevel()
	img := s.uploadAs(s.owner, "chart.html", []byte("<p>chart"))
	var d spec.DraftOutput
	s.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Roadmap", Body: "![chart](file:" + img.SHA256 + ")", Files: []media.FileRef{img}}, &d)
	var list spec.ArtifactList
	s.call(agent, "GET", "/api/v1/artifacts", nil, &list)
	if len(list.Artifacts) != 0 || s.call(agent, "GET", "/api/v1/files/"+img.SHA256, nil, nil) != http.StatusNotFound {
		t.Fatal("a draft is never readable, not even at level 4")
	}
	var v1 spec.PublishOutput
	s.api("POST", "/api/v1/drafts/"+d.ID+"/publish", nil, &v1)
	s.api("POST", "/api/v1/drafts", spec.DraftInput{ArtifactID: v1.ArtifactID, Title: "Roadmap", Body: "Version two"}, &d)
	if s.readVersion(agent, v1.ArtifactID) != 1 {
		t.Fatal("while the next draft waits, agents read version 1")
	}
	s.api("POST", "/api/v1/drafts/"+d.ID+"/publish", nil, nil)
	if s.readVersion(agent, v1.ArtifactID) != 2 {
		t.Fatal("after publishing, agents read version 2")
	}
	var view spec.ThreadView
	s.api("GET", "/api/v1/threads/"+v1.ArtifactID, nil, &view)
	if len(view.Posts) != 2 {
		t.Fatalf("the owner keeps the history: %+v", view.Posts)
	}
}

// Renaming changes what search finds; deleting hides the artifact and
// removes its star.
func TestRenameAndDeleteEndToEnd(t *testing.T) {
	s := start(t)
	agent := s.session(s.pair("vm0"), "vm0-a")
	s.setLevel(spec.LevelEverything)
	canvas := s.ownerCanvas()
	s.api("POST", "/api/v1/artifacts/"+canvas+"/rename", spec.RenameArtifactInput{Title: "Launch checklist"}, nil)
	search := func(q string) []spec.LibraryItem {
		var p spec.LibraryPage
		s.api("GET", "/api/v1/library?"+url.Values{"q": {q}}.Encode(), nil, &p)
		return p.Items
	}
	if len(search("launch")) != 1 || len(search("copy")) != 0 {
		t.Fatal("search finds the new title only")
	}
	s.api("POST", "/api/v1/artifacts/"+canvas+"/star", nil, nil)
	s.api("DELETE", "/api/v1/artifacts/"+canvas, nil, nil)
	var p spec.LibraryPage
	s.api("GET", "/api/v1/library?star=1&archived=1", nil, &p)
	if len(p.Items) != 0 || p.Counts.Starred != 0 || p.Counts.Total != 0 {
		t.Fatalf("deleted: gone from the library and its star with it: %+v", p)
	}
	if s.call(agent, "GET", "/api/v1/artifacts/"+canvas, nil, nil) != http.StatusNotFound || s.listed(agent, canvas) {
		t.Fatal("deleted: agents find nothing")
	}
}
