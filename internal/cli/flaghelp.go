package cli

// What each flag does and what a command's help adds, for the agent that
// asks for --help. The guide stays short, so the detail lives here.

// commandFlagHelp says what a command's flags do: command, then flag. A
// flag not listed here falls back to flagHelp.
var commandFlagHelp = map[string]map[string]string{
	"post": {
		"lang":         "language of the artifact for screen readers (BCP 47, e.g. vi or en-GB); omit to keep the current language",
		"title":        "what this is: the title of the artifact it starts, and of this version (required)",
		"summary":      "one or two sentences above the content, in Markdown (at most 4,000 characters)",
		"template":     "the template to fill; `cadenza templates` lists them",
		"data":         "what fills the template: JSON, @file.json, or - for stdin; `cadenza templates <name>` shows the slots",
		"artifact":     "add a version to this artifact (t_…) instead of starting a new one; a version replaces the one before",
		"notify-title": "a short title for the notification (default: the artifact's title)",
		"retry-id":     "the same post again returns the first one; a new id here posts it once more",
		"new":          "start a new artifact (what happens anyway without --artifact)",
		"review":       "ask your human to approve this version, then wait on the returned question; a new version without it closes the open review and asks nothing",
	},
	"ask": {
		"artifact":     "ask in this artifact (t_…): the question becomes a version of its own there; without it, a new artifact",
		"title":        "the title of the artifact the question starts (default: the question's first line)",
		"replaces":     "your older open question (q_…) that this one replaces; a wait on the old one then exits 4",
		"notify-title": "a short title for the notification (default: the artifact's title)",
		"retry-id":     "by default, the same ask keeps its id until you pick up the answer; older servers reuse only open questions, so check `cadenza inbox --no-ack` before retrying. Set an id to keep it after pickup (not cli-… or auto-…)",
		"waiting":      "say that you are blocked: you can't go on without this answer",
		"new":          "start a new artifact for the question (what happens anyway without --artifact or --about)",
		"review":       "ask for an OK: your human approves or asks for changes; takes no --choice",
	},
	"wait": {
		"timeout": "how long to wait: 30s, 10m, 2h or plain seconds; without it, until answered",
		"brief":   "for a post: while questions are open, print only how many and the answers you don't have yet; the end prints them all",
	},
	"inbox": {"no-ack": "only look: nothing is marked read, so the next inbox shows it again"},
	"done": {
		"artifact": "the artifact to mark (t_…); default: this session's latest open one, which the output names",
		"summary":  "one sentence on what you finished",
	},
	"trace": {"before": "the next cursor from trace, for older lines"},
	"open": {
		"reason":  "why you need it, shown to your human if they must be asked",
		"timeout": "how long --wait waits: 30s, 10m, 2h (default: until the request expires after 24 hours); alone it means --wait",
		"wait":    "if your human must be asked, wait for the answer instead of exiting 2",
		"html":    "also print the rendered HTML, not only Markdown",
		"before":  "the decisions_before of an earlier answer: gives your human's decisions before those",
		"edit":    "ask to add versions to it too; your human answers for this session and this artifact only",
	},
	"share": {
		"to":        "publish a public page on this host: a name from `cadenza hosts`",
		"to-person": "send a copy to this person: an email or @handle; always waits for your human's OK",
		"host":      "the source a copy to a person goes through, if there are several: a name from `cadenza hosts`",
		"reason":    "why, shown to your human when they are asked",
		"sync":      "keep the page or the copy up to date with new versions",
	},
	"login": {
		"console-key": "the server's console.key file: pairs without an approval step (Local mode, on the server's own computer)",
		"no-wait":     "with --console-key: don't wait for the server's first-run setup",
	},
	"setup": {
		"agent":      "only this agent: claude-code, codex, gemini, opencode or dsh (default: all)",
		"project":    "install into this project's folder instead of your home folder",
		"plan-check": "also install Claude Code's plan-check hook",
		"print":      "print the guide and install nothing",
		"check":      "only say whether the installed copies are current",
		"remove":     "take the guide, the plugin and the hook out again",
	},
	"templates":  {"start": "write the page the template starts from to this new file, to fill in (web-page has one)"},
	"plan-check": {"timeout": "how long to hold the agent for your answer (default 30m)"},
	"mcp":        {"remote": "print the URL and key for the server's /api/mcp instead of serving on stdin/stdout"},
	"upgrade": {
		"version": "the release to install (default: the latest)",
		"check":   "only say whether a newer release exists",
	},
}

