package main

import (
	"io"
	"net/http"
	"slices"
	"testing"
)

func TestUnsentWordsAreFoundInWhatOthersRead(t *testing.T) {
	mai, omar := &person{key: "mai", handle: "mai"}, &person{key: "omar", handle: "omar"}
	word := secretOf(mai, 7)
	for asked, leaked := range map[string]bool{
		"mai /drafts/d_1":                     false,
		"mai /threads/t_1":                    false,
		"mai probing omar /threads/t_1":       true,
		"omar /shared/c_1":                    true,
		"an agent of mai s_1 /artifacts/t_1":  true,
		"an agent of omar s_2 /artifacts/t_1": true,
		"anyone page of note 3":               true,
	} {
		seen := map[string][]byte{asked: []byte(`{"title":"a ` + word + `.png","body":"` + word + `"}`), "omar /me": []byte(`{}`)}
		got := leaks(seen, []*person{mai, omar})
		if want := []string{asked + ": " + word}; leaked != slices.Equal(got, want) || !leaked && len(got) != 0 {
			t.Errorf("%s: got %q, a leak: %t", asked, got, leaked)
		}
	}
}

func TestATextThatIsNowhereIsAProblem(t *testing.T) {
	who := &person{key: "mai", token: "mai"}
	answers := map[string]string{
		"/api/v1/drafts":      `{"drafts":[{"id":"d_1"}]}`,
		"/api/v1/drafts/d_1":  `{"body":"new canvas"}`,
		"/api/v1/threads/t_1": `{"posts":[{"summary":"one"},{"summary":"two"}],"draft":{"id":"d_2"}}`,
		"/api/v1/drafts/d_2":  `{"body":"three"}`,
	}
	for text, problems := range map[string]int{"one": 0, "two": 0, "three": 0, "new canvas": 0, "tw": 1, "four": 1} {
		r := run{client: newClient("https://example.test", newReport(io.Discard), "v0.3.6"), people: []*person{who}, notes: []*note{{who: who, id: "t_1"}},
			written: map[*person][]string{who: {"one", text}}}
		r.http.Transport = standIn(func(q *http.Request) string { return answers[q.URL.Path] })
		r.nothingLost(t.Context())
		if got := len(r.report.problems); (got > 0) != (problems > 0) {
			t.Errorf("%q: problems %q, want %d", text, r.report.problems, problems)
		}
	}
}

func TestAPageShowsWhichVersionsAndSecretsItHas(t *testing.T) {
	n := &note{versions: []string{"1", "2"}}
	word := secretOf(&person{handle: "duc-tran"}, 3)
	if got := onPage(n, "<p>Bản 2.</p>"); got != "bản 2" {
		t.Errorf("got %q", got)
	}
	if got := onPage(n, "<p>Bản 1.</p>"+word); got != "bản 1, "+word {
		t.Errorf("got %q", got)
	}
}
