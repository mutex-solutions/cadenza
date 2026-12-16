package prepare

import "testing"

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
