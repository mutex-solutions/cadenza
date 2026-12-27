package pairing

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

var home = keywire.Context{Server: "https://cadenza.example", Account: "o_abcdefghijklmnopqrstuvwx23", Machine: "m_abcdefghijklmnopqrstuvwx45"}

// folder is as the service manager makes it: every account may look in.
func folder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	must(t, os.Chmod(dir, 0o755)) //nolint:gosec // it is this open on purpose
	return dir
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func start(t *testing.T, dir string) *identity {
	t.Helper()
	i, err := load(dir, "dana")
	must(t, err)
	return i
}

func paired(t *testing.T, dir string) *identity {
	t.Helper()
	i := start(t, dir)
	_, err := i.Pair(home)
	must(t, err)
	return i
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	must(t, err)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return strings.Join(out, " ")
}

// full makes the folder one nothing can be written to, until the function it
// gives back is called.
func full(t *testing.T, dir string) (room func()) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("an administrator writes everywhere")
	}
	must(t, os.Chmod(dir, 0o555))                   //nolint:gosec // read-only
	room = func() { must(t, os.Chmod(dir, 0o755)) } //nolint:gosec // as in folder
	t.Cleanup(room)
	return room
}

// The example both the server and the apps read, made by the real helper.
func TestTheExamplePairing(t *testing.T) {
	raw, err := os.ReadFile("../../pkg/keywire/testdata/vectors.json")
	must(t, err)
	var want struct {
		Seed  string    `json:"helper_seed_hex"`
		ID    string    `json:"helper_id"`
		Pair  string    `json:"pair"`
		Sig   string    `json:"pair_sig"`
		Words [8]string `json:"words"`
		User  string    `json:"words_user"`
	}
	must(t, json.Unmarshal(raw, &want))
	seed, err := hex.DecodeString(want.Seed)
	must(t, err)
	p, err := keywire.ParsePair([]byte(want.Pair))
	must(t, err)
	dir := folder(t)
	must(t, os.WriteFile(filepath.Join(dir, keyhelper.IdentityFile), seed, keyhelper.PrivateMode))
	i, err := load(dir, want.User)
	must(t, err)
	i.now, i.system = func() time.Time { return time.Unix(p.At, 0) }, p.OS
	got, err := i.Pair(p.Context)
	must(t, err)
	if i.ID() != want.ID || string(got.Body) != want.Pair || keywire.Base64(got.Sig) != want.Sig {
		t.Errorf("%s paired as\n%s, want\n%s", i.ID(), got.Body, want.Pair)
	}
	if user, words, err := Words(dir); err != nil || user != want.User || words != want.Words {
		t.Errorf("words %v for %q, %v; want %v", words, user, err, want.Words)
	}
}

// answers is the part of the control socket that this package decides.
func answers(i *identity) func(string, keywire.Control) keywire.Reply {
	return func(_ string, m keywire.Control) keywire.Reply {
		admin, err := i.RememberAdmin(keywire.AdminNo)
		switch {
		case m.Op == "hello":
			return keywire.Reply{OK: true, Paired: i.Paired(), Helper: i.ID(), Admin: keywire.AdminNo}
		case m.Op == "ask" && !i.Paired():
			return keywire.Reply{Why: "not_paired"}
		case m.Op == "ask" && err != nil:
			return keywire.Reply{Why: "admin", Admin: admin}
		case m.Op != "pair":
			return keywire.Reply{Why: "not in this test"}
		}
		s, err := i.Pair(keywire.Context{Server: m.Server, Account: m.Account, Machine: m.Machine})
		switch {
		case errors.Is(err, keyhelper.ErrNotHTTPS):
			return keywire.Reply{Why: "not_https"}
		case errors.Is(err, keyhelper.ErrPaired):
			return keywire.Reply{Why: "paired"}
		case err != nil:
			return keywire.Reply{Why: "failed"}
		}
		return keywire.Reply{OK: true, Statement: string(s.Body), Sig: keywire.Base64(s.Sig)}
	}
}

