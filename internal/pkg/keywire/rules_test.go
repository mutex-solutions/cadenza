package keywire_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func TestReservedBuildVariables(t *testing.T) {
	for _, name := range []string{"GOWORK", "PKG_CONFIG"} {
		if !keywire.NamesProgram(name) || keywire.VariableFits(name+"=test") {
			t.Error(name)
		}
	}
}

func TestCanonicalHTTPS(t *testing.T) {
	for _, s := range []string{"https://cadenza.example.com", "https://cadenza.example.com:8443", "https://localhost:1", "https://10.0.0.5", "https://[fd00::1]:8443", "https://[::1]"} {
		if !keywire.CanonicalHTTPS(s) {
			t.Errorf("%q is refused", s)
		}
	}
	for _, s := range []string{
		"", "cadenza.example.com", "https://", "http://cadenza.example.com", "HTTPS://cadenza.example.com", "https://Cadenza.example.com",
		"https://cadenza.example.com/", "https://cadenza.example.com/app", "https://cadenza.example.com?", "https://cadenza.example.com?a=b",
		"https://cadenza.example.com#", "https://cadenza.example.com#a", "https://me@cadenza.example.com", "https://cadenza.example.com:",
		"https://cadenza.example.com:443", "https://cadenza.example.com:0", "https://cadenza.example.com:08443", "https://cadenza.example.com:65536",
		"https://[::ffff:192.0.2.1]", "https://[::ffff:c000:201]", "https://[0:0:0:0:0:ffff:1.2.3.4]:8443", "https://[::192.0.2.1]", "https://[1:2]", "https://[0:0::1]", "https://[fd00:0:0::1]", "https://[fd00::0001]", "https://[fd00::1%25eth0]",
		" https://cadenza.example.com", "https://cadenza.example.com\n", "https://bücher.example",
	} {
		if keywire.CanonicalHTTPS(s) {
			t.Errorf("%q passes", s)
		}
	}
}

// Both sides test against one file: the apps' copy is the same, byte for byte.
func TestBothSidesReadTheSameExamples(t *testing.T) {
	ours, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := os.ReadFile("../../../client/packages/key-card/src/testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ours, theirs) {
		t.Error("client/packages/key-card/src/testdata/vectors.json differs from testdata/vectors.json")
	}
}

// A helper reads the result of every answer, so it is there also when empty.
func TestAStateAlwaysSaysItsResult(t *testing.T) {
	got, err := json.Marshal(keywire.State{State: "live"})
	if err != nil || string(got) != `{"state":"live","result":""}` {
		t.Errorf("%s, %v", got, err)
	}
}

// The words two screens compare are the list everybody else uses, in its
// order: another list would show other words for the same helper.
func TestWordList(t *testing.T) {
	list, err := os.ReadFile("words.txt")
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(list); hex.EncodeToString(sum[:]) != "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda" {
		t.Fatal("words.txt is not the published list")
	}
	words := strings.Fields(string(list))
	if len(words) != 2048 {
		t.Fatalf("%d words", len(words))
	}
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Words []string `json:"words"`
		Index []int    `json:"words_index"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range v.Index {
		got = append(got, words[i])
	}
	if len(got) != 8 || !slices.Equal(got, v.Words) {
		t.Errorf("%v, want %v", got, v.Words)
	}
}

// Where these name a folder or a file, the program takes from it what it runs.
// The file of a cluster's or a cloud's sign-in is taken: it is compared as a
// file argument is.
func TestVariablesOfSettingsThatRunSomething(t *testing.T) {
	for _, name := range []string{"HGRCPATH", "WGETRC", "SYSTEM_WGETRC", "COMPILER_PATH", "GCC_EXEC_PREFIX", "GNUPGHOME"} {
		if !keywire.NamesProgram(name) || keywire.VariableFits(name+"=/work/x") {
			t.Errorf("%s is taken", name)
		}
	}
	for _, name := range []string{"KUBECONFIG", "AWS_CONFIG_FILE", "HGUSER", "GNUPG_KEY"} {
		if !keywire.VariableFits(name + "=/work/x") {
			t.Errorf("%s is refused", name)
		}
	}
}

// A key isn't put into such a variable either, in small letters or large ones.
func TestNamesThatRunProgramsHaveNoCase(t *testing.T) {
	for _, name := range []string{
		"ld_preload", "Git_Ssh", "less_key", "python_token", "XDG_CONFIG_DIRS", "AWKPATH", "AWKLIBPATH", "GRADLE_USER_HOME", "ANSIBLE_CONFIG", "TF_CLI_CONFIG_FILE",
		"RCLONE_CONFIG", "GLAB_CONFIG_DIR", "BUNDLE_APP_CONFIG", "COMPOSER", "CGO_CFLAGS_ALLOW", "CGO_LDFLAGS_ALLOW", "RCLONE_SFTP_SSH", "GOAUTH", "BUN_OPTIONS",
	} {
		if !keywire.NamesProgram(name) || keywire.VariableFits(name+"=x") {
			t.Errorf("%s is taken", name)
		}
	}
	for _, name := range []string{"RCLONE_CONFIG_PASS", "ANSIBLE_VAULT_PASSWORD", "github_token"} {
		if keywire.NamesProgram(name) {
			t.Errorf("%s is refused", name)
		}
	}
}

// Only a name that says that it holds a secret or a login is taken, or one that
// is known to. Of the others nobody can say what a program does with them.
func TestOnlyNamesThatSayWhatTheyHoldAreTaken(t *testing.T) {
	for _, name := range []string{
		"GITHUB_TOKEN", "github_token", "SSH_KEY", "AWS_SECRET_ACCESS_KEY", "AWS_ACCESS_KEY_ID", "CLIENT_SECRET", "PGPASSWORD", "RCLONE_CONFIG_PASS", "DB_USER", "PGUSER", "SMTP_USERNAME", "KEY_PASSPHRASE",
		"HTTPS_PROXY", "no_proxy", "SSL_CERT_FILE", "DATABASE_URL", "PGHOST",
	} {
		if !keywire.VariableFits(name + "=x") {
			t.Errorf("%s is refused", name)
		}
	}
	for _, name := range []string{
		"RCLONE_SFTP_SSH", "GOAUTH", "AWKPATH", "AWKLIBPATH", "RCLONE_PASSWORD_COMMAND", "RCLONE_CONFIG", "KUBECTL_EXTERNAL_DIFF", "CLOUDSDK_PYTHON", "BUN_OPTIONS", "R_PROFILE", "R_PROFILE_USER", "R_ENVIRON_USER", "MAVEN_ARGS",
		"GRADLE_USER_HOME", "HELM_PLUGINS", "ANSIBLE_CONFIG", "TF_CLI_CONFIG_FILE", "RESTIC_PASSWORD_COMMAND", "BORG_RSH", "BORG_PASSCOMMAND", "CARGO_HOME", "DOCKER_CONFIG", "VIMINIT", "MYSQL_HOME", "XDG_CONFIG_DIRS",
		"GLAB_CONFIG_DIR", "BUNDLE_APP_CONFIG", "COMPOSER", "CGO_CFLAGS_ALLOW", "CGO_LDFLAGS_ALLOW", "NODE_ENV", "PIP_INDEX_URL", "SSL_CERT_DIR", "ssl_cert_dir", "LANG",
		"SSH_ASKPASS", "LESSKEY", "PYTHON_TOKEN", "LD_KEY", // the names that run programs win
	} {
		if keywire.VariableFits(name + "=x") {
			t.Errorf("%s is taken", name)
		}
	}
}
