package media

import (
	"strings"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Files that hold secrets by their nature are never stored:
// the CLI refuses them before an agent posts, and the server refuses them
// wherever it records a file. The list is small on purpose; it
// catches the common mistakes, not every possible secret. The apps check the
// same rule before an upload (client/packages/app-state/src/artifact/uploads.ts);
// testdata/secretnames.json holds the names both sides test.

// secretNames are exact file names that are refused.
var secretNames = map[string]bool{
	".env": true, ".envrc": true, "credentials.json": true, "credentials": true, "service-account.json": true,
	".npmrc": true, ".netrc": true, "_netrc": true, ".pypirc": true, ".pgpass": true,
	".git-credentials": true, ".htpasswd": true, "secrets.json": true, "secrets.yaml": true, "secrets.yml": true,
	"kubeconfig": true,
}

// secretExts are refused as a name's last extension.
var secretExts = map[string]bool{
	"pem": true, "key": true, "p12": true, "pfx": true, "jks": true, "keystore": true, "kdbx": true,
}

// copyExts mark a copy of the file named before them (server.pem.bak,
// prod.env.txt): the check reads the name without them.
var copyExts = map[string]bool{
	"bak": true, "backup": true, "old": true, "orig": true, "save": true, "tmp": true, "txt": true,
}

// sshKeys start the names of SSH private keys (id_rsa, id_rsa.old,
// id_ed25519_work); their .pub halves are public.
var sshKeys = []string{"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"}

// envExamples end .env names that hold placeholders, not secrets.
var envExamples = map[string]bool{"example": true, "sample": true, "template": true}

// SecretFileName reports whether a file's name says it holds secrets: .env,
// .env.*, .env-* and .env_* (not the examples), *.env, .envrc, *.pem, *.key,
// id_rsa*, credentials.json, kubeconfig, .npmrc, .netrc and the like, and
// copies of them (key.pem.bak, prod.env.txt). The name is normalised first
// (NormalName), so look-alike characters and trailing dots don't slip past.
func SecretFileName(name string) bool {
	n := withoutCopyExts(NormalName(name))
	switch {
	case secretNames[n], strings.HasSuffix(n, ".env"):
		return true
	case strings.HasPrefix(n, ".env") && len(n) > 4 && strings.ContainsRune("._-", rune(n[4])):
		return !envExamples[n[5:]]
	case sshKey(n):
		return true
	}
	dot := strings.LastIndexByte(n, '.')
	return dot >= 0 && secretExts[n[dot+1:]]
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

// withoutCopyExts drops the endings a copy adds: .bak, .old, .txt and a
// trailing ~, as often as they repeat.
func withoutCopyExts(n string) string {
	for {
		n = strings.TrimRight(n, ". ~")
		dot := strings.LastIndexByte(n, '.')
		if dot <= 0 || !copyExts[n[dot+1:]] {
			return n
		}
		n = n[:dot]
	}
}

// NormalName is a file's base name as the secret check compares it: lower
// case, format characters and combining marks removed, fullwidth forms and
// dot look-alikes folded to ASCII (the part of NFKC that matters here; the
// full table needs a module pure packages may not import), every kind of
// space and blank filler read as a space, and spaces and trailing dots
// trimmed as Windows does.
func NormalName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.In(r, unicode.Cf, unicode.M):
		case r >= 0xFF01 && r <= 0xFF5E: // fullwidth ASCII
			b.WriteRune(r - 0xFF01 + '!')
		case r == 0x2024 || r == 0xFE52: // one dot leader, small full stop
			b.WriteByte('.')
		case unicode.IsSpace(r) || blank(r):
			b.WriteByte(' ')
		case r == '\\':
			b.WriteByte('/')
		default:
			b.WriteRune(r)
		}
	}
	n := strings.TrimRight(b.String(), ". /")
	n = n[strings.LastIndexByte(n, '/')+1:]
	return strings.TrimLeft(n, " ")
}

// blank reports a character that draws nothing but is not a space: the
// Hangul fillers and the empty braille pattern.
func blank(r rune) bool {
	return r == 0x115F || r == 0x1160 || r == 0x3164 || r == 0xFFA0 || r == 0x2800
}
