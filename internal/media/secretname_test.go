package media

import "testing"

func TestSecretFileName(t *testing.T) {
	for name, want := range map[string]bool{
		// The plain names.
		".env": true, ".env.production": true, "deploy/.ENV": true, "id_ed25519": true, "server.pem": true,
		"signing.KEY": true, "credentials.json": true, ".npmrc": true,
		// The wider list (Fable's review of #49).
		".envrc": true, "prod.env": true, "staging.ENV": true, "id_rsa_work": true, "id_rsa.old": true,
		"server.pem.bak": true, "key.pem.bak": true, "tls.key.orig": true, "kubeconfig": true,
		// Look-alikes and padding.
		"\u200b.env": true, ".e\u200dnv": true, "\uff0eenv": true, "\uff0e\uff45\uff4e\uff56": true, ".env.": true, ".env ": true,
		" .env": true, ".env...": true, "id_rsa\u200b": true, "server.pem\u3000": true, `C:\keys\server.pem`: true,
		// Not secrets.
		".env.example": false, ".env.sample": false, "env.md": false, "keys.pdf": false, "plan.pdf": false,
		"screenshot.webp": false, "credentials.md": false, "id_rsa.pub": false, "environment.md": false,
		"keynote.pdf": false, "pemberton.webp": false,
	} {
		if got := SecretFileName(name); got != want {
			t.Errorf("SecretFileName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestNormalName(t *testing.T) {
	for in, want := range map[string]string{
		"Plan.PDF": "plan.pdf", "\uff21\uff22\uff23.txt": "abc.txt", "a\u200bb\u2060c": "abc", "notes. . ": "notes",
		"dir/sub/File.md": "file.md", `dir\file.md`: "file.md", "\u3000x\u3000": "x",
	} {
		if got := NormalName(in); got != want {
			t.Errorf("NormalName(%q) = %q, want %q", in, got, want)
		}
	}
}
