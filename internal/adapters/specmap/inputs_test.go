package specmap

import (
	"reflect"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Upload, publish and send inputs carry their optional fields through unchanged.
func TestUploadAndSharingInputsRoundTrip(t *testing.T) {
	file := media.FileRef{SHA256: "ab", Size: 1, Type: media.TypePNG, Name: "a.png"}
	up := UploadArtifactInputFromSpec(spec.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{file}, RetryID: "r1",
		Rule: spec.RuleMachine, MachineID: "m_1", Hidden: true})
	wantUp := library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{file}, RetryID: "r1",
		Rule: spec.RuleMachine, MachineID: "m_1", Hidden: true}
	if !reflect.DeepEqual(up, wantUp) {
		t.Fatalf("upload input %+v, want %+v", up, wantUp)
	}
	pub := PublishInputFromSpec(spec.PublishInput{HostID: "h_1", Sync: true, Version: 2})
	if !reflect.DeepEqual(pub, sharing.PublishInput{HostID: "h_1", Sync: true, Version: 2}) {
		t.Fatalf("publish input %+v", pub)
	}
	send := SendInputFromSpec(spec.SendInput{To: "@bao", HostID: "h_1", Sync: true, Version: 3})
	if !reflect.DeepEqual(send, sharing.SendInput{To: "@bao", HostID: "h_1", Sync: true, Version: 3}) {
		t.Fatalf("send input %+v", send)
	}
	out := PublishOutputToSpec(library.PublishOutput{ArtifactID: "t_1", PostID: "p_1", Version: 1,
		Rule: spec.RuleOwnerOnly, MachineID: "m_1", Hidden: true})
	wantOut := spec.PublishOutput{ArtifactID: "t_1", PostID: "p_1", Version: 1,
		Rule: spec.RuleOwnerOnly, MachineID: "m_1", Hidden: true}
	if !reflect.DeepEqual(out, wantOut) {
		t.Fatalf("publish output %+v, want %+v", out, wantOut)
	}
}

// What the counter-notice's form told its sender reaches the use case.
func TestCounterInputKeepsWhetherTheSenderIsShown(t *testing.T) {
	for _, told := range []bool{false, true} {
		if got := CounterInputFromSpec(spec.CounterInput{Name: "Bo", SenderShown: told}); got.SenderShown != told || got.Name != "Bo" {
			t.Errorf("told %v: %+v", told, got)
		}
	}
}
