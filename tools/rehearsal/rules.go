package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The differences an upgrade may make, each with its reason. Everything else
// is a problem: add a rule only when the changelog or a decision says so.

// clocks are fields that change by themselves with every use.
var clocks = rule{where: regexp.MustCompile(` (last_used_at|last_active_at|last_seen_at|expires|as_of|last)$`), kind: changed, why: "a clock"}

var volatileRows = []rule{
	{where: regexp.MustCompile(`^settings\.`), kind: changed, when: func(d difference) bool { return d.row["key"] == "health_checked_at" }, why: "when the server last checked itself"},
}

var rowRules = append([]rule{
	{where: regexp.MustCompile(`^copies\.content$`), kind: changed, when: removedOver7Days,
		why: "the text of copies removed more than 7 days ago is deleted for good (changelog)"},
}, volatileRows...)

func removedOver7Days(d difference) bool {
	at, _ := d.row["removed_at"].(int64)
	return at > 0 && time.UnixMilli(at).Before(time.Now().Add(-7*24*time.Hour)) && strings.HasPrefix(d.is, "{}")
}

// byLastUse are lists that reading as these people and agents sorts again.
var byLastUse = rule{where: regexp.MustCompile(`^\S+ (/sessions sessions|/auth/devices devices)$`), kind: changed,
	when: func(d difference) bool { return d.was == oneOrder }, why: "sorted by when it was last used"}

var version = rule{where: regexp.MustCompile(` (/version server|/admin/status version)$`), kind: changed, why: "the version itself"}

var answerRules = []rule{
	clocks, version, byLastUse,
	{where: regexp.MustCompile(`^anyone /version features$`), kind: changed, when: onlyMore, why: "the new server says what else it can do"},
	{where: regexp.MustCompile(`^an agent of \S+ \{id\} /artifacts/\{id\} posts\[\] attachments\[\] file type$`), kind: changed,
		when: func(d difference) bool {
			return d.was == "application/octet-stream" && strings.HasPrefix(d.is, "text/")
		},
		why: "agents read what a text file is (changelog)"},
	{where: regexp.MustCompile(`^\S+ /reports reports\[\] (name|email|details)$`), kind: changed, when: reporterHidden, why: noReporter},
	{where: regexp.MustCompile(`^\S+ /reports reports\[\] signature$`), kind: lost, when: reporterHidden, why: noReporter},
	{where: regexp.MustCompile(`^an agent of \S+ \{id\} /responses next_step$`), kind: changed, when: namesMore,
		why: "an empty inbox looks through the agent's latest 50 sessions, so it can also name older work (changelog)"},
}

const noReporter = "an admin somebody reported no longer sees who sent the report or what they wrote (changelog)"

// reporterHidden says that a report is about the reading admin's own page, and that the field is empty now.
func reporterHidden(d difference) bool { return d.now["own"] == true && d.is == "" }

// namesMore says that a note of what waits for other sessions names all the artifacts it did, and another.
func namesMore(d difference) bool {
	const note = "Nothing new for this session. Another session of yours has not read"
	was, is := idPattern.FindAllString(d.was, -1), idPattern.FindAllString(d.is, -1)
	return strings.HasPrefix(d.is, note) && (strings.HasPrefix(d.was, note) || len(was) == 0) && len(is) > len(was) &&
		!slices.ContainsFunc(was, func(id string) bool { return !slices.Contains(is, id) })
}

// onlyMore says that a list kept all it had.
func onlyMore(d difference) bool {
	var was, is []string
	if json.Unmarshal([]byte(d.was), &was) != nil || json.Unmarshal([]byte(d.is), &is) != nil {
		return false
	}
	return !slices.ContainsFunc(was, func(s string) bool { return !slices.Contains(is, s) })
}

// backRules are for the old release on the restored backup.
var backRules = []rule{clocks, byLastUse}
