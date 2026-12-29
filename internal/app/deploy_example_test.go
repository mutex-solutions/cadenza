package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The team example works copied alone: it mounts no file from beside it, and
// each S3 key is written once and read by both Cadenza and SeaweedFS.
func TestTeamExampleIsOneFile(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, " ./") || strings.Contains(text, "\"./") {
		t.Error("the example mounts a file from its folder, so copying it alone breaks")
	}
	for _, line := range []string{
		"CADENZA_S3_ACCESS_KEY: *s3-access-key", "AWS_ACCESS_KEY_ID: *s3-access-key",
		"CADENZA_S3_SECRET_KEY: *s3-secret-key", "AWS_SECRET_ACCESS_KEY: *s3-secret-key",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("the example lacks %q: the S3 keys must come from the one place at the top", line)
		}
	}
	if !strings.Contains(text, "&s3-secret-key ${S3_SECRET_KEY:?") {
		t.Error("the example must not start with a storage secret anyone can read in this repository")
	}
	for _, anchor := range []string{"&s3-access-key ", "&s3-secret-key "} {
		if n := strings.Count(text, anchor); n != 1 {
			t.Errorf("%q is set %d times, want once", anchor, n)
		}
	}
	// The database password too comes from .env, for both. A copy from before
	// has a database with the old one, so without a value that stays.
	const fromEnv = "${POSTGRES_PASSWORD:-cadenza}"
	for _, line := range []string{
		"CADENZA_DATABASE: postgres://cadenza:" + fromEnv + "@postgres:5432/", "POSTGRES_PASSWORD: " + fromEnv + "\n",
		`echo "POSTGRES_PASSWORD=$(openssl rand -hex 24)" >> .env`,
	} {
		if !strings.Contains(text, line) {
			t.Errorf("the example lacks %q", line)
		}
	}
}

// The examples for a server behind an HTTPS proxy publish their plain HTTP
// ports on this computer only.
func TestProxyExamplesPublishOnThisComputerOnly(t *testing.T) {
	port := regexp.MustCompile(`(?m)^\s*ports: \["(.*)"\]`)
	for file, want := range map[string]int{"../../deploy/docker-compose.yml": 2, "../../deploy/local-hosted/compose.yml": 1} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := port.FindAllStringSubmatch(string(raw), -1)
		if len(found) != want {
			t.Errorf("%s publishes %d ports, want %d", file, len(found), want)
		}
		for _, m := range found {
			if !strings.HasPrefix(m[1], "127.0.0.1:") {
				t.Errorf("%s publishes %s on every address", file, m[1])
			}
		}
	}
}

// Every command of the example that writes into .env, which holds the
// passwords, keeps the file from the computer's other users.
func TestExampleKeepsItsSecretsPrivate(t *testing.T) {
	raw, err := os.ReadFile("../../deploy/docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	writes := 0
	for line := range strings.Lines(string(raw)) {
		if strings.Contains(line, ">> .env") {
			writes++
			if !strings.HasPrefix(line, "#   (umask 077; ") || !strings.HasSuffix(line, ")\n") {
				t.Errorf("this command leaves .env open to every user of the computer: %s", line)
			}
		}
	}
	if writes != 2 {
		t.Errorf("found %d commands that write into .env, want 2", writes)
	}
}