// commandNotes are the lines a command's help adds: what an agent otherwise
// learns from a failed call.
var commandNotes = map[string][]string{
	"post": {
		"The same post again (same content) returns the first one and stores nothing.",
		"Secret-looking values are hidden in text, Markdown, HTML and --data, with a warning. Other files (logs, JSON, CSV, code) are uploaded as they are and only warned about: check them first.",
		"Text over 100,000 characters: post the parts as artifacts of their own, or one PDF or HTML page.",
	},
	"ask": {
		"A question without --choice is read as yes/no and needs --if-yes and --if-no.",
		"An open question (a name, a number): give the answers you expect as --choice; your human can add their own words.",
		"With --about, leave out --why, --if-yes and --if-no: the post is the context.",
	},
	"wait": {
		"Takes a question (q_…), a post with questions (p_…) or a publish or send request (pr_…). For a request to read (ar_…) run `cadenza open <artifact id> --wait`.",
		"For a post, exit 0 means nothing is open any more: each item's status says answered, dismissed, withdrawn or replaced (a newer version closed it).",
		"For a question, exit 4 with replaced_by q_…: a newer question took its place; wait for that one. With replaced_by p_…: a newer version without --review closed the review. Other questions stay open.",
		"With --json, a notice while it waits (the server is away, retrying) is a JSON line on stderr: {\"notice\": …}.",
	},
	"inbox": {
		"After /clear or in a new chat you are a new session. Only the session your human answered gets the answer; if it has not read it, next_step names the artifact and says how to go on.",
	},
	"done": {
		"Prints the artifact it marked: thread and title. If questions of yours on it still wait, open_questions counts them and next_step says how to get or take back the answers.",
	},
	"mcp": {
		"A client that names no session needs no setting: each start of `cadenza mcp` is a new session, shown under the client's name.",
		"To keep one session over restarts, set CADENZA_SESSION (any fixed text) and CADENZA_AGENT (the agent's name) in this server's `env` in the client's MCP settings, then restart it.",
	},
	"open": {
		"Exit 2 means your human was asked. `cadenza open <id> --wait` waits for the answer; `cadenza wait` does not take the request id.",
	},
	"hosts": {
		"An empty list: only your human can add a place, in Settings → Sharing.",
	},
	"share": {
		"Exit 2 with request_id: your human must OK it. Run `cadenza wait <request_id>`: exit 0 allowed, 3 denied or nobody has that handle.",
		"A send that ends with status pending (exit 0) went out; the person has not accepted it yet. Nothing more to wait for.",
		"Status invited (exit 0): it went to an email address, which may have an account there or not. Nothing more to wait for.",
		"--to takes a name from `cadenza hosts`: \"Cadenza Hosted\" exists only if your human added it.",
	},
	"templates": {
		"For a web page: `cadenza templates web-page --start page.html` writes the start page in your human's theme; fill its body and post it.",
		"With a name and --json: \"definition\" holds the whole template (name, use_for, guide, slots, example).",
	},
	"add-template": {
		"A new name can be used at once. A change to a template waits (waits: true) until your human chooses it in Templates; until then posts use the version before.",
		"The file is one JSON object: name, use_for, guide, slots (each with name and block) and example (filled data that shows every slot). All are required.",
		"Start from a working one: `cadenza templates plan --json` prints it under \"definition\".",
	},
	"status": {
		"An agent whose kind sets no session id passes --session <id> and --agent-name <name> on every command, the same each time.",
	},
}

// flagText is what flag name of command does.
func flagText(command, name string) string {
	if h := commandFlagHelp[command][name]; h != "" {
		return h
	}
	return flagHelp[name]
}
