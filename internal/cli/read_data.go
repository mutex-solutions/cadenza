package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// readData reads --data: inline JSON, @file, or - for stdin.
func (a *App) readData(v string) (json.RawMessage, error) {
	if v == "" {
		return nil, kernel.Invalid("--template needs --data").WithFix(`pass --data '{"slot": …}' or --data @file.json; see cadenza templates <name>`)
	}
	return a.readJSON("--data", v, "check quotes and commas; pass a file with --data @file.json")
}

// readJSON reads the JSON of flag: inline, @file, or - for stdin. fix is for
// text that is not JSON.
func (a *App) readJSON(flag, v, fix string) (json.RawMessage, error) {
	var b []byte
	var err error
	switch {
	case v == "-":
		b, err = io.ReadAll(io.LimitReader(a.Stdin, 1<<20))
	case strings.HasPrefix(v, "@"):
		b, err = a.readToSend(v[1:])
	default:
		b = []byte(v)
	}
	if err != nil {
		return nil, notRead(err, "reading "+flag, "check the path after "+flag+" @")
	}
	if b, err = utf8JSON(flag, b); err != nil {
		return nil, err
	}
	if !json.Valid(b) {
		return nil, kernel.Invalid("%s is not valid JSON", flag).WithFix("%s", fix)
	}
	return json.RawMessage(b), nil
}

// redactJSON hides secret-looking text inside template data, keeping it valid JSON.
func redactJSON(data json.RawMessage) json.RawMessage { return media.RedactJSON(data) }

// redactData hides secrets in template data and says so: the agent wrote that
// text and would not see the change otherwise.
func redactData(data json.RawMessage, warnings []string) (json.RawMessage, []string) {
	shown := redactJSON(data)
	if !bytes.Equal(shown, data) {
		warnings = append(warnings, "--data: hid secret-looking text; it shows as [redacted …], so check the post reads right")
	}
	return shown, warnings
}
