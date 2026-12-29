package harness

import (
	"net/http"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The library a browser is shown is mixed and recent, its pictures open, and
// a folder that holds it is used again.
func TestALibraryToShow(t *testing.T) {
	const artifacts = 60
	cache, dir := t.TempDir(), t.TempDir()
	total := 0
	for _, again := range []bool{false, true} {
		env, err := StartShown(t.Context(), Engine{Name: "sqlite"}, artifacts, cache, dir)
		if err != nil {
			t.Fatal(err)
		}
		c := NewClient(env.URL)
		var login spec.LoginOutput
		if _, err := c.Do(t.Context(), Call{Method: "POST", Path: "/api/v1/auth/login", Body: spec.LoginInput{Password: dataset.Password}}, &login); err != nil {
			t.Fatal(err)
		}
		var page spec.LibraryPage
		if _, err := c.Do(t.Context(), Call{Method: "GET", Path: "/api/v1/library?limit=200", Token: login.Token}, &page); err != nil {
			t.Fatal(err)
		}
		checkShown(t, page)
		if again && page.Counts.Total != total {
			t.Errorf("the folder's library has %d artifacts the second time, had %d", page.Counts.Total, total)
		}
		total = page.Counts.Total
		if err := env.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func checkShown(t *testing.T, page spec.LibraryPage) {
	t.Helper()
	kinds, picture := map[string]int{}, ""
	for _, i := range page.Items {
		kinds[i.Kind]++
		if i.Kind == spec.KindUpload && i.ThumbURL != "" {
			picture = i.ThumbURL
		}
	}
	for _, kind := range []string{spec.KindPost, spec.KindCanvas, spec.KindUpload} {
		if kinds[kind] == 0 {
			t.Errorf("no artifact of kind %s among %v", kind, kinds)
		}
	}
	if age := time.Since(time.UnixMilli(page.Items[0].UpdatedAt)); age < 0 || age > time.Hour {
		t.Errorf("the newest artifact is %s old, want one from now", age)
	}
	if picture == "" {
		t.Fatal("no upload shows a picture")
	}
	res, err := http.Get(picture) //nolint:gosec,noctx // the test's own server
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("a row's picture answers %d", res.StatusCode)
	}
}
