package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// importedWords is an artifact whose text names somebody, made by import so
// the name was never mentioned at save: copying, publishing or exporting it
// must not mention the name either.
func (f *fixture) importedWords(t *testing.T, body string) string {
	t.Helper()
	out, err := f.Library.Import(ctx, f.ana, library.Imported{Title: "Words", Body: body})
	must(t, err)
	return out.ArtifactID
}

// nobodyShared resolves every pending word and fails the test when anything
// was shared or asked about afterwards.
func (f *fixture) nobodyShared(t *testing.T, artifact string) {
	t.Helper()
	must(t, f.Sharing.ProcessMentions(ctx))
	rows, err := f.Store.Sharing().ListSharePeople(ctx, f.ana, artifact)
	must(t, err)
	if len(rows) != 0 {
		t.Fatalf("shared with %d people", len(rows))
	}
	qs, err := f.Sharing.MentionQuestions(ctx, library.Caller{Account: f.ana}, artifact)
	must(t, err)
	if len(qs) != 0 {
		t.Fatalf("asked about %d people", len(qs))
	}
}

// A copy holds the words as plain text: a name in them lights up nothing and
// invites nobody.
func TestACopyMadeFromTextWithNamesInvitesNobody(t *testing.T) {
	f := setup(t)
	art := f.importedWords(t, "@bao")
	f.sendOf(t, art, "@chi")
	f.nobodyShared(t, art)
}

// A public page shows a name as plain text: publishing never invites anybody.
func TestAPublicPageMadeFromTextWithNamesInvitesNobody(t *testing.T) {
	f := setup(t)
	art := f.importedWords(t, "@bao")
	host, svc, _ := f.publishing(t)
	_, err := svc.Publish(ctx, f.ana, art, sharing.PublishInput{HostID: host})
	must(t, err)
	f.nobodyShared(t, art)
}

// An export writes the words out, it shares nothing with them.
func TestAnExportMadeFromTextWithNamesInvitesNobody(t *testing.T) {
	f := setup(t)
	art := f.importedWords(t, "@bao")
	_, err := f.Library.Export(ctx, f.ana, art, 0)
	must(t, err)
	f.nobodyShared(t, art)
}
