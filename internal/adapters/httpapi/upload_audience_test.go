package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An upload's audience is part of the upload call: it takes effect at once,
// and an invalid audience is refused without creating anything.
func TestUploadAudienceOverHTTP(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	h.mustCall(t, "POST", "/v1/access/level", owner, spec.AccessLevelInput{Level: spec.LevelEverything}, nil)
	var machines spec.MachineList
	h.mustCall(t, "GET", "/v1/machines", owner, nil, &machines)
	if len(machines.Machines) == 0 {
		t.Fatal("no machine paired")
	}
	pdf := media.FileRef{SHA256: sha("audience"), Size: 8, Type: media.TypePDF, Name: "plan.pdf"}
	h.upload(t, owner, pdf, []byte("audience"))

	var up spec.PublishOutput
	h.mustCall(t, "POST", "/v1/artifacts/uploads", owner, spec.UploadArtifactInput{Files: []media.FileRef{pdf},
		Rule: spec.RuleOwnerOnly}, &up)
	var acc spec.ArtifactAccess
	h.mustCall(t, "GET", "/v1/artifacts/"+up.ArtifactID+"/access", owner, nil, &acc)
	if acc.Rule != spec.RuleOwnerOnly || acc.Hidden {
		t.Fatalf("only-you upload access %+v", acc)
	}
	if code, _ := h.call(t, "GET", "/v1/artifacts/"+up.ArtifactID, agent, nil, nil); code != http.StatusForbidden {
		t.Fatalf("level 4 read an Only you upload: %d", code)
	}

	var machineUp spec.PublishOutput
	h.mustCall(t, "POST", "/v1/artifacts/uploads", owner, spec.UploadArtifactInput{Files: []media.FileRef{pdf},
		Rule: spec.RuleMachine, MachineID: machines.Machines[0].ID, Hidden: true}, &machineUp)
	h.mustCall(t, "GET", "/v1/artifacts/"+machineUp.ArtifactID+"/access", owner, nil, &acc)
	if acc.Rule != spec.RuleMachine || acc.MachineID != machines.Machines[0].ID || !acc.Hidden {
		t.Fatalf("machine upload access %+v", acc)
	}
	if code, _ := h.call(t, "GET", "/v1/artifacts/"+machineUp.ArtifactID, agent, nil, nil); code != http.StatusOK {
		t.Fatalf("the chosen machine cannot read the upload: %d", code)
	}

	var before spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library", owner, nil, &before)
	for _, in := range []spec.UploadArtifactInput{
		{Files: []media.FileRef{pdf}, Rule: "anyone"},
		{Files: []media.FileRef{pdf}, Rule: spec.RuleMachine, MachineID: "m_missing"},
	} {
		if code, _ := h.call(t, "POST", "/v1/artifacts/uploads", owner, in, nil); code < 300 {
			t.Fatalf("invalid audience accepted: %+v", in)
		}
	}
	var after spec.LibraryPage
	h.mustCall(t, "GET", "/v1/library", owner, nil, &after)
	if after.Counts.Total != before.Counts.Total {
		t.Fatalf("a refused audience made an artifact: %d, want %d", after.Counts.Total, before.Counts.Total)
	}
}
