package selfupdate_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/selfupdate"
	"github.com/mutex-solutions/cadenza/internal/testkit/sigtest"
)

const (
	workflow = "https://github.com/mutex-solutions/cadenza/.github/workflows/release.yml"
	github   = "https://token.actions.githubusercontent.com"
)

var sums = []byte("aa11  cadenza_linux_amd64.tar.gz\n")

func TestAReleaseSignedByTheReleaseWorkflowPasses(t *testing.T) {
	ca := sigtest.NewCA(t)
	if err := ca.Signer().Verify(sums, ca.Sign(t, sums, "0.3.6"), "0.3.6"); err != nil {
		t.Fatal(err)
	}
}

func TestASignatureThatDoesNotProveTheReleaseIsRefused(t *testing.T) {
	ca, other := sigtest.NewCA(t), sigtest.NewCA(t)
	good := ca.Sign(t, sums, "0.3.6")
	cases := []struct {
		name    string
		sums    []byte
		sig     []byte
		version string
		want    error
		says    string
	}{
		{"a changed checksums.txt", []byte("bb22  cadenza_linux_amd64.tar.gz\n"), good, "0.3.6", selfupdate.ErrBadSignature, "not the file that was signed"},
		{"the signature of another version", sums, good, "0.3.7", selfupdate.ErrBadSignature, "not by the release workflow for this version"},
		{"a branch instead of a tag", sums, ca.SignAs(t, sums, workflow+"@refs/heads/v0.3.6", github), "0.3.6", selfupdate.ErrBadSignature, "not by the release workflow"},
		{"another workflow of the repository", sums, ca.SignAs(t, sums, strings.Replace(workflow, "release.yml", "ci.yml", 1)+"@refs/tags/v0.3.6", github), "0.3.6", selfupdate.ErrBadSignature, "ci.yml"},
		{"another repository", sums, ca.SignAs(t, sums, strings.Replace(workflow, "mutex-solutions", "someone", 1)+"@refs/tags/v0.3.6", github), "0.3.6", selfupdate.ErrBadSignature, "someone"},
		{"a name another issuer vouches for", sums, ca.SignAs(t, sums, workflow+"@refs/tags/v0.3.6", "https://accounts.example.com"), "0.3.6", selfupdate.ErrBadSignature, "accounts.example.com"},
		{"an authority this program does not know", sums, other.Sign(t, sums, "0.3.6"), "0.3.6", selfupdate.ErrUnknownSigner, ""},
		{"a file that is no bundle", sums, []byte("<html>not found</html>"), "0.3.6", selfupdate.ErrBadSignature, "not a Sigstore bundle"},
		{"a bundle without a certificate", sums, []byte(`{"messageSignature":{}}`), "0.3.6", selfupdate.ErrBadSignature, "no readable certificate"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ca.Signer().Verify(c.sums, c.sig, c.version)
			if !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("got %v, want %v saying %q", err, c.want, c.says)
			}
		})
	}
}

func TestACertificateWithASignatureFromAnotherKeyIsRefused(t *testing.T) {
	ca := sigtest.NewCA(t)
	var a, b struct {
		VerificationMaterial struct {
			Certificate struct{ RawBytes []byte }
		}
		MessageSignature struct{ Signature []byte }
	}
	unmarshal(t, ca.Sign(t, sums, "0.3.6"), &a)
	unmarshal(t, ca.Sign(t, sums, "0.3.6"), &b)
	mixed := sigtest.Bundle(t, a.VerificationMaterial.Certificate.RawBytes, b.MessageSignature.Signature)
	if err := ca.Signer().Verify(sums, mixed, "0.3.6"); !errors.Is(err, selfupdate.ErrBadSignature) {
		t.Fatalf("got %v", err)
	}
}

