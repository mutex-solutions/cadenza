package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/selfupdate"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/sigtest"
)

// signedUpgrade runs `cadenza upgrade` on a CLI at 0.3.5 against a releases
// page whose latest release, 0.3.6, has the signature file sign makes (none
// when sign is nil). It returns what the run printed and the binary left.
func signedUpgrade(t *testing.T, ca *sigtest.CA, sign func(sums []byte) []byte, args ...string) (out, errs map[string]string, binary string) {
	t.Helper()
	rel := newRelease(t, "cadenza 0.3.6")
	sums := rel.checksum + "  cadenza_linux_amd64.tar.gz\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/latest":
			http.Redirect(w, req, "/tag/v0.3.6", http.StatusFound)
		case "/download/v0.3.6/checksums.txt", "/download/v0.3.3/checksums.txt":
			io.WriteString(w, sums)
		case "/download/v0.3.6/cadenza_linux_amd64.tar.gz", "/download/v0.3.3/cadenza_linux_amd64.tar.gz":
			w.Write(rel.archive)
		case "/download/v0.3.6/" + selfupdate.SignatureName:
			if sign == nil {
				http.NotFound(w, req)
				return
			}
			w.Write(sign([]byte(sums)))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	rel.srv = srv
	exe := fakeInstall(t)
	var o, e bytes.Buffer
	a := upgradeApp(rel, exe, &o, &e)
	a.Version = "0.3.5"
	a.Self.Releases.Signer = ca.Signer()
	a.Run(append([]string{"upgrade"}, args...))
	raw := map[string]any{}
	_ = json.Unmarshal(o.Bytes(), &raw)
	out = map[string]string{}
	for k, v := range raw {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	_ = json.Unmarshal(e.Bytes(), &errs)
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	return out, errs, string(b)
}

func TestUpgradeInstallsASignedRelease(t *testing.T) {
	ca := sigtest.NewCA(t)
	out, errs, binary := signedUpgrade(t, ca, func(sums []byte) []byte { return ca.Sign(t, sums, "0.3.6") })
	if binary != "cadenza 0.3.6" || out["cadenza"] != "0.3.6" {
		t.Fatalf("binary %q, out %v, errors %v", binary, out, errs)
	}
}

func TestUpgradeRefusesAReleaseItCannotProve(t *testing.T) {
	ca, other := sigtest.NewCA(t), sigtest.NewCA(t)
	cases := []struct {
		name  string
		sign  func(sums []byte) []byte
		error string
		fix   string
	}{
		{"no signature", nil,
			"release 0.3.6 has no signature (checksums.txt.sigstore.json); nothing was changed", "report it"},
		{"the signature of other checksums", func([]byte) []byte { return ca.Sign(t, []byte("other"), "0.3.6") },
			"the signature of release 0.3.6 is wrong", "report it"},
		{"the signature of another release", func(sums []byte) []byte { return ca.Sign(t, sums, "0.3.5") },
			"the signature of release 0.3.6 is wrong", "report it"},
		{"signed under an authority this cadenza does not know", func(sums []byte) []byte { return other.Sign(t, sums, "0.3.6") },
			"this cadenza is too old to check the signature of release 0.3.6; nothing was changed", "install.sh"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, errs, binary := signedUpgrade(t, ca, c.sign)
			if !strings.Contains(errs["error"], c.error) || !strings.Contains(errs["fix"], c.fix) {
				t.Errorf("got %v", errs)
			}
			if binary != "cadenza 0.1.8" {
				t.Fatalf("the binary changed: %q", binary)
			}
		})
	}
}

// A release from before signing has no signature file; naming it installs it
// on its checksum, over a cadenza that is older still.
func TestUpgradeInstallsANamedReleaseFromBeforeSigning(t *testing.T) {
	ca := sigtest.NewCA(t)
	var o, e bytes.Buffer
	rel := newRelease(t, "cadenza 0.2.0")
	exe := fakeInstall(t)
	a := upgradeApp(rel, exe, &o, &e)
	a.Self.Releases.Signer = ca.Signer()
	if code := a.Run([]string{"upgrade", "--version", "0.2.0"}); code != spec.ExitOK {
		t.Fatalf("%d %s", code, e.String())
	}
	if b, _ := os.ReadFile(exe); string(b) != "cadenza 0.2.0" {
		t.Fatalf("binary: %q", b)
	}
}

// Every released cadenza that checks signatures is newer than the releases
// without one, and upgrade never goes back: only install.sh installs those.
func TestUpgradeLeavesANewerCadenzaWhenAReleaseFromBeforeSigningIsNamed(t *testing.T) {
	out, errs, binary := signedUpgrade(t, sigtest.NewCA(t), nil, "--version", "0.3.3")
	if len(errs) != 0 || out["latest"] != "0.3.3" || out["cadenza"] != "0.3.5" {
		t.Errorf("got %v, errors %v", out, errs)
	}
	if binary != "cadenza 0.1.8" {
		t.Fatalf("the binary changed: %q", binary)
	}
}
