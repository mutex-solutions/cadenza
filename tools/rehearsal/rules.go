package main

import (
	"encoding/json"
	"path"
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
			name, _ := d.row["name"].(string)
			return d.was == "application/octet-stream" && d.is != "" && d.is == textFiles[path.Ext(name)]
		},
		why: "agents read what a text file is (changelog)"},
	{where: regexp.MustCompile(`^\S+ /reports reports\[\] (name|email|details)$`), kind: changed, when: reporterHidden, why: noReporter},
	{where: regexp.MustCompile(`^\S+ /reports reports\[\] signature$`), kind: lost, when: reporterHidden, why: noReporter},
	{where: regexp.MustCompile(`^an agent of \S+ \{id\} /responses next_step$`), kind: changed, when: namesMore,
		why: "an empty inbox looks through the agent's latest 50 sessions, so it can also name older work (changelog)"},
}

// textFiles are the types of the text files the rehearsal stores, by the ending of their name.
var textFiles = map[string]string{".md": "text/markdown", ".csv": "text/csv"}

const noReporter = "an admin somebody reported no longer sees who sent the report or what they wrote (changelog)"

// reporterHidden says that a report is about the reading admin's own page, and that the field is empty now.
func reporterHidden(d difference) bool { return d.now["own"] == true && d.is == "" }

// What an empty inbox says: that there is nothing, or the note of what waits for other sessions, around its artifacts.
const (
	nothingNew = "Nothing new from the owner. Carry on."
	noteBegins = "Nothing new for this session. Another session of yours has not read what your human sent in "
	noteEnds   = "; that goes only to that session. If it may still be working, or this is not the work you continue, carry on. " +
		"If it ended (a new chat, /clear) and you continue its work, read the artifact (`cadenza open <id>`), then ask your human again in a new " +
		"artifact: `cadenza ask \"…\" --why \"…\" --if-yes \"…\" --if-no \"…\"`, and say in it that the earlier session ended before it read what they sent."
)

// noted is an artifact in the note: its id and its quoted title.
var noted = regexp.MustCompile(`^(?:, )?((t_[A-Za-z0-9_-]{8,}) "(?:[^"\\]|\\.)*")`)

// namesMore says that an empty inbox still names all the artifacts it did, and another.
func namesMore(d difference) bool {
	was, ok := inboxNames(d.was)
	is, stillOK := inboxNames(d.is)
	if !ok || !stillOK || len(is) <= len(was) {
		return false
	}
	for id, artifact := range was {
		if is[id] != artifact {
			return false
		}
	}
	return true
}

// inboxNames are the artifacts an empty inbox names, by id. It is false for
// every other text, and for a note that names one twice.
func inboxNames(s string) (map[string]string, bool) {
	names := map[string]string{}
	if s == nothingNew {
		return names, true
	}
	list, isNote := strings.CutPrefix(s, noteBegins)
	list, whole := strings.CutSuffix(list, noteEnds)
	for list != "" {
		m := noted.FindStringSubmatch(list)
		if m == nil || names[m[2]] != "" {
			return nil, false
		}
		names[m[2]] = m[1]
		list = list[len(m[0]):]
	}
	return names, isNote && whole && len(names) > 0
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
