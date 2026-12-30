package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// tarGz builds a release archive holding files, as GoReleaser does.
func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestAssetNames(t *testing.T) {
	cases := map[[2]string]string{
		{"linux", "amd64"}: "cadenza_linux_amd64.tar.gz", {"darwin", "arm64"}: "cadenza_darwin_universal.tar.gz",
		{"darwin", "amd64"}:  "cadenza_darwin_universal.tar.gz",
		{"windows", "amd64"}: "cadenza_windows_amd64.zip",
	}
	for in, want := range cases {
		if got := AssetName("cadenza", in[0], in[1]); got != want {
			t.Errorf("AssetName(%v) = %q, want %q", in, got, want)
		}
	}
	if BinaryName("cadenza", "windows") != "cadenza.exe" || BinaryName("cadenza", "linux") != "cadenza" {
		t.Fatal("binary names")
	}
	if got := AssetName("cadenza-server", "linux", "arm64"); got != "cadenza-server_linux_arm64.tar.gz" {
		t.Fatalf("server asset: %q", got)
	}
	if got := AssetName("cadenza-server", "darwin", "amd64"); got != "cadenza-server_darwin_universal.tar.gz" {
		t.Fatalf("server macOS asset: %q", got)
	}
}

func TestVerifyAndExtract(t *testing.T) {
	archive := tarGz(t, map[string]string{"LICENSE": "apache", "cadenza": "new program"})
	sums := Checksums([]byte(sum(archive) + "  cadenza_linux_amd64.tar.gz\n" + strings.Repeat("0", 64) + "  other.zip\nnot a line\n"))
	if err := Verify(archive, "cadenza_linux_amd64.tar.gz", sums); err != nil {
		t.Fatal(err)
	}
	if err := Verify(append([]byte{}, archive[:len(archive)-1]...), "cadenza_linux_amd64.tar.gz", sums); !errors.Is(err, ErrChecksum) {
		t.Fatalf("a changed archive must fail: %v", err)
	}
	if err := Verify(archive, "cadenza_darwin_universal.tar.gz", sums); !errors.Is(err, ErrChecksum) {
		t.Fatalf("an archive with no line must fail: %v", err)
	}
	got, err := Extract(archive, "cadenza", "linux")
	if err != nil || string(got) != "new program" {
		t.Fatalf("extract tar.gz: %q %v", got, err)
	}
	got, err = Extract(tarGz(t, map[string]string{"cadenza-server": "server", "cadenza": "cli"}), "cadenza-server", "darwin")
	if err != nil || string(got) != "server" {
		t.Fatalf("extract the server: %q %v", got, err)
	}
	got, err = Extract(zipOf(t, map[string]string{"cadenza.exe": "windows program"}), "cadenza", "windows")
	if err != nil || string(got) != "windows program" {
		t.Fatalf("extract zip: %q %v", got, err)
	}
	if _, err := Extract(tarGz(t, map[string]string{"README": "x"}), "cadenza", "linux"); err == nil {
		t.Fatal("an archive without the program must fail")
	}
	if _, err := Extract([]byte("not an archive"), "cadenza", "linux"); err == nil {
		t.Fatal("garbage must fail")
	}
}

