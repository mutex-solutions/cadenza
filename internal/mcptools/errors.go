// Errors as an MCP agent reads them: the server and the CLI word a fix for the
// command line, so the commands and flags in it become tools and arguments.

package mcptools

import (
	"errors"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const uploadFix = "upload it first: cadenza does this for you; retry the command"

// Older servers may give only the fix, without the not_uploaded reason.
func postError(err error, remote bool) error {
	var e *kernel.Error
	if !errors.As(err, &e) || e.Reason != kernel.ReasonNotUploaded && !strings.HasPrefix(e.Fix, uploadFix) {
		return err
	}
	fix := `pass local paths as "files" instead of "file_refs" when you call post`
	if remote {
		fix = `call the upload tool, send the file bytes, then call post again with "file_refs"`
	}
	if rest, ok := strings.CutPrefix(e.Fix, uploadFix); ok {
		fix += rest
	}
	return e.WithFix("%s", fix)
}

// toolPhrases are fixes that read differently with tools, longest first.
var toolPhrases = strings.NewReplacer(
	"post without --artifact, which starts a new artifact", `call post with "new_thread": true to start a new artifact`,
	"add --about <post id>", `pass "post_id": "p_…"`,
	"ask --about <post id>", `pass "post_id": the post's id,`,
	"--to <host>", `"to": a name from hosts`,
	"--to-person <email|@handle>", `"to_person": an email or @handle`,
	uploadFix, "send its bytes to storage, then make this call again",
	"see the example in `cadenza post --help`", "see the pages example in the post tool description",
	"see cadenza post --help", "see the pages example in the post tool description",
	"see cadenza templates <name>", `call templates with "name"`,
	"cadenza withdraw <question id or post id>…", `call withdraw with "ids": ["q_…"] or "ids": ["p_…"]`,
	"`cadenza post --ask` printed", `post returned for your questions`,
	"post a new version of each with `cadenza post --artifact <id>`:", `call post once for each of these artifacts, with its id as "thread_id":`,
	"`cadenza withdraw <id>`", `withdraw with "ids": ["<id>"]`,
	"`cadenza post notes.md --title \"…\" --artifact <id>`", `call post with "template": "note", "data": {"body": "…"} and "thread_id": "<id>"`,
	"pass a new --retry-id or ask without one", "change the question text and call ask again",
	" (--lang on the command line)", "",
	" (the cadenza CLI does this)", "",
	"; the cadenza CLI does this when ffmpeg is installed", "",
	"cadenza shows one self-contained file", "the page must be one self-contained file",
	"run the command again; cadenza gets a new key automatically", "reconnect and make the call again",
	"run the command again", "make the call again",
	"retry the command", "repeat the call",
	"`cadenza reply <id> <text>`", "the reply tool",
	"`cadenza ask \"…\" --why \"…\" --if-yes \"…\" --if-no \"…\"`", `call ask with "text", "why", "if_yes" and "if_no"`,
	"or post the file itself: `cadenza post --title \"…\" report.md`", "or call post with your file and no template",
	"run the same command again", "make the same call again",
	"look with `cadenza trace` before you run it again", "look with trace before you call this again",
	"before you run it again", "before you call this again",
	"add --", "pass --",
)

var (
	// openCommand is `cadenza open <id>` with its flags, and which CLI it needs.
	openCommand = regexp.MustCompile("(?:run )?`cadenza open ([^` ]+)( --edit)?( --reason \"…\")?`(?: \\(CLI [^)]*\\))?")
	// nextVersion is a post that has to name the version it builds on: the
	// CLI remembers that, an agent over MCP says it.
	nextVersion = regexp.MustCompile(`bring the changes of version (\d+) into yours, then post again`)
	// postCommand is `cadenza post` for a new version of an artifact.
	postCommand = regexp.MustCompile("`cadenza post --artifact ([^` ]+)`")
	// toolCommand is a command that is a tool of the same name.
	toolCommand = regexp.MustCompile("(run )?`cadenza (" + strings.Join(localTools, "|") + ")`")
	// waitCommand is a wait for, or a withdrawal of, what an id names.
	waitCommand = regexp.MustCompile("(?:run )?`?cadenza (wait|withdraw) ([a-z]+_[a-z0-9]+)`?")
	// askCommand is a question about a post.
	askCommand = regexp.MustCompile("run `cadenza ask \"…\" --about ([^` ]+)`; next time run only `cadenza ask`")
	flagName   = regexp.MustCompile(`--[a-z][a-z-]*`)
)

// flagArguments are the arguments that go by another name than their flag.
var flagArguments = map[string]string{"--artifact": "thread_id", "--about": "post_id", "--ask": "questions", "--choice": "choices", "--new": "new_thread"}

// argumentFlags are the flags whose argument has the same name, with
// underscores.
var argumentFlags = map[string]bool{"--at": true, "--title": true, "--summary": true, "--template": true, "--data": true, "--review": true,
	"--notify-title": true, "--replaces": true, "--waiting": true, "--why": true, "--if-yes": true, "--if-no": true,
	"--to": true, "--to-person": true, "--host": true, "--sync": true, "--reason": true}

// toolFix is a fix with its commands and flags named as tools and arguments.
// `cadenza login`, setup and mcp stay: a person runs those.
func toolFix(fix string) string {
	fix = toolPhrases.Replace(fix)
	fix = openCommand.ReplaceAllStringFunc(fix, func(s string) string {
		m := openCommand.FindStringSubmatch(s)
		out := `call open with "artifact": "` + m[1] + `"`
		if m[2] != "" {
			out += `, "edit": true`
		}
		if m[3] != "" {
			out += `, "reason": "…"`
		}
		return out
	})
	fix = nextVersion.ReplaceAllString(fix, `bring the changes of version $1 into yours, then call post again with "base_version": $1`)
	fix = postCommand.ReplaceAllString(fix, `post and "thread_id": "$1"`)
	fix = waitCommand.ReplaceAllStringFunc(fix, func(s string) string {
		m := waitCommand.FindStringSubmatch(s)
		if m[1] == "wait" {
			return `call wait with "question_id": "` + m[2] + `"`
		}
		return `call withdraw with "ids": ["` + m[2] + `"]`
	})
	fix = askCommand.ReplaceAllString(fix, `call ask with "post_id": "$1"; next time call only ask`)
	fix = toolCommand.ReplaceAllStringFunc(fix, func(s string) string {
		m := toolCommand.FindStringSubmatch(s)
		if m[1] != "" {
			return "call " + m[2]
		}
		return m[2]
	})
	return flagName.ReplaceAllStringFunc(fix, func(flag string) string {
		if arg, ok := flagArguments[flag]; ok {
			return `"` + arg + `"`
		}
		if argumentFlags[flag] {
			return `"` + strings.ReplaceAll(flag[2:], "-", "_") + `"`
		}
		return flag
	})
}

// ToolWarnings are a post's warnings with commands named as tools.
func ToolWarnings(warnings []string) []string {
	out := make([]string, len(warnings))
	for i, w := range warnings {
		out[i] = toolFix(w)
	}
	return out
}

// errorText is err as a tool answers it.
func errorText(err error) string {
	text := err.Error()
	var e *kernel.Error
	if errors.As(err, &e) && kernel.DatabaseAway(e) {
		// Its cause names the database's address, which is for the server's log.
		shown := *e
		shown.Err = nil
		text = shown.Error()
	}
	if e != nil && e.Fix != "" {
		fix := toolFix(e.Fix)
		switch {
		case e.Kind == kernel.KindOutdated:
			fix = "ask your human to update the local CLI and reconnect"
		case strings.Contains(fix, "`cadenza login"), fix == "sign in again with cadenza login":
			fix = "ask your human to pair this machine with the server again"
		case strings.Contains(fix, "--session"):
			fix = "reconnect in the agent session that made the request"
		}
		text = strings.Replace(text, " (fix: "+e.Fix+")", " (fix: "+fix+")", 1)
	}
	return text
}
