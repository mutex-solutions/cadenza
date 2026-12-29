package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// accountLimit counts a signed-in account's call to a costly endpoint
// against its minute.
func (a *API) accountLimit(e spec.Endpoint, r *http.Request, p *accessdomain.Principal) error {
	if p == nil {
		return nil
	}
	// The list of drafts is cheap; only a search in it reads their texts.
	if e.Name == "drafts" && len(library.SearchWords(r.URL.Query().Get("q"))) == 0 {
		return nil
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
	return a.limiter.check("account#"+string(owner)+"#"+endpoint, limit)
}

// accountPerMinute limits endpoints that make work outside the account for
// each call: a test notification posts to an address the account chose, a
// report lands on the admins' list, finding people reads who is here,
// first-share reads every version, a new device writes rows, starting a
// connection asks the address the account typed and keeps the answer for a
// while, saving a note or searching the drafts reads long texts and files, and
// opening a .cadenza file reads and unpacks it.
// app-code and passkey-add-start store a sign-in step for a while. Templates
// and blocks are up to 256 KB, and checking or previewing one fills its blocks.
var accountPerMinute = map[string]int{
	"add-template":           templateSavesPerMinute,
	"block-fill":             checksPerMinute,
	"catalog-check":          checksPerMinute,
	"catalog-item":           templateReadsPerMinute,
	"catalog-save":           templateSavesPerMinute,
	"page-preview":           checksPerMinute,
	"template":               templateReadsPerMinute,
	"connection-start":       connectionsPerMinute,
	"device-register":        registersPerMinute,
	"drafts":                 draftSearchesPerMinute,
	"first-share":            20,
	"note-save":              noteSavesPerMinute,
	"notification-test":      5,
	"shared-report":          reportsPerMinute,
	"shared-artifact-report": reportsPerMinute,
	"people-find":            findsPerMinute,
	"app-code":               stepsPerMinute,
	"artifact-file-open":     opensPerMinute,
	"passkey-add-start":      stepsPerMinute,
}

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

// draftSearchesPerMinute is more than somebody types: the apps search once
// they pause.
const draftSearchesPerMinute = 240

// connectionsPerMinute is enough for somebody who mistypes an address a few times.
const connectionsPerMinute = 10

// findsPerMinute is enough for somebody typing a name.
const findsPerMinute = 60

// agentWritesPerMinute is far more than any agent at work needs.
const agentWritesPerMinute = 600
