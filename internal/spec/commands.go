package spec

import "github.com/mutex-solutions/cadenza/internal/kernel"

// Command is one `cadenza` subcommand. The CLI takes its usage, help and
// flags from here, and the agent guide must mention every agent command, its
// flags and its exit codes, so a command changes in this file first.
type Command struct {
	Name  string
	Usage string // after "cadenza ", as help prints it
	// Help is one line for help. Empty means the summary of the endpoint
	// with the same name.
	Help string
	// Example is how the agent guide shows the command, after "cadenza ".
	// Empty means Usage.
	Example string
	// Agent marks commands agents run; the guide covers them in full.
	Agent bool
	Flags []Flag
	// Exits are the exit codes with a meaning of their own for this
	// command, besides the ones every command has (CommonExits).
	Exits []ExitCode
}

// Flag is one command-line flag.
type Flag struct {
	Name string
	// Value is true when the flag takes a value (--title T); false for a
	// switch (--new).
	Value bool
	// RenamedTo marks an old flag kept for one release: it still works but
	// is left out of help and the guide.
	RenamedTo string
}

// ExitCode is a process exit code and what it means to the caller.
type ExitCode struct {
	Code    int
	Meaning string
}

// Exit codes. Every command exits ExitOK, ExitError, ExitNotFound or
// ExitUnreachable; wait, open and share also use the others.
const (
	ExitOK          = 0
	ExitAnswered    = 0
	ExitError       = 1
	ExitStillOpen   = 2
	ExitWaiting     = 2 // open: the access request waits for the owner
	ExitDismissed   = 3
	ExitNotFound    = 3
	ExitNotAllowed  = 3 // open: not found, refused, muted or over the request limit
	ExitReplaced    = 4
	ExitUnreachable = 5
	// ExitPlanBlocked is what Claude Code's hooks read as "block, and tell
	// the agent what stderr says".
	ExitPlanBlocked = 2
)

// ExitOf is the exit code a command ends with on an error of kind k: the
// server or a dependency being unreachable is ExitUnreachable, so the agent
// decides for itself; something that doesn't exist is ExitNotFound; any other
// error is ExitError.
func ExitOf(k kernel.Kind) int {
	switch k {
	case kernel.KindUnavailable:
		return ExitUnreachable
	case kernel.KindNotFound:
		return ExitNotFound
	}
	return ExitError
}

// CommonExits are the exit codes every command can end with.
var CommonExits = []ExitCode{
	{ExitOK, "done"},
	{ExitError, "error (stderr says why)"},
	{ExitNotFound, "not found"},
	{ExitUnreachable, "Cadenza unreachable"},
}

// GlobalFlags work with every command that talks to the server.
var GlobalFlags = []Flag{
	{Name: "session", Value: true},
	{Name: "agent-name", Value: true},
	{Name: "server", Value: true},
	{Name: "json"},
	{Name: "help"},
}

func valued(names ...string) []Flag {
	out := make([]Flag, len(names))
	for i, n := range names {
		out[i] = Flag{Name: n, Value: true}
	}
	return out
}

func switches(names ...string) []Flag {
	out := make([]Flag, len(names))
	for i, n := range names {
		out[i] = Flag{Name: n}
	}
	return out
}

