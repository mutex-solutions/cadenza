package prepare

import (
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// Synthetic secrets are built by concatenation so secret scanners (gitleaks)
// never see them whole in the source.

func TestCheckSecretsNames(t *testing.T) {
	refused := []string{".env", ".env.local", ".env.production", "server.pem", "tls.KEY", "id_rsa", "/home/u/.ssh/id_ed25519",
		"credentials.json", ".npmrc", ".netrc", "cert.p12", ".git-credentials"}
	for _, n := range refused {
		if e := wantInvalidNoFatal(CheckSecrets(n, nil)); e == "" {
			t.Errorf("%s: not refused", n)
		}
	}
	allowed := []string{".env.example", "env.md", "keys.md", "id_rsa.pub", "report.pdf", "credentials.md"}
	for _, n := range allowed {
		if err := CheckSecrets(n, []byte("hello")); err != nil {
			t.Errorf("%s: refused: %v", n, err)
		}
	}
	head := []byte("-----BEGIN " + "OPENSSH PRIVATE KEY-----\nabc")
	if CheckSecrets("notes.txt", head) == nil {
		t.Error("private key content not refused")
	}
}

func wantInvalidNoFatal(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Windows opens .env::$DATA as .env, and .env:part as a part of it. Elsewhere
// a colon is a character like any other.
func TestAStreamOfASecretsFileCountsAsTheFile(t *testing.T) {
	secret := func(goos, path string) bool { return slices.ContainsFunc(namesOf(goos, path), media.SecretFileName) }
	for _, path := range []string{`.env::$DATA`, `C:\app\.env:part`, `C:\app\cert.p12::$DATA`, `C:/app/id_rsa:x.log`} {
		if !secret("windows", path) {
			t.Errorf("%s: not refused", path)
		}
	}
	for goos, path := range map[string]string{"windows": `C:\app\notes.log:part`, "linux": "/app/credentials: how to.md"} {
		if secret(goos, path) {
			t.Errorf("%s: %s refused", goos, path)
		}
	}
}
