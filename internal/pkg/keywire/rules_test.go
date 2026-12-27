package keywire_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestStrongest(t *testing.T) {
	no, unknown, yes := keywire.AdminNo, keywire.AdminUnknown, keywire.AdminYes
	for _, c := range []struct {
		in   []keywire.Admin
		want keywire.Admin
	}{
		{nil, no}, {[]keywire.Admin{no, no}, no}, {[]keywire.Admin{no, unknown}, unknown}, {[]keywire.Admin{unknown, no}, unknown},
		{[]keywire.Admin{unknown, yes, no}, yes}, {[]keywire.Admin{yes, unknown}, yes}, {[]keywire.Admin{""}, unknown}, {[]keywire.Admin{"YES", no}, unknown},
	} {
		if got := keywire.Strongest(c.in...); got != c.want {
			t.Errorf("%q: %s, want %s", c.in, got, c.want)
		}
	}
}

func TestCanonicalHTTPS(t *testing.T) {
	for _, s := range []string{"https://cadenza.example.com", "https://cadenza.example.com:8443", "https://localhost:1", "https://10.0.0.5", "https://[fd00::1]:8443", "https://[::1]"} {
		if !keywire.CanonicalHTTPS(s) {
			t.Errorf("%q is refused", s)
		}
	}
	for _, s := range []string{
		"", "cadenza.example.com", "https://", "http://cadenza.example.com", "HTTPS://cadenza.example.com", "https://Cadenza.example.com",
		"https://cadenza.example.com/", "https://cadenza.example.com/app", "https://cadenza.example.com?", "https://cadenza.example.com?a=b",
		"https://cadenza.example.com#", "https://cadenza.example.com#a", "https://me@cadenza.example.com", "https://cadenza.example.com:",
		"https://cadenza.example.com:443", "https://cadenza.example.com:0", "https://cadenza.example.com:08443", "https://cadenza.example.com:65536",
		" https://cadenza.example.com", "https://cadenza.example.com\n", "https://bücher.example",
	} {
		if keywire.CanonicalHTTPS(s) {
			t.Errorf("%q passes", s)
		}
	}
}

// The helper can't import the spec, so its two paths are written once more
// here.
func TestHelperPathsAreTheServers(t *testing.T) {
	const id = "kr_abcdefghijklmnopqrstuvwxyz"
	for name, got := range map[string]string{"key-check": keywire.CheckPath(id), "key-end": keywire.EndPath(id)} {
		e, ok := spec.LookupKey(name)
		if want := strings.Replace(e.Path, "{id}", id, 1); !ok || got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if got := keywire.CheckPath("a/../b"); got != "/api/v1/key-requests/a%2F..%2Fb/check" {
		t.Errorf("an id leaves its place: %s", got)
	}
}

// Both sides test against one file: the apps' copy is the same, byte for byte.
func TestBothSidesReadTheSameExamples(t *testing.T) {
	ours, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := os.ReadFile("../../../client/packages/key-card/src/testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ours, theirs) {
		t.Error("client/packages/key-card/src/testdata/vectors.json differs from testdata/vectors.json")
	}
}

// A helper reads the result of every answer, so it is there also when empty.
func TestAStateAlwaysSaysItsResult(t *testing.T) {
	got, err := json.Marshal(keywire.State{State: "live"})
	if err != nil || string(got) != `{"state":"live","result":""}` {
		t.Errorf("%s, %v", got, err)
	}
}

// The words two screens compare are the list everybody else uses, in its
// order: another list would show other words for the same helper.
func TestWordList(t *testing.T) {
	list, err := os.ReadFile("words.txt")
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(list); hex.EncodeToString(sum[:]) != "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda" {
		t.Fatal("words.txt is not the published list")
	}
	words := strings.Fields(string(list))
	if len(words) != 2048 {
		t.Fatalf("%d words", len(words))
	}
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Words []string `json:"words"`
		Index []int    `json:"words_index"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range v.Index {
		got = append(got, words[i])
	}
	if len(got) != 8 || !slices.Equal(got, v.Words) {
		t.Errorf("%v, want %v", got, v.Words)
	}
}
