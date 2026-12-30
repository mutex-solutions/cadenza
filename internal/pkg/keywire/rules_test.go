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
)

func TestReservedBuildVariables(t *testing.T) {
	for _, name := range []string{"GOWORK", "PKG_CONFIG"} {
		if !keywire.NamesProgram(name) || keywire.VariableFits(name+"=test") {
			t.Error(name)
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
		"https://[::ffff:192.0.2.1]", "https://[::ffff:c000:201]", "https://[0:0:0:0:0:ffff:1.2.3.4]:8443", "https://[::192.0.2.1]", "https://[1:2]", "https://[0:0::1]", "https://[fd00:0:0::1]", "https://[fd00::0001]", "https://[fd00::1%25eth0]",
		" https://cadenza.example.com", "https://cadenza.example.com\n", "https://bücher.example",
	} {
		if keywire.CanonicalHTTPS(s) {
			t.Errorf("%q passes", s)
		}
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
