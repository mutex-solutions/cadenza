package media

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Files that hold secrets by their nature are never stored:
// the CLI refuses them before an agent posts, and the server refuses them
// in the owner's uploads and canvases. The list is small on purpose; it
// catches the common mistakes, not every possible secret.

// secretNames are exact file names that are refused.
var secretNames = map[string]bool{
	".env": true, ".envrc": true, "credentials.json": true, "credentials": true, "service-account.json": true,
	".npmrc": true, ".netrc": true, "_netrc": true, ".pypirc": true, ".pgpass": true,
	".git-credentials": true, ".htpasswd": true, "secrets.json": true, "kubeconfig": true,
}

// secretExts are extensions that are refused, also before another one
// (server.pem.bak, key.pem.old).
var secretExts = map[string]bool{
	"pem": true, "key": true, "p12": true, "pfx": true, "jks": true, "keystore": true, "kdbx": true,
}

// sshKeys start the names of SSH private keys (id_rsa, id_rsa.old,
// id_ed25519_work); their .pub halves are public.
var sshKeys = []string{"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"}

// envExamples are .env.* names that hold placeholders, not secrets.
var envExamples = map[string]bool{".env.example": true, ".env.sample": true, ".env.template": true}

// SecretFileName reports whether a file's name says it holds secrets: .env,
// .env.* (not the examples), *.env, .envrc, *.pem, *.key and those with a
// later extension (key.pem.bak), id_rsa*, credentials.json, kubeconfig,
// .npmrc, .netrc and the like. The name is normalised first (NormalName),
// so look-alike characters and trailing dots don't slip past.
func SecretFileName(name string) bool {
	n := NormalName(name)
	switch {
	case secretNames[n], envExamples[n]:
		return secretNames[n]
	case strings.HasPrefix(n, ".env.") || strings.HasSuffix(n, ".env"):
		return true
	case sshKey(n):
		return true
	}
	parts := strings.Split(n, ".")
	for _, p := range parts[1:] {
		if secretExts[p] {
			return true
		}
	}
	return false
}

// RefuseSecretFile is the error for a file whose name says it holds secrets,
// or nil. Uploads and artifacts both answer with it, so a refused file is
// never stored first.
func RefuseSecretFile(name string) error {
	if !SecretFileName(name) {
		return nil
	}
	return kernel.Invalid("%s looks like a secrets file; Cadenza does not store it", name).
		WithFix("leave it out, or upload a copy with the secrets removed")
}

func sshKey(n string) bool {
	for _, k := range sshKeys {
		if strings.HasPrefix(n, k) && !strings.HasSuffix(n, ".pub") {
			return true
		}
	}
	return false
}

// NormalName is a file's base name as the secret check compares it: format
// characters removed, fullwidth forms folded to ASCII (the part of NFKC that
// matters here; the full table needs a module pure packages may not import),
// spaces and trailing dots trimmed as Windows does, and lower case.
func NormalName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.Is(unicode.Cf, r):
		case r >= 0xFF01 && r <= 0xFF5E: // fullwidth ASCII
			b.WriteRune(r - 0xFF01 + '!')
		case r == 0x3000: // ideographic space
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	n := filepath.Base(strings.ReplaceAll(b.String(), "\\", "/"))
	n = strings.TrimFunc(n, unicode.IsSpace)
	n = strings.TrimRight(n, ". ")
	return strings.ToLower(n)
}
