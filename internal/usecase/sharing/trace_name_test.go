package sharing

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestPageToldHasNoNameEvenWithoutAHandle(t *testing.T) {
	line := &library.TraceLine{Action: librarydomain.TracePageTold, SubjectKind: librarydomain.SubjectPerson, SubjectID: "bao"}
	people := map[kernel.OwnerID]*Person{"bao": {Name: "Bao"}}
	got := traceEntry(line, people)
	if got.About == nil || got.About.Name != "" || people["bao"].Name != "Bao" {
		t.Fatalf("about: %+v", got.About)
	}
}
