package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What the agent hears when a call got no answer. The server may have done the
// work all the same, and only the CLI knows whether the call could reach it.

// once says what a call that changes something does when it is made twice.
var once = map[string]string{
	"post":  "it is posted once",
	"reply": "it is stored once", "done": "it is stored once", "archive": "it is stored once", "withdraw": "it is stored once",
	"share": "it is stored once", "artifact-request": "it is asked once", "add-template": "it is stored once", "shared-note-save": "it is stored once",
}

// lostFix is the fix for a call that may have reached the server and got no
// answer; "" for one that only reads or that the CLI makes on its own.
func lostFix(name string, params map[string]string) string {
	const stored = "it may have been stored: "
	if what := once[name]; what != "" {
		return stored + "run the same command again, " + what
	}
	switch name {
	case "ask":
		return stored + "older servers reuse only open questions; check `cadenza inbox --no-ack` before retrying. On newer servers the same ask keeps its id until you pick up the answer"
	case "shared-comment":
		return stored + "look with `cadenza trace` before you run it again"
	case "draw":
		if !hintID(params["id"]) {
			return stored + "run `cadenza open <id>` to see whether it is there before you run it again"
		}
		return stored + "run `cadenza open " + params["id"] + "` to see whether it is there before you run it again"
	}
	return ""
}

// lost words err for a call that may have reached the server.
func lost(err *kernel.Error, name string, params map[string]string) *kernel.Error {
	if fix := lostFix(name, params); fix != "" {
		return err.WithFix("%s", fix)
	}
	return err
}

// maybeStored adds to err, that something else answered in the server's place,
// what lost says: a proxy may have passed the call on before.
func maybeStored(err error, name string, params map[string]string) error {
	fix := lostFix(name, params)
	ke, ok := errors.AsType[*kernel.Error](err)
	if fix == "" || !ok {
		return err
	}
	ke = ke.WithFix("%s; if it stays so, %s", fix, ke.Fix)
	if page, ok := errors.AsType[*foreignAnswer](err); ok {
		return &foreignAnswer{page.server, ke}
	}
	return ke
}

// noAnswer is the error of a call that got none; sent says whether it may have
// left this computer.
func noAnswer(err error, server string, sent bool, name string, params map[string]string) *kernel.Error {
	away := &kernel.Error{Kind: kernel.KindUnavailable, Msg: fmt.Sprintf("Cadenza is unreachable at %s", server),
		Fix: "check the network or the server; you decide whether to carry on without it", Err: err}
	if !sent {
		return away.WithFix("nothing was sent; %s", away.Fix)
	}
	if lostFix(name, params) != "" {
		away.Msg = fmt.Sprintf("the answer from %s was lost", server)
	}
	return lost(away, name, params)
}

// watchSent returns req and whether it got a connection: before that nothing
// of it can have left this computer.
func watchSent(req *http.Request) (*http.Request, *atomic.Bool) {
	sent := &atomic.Bool{}
	return req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) { sent.Store(true) },
	})), sent
}