func TestManagedBy(t *testing.T) {
	for _, p := range []string{"/opt/homebrew/Cellar/cadenza/0.1.7/bin/cadenza", "/home/linuxbrew/.linuxbrew/bin/cadenza",
		"/nix/store/abc-cadenza/bin/cadenza", `C:\Users\me\scoop\apps\cadenza\current\cadenza.exe`} {
		if _, ok := ManagedBy(filepath.FromSlash(strings.ReplaceAll(p, `\`, "/")), "cadenza"); !ok {
			t.Errorf("%s should be managed", p)
		}
	}
	m, _ := ManagedBy("/usr/local/Cellar/cadenza/bin/cadenza", "cadenza")
	if m.Command != "brew upgrade cadenza" {
		t.Fatalf("homebrew command: %q", m.Command)
	}
	if m, _ := ManagedBy("/opt/homebrew/Cellar/cadenza-server/0.2.11/bin/cadenza-server", "cadenza-server"); m.Command != "brew upgrade cadenza-server" {
		t.Fatalf("homebrew server command: %q", m.Command)
	}
	if _, ok := ManagedBy("/home/me/.local/bin/cadenza", "cadenza"); ok {
		t.Fatal("install.sh's folder is not a package manager")
	}
}

// fakeProbe reports the version written in a fake binary: "cadenza 0.2.0".
func fakeProbe(_ context.Context, path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	v, ok := strings.CutPrefix(string(b), "cadenza ")
	if !ok {
		return "", errors.New("exec format error")
	}
	return v, nil
}

func installed(t *testing.T, body string) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "cadenza")
	if err := os.WriteFile(exe, []byte(body), 0o755); err != nil { //nolint:gosec // a fake program
		t.Fatal(err)
	}
	return exe
}

func TestInstallSwapsAfterTheNewBinaryRuns(t *testing.T) {
	exe := installed(t, "cadenza 0.1.8")
	if err := os.WriteFile(exe+OldSuffix, []byte("left by a Windows upgrade"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := "cadenza 0.1.8"
	for _, version := range []string{"0.2.0", "0.3.0"} {
		if err := Install(context.Background(), exe, []byte("cadenza "+version), "v"+version, fakeProbe); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(exe); string(b) != "cadenza "+version {
			t.Fatalf("binary: %q", b)
		}
		want := []string{"cadenza"}
		if runtime.GOOS == "windows" { // the program that upgrades still runs from it; the next upgrade removes it
			want = append(want, "cadenza"+OldSuffix)
			if b, _ := os.ReadFile(exe + OldSuffix); string(b) != before {
				t.Errorf("beside %s: %q, want %q", version, b, before)
			}
		}
		if names := namesIn(t, filepath.Dir(exe)); !slices.Equal(names, want) {
			t.Fatalf("after the upgrade to %s: %v, want %v", version, names, want)
		}
		before = "cadenza " + version
	}
}

func TestInstallKeepsTheOldBinaryWhenTheNewOneFails(t *testing.T) {
	cases := map[string]struct {
		binary string
		probe  Probe
	}{
		"does not run":  {"\x7fELF for another machine", fakeProbe},
		"wrong version": {"cadenza 0.1.9", fakeProbe},
		"fails in place": {"cadenza 0.2.0", func(ctx context.Context, p string) (string, error) {
			if filepath.Base(p) == "cadenza" {
				return "", errors.New("killed")
			}
			return fakeProbe(ctx, p)
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			exe := installed(t, "cadenza 0.1.8")
			if err := Install(context.Background(), exe, []byte(c.binary), "0.2.0", c.probe); err == nil {
				t.Fatal("install must fail")
			}
			if b, _ := os.ReadFile(exe); string(b) != "cadenza 0.1.8" {
				t.Fatalf("the old binary must stay: %q", b)
			}
			if entries, _ := os.ReadDir(filepath.Dir(exe)); len(entries) != 1 {
				t.Fatalf("nothing else may be left behind: %v", entries)
			}
		})
	}
}

func TestCheckWritable(t *testing.T) {
	exe := installed(t, "x")
	if err := CheckWritable(exe); err != nil {
		t.Fatal(err)
	}
	if err := CheckWritable(filepath.Join(t.TempDir(), "missing", "cadenza")); err == nil {
		t.Fatal("a folder that cannot take a file must fail")
	}
}

func TestSource(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/r/latest":
			http.Redirect(w, r, "/r/tag/v0.3.1", http.StatusFound)
		case "/r/download/v0.3.1/checksums.txt":
			w.Write([]byte("abc  x\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s := Source{HTTP: srv.Client(), BaseURL: srv.URL + "/r"}
	ctx := context.Background()
	if v, err := s.Latest(ctx); err != nil || v != "0.3.1" {
		t.Fatalf("latest: %q %v", v, err)
	}
	if b, err := s.Download(ctx, "v0.3.1", "checksums.txt"); err != nil || string(b) != "abc  x\n" {
		t.Fatalf("download: %q %v", b, err)
	}
	if _, err := s.Download(ctx, "0.3.1", "nope.tar.gz"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing asset: %v", err)
	}
	if _, err := (Source{HTTP: srv.Client(), BaseURL: srv.URL + "/none"}).Latest(ctx); err == nil {
		t.Fatal("a page with no latest release must fail")
	}
}

// A version that is not a strict release number never reaches a URL
// (GitHub resolves ../ in release paths).
func TestSourceRefusesVersionsThatAreNotReleases(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Location", "/r/tag/v0/../../evil")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	s := Source{HTTP: srv.Client(), BaseURL: srv.URL + "/r"}
	for _, v := range []string{"0/../../../../../evil/repo/releases/download/v1", "0.2.1/x", "0.2.1%2Fx", "0.2.1?x", "0.2.1#x"} {
		if _, err := s.Download(context.Background(), v, "checksums.txt"); !errors.Is(err, ErrBadVersion) {
			t.Errorf("%q: %v", v, err)
		}
	}
	if hits != 0 {
		t.Fatalf("%d requests went out", hits)
	}
	if _, err := s.Latest(context.Background()); !errors.Is(err, ErrBadVersion) {
		t.Fatalf("a latest tag with a path must be refused: %v", err)
	}
}

// Downloads follow redirects only over HTTPS to GitHub.
func TestDownloadRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("evil")) }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/x", http.StatusFound)
	}))
	defer srv.Close()
	s := Source{HTTP: srv.Client(), BaseURL: srv.URL}
	if b, err := s.Download(context.Background(), "0.2.0", "checksums.txt"); err == nil || !strings.Contains(err.Error(), "refused a redirect") {
		t.Fatalf("followed a redirect off GitHub: %q %v", b, err)
	}
	for u, ok := range map[string]bool{"https://objects.githubusercontent.com/a": true, "https://release-assets.githubusercontent.com/a": true,
		"https://github.com/a": true, "http://github.com/a": false, "https://github.com.evil.io/a": false, "https://example.com/a": false} {
		req := httptest.NewRequest(http.MethodGet, u, nil)
		if err := checkRedirect(req, []*http.Request{req}); (err == nil) != ok {
			t.Errorf("%s: %v", u, err)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "https://github.com/a", nil)
	if checkRedirect(req, slices.Repeat([]*http.Request{req}, maxRedirects)) == nil {
		t.Fatal("too many redirects must fail")
	}
}

// A program larger than the cap is an error, not a cut-off binary.
func TestExtractCapsTheProgram(t *testing.T) {
	if _, err := extract(tarGz(t, map[string]string{"cadenza": "12345"}), "cadenza", "linux", 4); err == nil {
		t.Fatal("tar.gz over the cap must fail")
	}
	if _, err := extract(zipOf(t, map[string]string{"cadenza.exe": "12345"}), "cadenza", "windows", 4); err == nil {
		t.Fatal("zip over the cap must fail")
	}
	if b, err := extract(tarGz(t, map[string]string{"cadenza": "1234"}), "cadenza", "linux", 4); err != nil || string(b) != "1234" {
		t.Fatalf("at the cap: %q %v", b, err)
	}
}

// A previous binary that cannot be removed (still running on Windows) is
// reported with what to do, and nothing changes.
func TestInstallExplainsALeftoverOldBinary(t *testing.T) {
	exe := installed(t, "cadenza 0.1.8")
	if err := os.MkdirAll(filepath.Join(exe+OldSuffix, "busy"), 0o700); err != nil {
		t.Fatal(err)
	}
	err := Install(context.Background(), exe, []byte("cadenza 0.2.0"), "0.2.0", fakeProbe)
	if err == nil || !strings.Contains(err.Error(), "is still in use or cannot be removed") || !strings.Contains(err.Error(), exe+OldSuffix) {
		t.Fatalf("%v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "cadenza 0.1.8" {
		t.Fatal("the installed binary must stay")
	}
}

// Every release's version output parses: JSON from the CLI, plain text from
// older CLIs, from a person's terminal and from the server.
func TestParseVersion(t *testing.T) {
	for out, want := range map[string]string{
		`{"cadenza":"0.2.11"}` + "\n": "0.2.11", `{"cadenza": "v0.3.0"}`: "0.3.0",
		"cadenza 0.2.11\n": "0.2.11", "cadenza-server v0.3.0\n": "0.3.0", "cadenza-server dev": "dev",
	} {
		if got, err := ParseVersion([]byte(out)); err != nil || got != want {
			t.Errorf("%q: %q %v", out, got, err)
		}
	}
	for _, out := range []string{"", "  \n", `{"other":"1"}`} {
		if _, err := ParseVersion([]byte(out)); err == nil {
			t.Errorf("%q must fail", out)
		}
	}
}
