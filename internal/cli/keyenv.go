package cli

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// keyNodeFile writes what Node, and so npm, runs before a program. It gives
// the pass its other names again: dash, the sh of Debian and Ubuntu, drops a
// variable whose name is no word. The first of the names is one. The file names
// the pass, and doesn't hold it. It is written in run, the command's own
// folder, and put beside that whole. There it stays: what the program leaves
// running starts Node with it later.
func keyNodeFile(run string, p keywire.Profile) (file string, err error) {
	var js strings.Builder
	for _, name := range p.PassEnv[1:] {
		fmt.Fprintf(&js, "if (process.env.%[1]s) process.env[%[2]q] = process.env.%[1]s;\n", p.PassEnv[0], name)
	}
	// Once the command is over its certificates are gone and its port is free:
	// npm would ask whoever listens there for a plain http address too.
	// A proxy set by somebody else since then stays.
	// Node names the folder without the links on the way to it.
	js.WriteString(`const certs = process.env.SSL_CERT_FILE || "", path = require("path"), fs = require("fs");
let home;
try { home = fs.realpathSync(path.dirname(path.dirname(certs))); } catch {}
if (home === __dirname && !fs.existsSync(certs)) {
  for (const name of Object.keys(process.env)) if (/^(npm_config_)?https_proxy$/i.test(name.replace(/-/g, "_"))) delete process.env[name];
}
`)
	written := filepath.Join(run, "node.cjs")
	file = filepath.Join(filepath.Dir(run), p.Name+".cjs")
	if os.WriteFile(written, []byte(js.String()), 0o600) != nil || os.Rename(written, file) != nil {
		return "", kernel.Unavailable("can't write the file that hands npm its pass")
	}
	return file, nil
}

// nodeOptions are the shell's options for Node, after the one that runs file.
func nodeOptions(shell []string, file string) string {
	if strings.ContainsAny(file, ` "\`) {
		file = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(file) + `"`
	}
	options := "--require=" + file
	for _, line := range shell {
		if theirs, ok := strings.CutPrefix(line, "NODE_OPTIONS="); ok && theirs != "" {
			options += " " + theirs
		}
	}
	return options
}

// keyEnv is the shell's environment with what the program needs to use the
// key. Nothing of the shell may stand beside it: npm reads its settings in any
// case, and takes - for _.
func keyEnv(shell []string, p keywire.Profile, adapter, certificates, node, pass string) []string {
	set := map[string]string{
		"NODE_OPTIONS": nodeOptions(shell, node),
		"HTTPS_PROXY":  adapter, "https_proxy": adapter,
		"SSL_CERT_FILE": certificates, "CURL_CA_BUNDLE": certificates, "NODE_EXTRA_CA_CERTS": certificates, "npm_config_cafile": certificates,
	}
	for _, name := range p.PassEnv {
		set[name] = pass
	}
	for name, value := range p.SetEnv {
		if value == keywire.EnvAdapter {
			value = adapter
		}
		set[name] = value
	}
	plain := func(name string) string { return strings.ToLower(strings.ReplaceAll(name, "-", "_")) }
	ours := map[string]bool{"no_proxy": true}
	for name := range set {
		ours[plain(name)] = true
	}
	env := slices.DeleteFunc(slices.Clone(shell), func(line string) bool {
		name, _, _ := strings.Cut(line, "=")
		return ours[plain(name)]
	})
	for _, name := range slices.Sorted(maps.Keys(set)) {
		env = append(env, name+"="+set[name])
	}
	return env
}
