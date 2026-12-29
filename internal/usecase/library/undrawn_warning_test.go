package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The warning about a chart is made before the artifact of a new post is
// known, and still names it; a retry says the same.
func TestAChartThatIsNotDrawnIsToldWithItsArtifact(t *testing.T) {
	f := setup(t)
	in := library.ShowInput{Title: "Cost", RetryID: "r1", Attachments: []library.AttachmentInput{{Template: "data-report",
		Data: []byte(`{"headline":[{"label":"x","value":1}],"findings":["ok"],"chart":{"mrak":"bar","data":{"values":[{"x":1}]}}}`)}}}
	for _, call := range []string{"the post", "its retry"} {
		out, err := f.Library.Show(ctx, f.a, in)
		mustOK(t, err)
		if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], `did you mean "mark"?`) || !strings.HasSuffix(out.Warnings[0], "to artifact "+out.ThreadID) {
			t.Errorf("%s: warnings %q of artifact %s", call, out.Warnings, out.ThreadID)
		}
	}
}