func TestTheTalksAboutPairing(t *testing.T) {
	values := func() keytest.Values {
		return keytest.Values{"server": home.Server, "account": home.Account, "machine": home.Machine}
	}
	t.Run("pairing", func(t *testing.T) {
		i, at := start(t, folder(t)), int64(1_798_387_200)
		i.now = func() time.Time { at++; return time.Unix(at, 0) }
		must(t, keytest.TalkNamed("pairing").Replay(values(), answers(i)))
	})
	t.Run("a pairing that can't be kept", func(t *testing.T) {
		dir := folder(t)
		i := start(t, dir)
		room := full(t, dir)
		must(t, keytest.TalkNamed("a pairing that can't be kept").Replay(values(), answers(i)))
		if i.Paired() || start(t, dir).Paired() {
			t.Error("it is paired, but it said it is not")
		}
		room()
		_, err := i.Pair(home)
		must(t, err)
	})
	t.Run("a warning that can't be kept", func(t *testing.T) {
		dir := folder(t)
		i := paired(t, dir)
		full(t, dir)
		must(t, keytest.TalkNamed("a warning that can't be kept").Replay(values(), answers(i)))
	})
}

// Whatever is lost on the way, the same key pairs again with the same words,
// also after a restart.
func TestPairingAgain(t *testing.T) {
	dir := folder(t)
	i := start(t, dir)
	first, err := i.Pair(home)
	must(t, err)
	_, words, err := Words(dir)
	must(t, err)
	i.now = func() time.Time { return time.Now().Add(time.Hour) }
	again, err := i.Pair(home)
	must(t, err)
	next := start(t, dir)
	third, err := next.Pair(home)
	must(t, err)
	if bytes.Equal(first.Body, again.Body) {
		t.Error("the second statement is not a fresh one")
	}
	if next.ID() != i.ID() || next.Context() != home {
		t.Errorf("after a restart it is %s of %v", next.ID(), next.Context())
	}
	for _, s := range []keywire.Signed{first, again, third} {
		p, err := keywire.ParsePair(s.Body)
		if err != nil || keywire.Verify(i.Public(), keywire.PrefixPair, s) != nil || keywire.Words(p) != words {
			t.Errorf("%s: %v", s.Body, err)
		}
	}
}

