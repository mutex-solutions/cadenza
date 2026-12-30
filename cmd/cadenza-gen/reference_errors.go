package main

import (
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// kindMeanings says what each error kind means to the person or agent who
// gets it. A test fails when kernel.Kinds has one without a meaning here.
var kindMeanings = map[kernel.Kind]string{
	kernel.KindInvalid:      "The request is wrong.",
	kernel.KindNotFound:     "It doesn't exist, or you can't see it. Hidden work looks the same as missing work.",
	kernel.KindConflict:     "It is in a state that doesn't allow this, such as a question already answered.",
	kernel.KindUnauthorized: "No credentials, or they expired or were removed. Sign in or pair again.",
	kernel.KindForbidden:    "You are signed in but may not do this.",
	kernel.KindRateLimited:  "Too many tries for now, from any limit or lockout. Wait `retry_after` seconds (the `Retry-After` header says the same), then try once more.",
	kernel.KindUnavailable:  "The server or something it depends on (database, storage, push) can't be reached. Try again later.",
	kernel.KindOutdated:     "Your CLI or app is older than the server accepts. `fix` is the command that updates it.",
	kernel.KindInternal:     "A bug in Cadenza. Report it with the `request_id`.",
}

// ErrorsReference renders docs/reference/errors.md: the error kinds with
// their HTTP status and CLI exit code, and every exit code.
func ErrorsReference() string {
	var b strings.Builder
	b.WriteString("What an error looks like, its kinds, and every exit code the `cadenza` CLI uses. " +
		"The fixes for the messages people meet most are in [Troubleshooting](" + siteURL + "troubleshooting/).\n\n")
	b.WriteString("## The error body\n\nEvery HTTP error answer is JSON:\n\n```json\n" +
		`{"error": {"kind": "not_found", "message": "artifact t_123 not found", "request_id": "9f2c41d07ab3e655"}}` +
		"\n```\n\n`request_id` matches the server's log line for the request.\n\n" +
		"With `--json` or `CADENZA_OUTPUT=json`, errors from recognized CLI commands go to stderr as JSON with `error` " +
		"(the message) and `kind`, plus `fix` when a fix is known. Unknown commands print a text error on stderr " +
		"and usage on stdout, even when JSON is requested.\n\n")
	rows := make([][]string, len(kernel.Kinds))
	for i, k := range kernel.Kinds {
		rows[i] = []string{code(string(k)), fmt.Sprint(httpapi.StatusOf(k)), fmt.Sprint(spec.ExitOf(k)), kindMeanings[k]}
	}
	b.WriteString("## Error kinds\n\n" + table([]string{"Kind", "HTTP status", "CLI exit code", "Meaning"}, rows))
	b.WriteString("\n## Exit codes every command uses\n\n" + table([]string{"Code", "Meaning"}, exitRows(spec.CommonExits)))
	b.WriteString("\n## Exit codes of single commands\n\n")
	var cmdRows [][]string
	for _, c := range spec.Commands {
		for _, e := range c.Exits {
			cmdRows = append(cmdRows, []string{code("cadenza " + c.Name), fmt.Sprint(e.Code), e.Meaning})
		}
	}
	b.WriteString(table([]string{"Command", "Code", "Meaning"}, cmdRows))
	return page("Errors and exit codes", "Cadenza's error kinds, their HTTP status and CLI exit code, and every exit code, generated from the code.", b.String())
}
