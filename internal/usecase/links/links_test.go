package links

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/linksdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestParse(t *testing.T) {
	cases := map[string]Link{
		"https://c.example.com/a/t_81":                  {"https", "c.example.com", linksdomain.LinkArtifact, "t_81"},
		"  C.Example.com:8443/p/team-retro/ ":           {"https", "c.example.com:8443", linksdomain.LinkPublic, "team-retro"},
		"http://box.lan:7380/s/onboarding?x=1#top":      {"http", "box.lan:7380", linksdomain.LinkShared, "onboarding"},
		"https://c.example.com/t/t_81":                  {"https", "c.example.com", linksdomain.LinkArtifact, "t_81"},
		"cadenza://open?url=https%3A%2F%2Fh.io%2Fa%2Fx": {"https", "h.io", linksdomain.LinkArtifact, "x"},
	}
	for raw, want := range cases {
		got, err := Parse(raw)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", raw, got, err, want)
		}
	}
	for _, bad := range []string{"", "hello", "https://h.io/", "https://h.io/x/1", "https://h.io/a/1/2", "ftp://h.io/a/1",
		"https://h.io/a/" + strings.Repeat("x", 129), "https://u:p@h.io/a/1", "https://h.io/a/<b>", "cadenza://open"} {
		if _, err := Parse(bad); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("Parse(%q) = %v, want invalid", bad, err)
		}
	}
}

func TestStringIsCanonical(t *testing.T) {
	l, _ := Parse("h.io/t/t_1")
	if got := l.String(); got != "https://h.io/a/t_1" {
		t.Fatalf("String = %q", got)
	}
	back, err := Parse("cadenza://open?url=" + url.QueryEscape(l.String()))
	if err != nil || back != l {
		t.Fatalf("round trip = %+v, %v", back, err)
	}
}

type fakeArtifacts map[string]string

func (f fakeArtifacts) ArtifactTitle(_ context.Context, _ kernel.OwnerID, id string) (string, error) {
	if t, ok := f[id]; ok {
		return t, nil
	}
	return "", kernel.NotFound("no artifact")
}

type fakeCopies struct {
	public map[string]string
	shared map[string]kernel.OwnerID // slug → the one person it was sent to
	calls  int
}

func (f *fakeCopies) PublicCopy(_ context.Context, slug string) (Copy, error) {
	f.calls++
	if t, ok := f.public[slug]; ok {
		return Copy{Title: t}, nil
	}
	return Copy{}, kernel.NotFound("no copy")
}

func (f *fakeCopies) SharedCopy(_ context.Context, slug string, viewer kernel.OwnerID) (Copy, error) {
	f.calls++
	if f.shared[slug] == viewer {
		return Copy{Title: "Shared " + slug}, nil
	}
	return Copy{}, kernel.NotFound("no copy")
}

func TestResolve(t *testing.T) {
	copies := &fakeCopies{public: map[string]string{"retro": "Team retro"}, shared: map[string]kernel.OwnerID{"flow": "mai"}}
	s := NewService([]string{"C.example.com"}, fakeArtifacts{"t_1": "Checkout"}, copies)
	cases := []struct {
		name, viewer, url, state, title string
	}{
		{"public copy, signed out", "", "c.example.com/p/retro", linksdomain.LinkReadOnly, "Team retro"},
		{"public copy, signed in", "owner", "c.example.com/p/retro", linksdomain.LinkReadOnly, "Team retro"},
		{"missing public copy", "", "c.example.com/p/nope", linksdomain.LinkNotFound, ""},
		{"private, signed in", "owner", "https://c.example.com/a/t_1", linksdomain.LinkOpen, "Checkout"},
		{"private, signed out", "", "https://c.example.com/a/t_1", linksdomain.LinkSignIn, ""},
		{"missing, signed out says sign in too", "", "https://c.example.com/a/nope", linksdomain.LinkSignIn, ""},
		{"missing, signed in", "owner", "https://c.example.com/a/nope", linksdomain.LinkNotFound, ""},
		{"shared with you", "mai", "c.example.com/s/flow", linksdomain.LinkOpen, "Shared flow"},
		{"shared with someone else", "owner", "c.example.com/s/flow", linksdomain.LinkNotFound, ""},
		{"shared, signed out", "", "c.example.com/s/flow", linksdomain.LinkSignIn, ""},
		{"another server", "owner", "https://other.io/a/t_1", linksdomain.LinkOtherHost, ""},
	}
	for _, c := range cases {
		got, err := s.Resolve(context.Background(), kernel.OwnerID(c.viewer), c.url)
		if err != nil || got.State != c.state || got.Title != c.title {
			t.Errorf("%s: %+v, %v; want %s %q", c.name, got, err, c.state, c.title)
		}
	}
	if _, err := s.Resolve(context.Background(), "", "not a link"); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("not a link: %v", err)
	}
}

