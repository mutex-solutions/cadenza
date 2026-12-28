package httpapi

import (
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// accountLimit counts a signed-in account's call to a costly endpoint
// against its minute.
func (a *API) accountLimit(e spec.Endpoint, p *accessdomain.Principal) error {
	limit, ok := accountPerMinute[e.Name]
	if !ok || p == nil {
		return nil
	}
	return a.limiter.check("account#"+string(p.Owner)+"#"+e.Name, limit)
}

// accountPerMinute limits endpoints that make work outside the account for
// each call: a test notification posts to an address the account chose, a
// report lands on the admins' list, finding people reads who is here,
// first-share reads every version, a new device writes rows, and starting a
// connection asks the address the account typed and keeps the answer for a
// while.
// app-code and passkey-add-start store a sign-in step for a while.
var accountPerMinute = map[string]int{
	"connection-start":       connectionsPerMinute,
	"device-register":        registersPerMinute,
	"first-share":            20,
	"notification-test":      5,
	"shared-report":          reportsPerMinute,
	"shared-artifact-report": reportsPerMinute,
	"people-find":            findsPerMinute,
	"app-code":               stepsPerMinute,
	"passkey-add-start":      stepsPerMinute,
}

// stepsPerMinute is far more than a person signing apps in needs.
const stepsPerMinute = 30

// registersPerMinute lets every device an account may have register again at
// once, as after an update.
const registersPerMinute = 30

// connectionsPerMinute is enough for somebody who mistypes an address a few times.
const connectionsPerMinute = 10

// findsPerMinute is enough for somebody typing a name.
const findsPerMinute = 60

// agentWritesPerMinute is far more than any agent at work needs.
const agentWritesPerMinute = 600
