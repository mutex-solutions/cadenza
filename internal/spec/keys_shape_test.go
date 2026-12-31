package spec

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What each version stood for: a digest of everything that servers, commands and
// apps say to each other about keys under it. Add a line, never change one.
var keyShapes = map[int]string{
	3: "bd6f061941383f2550a518867d986f5c3680f29d4afdcc829abb5e92cf02c762",
}

// An app, a command and a server of two shapes can't read each other, and find
// out only by the name of the feature. So the name goes with the shape.
func TestTheNameOfKeysForAgentsGoesWithTheirShape(t *testing.T) {
	if want := fmt.Sprintf("agent-keys-v%d", keywire.Version); FeatureAgentKeys != want {
		t.Errorf("the feature is called %s, and its messages say %s", FeatureAgentKeys, want)
	}
	const apps = "../../client/packages/app-state/src/keys/switch.ts"
	if b, err := os.ReadFile(apps); err != nil || !strings.Contains(string(b), `"`+FeatureAgentKeys+`"`) {
		t.Errorf("the apps look for another name than %s in %s: %v", FeatureAgentKeys, apps, err)
	}
	sum := sha256.Sum256([]byte(keyShape(t)))
	if got := hex.EncodeToString(sum[:]); got != keyShapes[keywire.Version] {
		t.Errorf("What is said about keys for agents has another shape than %s stands for (its digest is %s now).\n"+
			"Older apps, commands and servers can't read it. Give it the next name: keywire.Version, FeatureAgentKeys,\n"+
			"the words in front of what is signed, %s and v in client/packages/key-card,\n"+
			"then add a line for the new version to keyShapes. Don't change the line of one that was released.", FeatureAgentKeys, got, apps)
	}
}

// keyShape is each signed message as it is written, what stands in front of it,
// and each call with what goes in and comes out.
func keyShape(t *testing.T) string {
	t.Helper()
	var s strings.Builder
	key := make([]byte, 1216)
	helper := strings.Repeat("0", 16)
	r := keywire.Request{V: keywire.Version, Kind: keywire.KindKey, ID: "kr_1", Server: "https://example.test", Account: "o_1", Machine: "m_1", Helper: helper,
		Agent: "agent", Session: "s_1", Asked: 1, Deadline: 601, Name: "TOKEN", Method: keywire.Env, Fields: []keywire.Field{{Name: "TOKEN", Kind: keywire.Token, Label: "TOKEN"}},
		Why: "read\"\\", Argv: []string{"tool", "a\tb\n"}, Program: "/tool", Folder: "/", Vars: []string{"DB_USER=x"}, Suite: keywire.Suite, Key: key}
	body, err := keywire.EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	s.Write(body)
	s.Write(keywire.EncodeStatement(keywire.Statement{Op: keywire.OpReport, ID: "kr_1", Helper: helper, At: 1, Attempt: 1, Result: keywire.Failed, Status: 1}))
	s.Write(keywire.EncodePair(keywire.Pair{Context: keywire.Context{Server: "https://example.test", Account: "o_1", Machine: "m_1"}, User: "1000", OS: "linux", Public: key[:32], Helper: helper, At: 1}))
	fmt.Fprintf(&s, "%s%s%s%x %d\n", keywire.PrefixRequest, keywire.PrefixStatement, keywire.PrefixPair, keywire.AnswerInfo(nil), keywire.SealedSize)
	for _, e := range KeyEndpoints {
		fmt.Fprintf(&s, "%s %s %s %s %s\n", e.Method, e.Path, e.Auth, jsonShape(reflect.TypeOf(e.Input)), jsonShape(reflect.TypeOf(e.Output)))
	}
	return s.String()
}

// jsonShape is what a type looks like in JSON: its names and kinds.
func jsonShape(t reflect.Type) string {
	switch {
	case t == nil:
		return "-"
	case t.Kind() == reflect.Slice || t.Kind() == reflect.Pointer:
		return "[" + jsonShape(t.Elem()) + "]"
	case t.Kind() != reflect.Struct:
		return t.Kind().String()
	}
	var fields []string
	for i := range t.NumField() {
		f := t.Field(i)
		fields = append(fields, f.Name+" "+f.Tag.Get("json")+" "+jsonShape(f.Type))
	}
	return "{" + strings.Join(fields, ";") + "}"
}