func TestSignedOutNeverLooksUpPrivateLinks(t *testing.T) {
	copies := &fakeCopies{}
	s := NewService([]string{"h.io"}, fakeArtifacts{}, copies)
	for _, u := range []string{"h.io/a/x", "h.io/s/x"} {
		if _, err := s.Resolve(context.Background(), "", u); err != nil {
			t.Fatal(err)
		}
	}
	if copies.calls != 0 {
		t.Fatalf("a signed-out resolve looked up %d private copies", copies.calls)
	}
}

func TestWellKnown(t *testing.T) {
	if (linksdomain.Apps{}).AssetLinks() != nil || (linksdomain.Apps{AndroidPackage: "x"}).AssetLinks() != nil || (linksdomain.Apps{}).AppleAppSiteAssociation() != nil {
		t.Fatal("unconfigured apps must serve nothing")
	}
	a := linksdomain.Apps{AndroidPackage: "solutions.mutex.cadenza", AndroidCerts: []string{"AA:BB"}, AppleAppID: "TEAM.solutions.mutex.cadenza"}
	var al []struct {
		Relation []string `json:"relation"`
		Target   struct {
			Package string   `json:"package_name"`
			Certs   []string `json:"sha256_cert_fingerprints"`
		} `json:"target"`
	}
	if err := json.Unmarshal(a.AssetLinks(), &al); err != nil || len(al) != 1 || al[0].Target.Package != "solutions.mutex.cadenza" ||
		al[0].Target.Certs[0] != "AA:BB" || al[0].Relation[0] != "delegate_permission/common.handle_all_urls" {
		t.Fatalf("assetlinks = %s (%v)", a.AssetLinks(), err)
	}
	var aasa struct {
		Applinks struct {
			Details []struct {
				AppIDs     []string            `json:"appIDs"`
				Components []map[string]string `json:"components"`
			} `json:"details"`
		} `json:"applinks"`
	}
	if err := json.Unmarshal(a.AppleAppSiteAssociation(), &aasa); err != nil {
		t.Fatal(err)
	}
	d := aasa.Applinks.Details[0]
	var paths []string
	for _, c := range d.Components {
		paths = append(paths, c["/"])
	}
	if d.AppIDs[0] != "TEAM.solutions.mutex.cadenza" || !slices.Equal(paths, []string{"/a/*", "/p/*", "/s/*", "/l/*"}) {
		t.Fatalf("aasa = %s", a.AppleAppSiteAssociation())
	}
}

// The web app's host is the passkeys' relying party; the well-known files
// let the phone apps use its passkeys too.
func TestWellKnownLetsTheAppsUsePasskeys(t *testing.T) {
	a := linksdomain.Apps{AndroidPackage: "solutions.mutex.cadenza", AndroidCerts: []string{"AA:BB"}, AppleAppID: "TEAM.solutions.mutex.cadenza"}
	var al []struct {
		Relation []string `json:"relation"`
	}
	if err := json.Unmarshal(a.AssetLinks(), &al); err != nil || len(al) != 1 ||
		!slices.Contains(al[0].Relation, "delegate_permission/common.get_login_creds") {
		t.Fatalf("assetlinks = %s (%v)", a.AssetLinks(), err)
	}
	var aasa struct {
		WebCredentials struct {
			Apps []string `json:"apps"`
		} `json:"webcredentials"`
	}
	if err := json.Unmarshal(a.AppleAppSiteAssociation(), &aasa); err != nil || !slices.Equal(aasa.WebCredentials.Apps, []string{"TEAM.solutions.mutex.cadenza"}) {
		t.Fatalf("aasa = %s (%v)", a.AppleAppSiteAssociation(), err)
	}
}
