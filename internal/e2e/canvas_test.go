package e2e

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// firstPost is the artifact's first version as the owner sees it.
func (s *system) firstPost(id string) spec.PostView {
	s.t.Helper()
	var v spec.ThreadView
	s.api("GET", "/api/v1/threads/"+id, nil, &v)
	if len(v.Posts) == 0 {
		s.t.Fatalf("%s has no version", id)
	}
	return v.Posts[0]
}

// moveAccount exports the owner's account from s and imports it into to.
func (s *system) moveAccount(to *system) {
	s.t.Helper()
	to.importAccount(s.exportAccount())
}

func (s *system) exportAccount() []byte {
	s.t.Helper()
	req, _ := http.NewRequest("GET", s.url+"/api/v1/account/export?id=move", nil)
	req.Header.Set("Authorization", "Bearer "+s.owner)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	file, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK {
		s.t.Fatalf("export: %d %v", res.StatusCode, err)
	}
	var st spec.ExportStatus
	if s.api("GET", "/api/v1/account/export/status?id=move", nil, &st); st.State != "done" || st.Missing != 0 {
		s.t.Fatalf("export status: %+v", st)
	}
	return file
}

func (s *system) importAccount(file []byte) {
	s.t.Helper()
	req, _ := http.NewRequest("POST", s.url+"/api/v1/account/import", bytes.NewReader(file))
	req.Header.Set("Authorization", "Bearer "+s.owner)
	req.Header.Set("Content-Type", "application/zip")
	in, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer in.Body.Close()
	if b, _ := io.ReadAll(in.Body); in.StatusCode != http.StatusOK {
		s.t.Fatalf("import: %d %s", in.StatusCode, b)
	}
}

// A canvas of the longest body, with two pictures of one name, is published
// whole with its pictures in place, and is the same after its account moved
// to another server.
func TestLongCanvasWithPicturesMovesWhole(t *testing.T) {
	a, b := start(t), start(t)
	red := uploadAsOwner(t, a, "image.webp", []byte("red"))
	blue := uploadAsOwner(t, a, "image.webp", []byte("blue"))
	const end = "THE-END"
	head := "![pic](./image.webp) ![other](file:" + blue.SHA256 + ")\n\n"
	body := head + strings.Repeat("chữ ", (spec.MaxCanvasBody-len(head)-len(end))/4) + end
	var d spec.DraftOutput
	a.api("POST", "/api/v1/drafts", spec.DraftInput{Title: "Long", Body: body, Files: []media.FileRef{red, blue}}, &d)
	var pub spec.PublishOutput
	a.api("POST", "/api/v1/drafts/"+d.ID+"/publish", nil, &pub)

	from := a.firstPost(pub.ArtifactID)
	want := `<p><img src="cadenza-file:` + red.SHA256 + `" alt="pic"> <img src="cadenza-file:` + blue.SHA256 + `" alt="other"></p>`
	if !strings.HasPrefix(from.SummaryHTML, want) || !strings.Contains(from.SummaryHTML, end) {
		t.Fatalf("published %.300s … %s", from.SummaryHTML, from.SummaryHTML[len(from.SummaryHTML)-40:])
	}
	a.moveAccount(b)
	if to := b.firstPost(pub.ArtifactID); to.Summary != body || to.SummaryHTML != from.SummaryHTML {
		t.Fatalf("imported %d of %d characters, HTML %.300s", len(to.Summary), len(body), to.SummaryHTML)
	}
}

// An agent opens what it posted, though its chart lists checksums.
func TestOpenWithChecksumsInAChart(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	data := `{"headline":[{"label":"files","value":1}],"findings":["ok"],"chart":{"mark":"bar","data":{"values":[` +
		`{"name":"app.tar.gz","sha256":"` + strings.Repeat("b", 64) + `","size":12}]}}}`
	show := s.mustCadenza("post", "--title", "sizes", "--template", "data-report", "--data", data)
	if out, code := s.cadenza("open", show["thread"].(string)); code != spec.ExitOK || !strings.Contains(out, "app.tar.gz") {
		t.Fatalf("open: exit %d: %s %s", code, out, s.stderr.String())
	}
}
