package httpapi_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// links/resolve answers with or without credentials; only the owner's open
// private links, and nobody else learns whether they exist (R46).
func TestLinkResolveIsRateLimited(t *testing.T) {
	h := newHarness(t)
	link := "/api/v1/links/resolve?url=" + url.QueryEscape("https://cadenza.test/a/t_x")
	for range 120 {
		h.mustCall(t, "GET", link, "", nil, nil)
	}
	if code, _ := h.call(t, "GET", link, "", nil, nil); code != 429 {
		t.Fatalf("lookup 121 in a minute: %d", code)
	}
}

func TestLinkResolve(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Owner(t)
	sessionKey, author := h.Session(t, h.Machine(t, "vm0"), "author")
	ref := h.UploadAs(t, author, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := h.Library.Show(context.Background(), author, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(link, token string) spec.LinkResolution {
		t.Helper()
		var out spec.LinkResolution
		h.mustCall(t, "GET", "/api/v1/links/resolve?url="+url.QueryEscape(link), token, nil, &out)
		return out
	}
	mine, missing := "https://cadenza.test/a/"+show.ThreadID, "https://cadenza.test/a/t_missing"
	cases := []struct {
		name, link, token, state, title string
	}{
		{"owner", mine, owner, spec.LinkOpen, "Checkout"},
		{"owner, missing", missing, owner, spec.LinkNotFound, ""},
		{"signed out", mine, "", spec.LinkSignIn, ""},
		{"an agent", mine, sessionKey, spec.LinkSignIn, ""},
		{"a bad token", mine, "nope", spec.LinkSignIn, ""},
		// A missing link must look like any private one to someone signed out.
		{"signed out, missing", missing, "", spec.LinkSignIn, ""},
		{"an agent, missing", missing, sessionKey, spec.LinkSignIn, ""},
		{"public copy before share hosts", "cadenza.test/p/team-retro", "", spec.LinkNotFound, ""},
		{"other host", "https://elsewhere.io/a/x", owner, spec.LinkOtherHost, ""},
	}
	for _, c := range cases {
		if r := resolve(c.link, c.token); r.State != c.state || r.Title != c.title {
			t.Errorf("%s: %+v, want %s %q", c.name, r, c.state, c.title)
		}
	}
	if code, e := h.call(t, "GET", "/api/v1/links/resolve?url=hello", "", nil, nil); code != 400 || e.Kind != "invalid" {
		t.Errorf("not a link: %d %+v", code, e)
	}
}

// A /s link sent to the caller and waiting for their answer resolves as
// pending, with the share to accept; to anyone else it is not found.
func TestLinkResolvePendingShare(t *testing.T) {
	h := newHarness(t)
	ana, _ := h.Public(t)
	h.Handle(t, ana, "ana")
	_, baoTok := h.Person(t, "bao")
	_, chiTok := h.Person(t, "chi")
	_, actor := h.Session(t, h.Machine(t, "vm"), "s1")
	file := h.UploadAs(t, actor, "a.png", media.TypePNG, []byte("pixels"))
	out, err := h.Library.Show(ctx, actor, library.ShowInput{Title: "Plan", Summary: "x", RetryID: "r1",
		Attachments: []library.AttachmentInput{{File: &file}}})
	if err != nil {
		t.Fatal(err)
	}
	sent, err := h.Sharing.Send(ctx, ana, out.ThreadID, sharing.SendInput{To: "@bao"})
	if err != nil {
		t.Fatal(err)
	}
	var r spec.LinkResolution
	h.mustCall(t, "GET", "/api/v1/links/resolve?url="+url.QueryEscape(sent.Link), baoTok, nil, &r)
	var shared spec.SharedList
	h.mustCall(t, "GET", "/api/v1/shared", baoTok, nil, &shared)
	if r.State != spec.LinkPending || r.Title != "" || len(shared.Items) != 1 || r.ShareID != shared.Items[0].ID {
		t.Fatalf("bao: %+v (shared %+v)", r, shared.Items)
	}
	r = spec.LinkResolution{}
	h.mustCall(t, "GET", "/api/v1/links/resolve?url="+url.QueryEscape(sent.Link), chiTok, nil, &r)
	if r.State != spec.LinkNotFound || r.ShareID != "" {
		t.Fatalf("chi: %+v", r)
	}
}
