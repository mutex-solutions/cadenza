package spec

// EnvVar is an environment variable the `cadenza` CLI reads. The
// configuration reference lists these after the server's settings.
type EnvVar struct {
	Name  string
	About string // Markdown, one or two sentences
	// Hidden keeps a switch for unfinished work out of the reference.
	Hidden bool
}

// CLIEnv is every CADENZA_* variable the CLI reads. A test in internal/cli
// fails when the CLI reads one that is not here.
var CLIEnv = []EnvVar{
	{Name: "CADENZA_SESSION", About: "The agent session id, for an agent the CLI can't detect. `--session` wins over it."},
	{Name: "CADENZA_AGENT", About: "The agent's name, shown in the apps. `--agent-name` wins over it."},
	{Name: "CADENZA_OPENCODE_SESSION", About: "The OpenCode session id. The plugin `cadenza setup` installs for OpenCode sets it; `CADENZA_SESSION` wins over it."},
	{Name: "CADENZA_SERVER", About: "Which paired server to use. `--server` wins over it; without either, the CLI uses the last server you logged in to."},
	{Name: "CADENZA_CONFIG_DIR", About: "Where the CLI keeps its pairings and keys. Defaults to `$XDG_CONFIG_HOME/cadenza`, else `~/.config/cadenza`."},
	{Name: "CADENZA_OUTPUT", About: "`json` makes every command print JSON, as `--json` does. Agents and scripts use it; people leave it unset for readable output."},
	{Name: "CADENZA_NO_GUIDE_REFRESH", About: "`1` keeps a command from refreshing the installed agent guides. `cadenza upgrade` sets it while it checks a new binary."},
	{Name: "CADENZA_AGENT_KEYS", About: "`off` keeps `cadenza key` away from this computer, also where the server has passwords and keys for agents on. `0`, `false` and `no` do the same, in any case; a word it doesn't know is refused."},
}