// Sigstore's authority could certify other things than signing; such a
// certificate signs no release, nor does one from outside the authority's own
// years.
func TestACertificateTheAuthorityDidNotMakeForSigningIsRefused(t *testing.T) {
	ca := sigtest.NewCA(t)
	for name, change := range map[string]func(*x509.Certificate){
		"made for a web server":          func(c *x509.Certificate) { c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth} },
		"dated before the authority was": func(c *x509.Certificate) { c.NotBefore = c.NotBefore.AddDate(-5, 0, 0) },
	} {
		t.Run(name, func(t *testing.T) {
			sig := ca.SignWith(t, sums, workflow+"@refs/tags/v0.3.6", github, change)
			if err := ca.Signer().Verify(sums, sig, "0.3.6"); !errors.Is(err, selfupdate.ErrBadSignature) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestWithoutAKnownAuthorityNothingPasses(t *testing.T) {
	ca := sigtest.NewCA(t)
	err := selfupdate.Signer{}.Verify(sums, ca.Sign(t, sums, "0.3.6"), "0.3.6")
	if !errors.Is(err, selfupdate.ErrUnknownSigner) {
		t.Fatalf("got %v", err)
	}
}

// GoReleaser signs its checksums.txt as Cadenza's release does, from a
// GitHub workflow with keyless Cosign: its v2.20.7 files are in testdata.
func TestARealKeylessSignatureChecksAgainstSigstoresAuthority(t *testing.T) {
	published, sig := read(t, "testdata/goreleaser-checksums.txt"), read(t, "testdata/goreleaser-checksums.txt.sigstore.json")
	theirs := selfupdate.ReleaseSigner()
	theirs.Workflows = []string{"https://github.com/goreleaser/goreleaser/.github/workflows/release.yml"}
	if err := theirs.VerifyAt(published, sig, "@refs/tags/v2.20.7"); err != nil {
		t.Fatalf("their own signature: %v", err)
	}
	if err := theirs.VerifyAt(append(published, '\n'), sig, "@refs/tags/v2.20.7"); !errors.Is(err, selfupdate.ErrBadSignature) {
		t.Fatalf("a changed file: %v", err)
	}
	// Somebody else's real signature is not Cadenza's.
	if err := selfupdate.ReleaseSigner().VerifyAt(published, sig, "@refs/tags/v2.20.7"); !errors.Is(err, selfupdate.ErrBadSignature) {
		t.Fatalf("as Cadenza's release: %v", err)
	}
}

// page serves the files of one release.
func page(t *testing.T, version string, files map[string][]byte) selfupdate.Source {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/download/v"+version+"/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return selfupdate.Source{HTTP: srv.Client(), BaseURL: srv.URL}
}

func TestSignedChecksums(t *testing.T) {
	ca := sigtest.NewCA(t)
	sig := ca.Sign(t, sums, "0.3.6")
	cases := []struct {
		name    string
		version string
		files   map[string][]byte
		want    error
	}{
		{"a signed release", "0.3.6", map[string][]byte{"checksums.txt": sums, selfupdate.SignatureName: sig}, nil},
		{"a release without its signature", "0.3.6", map[string][]byte{"checksums.txt": sums}, selfupdate.ErrUnsigned},
		{"the first signed release without its signature", selfupdate.FirstSigned, map[string][]byte{"checksums.txt": sums}, selfupdate.ErrUnsigned},
		{"checksums changed after signing", "0.3.6", map[string][]byte{"checksums.txt": []byte("bb22  cadenza_linux_amd64.tar.gz\n"), selfupdate.SignatureName: sig}, selfupdate.ErrBadSignature},
		{"a pre-release of the first signed version without its signature", selfupdate.FirstSigned + "-rc.1", map[string][]byte{"checksums.txt": sums}, selfupdate.ErrUnsigned},
		{"a release from before signing", "0.3.3", map[string][]byte{"checksums.txt": sums}, nil},
		{"no such release", "0.3.6", nil, selfupdate.ErrNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := page(t, c.version, c.files)
			src.Signer = ca.Signer()
			got, err := src.SignedChecksums(context.Background(), c.version)
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if c.want == nil && got["cadenza_linux_amd64.tar.gz"] != "aa11" {
				t.Fatalf("checksums: %v", got)
			}
		})
	}
}

// v0.3.4 was published on 2026-12-25 without checksums.txt.sigstore.json: the
// workflow that signs checksums.txt comes with v0.3.5. Naming v0.3.4 must
// install it, as any release from before signing.
func TestTheLastReleaseBeforeSigningInstallsOnItsChecksum(t *testing.T) {
	src := page(t, "0.3.4", map[string][]byte{"checksums.txt": sums})
	src.Signer = sigtest.NewCA(t).Signer()
	if _, err := src.SignedChecksums(context.Background(), "0.3.4"); err != nil {
		t.Fatalf("v0.3.4 has no signature and never will: %v", err)
	}
}

func TestASourceWithoutASignerRefusesSignedReleases(t *testing.T) {
	ca := sigtest.NewCA(t)
	src := page(t, "0.3.6", map[string][]byte{"checksums.txt": sums, selfupdate.SignatureName: ca.Sign(t, sums, "0.3.6")})
	if _, err := src.SignedChecksums(context.Background(), "0.3.6"); !errors.Is(err, selfupdate.ErrUnknownSigner) {
		t.Fatalf("got %v", err)
	}
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Clone(b)
}

func unmarshal(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

var pemBlock = regexp.MustCompile(`-----BEGIN CERTIFICATE-----\r?\n[A-Za-z0-9+/=\r\n]+-----END CERTIFICATE-----`)

// Each installer carries its own copy of who signs a release, because it
// runs alone. All must agree with ReleaseSigner, or one of them would refuse
// releases the others accept.
func TestInstallersTrustWhatUpgradeTrusts(t *testing.T) {
	want := strings.Join(strings.Fields(string(read(t, "sigstore.pem"))), "\n")
	s := selfupdate.ReleaseSigner()
	for _, name := range []string{"install.sh", "install-server.sh", "install-docker.sh", "install.ps1"} {
		script := string(read(t, "../../"+name))
		blocks := pemBlock.FindAllString(script, -1)
		if got := strings.Join(strings.Fields(strings.Join(blocks, "\n")), "\n"); got != want {
			t.Errorf("%s does not hold the certificates of sigstore.pem", name)
		}
		for _, value := range []string{`"` + s.Workflows[0] + `"`, `"` + s.Issuer + `"`, `"` + selfupdate.FirstSigned + `"`} {
			if name != "install.ps1" {
				value = strings.Replace(value, `"`+selfupdate.FirstSigned+`"`, "FIRST_SIGNED="+selfupdate.FirstSigned+"\n", 1)
			}
			if !strings.Contains(script, value) {
				t.Errorf("%s lacks %s", name, value)
			}
		}
	}
}