func TestPairedForOneOnly(t *testing.T) {
	dir := folder(t)
	i := paired(t, dir)
	before, err := os.ReadFile(filepath.Join(dir, keyhelper.PairingFile))
	must(t, err)
	for _, c := range []keywire.Context{
		{Server: "https://other.example", Account: home.Account, Machine: home.Machine},
		{Server: home.Server, Account: "o_2", Machine: home.Machine},
		{Server: home.Server, Account: home.Account, Machine: "m_2"},
	} {
		if _, err := i.Pair(c); !errors.Is(err, keyhelper.ErrPaired) {
			t.Errorf("%v: %v", c, err)
		}
	}
	if _, err := i.Pair(keywire.Context{Server: "http://cadenza.example"}); !errors.Is(err, keyhelper.ErrNotHTTPS) {
		t.Errorf("http: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(dir, keyhelper.PairingFile))
	must(t, err)
	if i.Context() != home || !bytes.Equal(before, after) {
		t.Errorf("now it belongs to %v", i.Context())
	}
	// Another user's programs must not ask under the words dana compared.
	if _, err := Load(dir, "minh"); err == nil || !strings.Contains(err.Error(), "reset") {
		t.Errorf("for another user: %v", err)
	}
}

func TestARefusedPairingKeepsNothing(t *testing.T) {
	for name, c := range map[string]keywire.Context{
		"http":           {Server: "http://cadenza.example", Account: "o_1", Machine: "m_1"},
		"no account":     {Server: home.Server, Machine: "m_1"},
		"a line break":   {Server: home.Server, Account: "o_1\nm_1", Machine: "m_1"},
		"far too long":   {Server: home.Server, Account: "o_1", Machine: strings.Repeat("m", maxFile)},
		"nothing at all": {},
	} {
		dir := folder(t)
		i := start(t, dir)
		if _, err := i.Pair(c); err == nil {
			t.Errorf("%s: it paired", name)
		}
		if got := names(t, dir); i.Paired() || got != keyhelper.IdentityFile {
			t.Errorf("%s: paired %t, and kept %s", name, i.Paired(), got)
		}
		_, err := i.Pair(home) // no reset is needed
		must(t, err)
	}
	dir := folder(t)
	i, err := load(dir, "")
	must(t, err)
	if _, err := i.Pair(home); err == nil || i.Paired() {
		t.Error("it paired for nobody")
	}
}

// Another helper on the same folder got there first.
func TestPairedMeanwhile(t *testing.T) {
	dir := folder(t)
	one, two, three := start(t, dir), start(t, dir), start(t, dir)
	_, err := one.Pair(home)
	must(t, err)
	if _, err := two.Pair(home); err != nil || two.Context() != home {
		t.Errorf("the same: %v", err)
	}
	other := keywire.Context{Server: "https://other.example", Account: "o_1", Machine: "m_1"}
	if _, err := three.Pair(other); !errors.Is(err, keyhelper.ErrPaired) || three.Context() != home {
		t.Errorf("another: %v, and it belongs to %v", err, three.Context())
	}
}

func TestFirstStartsAtOnce(t *testing.T) {
	dir := folder(t)
	ids := make([]string, 8)
	var all sync.WaitGroup
	for n := range ids {
		all.Go(func() {
			if i, err := Load(dir, "dana"); err == nil {
				ids[n] = i.ID()
			}
		})
	}
	all.Wait()
	want := start(t, dir).ID()
	for _, id := range ids {
		if id != "" && id != want {
			t.Errorf("one runs as %s, but %s is kept", id, want)
		}
	}
}

// A second first start that looked before the first one had written its key
// must not put its own in that place: the first one runs with it already.
func TestAFirstKeyIsNeverReplaced(t *testing.T) {
	dir := folder(t)
	id := start(t, dir).ID()
	if _, err := newSeed(dir); !errors.Is(err, fs.ErrExist) {
		t.Errorf("a second key: %v", err)
	}
	if got := start(t, dir).ID(); got != id {
		t.Errorf("the helper is now %s, not %s", got, id)
	}
	if got := names(t, dir); got != keyhelper.IdentityFile {
		t.Errorf("left are %q", got)
	}
}

func TestTheWarningNeverGetsWeaker(t *testing.T) {
	dir := folder(t)
	i := start(t, dir)
	remember := func(fresh, want keywire.Admin) {
		t.Helper()
		if got, err := i.RememberAdmin(fresh); err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", fresh, got, err, want)
		}
	}
	remember(keywire.AdminNo, keywire.AdminNo)
	remember(keywire.AdminUnknown, keywire.AdminUnknown)
	remember(keywire.AdminNo, keywire.AdminUnknown)
	i = start(t, dir)
	remember(keywire.AdminNo, keywire.AdminUnknown)
	_, err := i.Pair(home)
	must(t, err)
	remember(keywire.AdminNo, keywire.AdminUnknown)
	remember(keywire.AdminYes, keywire.AdminYes)
	i = start(t, dir)
	_, err = i.Pair(home)
	must(t, err)
	remember(keywire.AdminNo, keywire.AdminYes)

	i = start(t, folder(t))
	remember("neither", keywire.AdminUnknown)
}

func TestManyWarningsAtOnce(t *testing.T) {
	i := start(t, folder(t))
	var all sync.WaitGroup
	for n := range 30 {
		all.Go(func() {
			fresh := []keywire.Admin{keywire.AdminNo, keywire.AdminUnknown, keywire.AdminYes}[n%3]
			if got, err := i.RememberAdmin(fresh); err != nil || keywire.Strongest(got, fresh) != got {
				t.Errorf("%s gave %s, %v", fresh, got, err)
			}
			_, _ = i.Paired(), i.Context()
		})
	}
	all.Wait()
	if got, err := readAdmin(i.dir); err != nil || got != keywire.AdminYes {
		t.Errorf("kept %q, %v", got, err)
	}
}

// What was seen while nothing could be written still counts once it can.
func TestAWarningOutlastsAFullDisk(t *testing.T) {
	dir := folder(t)
	i := start(t, dir)
	_, err := i.RememberAdmin(keywire.AdminNo)
	must(t, err)
	room := full(t, dir)
	if got, err := i.RememberAdmin(keywire.AdminYes); err == nil || got != "" {
		t.Errorf("not kept, but it says %q", got)
	}
	room()
	if got, err := i.RememberAdmin(keywire.AdminNo); err != nil || got != keywire.AdminYes {
		t.Errorf("%q, %v", got, err)
	}
	if got, err := readAdmin(dir); err != nil || got != keywire.AdminYes {
		t.Errorf("kept %q, %v", got, err)
	}
}

func TestADamagedRecordIsNoWarning(t *testing.T) {
	for _, text := range []string{"", "{}", `{"admin":"no"}`, `{"admin":"no"}` + "\n\n", `{"admin":"maybe"}` + "\n", strings.Repeat(" ", maxFile+1)} {
		dir := folder(t)
		i := paired(t, dir)
		path := filepath.Join(dir, keyhelper.AdminFile)
		must(t, os.WriteFile(path, []byte(text), keyhelper.PrivateMode))
		if got, err := i.RememberAdmin(keywire.AdminNo); err == nil || got != "" {
			t.Errorf("%.20q reads as %q", text, got)
		}
		if after, err := os.ReadFile(path); err != nil || string(after) != text {
			t.Errorf("%.20q was written over", text)
		}
	}
}

// The private key shows in no print of the identity and in no error.
func TestThePrivateKeyIsNeverShown(t *testing.T) {
	dir := folder(t)
	i := paired(t, dir)
	seed, err := os.ReadFile(filepath.Join(dir, keyhelper.IdentityFile))
	must(t, err)
	shown := fmt.Sprintf("%v %+v %#v", i, i, i)
	longer := append(slices.Clone(seed), 1)
	must(t, os.WriteFile(filepath.Join(dir, keyhelper.IdentityFile), longer, keyhelper.PrivateMode)) //nolint:gosec // in the test's own folder
	_, err = Load(dir, "dana")
	if err == nil {
		t.Fatal("a key of 33 bytes passed")
	}
	shown += err.Error()
	part := seed[:8]
	list := strings.Trim(fmt.Sprintf("%d", part), "[]")
	for _, secret := range []string{string(part), hex.EncodeToString(part), strings.ToUpper(hex.EncodeToString(part)), list,
		strings.TrimSuffix(strings.TrimPrefix(fmt.Sprintf("%#v", part), "[]byte{"), "}"), base64.StdEncoding.EncodeToString(seed[:6])} {
		if strings.Contains(shown, secret) {
			t.Errorf("%q is in %s", secret, shown)
		}
	}
	if public := strings.Trim(fmt.Sprintf("%d", i.public[:8]), "[]"); !strings.Contains(shown, public) {
		t.Error("the search doesn't find the public key either")
	}
}

func TestWhoAsksCantChangeTheKey(t *testing.T) {
	i := start(t, folder(t))
	clear(i.Public())
	body := []byte("a message")
	if !ed25519.Verify(i.Public(), append([]byte("one\n"), body...), i.Sign("one\n", body)) {
		t.Error("its signature doesn't fit its public key any more")
	}
	if keywire.Verify(i.Public(), "two\n", keywire.Signed{Body: body, Sig: i.Sign("one\n", body)}) == nil {
		t.Error("a signature of one kind of message passes for another")
	}
}

func TestWordsBeforePairing(t *testing.T) {
	dir := folder(t)
	start(t, dir)
	if user, words, err := Words(dir); !errors.Is(err, fs.ErrNotExist) || user != "" || words != [8]string{} {
		t.Errorf("%q, %v, %v", user, words, err)
	}
}