func flags(groups ...[]Flag) []Flag {
	var out []Flag
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

// Commands is every `cadenza` subcommand, agent commands first, in the order
// the guide lists them.
var Commands = []Command{
	{Name: "post", Agent: true,
		Usage:   "post [files…] --title T [--template NAME] [--data JSON|@file] [--artifact ID] [--lang BCP47]",
		Help:    "Post a filled template or files: a new artifact, or a new version with --artifact.",
		Example: `post --title "Checkout redesign" --template ui-change --data '{"summary": "…", "after": {"file": "./after.png"}}'`,
		Flags: flags(valued("title", "summary", "template", "data", "artifact", "notify-title", "retry-id", "ask"), switches("new", "review"),
			[]Flag{{Name: "lang", Value: true}, {Name: "thread", Value: true, RenamedTo: "artifact"}})},
	{Name: "ask", Agent: true,
		Usage:   `ask "question" (--about POST | --why W --if-yes Y --if-no N [--artifact ID]) [--choice A]… [--review]`,
		Help:    "Ask; wait for the returned id.",
		Example: `ask "Delete tests/legacy.test.js?" --review --why "It tests code removed in v3 and fails every run" --if-yes "I delete it and rerun the suite" --if-no "I mark it skipped"`,
		Flags: flags(valued("choice", "about", "artifact", "title", "replaces", "notify-title", "retry-id", "why", "if-yes", "if-no", "at", "recommend", "reason", "proposal"), switches("waiting", "new", "review"),
			[]Flag{{Name: "post", Value: true, RenamedTo: "about"}, {Name: "thread", Value: true, RenamedTo: "artifact"}, {Name: "text", Value: true, RenamedTo: "the question as the first argument"}})},
	{Name: "withdraw", Agent: true, Usage: "withdraw <question-id|post-id>…", Example: "withdraw p_123",
		Help: "Take back your open questions (q_…, or all of post p_…)."},
	{Name: "wait", Agent: true,
		Usage: "wait <question-id|post-id|request-id> [--timeout 10m] [--brief]", Example: "wait q_123 --timeout 30m",
		Help:  "Wait for a question's answer, a post's answers (p_…) or a publish or send request (pr_…).",
		Flags: flags(valued("timeout"), switches("brief")),
		Exits: []ExitCode{
			{ExitAnswered, "answered (the answer is printed)"},
			{ExitStillOpen, "stopped, no answer collected: check inbox, wait again"},
			{ExitDismissed, "dismissed, withdrawn, denied or not found"},
			{ExitReplaced, "replaced by a newer question or round"},
		}},
	{Name: "inbox", Agent: true, Usage: "inbox [--no-ack]", Example: "inbox", Help: "New replies and updates.",
		Flags: flags(switches("no-ack"), []Flag{{Name: "peek", RenamedTo: "no-ack"}})},
	{Name: "reply", Agent: true, Usage: `reply <reply-id> "text"`, Example: `reply r_123 "fixed in round 2"`, Help: "Answer one of your human's comments."},
	{Name: "files", Agent: true, Usage: "files <reply-id>", Example: "files r_123", Help: "Get a reply's files again."},
	{Name: "done", Agent: true, Usage: "done [artifact-id] [--summary S]", Example: `done --summary "Checkout redesign shipped"`,
		Flags: flags(valued("artifact", "summary"), []Flag{{Name: "thread", Value: true, RenamedTo: "artifact"}})},
	{Name: "people", Agent: true, Usage: "people ID", Help: "Handles and roles on this artifact."},
	{Name: "trace", Agent: true, Usage: "trace ID", Help: "Who did what. Pass next as --before.", Flags: valued("before")},
	{Name: "comment", Agent: true, Usage: `comment ID "text"`, Help: "Comment on notes and shared work you can edit. @names share nothing."},
	{Name: "draw", Agent: true, Usage: `draw ID VERSION changes.json`, Help: "Drawing: add, set or remove shapes; ids from open."},
	{Name: "note-save", Agent: true, Usage: `note-save ID VERSION "text"`, Help: "Note: replace the text, keep pictures. Use the version from open."},
	{Name: "archive", Agent: true, Usage: "archive <artifact-id>", Example: "archive t_123"},
	{Name: "artifacts", Agent: true, Usage: "artifacts", Help: "Open artifacts you can continue with --artifact."},
	{Name: "list", Agent: true, Usage: "list", Help: "What exists at your access level, marked read or ask. Never content."},
	{Name: "open", Agent: true, Usage: `open <id|title> [--html] [--edit] [--reason "…"] [--wait --timeout 30m]`,
		Example: `open t_123 --reason "need the checkout copy rules"`,
		Help:    "Latest version in Markdown; --html adds HTML. Files: .cadenza/artifacts/<id>/. Asks if needed.",
		Flags:   flags(valued("reason", "timeout", "before"), switches("wait", "html", "edit")),
		Exits: []ExitCode{
			{ExitOK, "readable"},
			{ExitWaiting, "waiting for your human's OK"},
			{ExitNotAllowed, "not found or not allowed (see stderr), or expired"},
		}},
	{Name: "hosts", Agent: true, Usage: "hosts", Help: "Where public pages go; if agents may publish there."},
	{Name: "share", Agent: true, Usage: `share <id> --to <host> [--sync] | --to-person <email|@handle> [--host <source>] [--reason "…"]`,
		Example: `share t_123 --to <host>`,
		Help: "Publish a public page, or send a copy: `cadenza share t_123 --to-person @bao --reason \"For review\"`. " +
			"Exit 2: your human must OK it; `cadenza wait <request_id>`.",
		Flags: flags(valued("to", "to-person", "host", "reason"), switches("sync")),
		Exits: []ExitCode{
			{ExitWaiting, "waiting for your human's OK"},
			{ExitNotAllowed, "not found or not allowed (see stderr)"},
		}},
	{Name: "templates", Agent: true, Usage: "templates [name] [--start FILE]", Example: "templates web-page --start page.html",
		Help:  "List templates or show one.",
		Flags: valued("start")},
	{Name: "add-template", Agent: true, Usage: "add-template <file.json|->", Example: "add-template ./my-template.json"},

	{Name: "login", Usage: "login <address> [--name NAME] [--no-browser] [--console-key FILE [--no-wait]]",
		Help: "Pair this CLI with Cadenza Hosted or your own server (once per computer for each). " +
			"The address is cadenza.mutex.solutions for Cadenza Hosted, or the one your server prints when it starts. " +
			"On the server's own computer, --console-key with the server's console.key pairs it without an approval step " +
			"(Local mode, localhost only); it waits for first-run setup unless --no-wait.",
		Example: "login cadenza.mutex.solutions",
		Flags:   flags(valued("name", "console-key"), switches("no-browser", "no-wait"))},
	{Name: "logout", Usage: "logout", Help: "Forget every server pairing of this computer and all session keys."},
	{Name: "setup", Usage: "setup [--agent NAME] [--project] [--plan-check] [--check|--remove|--print]",
		Help: "Install the guide that teaches agents to use Cadenza: a skill for --agent claude-code, codex, gemini, opencode or dsh (default all). " +
			"For OpenCode it adds a small plugin that names the session. " +
			"--plan-check also installs Claude Code's plan-check hook; --remove takes all of it out.",
		Flags: flags(valued("agent"), switches("project", "plan-check", "print", "check", "remove")),
		Exits: []ExitCode{{ExitError, "with --check: a copy is stale or missing; the output names the fix"}}},
	{Name: "plan-check", Usage: "plan-check [--timeout 30m]",
		Help: "Claude Code's hook before it leaves plan mode: posts the plan for your review and holds the agent until you approve " +
			"or ask for changes. Installed by `setup --plan-check`.",
		Flags: valued("timeout"),
		Exits: []ExitCode{
			{ExitOK, "approved, or no answer was needed"},
			{ExitPlanBlocked, "changes asked, or no answer yet (stderr tells the agent)"},
		}},
	{Name: "mcp", Usage: "mcp [--remote]", Help: "Serve the Cadenza tools over MCP on stdin/stdout, for agents that prefer MCP. " +
		"--remote prints instead what a client that can't run commands needs for the server's /api/mcp: its URL and this agent " +
		"session's key as a Bearer header. The key is a password: paste it only into that client's settings.",
		Flags: switches("remote")},
	{Name: "status", Usage: "status", Help: "Show the server, this computer and the current agent session."},
	{Name: "version", Usage: "version", Help: "Print the version."},
	{Name: "upgrade", Usage: "upgrade [--version V] [--check]",
		Help: "Replace this cadenza with the latest release, or --version V, after checking its signature and checksum. It never goes back to an older release; install.sh with CADENZA_VERSION does. --check only reports. " +
			"Installed with Homebrew: brew upgrade cadenza. Running install.sh again also updates it in place.",
		Flags: flags(valued("version"), switches("check"))},
}

// LookupCommand returns the command with this name.
func LookupCommand(name string) (Command, bool) {
	for _, c := range Commands {
		if c.Name == name {
			return c, true
		}
	}
	return Command{}, false
}

// Summary is the command's one-line help.
func (c Command) Summary() string {
	if c.Help != "" {
		return c.Help
	}
	if e, ok := Lookup(c.Name); ok {
		return e.Summary
	}
	return ""
}

// Shown is how the guide shows the command, after "cadenza ".
func (c Command) Shown() string {
	if c.Example != "" {
		return c.Example
	}
	return c.Usage
}

// CurrentFlags are the command's flags without the renamed ones.
func (c Command) CurrentFlags() []Flag {
	var out []Flag
	for _, f := range c.Flags {
		if f.RenamedTo == "" {
			out = append(out, f)
		}
	}
	return out
}
