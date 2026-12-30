package main

import (
	"cmp"
	"encoding/json"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The differences an upgrade may make, each with its reason. Everything else
// is a problem: add a rule only when the changelog or a decision says so, and
// name the release that made the change: an upgrade from that release or a
// later one must not make it again.

// from is the rules for an upgrade that starts at a release.
func from(release string, rules []rule) []rule {
	return slices.DeleteFunc(slices.Clone(rules), func(r rule) bool { return r.by != "" && !older(release, r.by) })
}

// older says that release a, such as v0.3.6, came before b.
func older(a, b string) bool { return slices.Compare(numbers(a), numbers(b)) < 0 }

func numbers(release string) []int {
	var out []int
	for part := range strings.SplitSeq(strings.TrimPrefix(release, "v"), ".") {
		n, _ := strconv.Atoi(part)
		out = append(out, n)
	}
	return out
}

// clocks are fields that change by themselves with every use.
var clocks = rule{where: regexp.MustCompile(` (last_used_at|last_active_at|last_seen_at|expires|as_of|last)$`), kind: changed, why: "a clock"}

var volatileRows = []rule{
	{where: regexp.MustCompile(`^settings\.`), kind: changed, when: func(d difference) bool { return d.row["key"] == "health_checked_at" }, why: "when the server last checked itself"},
	{where: signInRows, kind: lost, when: func(d difference) bool { return sweptBy(d.row, time.Now()) }, why: sweptSignIn},
	{where: signInRows, kind: gained, when: func(d difference) bool { return sweptBy(d.now, time.Now()) }, why: sweptSignIn},
}

var signInRows = regexp.MustCompile(`^email_code(s|_guards)$`)

const sweptSignIn = "every release sweeps away sign-in codes that ran out and counts of emails with nothing left to remember"

// How long the server remembers emails sent to an address and wrong codes (usecase/access).
const (
	sentMemory    = 10 * time.Minute
	failureMemory = 24 * time.Hour
)

// sweptBy says that the server's own sweep may have removed a sign-in row by
// then. A guard that holds a lockout never counts as swept here.
func sweptBy(r row, now time.Time) bool {
	at := func(column string) time.Time {
		ms, _ := r[column].(int64)
		return time.UnixMilli(ms)
	}
	if _, code := r["code_hash"]; code {
		return r["used_at"] != nil || !at("expires_at").After(now)
	}
	return r["lockouts"] == int64(0) && !at("sent_since").After(now.Add(-sentMemory)) &&
		!at("failed_since").After(now.Add(-failureMemory)) && !at("locked_until").After(now)
}

var rowRules = append([]rule{
	writtenSince,
	{where: regexp.MustCompile(`^copies\.content$`), kind: changed, when: removedOver7Days,
		why: "the text of copies removed more than 7 days ago is deleted for good (changelog)"},
	{by: "v0.3.5", where: regexp.MustCompile(`^copy_recipients\.opened_at$`), kind: changed, when: func(d difference) bool { return d.is == "0" },
		why: "an opening counts only while the person always accepts from the sender, as the sender saw it (migration 38)"},
	{by: "v0.3.8", where: regexp.MustCompile(`^threads\.(title|block)_words$`), kind: changed, when: newWords,
		why: "search finds emoji, and Chinese, Japanese and Thai words anywhere in a title (migration 66)"},
	{by: "v0.3.5", where: regexp.MustCompile(`^copies\.sent_by$`), kind: changed, when: isEmpty, why: noMaker},
	{by: "v0.3.10", where: regexp.MustCompile(`^settings$`), kind: gained, when: func(d difference) bool { return d.now["key"] == addressKey }, why: madeAddressKey},
	{by: "v0.3.26", where: regexp.MustCompile(`^settings$`), kind: gained, when: func(d difference) bool { return d.now["key"] == "discovery_server_id" }, why: "every server has an id now, not only one that announces itself at home"},
	{by: "v0.3.27", where: regexp.MustCompile(`^share_(links|invites)\.sender_name$`), kind: changed, when: func(d difference) bool { return d.was == "" },
		why: "links and invitations from before the sender's name was kept get it (migration 96)"},
	{where: regexp.MustCompile(`^settings\.value$`), kind: changed, when: func(d difference) bool { return d.row["key"] == "update_check_wait" && d.is == "{}" },
		why: "a build that is no release asks for no updates, which ends the schedule of the daily question"},
}, volatileRows...)

// killedRows are for two upgrades of the same data, each with a first start of its own.
var killedRows = append([]rule{
	{by: "v0.3.10", where: regexp.MustCompile(`^settings\.value$`), kind: changed, when: func(d difference) bool { return d.row["key"] == addressKey }, why: madeAddressKey},
}, volatileRows...)

// The setting with the key that hides addresses, and why it is new.
const (
	addressKey     = "address_key"
	madeAddressKey = "the first start makes a random key that hides the addresses links and invitations were sent to"
)

// searchedRows are for a server the rehearsal has searched on: that is use.
var searchedRows = append([]rule{
	{where: regexp.MustCompile(`^signin_devices\.last_used_at$`), kind: changed, why: "a clock"},
}, volatileRows...)

// spaceless are letters of languages written without spaces between words.
var spaceless = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}\p{Thai}\p{Lao}\p{Khmer}\p{Myanmar}]`)

var letterOrDigit = regexp.MustCompile(`[\p{L}\p{N}]`)

// newWords says that a title's words changed only as migration 66 makes them:
// text without spaces is cut anew, and elsewhere only signs were added.
func newWords(d difference) bool {
	if spaceless.MatchString(d.was) {
		return true
	}
	was, is := strings.Fields(d.was), strings.Fields(d.is)
	kept := !slices.ContainsFunc(was, func(w string) bool { return !slices.Contains(is, w) })
	return kept && !slices.ContainsFunc(is, func(w string) bool { return !slices.Contains(was, w) && letterOrDigit.MatchString(w) })
}

// noMaker explains the maker's name that is gone from received copies, and only from those.
const noMaker = "a shared copy no longer says who or which agent made it (changelog)"

func isEmpty(d difference) bool { return d.is == "" }

func ofACopy(d difference) bool { return isEmpty(d) && d.row["author"] == "shared" }

func removedOver7Days(d difference) bool {
	at, _ := d.row["removed_at"].(int64)
	return at > 0 && time.UnixMilli(at).Before(time.Now().Add(-7*24*time.Hour)) && strings.HasPrefix(d.is, "{}")
}

// byLastUse are lists that reading as these people and agents sorts again.
var byLastUse = rule{where: regexp.MustCompile(`^\S+ (/sessions sessions|/auth/devices devices)$`), kind: changed,
	when: func(d difference) bool { return d.was == oneOrder }, why: "sorted by when it was last used"}

var version = rule{where: regexp.MustCompile(` (/version server|/admin/status version)$`), kind: changed, why: "the version itself"}

var answerRules = []rule{
	{by: "v0.3.16", where: regexp.MustCompile(` /templates templates\[\] use_for$`), kind: changed, when: func(d difference) bool { return strings.HasPrefix(d.is, d.was) },
		why: "a built-in template says more about when to use it (changelog)"},
	{by: "v0.3.19", where: regexp.MustCompile(`^\S+ /reports reports$`), kind: changed, when: undecidedFirst,
		why: "the reports an admin still has to decide come first, legal notices before the others"},
	clocks, version, byLastUse,
	{where: regexp.MustCompile(`^anyone /version features$`), kind: changed, when: onlyMore, why: "the new server says what else it can do"},
	{by: "v0.3.5", where: regexp.MustCompile(`^\S+ /shared/\{id\} (content|origin) author$`), kind: lost, why: noMaker},
	{by: "v0.3.5", where: regexp.MustCompile(`^\S+ /shared/\{id\} content (post )?summary$`), kind: lost,
		why: "a copy is read as it is shown, without the Markdown it was made from (changelog)"},
	{by: "v0.3.5", where: regexp.MustCompile(`^\S+ /shared/\{id\} origin (source|artifact_id)$`), kind: changed, when: isEmpty,
		why: "a copy no longer tells the address of the sender's server or the original's id there (changelog)"},
	{by: "v0.3.5", where: regexp.MustCompile(`^\S+ /library\?\S* page \d+ items\[\] agent$`), kind: changed, when: ofACopy, why: noMaker},
	{by: "v0.3.6", where: regexp.MustCompile(`^an agent of \S+ \{id\} /artifacts/\{id\} posts\[\] attachments\[\] file type$`), kind: changed,
		when: func(d difference) bool {
			name, _ := d.row["name"].(string)
			return d.was == "application/octet-stream" && d.is != "" && d.is == textFiles[path.Ext(name)]
		},
		why: "agents read what a text file is (changelog)"},
	{by: "v0.3.6", where: regexp.MustCompile(`^\S+ /reports reports\[\] (name|email|details)$`), kind: changed, when: reporterHidden, why: noReporter},
	{by: "v0.3.6", where: regexp.MustCompile(`^\S+ /reports reports\[\] (signature|note)$`), kind: lost, when: reporterHidden, why: noReporter},
	{by: "v0.3.6", where: regexp.MustCompile(`^an agent of \S+ \{id\} /responses next_step$`), kind: changed, when: namesMore,
		why: "an empty inbox looks through the agent's latest 50 sessions, so it can also name older work (changelog)"},
	{by: "v0.3.6", where: regexp.MustCompile(`^an agent of \S+ \{id\} /artifacts artifacts\[\] version$`), kind: changed,
		when: func(d difference) bool { return d.was == "1" && d.is == "0" }, why: "a question alone is no version (changelog)"},
	{by: "v0.3.7", where: agentThreads, kind: changed, when: func(d difference) bool { return d.was == oneOrder && d.is == newestFirst },
		why: "what an agent may continue is listed newest first; before, what it was let edit came last, in any order"},
	{by: "v0.3.7", where: regexp.MustCompile(`^\S+ /templates templates$`), kind: changed, when: onlyWebPage, why: "the template web-page is new (changelog)"},
	{by: "v0.3.8", where: regexp.MustCompile(`^\S+ /library\?q=\S+ every page items\[\]$`), kind: gained, when: foundInside, why: looksInside},
	{by: "v0.3.8", where: regexp.MustCompile(`^\S+ /library\?q=\S+ every page counts (matching|(clients|authors)\[\] (matching|needs_you))$`), kind: changed,
		when: func(d difference) bool { return number(d.is) > number(d.was) }, why: looksInside},
}

// undecidedFirst says that only the order of the reports changed, and that they
// are by what is left to do now, and newest first in each part.
func undecidedFirst(d difference) bool {
	place := map[string]int{"received": 1, "countered": 2, "disabled": 3, "rejected": 4, "restored": 4, "upheld": 4}
	placeOf := func(r obj) int {
		if why := r.str("reason"); r.str("status") == "received" && (why == "copyright" || why == "illegal") {
			return 0
		}
		return place[r.str("status")]
	}
	reports := obj(d.now).list("reports")
	return d.was == oneOrder && len(reports) > 0 && slices.IsSortedFunc(reports, func(a, b obj) int {
		return cmp.Or(cmp.Compare(placeOf(a), placeOf(b)), cmp.Compare(b.num("created_at"), a.num("created_at")), cmp.Compare(b.str("id"), a.str("id")))
	})
}

// onlyWebPage says that a list of templates is as before but for web-page.
func onlyWebPage(d difference) bool {
	var was, is []obj
	if json.Unmarshal([]byte(d.was), &was) != nil || json.Unmarshal([]byte(d.is), &is) != nil {
		return false
	}
	is = slices.DeleteFunc(is, func(t obj) bool { return t.str("name") == "web-page" })
	return show(was) == show(is)
}

const looksInside = "search finds words inside artifacts, and Chinese, Japanese and Thai ones anywhere in a title (changelog)"

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}

var searched = regexp.MustCompile(`/library\?q=(\S+) `)

// foundInside says that a search has a new item for a reason: it names the
// place inside where the words are, or its title has them in the middle.
func foundInside(d difference) bool {
	var item obj
	if json.Unmarshal([]byte(d.is), &item) != nil {
		return false
	}
	if item.sub("found").str("in") != "" {
		return true
	}
	q := searched.FindStringSubmatch(d.where)
	if q == nil {
		return false
	}
	words, err := url.QueryUnescape(q[1])
	return err == nil && strings.Contains(item.str("title"), words)
}

var agentThreads = regexp.MustCompile(`^an agent of \S+ \{id\} /threads threads$`)

// textFiles are the types of the text files the rehearsal stores, by the ending of their name.
var textFiles = map[string]string{".md": "text/markdown", ".csv": "text/csv"}

const noReporter = "an admin somebody reported no longer sees who sent the report, what they wrote or the note of who decided it (changelog)"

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

// freshSignIn is how long after signing in the server offers a first passkey (usecase/access).
const freshSignIn = 10 * time.Minute

// offerIsOver explains the offer of a passkey that is gone in a run that took longer than the offer stands.
func offerIsOver(signedIn time.Time) rule {
	return rule{where: regexp.MustCompile(`^\S+ /me needs_passkey$`), kind: lost,
		when: func(difference) bool { return time.Since(signedIn) > freshSignIn }, why: "a passkey is offered for 10 minutes after signing in"}
}

// backRules are for the old release on the restored backup.
var backRules = []rule{clocks, byLastUse,
	{where: agentThreads, kind: changed, when: func(d difference) bool { return d.was == oneOrder },
		why: "releases before v0.3.7 list what an agent was let edit in another order each time"},
}
