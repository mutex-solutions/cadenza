package httpapi_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// An invited person and their agent get a note's HTML as it is shown, without
// the sign the server stores it with.
func TestInvitedReadersGetANotesHTMLAsShown(t *testing.T) {
	w := newOwnersArtifact(t)
	key, _ := w.Session(t, w.machineOf(t, w.eve, "home"), "reader")
	w.mustCall(t, "POST", "/api/v1/access/level", w.eveToken, spec.AccessLevelInput{Level: 4}, nil)
	var agent spec.ArtifactContent
	w.mustCall(t, "GET", "/api/v1/artifacts/"+w.note+"?originals=true", key, nil, &agent)
	if len(agent.Posts) == 0 || !strings.HasPrefix(agent.Posts[0].SummaryHTML, "<p>") {
		t.Fatalf("the agent got %+v", agent.Posts)
	}
}
