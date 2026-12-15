package media

import (
	"path/filepath"
	"strings"
)

// Files that hold secrets by their nature are never stored (R1, plan §11):
// the CLI refuses them before an agent posts, and the server refuses them
// in the owner's uploads and canvases. The list is small on purpose; it
// catches the common mistakes, not every possible secret.

// secretNames are exact file names that are refused.
var secretNames = map[string]bool{
	".env": true, "id_rsa": true, "id_dsa": true, "id_ecdsa": true, "id_ed25519": true,
	"credentials.json": true, "credentials": true, "service-account.json": true,
	".npmrc": true, ".netrc": true, "_netrc": true, ".pypirc": true, ".pgpass": true,
	".git-credentials": true, ".htpasswd": true, "secrets.json": true,
}

// secretExts are file extensions that are refused.
var secretExts = map[string]bool{
	".pem": true, ".key": true, ".p12": true, ".pfx": true, ".jks": true, ".keystore": true, ".kdbx": true,
}

// envExamples are .env.* names that hold placeholders, not secrets.
var envExamples = map[string]bool{".env.example": true, ".env.sample": true, ".env.template": true}

// SecretFileName reports whether a file's name says it holds secrets: .env,
// .env.* (not the examples), *.pem, *.key, id_rsa, credentials.json, .npmrc,
// .netrc and the like.
func SecretFileName(name string) bool {
	n := strings.ToLower(filepath.Base(name))
	return secretNames[n] || secretExts[filepath.Ext(n)] || (strings.HasPrefix(n, ".env.") && !envExamples[n])
}
