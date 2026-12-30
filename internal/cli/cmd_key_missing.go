//go:build linux || darwin

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// oftenNeeded are variables without which many programs fail that work for the
// caller: how to reach the network, whom to trust there, and where a tool has
// its settings, but for the few folders of settings that no program is given. A program with a key gets each only by --env.
var oftenNeeded = []string{
	"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "NODE_EXTRA_CA_CERTS", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE", "GIT_SSL_CAINFO", "AWS_CA_BUNDLE",
	"SSH_AUTH_SOCK",
	"DOCKER_CONFIG", "DOCKER_HOST", "KUBECONFIG", "AWS_CONFIG_FILE", "AWS_SHARED_CREDENTIALS_FILE",
	"AWS_PROFILE", "CLOUDSDK_CONFIG", "AZURE_CONFIG_DIR", "CARGO_HOME", "GNUPGHOME",
}

// ownFolders are parts of the folders where these put programs. PATH can't be
// added, so a program that starts one of them has to name it whole.
var ownFolders = []struct{ name, part string }{
	{"Homebrew", "/homebrew/"}, {"Homebrew", "/.linuxbrew/"}, {"mise", "/mise/"}, {"nvm", "/.nvm/"},
}

// variableNames are the names a program gets beside those every one gets.
func variableNames(r w.Request) []string {
	var names []string
	for _, v := range r.Vars {
		name, _, _ := strings.Cut(v, "=")
		names = append(names, name)
	}
	if r.Method == w.Env {
		for _, f := range r.Fields {
			names = append(names, f.Name)
		}
	}
	return names
}

// ranWithout is what a caller reads after its program failed: which of these
// the caller has and the program did not get. It holds names of fixed lists,
// never a value. "" where it had all of them, and where a signal or Stop ended
// it. again says that --env needs a new question.
func ranWithout(status int, program string, got []string, again bool) string {
	if status == 0 || status > 128 && status <= 128+64 {
		return ""
	}
	var missing []string
	for _, name := range oftenNeeded {
		if os.Getenv(name) != "" && !slices.Contains(got, name) {
			missing = append(missing, name)
		}
	}
	var says []string
	if len(missing) > 0 {
		add := "Add them with --env."
		if again {
			add = "Ask again with --env to add them."
		}
		says = append(says, fmt.Sprintf("It ran without %s. %s", strings.Join(missing, ", "), add))
	}
	if tools := unsearched(program); len(tools) > 0 {
		says = append(says, fmt.Sprintf("Its PATH has no folder of %s: name a program there by its whole path.", strings.Join(tools, ", ")))
	}
	return strings.Join(says, " ")
}

// unsearched are the tools whose folders are in the caller's PATH and not in
// the program's.
func unsearched(program string) []string {
	searched := filepath.SplitList(launch.SearchPath(program))
	var tools []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		for _, f := range ownFolders {
			if strings.Contains(dir+"/", f.part) && !slices.Contains(searched, filepath.Clean(dir)) && !slices.Contains(tools, f.name) {
				tools = append(tools, f.name)
			}
		}
	}
	return tools
}
