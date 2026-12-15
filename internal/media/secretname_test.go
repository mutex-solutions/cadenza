package media

import "testing"

func TestSecretFileName(t *testing.T) {
	for name, want := range map[string]bool{
		".env": true, ".env.production": true, "deploy/.ENV": true, "id_ed25519": true, "server.pem": true,
		"signing.KEY": true, "credentials.json": true, ".npmrc": true,
		".env.example": false, ".env.sample": false, "env.md": false, "keys.pdf": false, "plan.pdf": false,
		"screenshot.webp": false, "credentials.md": false,
	} {
		if got := SecretFileName(name); got != want {
			t.Errorf("SecretFileName(%q) = %v, want %v", name, got, want)
		}
	}
}
