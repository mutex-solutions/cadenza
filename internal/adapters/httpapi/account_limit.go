package httpapi

import (
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// accountLimit counts a signed-in account's call to a costly endpoint
// against its minute, and every other change it makes against one minute for
// all of them.
func (a *API) accountLimit(e spec.Endpoint, r *http.Request, p *accessdomain.Principal) error {
	if p == nil {
		return nil
	}
	limit := accountPerMinute[e.Name]
	if limit == 0 {
		return a.smallWrite(e, p)
	}
	// The list of drafts is cheap; only a search in it reads their texts.
	if e.Name == "drafts" {
		q := r.URL.Query().Get("q")
		if len(q) <= kernel.MaxParamBytes && strings.TrimSpace(q) == "" {
			return nil
		}
	}
	return a.AllowAccount(p.Owner, e.Name)
}

// AllowAccount counts one call of an account to an endpoint, on this API or
// through the MCP tool that does the same, or refuses it when the account made
// too many this minute. Most endpoints have no limit.
func (a *API) AllowAccount(owner kernel.OwnerID, endpoint string) error {
	limit, ok := accountPerMinute[endpoint]
	if !ok {
		return nil
	}
	// The benchmark's throwaway server, with writes in bulk.
	if endpoint == "draft-save" && a.d.AgentWritesPerMinute < 0 {
		return nil
	}
	return a.limiter.check("account#"+string(owner)+"#"+endpoint, limit)
}

// smallWrite counts a change without a limit of its own. What it refuses was
// not begun, and the apps send it again after the wait.
func (a *API) smallWrite(e spec.Endpoint, p *accessdomain.Principal) error {
	if e.Method == http.MethodGet || uncounted[e.Name] || !p.Person() || a.d.AgentWritesPerMinute < 0 {
		return nil
	}
	key := "account-writes#" + string(p.Owner)
	if a.limiter.allow(key, smallWritesPerMinute) {
		return nil
	}
	return kernel.RateLimited(a.limiter.left(key)).WithReason(kernel.ReasonWait)
}

// smallWritesPerMinute is far more than anybody makes in the apps: 200
// artifacts archived one after the other and brought back again are 400, and a
// key held down on Star makes about 1,800.
const smallWritesPerMinute = 2400

// uncounted are the changes that smallWrite lets through.
var uncounted = map[string]bool{
	// Undo: each needs a counted change before it, and has a short time to work in.
	"access-request-undo":  true,
	"artifact-restore":     true,
	"publish-request-undo": true,
	"reply-take-back":      true,
	"shared-undo":          true,
	// An answer about a key, and everything that ends its use.
	"key-answer":         true,
	"key-done":           true,
	"key-helper-block":   true,
	"key-helper-nomatch": true,
	"key-helper-remove":  true,
	"key-refuse":         true,
	"key-stop":           true,
	// Signing out or taking access away works also while something else
	// that is signed in uses the account's minute up.
	"logout":                    true,
	"machine-remove":            true,
	"passkey-remove":            true,
	"session-revoke":            true,
	"signin-device-end":         true,
	"signin-devices-end-others": true,
	"trusted-device-deny":       true,
	"trusted-device-remove":     true,
	// Drafts save by themselves while somebody writes.
	"draft-discard": true,
	"draft-publish": true,
	// Templates, blocks and the pages made of them.
	"catalog-delete":  true,
	"catalog-discard": true,
	"catalog-restore": true,
	"catalog-use":     true,
	"page-new":        true,
	"page-save":       true,
	// Publishing and copies, with the servers they go to.
	"agent-publishing-seen":  true,
	"artifact-publish":       true,
	"artifact-unpublish":     true,
	"copy-link-accept":       true,
	"copy-link-create":       true,
	"copy-publish":           true,
	"copy-reader-remove":     true,
	"copy-remove":            true,
	"copy-renew":             true,
	"copy-send":              true,
	"copy-set":               true,
	"copy-sync":              true,
	"copy-update":            true,
	"host-key-remove":        true,
	"host-key-set":           true,
	"person-take-back":       true,
	"publish-request-decide": true,
	"publish-tell":           true,
	"share-host-remove":      true,
	"share-host-set":         true,
	// Reports are decided by an admin.
	"account-report-resolve": true,
	"report-decide":          true,
	// Files have limits of their own, by size and by how many are unfinished.
	"account-import":  true,
	"artifact-upload": true,
	"upload":          true,
}

// accountPerMinute limits endpoints that make work outside the account for
// each call: a test notification posts to an address the account chose, a
// report lands on the admins' list, finding people reads who is here,
// first-share reads every version, a new device writes rows, starting a
// connection asks the address the account typed and keeps the answer for a
// while, asking a source what it can do or how the account appears there waits
// for that server, saving a note or a draft or searching the drafts reads long
// texts and files, and opening a .cadenza file reads and unpacks it.
// app-code and passkey-add-start store a sign-in step for a while. Templates
// and blocks are up to 256 KB, and checking or previewing one fills its blocks.
var accountPerMinute = map[string]int{
	"incoming-copy":          120,
	"incoming-copy-update":   120,
	"share-host-add":         20,
	"share-host-here":        20,
	"host-key-add":           20,
	"add-template":           templateSavesPerMinute,
	"block-fill":             checksPerMinute,
	"catalog-check":          checksPerMinute,
	"catalog-item":           templateReadsPerMinute,
	"catalog-save":           templateSavesPerMinute,
	"page-preview":           checksPerMinute,
	"template":               templateReadsPerMinute,
	"connection-start":       connectionsPerMinute,
	"device-register":        registersPerMinute,
	"draft-save":             draftSavesPerMinute,
	"drafts":                 draftSearchesPerMinute,
	"first-share":            20,
	"note-save":              noteSavesPerMinute,
	"notification-test":      5,
	"shared-report":          reportsPerMinute,
	"shared-artifact-report": reportsPerMinute,
	"people-find":            findsPerMinute,
	"key-helper-pair":        30, // once for each sign-in of a computer
	"key-ask":                60, // each may ring the owner's phones
	"key-grants":             keyReadsPerMinute,
	"share-host-can":         sharing.HostAsksPerMinute,
	"share-host-handle":      sharing.HostAsksPerMinute,
	"app-code":               stepsPerMinute,
	"artifact-file-open":     opensPerMinute,
	"passkey-add-start":      stepsPerMinute,
}

// keyReadsPerMinute is as many as key-ask: a command with a key asks once how
// its request stands, and only where no helper of it answers on the computer.
const keyReadsPerMinute = 60

// checksPerMinute is more than typing makes: the apps wait 300 ms after a key
// before they ask for a preview.
const checksPerMinute = 240

// templateSavesPerMinute is enough to bring every template and block of one
// server to another in a few minutes.
const templateSavesPerMinute = 240

// templateReadsPerMinute lets all agents of an account read the template
// before each post.
const templateReadsPerMinute = 1200

// stepsPerMinute is far more than a person signing apps in needs.
const stepsPerMinute = 30

// opensPerMinute is far more than a person opens: each file takes a look and,
// from someone new, a yes.
const opensPerMinute = 60

// registersPerMinute lets every device an account may have register again at
// once, as after an update.
const registersPerMinute = 30

// noteSavesPerMinute counts refused saves too. The editor saves after 20
// seconds without typing, on leaving, and again when a save was refused: a few
// times a minute for each open note.
const noteSavesPerMinute = 240

// draftSavesPerMinute counts refused saves too. An editor saves once typing has
// paused for 0.8 seconds, so at most 75 times a minute, and again when another
// device saved first. This is eight editors at their fastest.
const draftSavesPerMinute = 600

// draftSearchesPerMinute is more than somebody types: the apps search once
// they pause.
const draftSearchesPerMinute = 240

// connectionsPerMinute is enough for somebody who mistypes an address a few times.
const connectionsPerMinute = 10

// findsPerMinute is enough for somebody typing a name.
const findsPerMinute = 60

// agentWritesPerMinute is far more than any agent at work needs.
const agentWritesPerMinute = 600
