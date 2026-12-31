package keywire

import (
	"regexp"
	"slices"
	"strings"
)

// MaxVars is how many variables an agent may add for a program.
const MaxVars = 16

// NamesProgram reports whether a program that finds a variable of this name
// loads or runs what its value says, or whether the helper sets it itself: the
// card could show the variable, but not what comes of it. Each name stands in
// the documentation of the program that reads it.
func NamesProgram(name string) bool {
	if namesProgram.MatchString(name) {
		return true
	}
	// npm reads its settings from variables in capitals too.
	setting, ok := strings.CutPrefix(strings.ToLower(name), "npm_config_")
	return ok && slices.Contains(npmPrograms, setting)
}

// NameMayBeAdded reports whether an agent may add a variable of this name. No
// list of what makes a program load or run something is ever whole, so only a
// name that says what it holds is taken: a secret, a login, or how to reach the
// network. A file that one of them names is compared like a file argument. A
// folder can't be, so none is taken.
func NameMayBeAdded(name string) bool { return mayBeAdded.MatchString(name) && !NamesProgram(name) }

var mayBeAdded = regexp.MustCompile(`(?i)^(?:` + strings.Join([]string{
	`[A-Z0-9_]*(?:TOKEN|KEY|KEY_ID|CLIENT_ID|TENANT_ID|SECRET|PASSWORD|PASSWD|PASSPHRASE|PASS|USER|USERNAME|LOGIN|EMAIL)`,
	`MYSQL_PWD|DATABASE_URL|REDIS_URL|MONGODB_URI`,
	`(?:HTTPS?|ALL|NO)_PROXY|SSL_CERT_FILE|NODE_EXTRA_CA_CERTS|REQUESTS_CA_BUNDLE|CURL_CA_BUNDLE|AWS_CA_BUNDLE|GIT_SSL_CAINFO`,
	`SSH_AUTH_SOCK|DOCKER_HOST|GH_HOST|PGHOST|PGPORT|PGDATABASE|MYSQL_HOST`,
	`KUBECONFIG|GOOGLE_APPLICATION_CREDENTIALS|AWS_(?:PROFILE|REGION|DEFAULT_REGION|CONFIG_FILE|SHARED_CREDENTIALS_FILE)`,
}, "|") + `)$`)

var namesProgram = regexp.MustCompile(`(?i)^(?:` + strings.Join([]string{
	`PATH|HOME|USER|CADENZA_RUN`, // the helper sets these
	// Folders of settings that name programs to start.
	`XDG_CONFIG_(?:HOME|DIRS)|CURL_HOME|GH_CONFIG_DIR|GLAB_CONFIG_DIR|GNUPGHOME|GRADLE_USER_HOME`,
	`ANSIBLE_CONFIG|TF_CLI_CONFIG_FILE|RCLONE_CONFIG|BUNDLE_APP_CONFIG`,
	// Files of settings that do, and the folders where a compiler finds its parts.
	`HGRCPATH|WGETRC|SYSTEM_WGETRC|COMPILER_PATH|GCC_EXEC_PREFIX`,
	// The loaders of Linux and macOS, and what glibc ignores for a program with more rights than its caller.
	`(?:LD|DYLD)_.*|GLIBC_TUNABLES|GCONV_PATH|GETCONF_DIR|HOSTALIASES|LOCALDOMAIN|LOCPATH|MALLOC_TRACE|NIS_PATH|NLSPATH|RESOLV_HOST_CONF|RES_OPTIONS|TZDIR`,
	// Shells. A shell expands PS4, and with that runs what is in it.
	`BASH_ENV|BASH_LOADABLES_PATH|ENV|SHELLOPTS|BASHOPTS|PS4|PROMPT_COMMAND|ZDOTDIR|FPATH|NULLCMD|READNULLCMD|SHELL`,
	// Interpreters.
	`NODE_OPTIONS|NODE_PATH|NODE_REPL_EXTERNAL_MODULE|NODE_COMPILE_CACHE|BUN_OPTIONS|PYTHON.*|PERL.*|RUBY.*|GEM_HOME|GEM_PATH|BUNDLE_GEMFILE|COMPOSER|AWKPATH|AWKLIBPATH|LUA_.*|PHPRC|PHP_INI_SCAN_DIR`,
	`JAVA_HOME|JAVA_TOOL_OPTIONS|JDK_JAVA_OPTIONS|_JAVA_OPTIONS|JAVA_OPTS|MAVEN_OPTS|GRADLE_OPTS|CLASSPATH`,
	`R_(?:PROFILE|ENVIRON).*`,
	`DOTNET_ROOT|DOTNET_STARTUP_HOOKS|(?:DOTNET|CORECLR)_PROFILER.*`,
	// Programs that start others.
	`GIT_SSH|GIT_SSH_COMMAND|GIT_EXTERNAL_DIFF|GIT_PROXY_COMMAND|GIT_ALLOW_PROTOCOL|GIT_EXEC_PATH|GIT_TEMPLATE_DIR|GIT_CONFIG.*|GIT_DIR|GIT_COMMON_DIR|GIT_WORK_TREE`,
	`.*PAGER|.*EDITOR|VISUAL|.*BROWSER|.*ASKPASS|LESS.*|GH_PATH|SSH_SK_PROVIDER|PSQLRC|TAR_OPTIONS|CVS_RSH|SVN_SSH|RSYNC_RSH|RSYNC_SHELL|RSYNC_CONNECT_PROG|RCLONE_SFTP_SSH`,
	`MAKEFLAGS|MAKEFILES|GNUMAKEFLAGS|CC|CXX|GOWORK|PKG_CONFIG|GOFLAGS|CGO_(?:C|LD)FLAGS_ALLOW|GOENV|GOROOT|GOTOOLCHAIN|GOCACHEPROG|GOAUTH|RUSTC.*|RUSTDOC.*|RUSTFMT|RUSTFLAGS`,
	`CARGO_(?:BUILD_RUST|ENCODED_RUST|ALIAS_).*|CARGO_TARGET_.*_(?:LINKER|RUNNER|RUSTFLAGS|RUSTDOCFLAGS)|CARGO_.*CREDENTIAL_(?:PROVIDERS?|ALIAS_.*)`,
	// OpenSSL loads modules, or writes down what opens a connection.
	`OPENSSL_CONF|OPENSSL_CONF_INCLUDE|OPENSSL_MODULES|OPENSSL_ENGINES|SSLKEYLOGFILE`,
}, "|") + `)$`)

// The settings of npm that name a program, a module or options for one.
var npmPrograms = []string{"node_options", "script_shell", "shell", "git", "editor", "browser", "viewer", "init_module", "node_gyp", "call", "userconfig", "globalconfig"}

// VariableFits is the rule for one NAME=value an agent adds.
func VariableFits(variable string) bool {
	name, value, ok := strings.Cut(variable, "=")
	return ok && namePattern.MatchString(name) && NameMayBeAdded(name) && argument(value)
}

// varsFit: a program's variables, each once, none in the place of a key. With
// the command they are no longer than a command may be.
func (r Request) varsFit() bool {
	if len(r.Vars) > MaxVars {
		return false
	}
	seen := map[string]bool{}
	if r.Method == Env {
		for _, f := range r.Fields {
			seen[f.Name] = true
		}
	}
	size := 0
	for _, a := range r.Argv {
		size += len(a) + 1
	}
	for _, v := range r.Vars {
		name, _, _ := strings.Cut(v, "=")
		size += len(v) + 1
		if !VariableFits(v) || seen[name] || size > MaxCommand {
			return false
		}
		seen[name] = true
	}
	return true
}
