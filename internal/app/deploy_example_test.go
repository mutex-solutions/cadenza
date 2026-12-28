package app

import (
	"os"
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
