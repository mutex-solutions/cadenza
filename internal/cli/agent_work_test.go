// These command tests use an in-memory transport and no running server.
package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

func agentResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestPlanReviewKeepsTheEndOfALongStep(t *testing.T) {
	a, _, _ := fakeApp(t)
	c := &client{a: a, server: "https://example.test"}
	var posts []spec.ShowInput
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		var in spec.ShowInput
		must(t, json.NewDecoder(r.Body).Decode(&in))
		posts = append(posts, in)
		return agentResponse(`{"question":"q_1"}`), nil
	})}
	for _, ending := range []string{"Use blue.", "Use green."} {
		f, err := parseCommandFlags("plan-check", nil)
		must(t, err)
		plan := "# Colours\n- " + strings.Repeat("word ", 60) + ending
		_, err = a.postPlan(t.Context(), c, f, plan)
		must(t, err)
		if !bytes.Contains(mustJSON(t, posts[len(posts)-1]), []byte(ending)) {
			t.Errorf("review omitted %q", ending)
		}
	}
	if posts[0].RetryID == posts[1].RetryID {
		t.Error("different plans reuse the same review id")
	}
}

func TestOpenLatestAfterLongHistory(t *testing.T) {
	h := newCLIHarness(t)
	h.pair("https://example.test")
	var out, stderr bytes.Buffer
	a := h.app(&out, &stderr)
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			return agentResponse(`{}`), nil
		}
		text := strings.Repeat("a", 99000)
		data := mustJSON(t, template.View{Template: "note", Slots: []template.ViewSlot{{
			Name: "body", Block: template.BlockText, Value: template.Markdown{MD: text, HTML: "<p>" + text + "</p>"},
		}}})
		parts := []io.Reader{strings.NewReader(fmt.Sprintf(`{"artifact":{"id":%q},"version":86,"posts":[`, openID))}
		for seq := 1; seq <= 85; seq++ {
			prefix := fmt.Sprintf(`{"id":"p_%d","seq":%d,"attachments":[{"template":"note","data":`, seq, seq)
			parts = append(parts, strings.NewReader(prefix), bytes.NewReader(data), strings.NewReader(`}]},`))
		}
		parts = append(parts, strings.NewReader(`{"id":"p_86","seq":86,"title":"Latest"}]}`))
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(io.MultiReader(parts...))}, nil
	})}
	if code := a.Run([]string{"open", openID}); code != 0 || !strings.Contains(out.String(), "Latest") {
		t.Fatalf("opening version 86: exit %d, %s", code, &stderr)
	}
}

func TestPicturePostChecksFeaturesOnce(t *testing.T) {
	h := newCLIHarness(t)
	h.pair("https://example.test")
	must(t, os.WriteFile(filepath.Join(h.cwd, "after.png"), pngBytes(t, 40, 30), 0o600))
	var stderr bytes.Buffer
	a := h.app(io.Discard, &stderr)
	var paths []string
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Body != nil {
			defer r.Body.Close()
		}
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/api/v1/version" {
			return agentResponse(string(mustJSON(t, spec.Version{Server: "1.0.0", Features: spec.ServerFeatures()}))), nil
		}
		return agentResponse(`{}`), nil
	})}
	args := []string{"post", "--title", "Design", "--template", "ui-change", "--ask", askExample,
		"--data", `{"summary":"x","after":{"file":"after.png","alt":"New form"}}`}
	if code := a.Run(args); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	if strings.Count(strings.Join(paths, " "), "/api/v1/version") != 1 {
		t.Errorf("want one feature check, got %v", paths)
	}
}

func TestPagePostChecksFeaturesOncePerCommand(t *testing.T) {
	h := newCLIHarness(t)
	h.pair("https://example.test")
	var stderr bytes.Buffer
	a := h.app(io.Discard, &stderr)
	versions := 0
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/version" {
			versions++
			return agentResponse(string(mustJSON(t, spec.Version{Server: "1.0.0", Features: spec.ServerFeatures()}))), nil
		}
		defer r.Body.Close()
		return agentResponse(`{}`), nil
	})}
	for range 2 {
		if code := a.Run([]string{"post", "--title", "Pages", "--ask", askExample, "--data", template.LayoutExample}); code != 0 {
			t.Fatalf("exit %d: %s", code, &stderr)
		}
	}
	if versions != 2 {
		t.Errorf("%d feature checks in two commands", versions)
	}
}

func TestTooManyAttachmentsStopBeforeUpload(t *testing.T) {
	h := newCLIHarness(t)
	h.pair("https://example.test")
	args := []string{"post", "--title", "Drafts"}
	for i := range 21 {
		name := fmt.Sprintf("draft%d.html", i)
		must(t, os.WriteFile(filepath.Join(h.cwd, name), []byte("<p>"+name+"</p>"), 0o600))
		args = append(args, name)
	}
	var stderr bytes.Buffer
	a := h.app(io.Discard, &stderr)
	puts := 0
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		switch r.URL.Path {
		case "/api/v1/uploads":
			var in spec.UploadRequest
			must(t, json.NewDecoder(r.Body).Decode(&in))
			var out spec.UploadResponse
			for _, file := range in.Files {
				out.Uploads = append(out.Uploads, spec.Upload{SHA256: file.SHA256, URL: "https://example.test/blob"})
			}
			return agentResponse(string(mustJSON(t, out))), nil
		case "/blob":
			_, err := io.Copy(io.Discard, r.Body)
			must(t, err)
			puts++
			return agentResponse(""), nil
		default:
			res := agentResponse(`{"error":{"kind":"invalid","message":"a post needs 1 to 20 attachments, got 21"}}`)
			res.StatusCode = http.StatusBadRequest
			return res, nil
		}
	})}
	if code := a.Run(args); code != spec.ExitError || puts != 0 || !strings.Contains(stderr.String(), "20") {
		t.Fatalf("exit %d after %d uploads: %s", code, puts, &stderr)
	}
}
