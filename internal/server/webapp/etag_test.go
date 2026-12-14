package webapp

import (
	"strings"
	"testing"
)

func TestRevalidatedFilesHaveETags(t *testing.T) {
	h := handler(prunedApp(t))
	tags := map[string]string{}
	for _, accept := range []string{"br", "gzip", ""} {
		r := request(h, "GET", "/sw.js", "Accept-Encoding", accept)
		tag := r.Header().Get("ETag")
		if !strings.HasPrefix(tag, `"`) || !strings.HasSuffix(tag, `"`) || r.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("accept %q: ETag %q, Cache-Control %q", accept, tag, r.Header().Get("Cache-Control"))
		}
		tags[tag] = accept
	}
	if len(tags) != 3 {
		t.Errorf("each encoding is its own representation and needs its own tag, got %v", tags)
	}
	if r := request(h, "GET", "/assets/app-1.js", "Accept-Encoding", "br"); r.Header().Get("ETag") != "" {
		t.Error("immutable hashed assets need no ETag")
	}
}

func TestIfNoneMatch(t *testing.T) {
	h := handler(prunedApp(t))
	tag := request(h, "GET", "/sw.js", "Accept-Encoding", "br").Header().Get("ETag")
	cases := []struct {
		name, inm string
		want      int
	}{
		{"same tag", tag, 304},
		{"weak form", "W/" + tag, 304},
		{"in a list", `"other", ` + tag, 304},
		{"any", "*", 304},
		{"other tag", `"other"`, 200},
		{"another encoding's tag", strings.TrimSuffix(tag, `-br"`) + `-gzip"`, 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := request(h, "GET", "/sw.js", "Accept-Encoding", "br", "If-None-Match", c.inm)
			if r.Code != c.want {
				t.Fatalf("status %d, want %d", r.Code, c.want)
			}
			if c.want == 304 && (r.Body.Len() != 0 || r.Header().Get("ETag") != tag || r.Header().Get("Vary") != "Accept-Encoding") {
				t.Errorf("304: %d body bytes, ETag %q, Vary %q", r.Body.Len(), r.Header().Get("ETag"), r.Header().Get("Vary"))
			}
		})
	}
}

func TestIndexIsRevalidatedOnEveryAppRoute(t *testing.T) {
	h := handler(prunedApp(t))
	root := request(h, "GET", "/")
	tag := root.Header().Get("ETag")
	if tag == "" || root.Body.String() != "<html>app</html>" {
		t.Fatalf("index: ETag %q body %q", tag, root.Body)
	}
	for _, p := range []string{"/", "/t/t_abc", "/index.html"} {
		r := request(h, "GET", p, "If-None-Match", tag)
		if r.Code != 304 || r.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s: %d, Cache-Control %q", p, r.Code, r.Header().Get("Cache-Control"))
		}
	}
	changed := prunedApp(t)
	changed["index.html"].Data = []byte("<html>new release</html>")
	if r := request(handler(changed), "GET", "/", "If-None-Match", tag); r.Code != 200 {
		t.Error("a new release must not match the old tag")
	}
}

func TestMatchesETag(t *testing.T) {
	cases := []struct {
		header, etag string
		want         bool
	}{
		{`"a"`, `"a"`, true},
		{`W/"a"`, `"a"`, true},
		{` "b" , "a" `, `"a"`, true},
		{"*", `"a"`, true},
		{`"b"`, `"a"`, false},
		{`,`, `"a"`, false},
		{`"a-br"`, `"a"`, false},
	}
	for _, c := range cases {
		if got := matchesETag(c.header, c.etag); got != c.want {
			t.Errorf("matchesETag(%q, %q) = %v, want %v", c.header, c.etag, got, c.want)
		}
	}
}
