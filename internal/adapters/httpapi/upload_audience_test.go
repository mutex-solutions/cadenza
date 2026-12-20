package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// uploadServer has the owner, an agent, the paired machine and a stored file
// ready for upload-audience checks.
type uploadServer struct {
	h        *harness
	owner    string
	agent    string
	machines spec.MachineList
	pdf      media.FileRef
}

func newUploadServer(t *testing.T) uploadServer {
	t.Helper()
	h, owner, agent, _ := libraryHarness(t)
	h.mustCall(t, "POST", "/api/v1/access/level", owner, spec.AccessLevelInput{Level: spec.LevelEverything}, nil)
	var machines spec.MachineList
	h.mustCall(t, "GET", "/api/v1/machines", owner, nil, &machines)
	if len(machines.Machines) == 0 {
		t.Fatal("no machine paired")
	}
	pdf := media.FileRef{SHA256: sha("audience"), Size: 8, Type: media.TypePDF, Name: "plan.pdf"}
	h.upload(t, owner, pdf, []byte("audience"))
	return uploadServer{h: h, owner: owner, agent: agent, machines: machines, pdf: pdf}
}

// An upload's audience is part of the upload call: it takes effect at once,
// and the response echoes the applied rule.
func TestUploadOwnerOnlyAudienceOverHTTP(t *testing.T) {
	s := newUploadServer(t)
	var up spec.PublishOutput
	s.h.mustCall(t, "POST", "/api/v1/artifacts/uploads", s.owner, spec.UploadArtifactInput{Files: []media.FileRef{s.pdf},
		Rule: spec.RuleOwnerOnly}, &up)
	if up.Rule != spec.RuleOwnerOnly || up.Hidden || up.MachineID != "" {
		t.Fatalf("upload output does not echo the applied audience: %+v", up)
	}
	var acc spec.ArtifactAccess
	s.h.mustCall(t, "GET", "/api/v1/artifacts/"+up.ArtifactID+"/access", s.owner, nil, &acc)
	if acc.Rule != spec.RuleOwnerOnly || acc.Hidden {
		t.Fatalf("only-you upload access %+v", acc)
	}
	if code, _ := s.h.call(t, "GET", "/api/v1/artifacts/"+up.ArtifactID, s.agent, nil, nil); code != http.StatusForbidden {
		t.Fatalf("level 4 read an Only you upload: %d", code)
	}
}

// A machine rule and Hidden are applied atomically and echoed.
func TestUploadMachineAndHiddenAudienceOverHTTP(t *testing.T) {
	s := newUploadServer(t)
	var up spec.PublishOutput
	s.h.mustCall(t, "POST", "/api/v1/artifacts/uploads", s.owner, spec.UploadArtifactInput{Files: []media.FileRef{s.pdf},
		Rule: spec.RuleMachine, MachineID: s.machines.Machines[0].ID, Hidden: true}, &up)
	if up.Rule != spec.RuleMachine || up.MachineID != s.machines.Machines[0].ID || !up.Hidden {
		t.Fatalf("upload output does not echo the machine audience: %+v", up)
	}
	var acc spec.ArtifactAccess
	s.h.mustCall(t, "GET", "/api/v1/artifacts/"+up.ArtifactID+"/access", s.owner, nil, &acc)
	if acc.Rule != spec.RuleMachine || acc.MachineID != s.machines.Machines[0].ID || !acc.Hidden {
		t.Fatalf("machine upload access %+v", acc)
	}
	if code, _ := s.h.call(t, "GET", "/api/v1/artifacts/"+up.ArtifactID, s.agent, nil, nil); code != http.StatusOK {
		t.Fatalf("the chosen machine cannot read the upload: %d", code)
	}
}

// An upload that omits the audience still follows the level and echoes that.
func TestUploadDefaultAudienceOverHTTP(t *testing.T) {
	s := newUploadServer(t)
	var up spec.PublishOutput
	s.h.mustCall(t, "POST", "/api/v1/artifacts/uploads", s.owner, spec.UploadArtifactInput{Files: []media.FileRef{s.pdf}}, &up)
	if up.Rule != spec.RuleFollow || up.Hidden {
		t.Fatalf("default upload audience %+v", up)
	}
}

// An unknown rule is 400 and a missing machine is 404, without making an
// artifact either way.
func TestUploadRefusesBadAudienceOverHTTP(t *testing.T) {
	s := newUploadServer(t)
	var before spec.LibraryPage
	s.h.mustCall(t, "GET", "/api/v1/library", s.owner, nil, &before)
	bad := []struct {
		in   spec.UploadArtifactInput
		want int
	}{
		{spec.UploadArtifactInput{Files: []media.FileRef{s.pdf}, Rule: "anyone"}, http.StatusBadRequest},
		{spec.UploadArtifactInput{Files: []media.FileRef{s.pdf}, Rule: spec.RuleMachine, MachineID: "m_missing"}, http.StatusNotFound},
	}
	for _, c := range bad {
		code, e := s.h.call(t, "POST", "/api/v1/artifacts/uploads", s.owner, c.in, nil)
		if code != c.want {
			t.Errorf("invalid audience %+v: %d %+v, want %d", c.in, code, e, c.want)
		}
	}
	var after spec.LibraryPage
	s.h.mustCall(t, "GET", "/api/v1/library", s.owner, nil, &after)
	if after.Counts.Total != before.Counts.Total {
		t.Fatalf("a refused audience made an artifact: %d, want %d", after.Counts.Total, before.Counts.Total)
	}
}

// A changed-audience retry returns 409 naming the existing artifact.
func TestUploadRetryConflictNamesArtifactOverHTTP(t *testing.T) {
	s := newUploadServer(t)
	in := spec.UploadArtifactInput{Files: []media.FileRef{s.pdf}, RetryID: "conflict", Rule: spec.RuleOwnerOnly}
	var up spec.PublishOutput
	s.h.mustCall(t, "POST", "/api/v1/artifacts/uploads", s.owner, in, &up)
	in.Rule = spec.RuleAllAgents
	code, e := s.h.call(t, "POST", "/api/v1/artifacts/uploads", s.owner, in, nil)
	if code != http.StatusConflict || e.ArtifactID != up.ArtifactID {
		t.Fatalf("conflict: %d %+v, want conflict naming %s", code, e, up.ArtifactID)
	}
}
