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
	{where: regexp.MustCompile(`^copy_recipients\.opened_at$`), kind: changed, when: func(d difference) bool { return d.is == "0" },
		why: "an opening counts only while the person always accepts from the sender, as the sender saw it (migration 38)"},
	{where: regexp.MustCompile(`^copies\.sent_by$`), kind: changed, when: isEmpty, why: noMaker},
}, volatileRows...)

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
	clocks, version, byLastUse,
	{where: regexp.MustCompile(`^\S+ /shared/\{id\} (content|origin) author$`), kind: lost, why: noMaker},
	{where: regexp.MustCompile(`^\S+ /shared/\{id\} content (post )?summary$`), kind: lost,
		why: "a copy is read as it is shown, without the Markdown it was made from (changelog)"},
	{where: regexp.MustCompile(`^\S+ /shared/\{id\} origin (source|artifact_id)$`), kind: changed, when: isEmpty,
		why: "a copy no longer tells the address of the sender's server or the original's id there (changelog)"},
	{where: regexp.MustCompile(`^\S+ /library\?\S* page \d+ items\[\] agent$`), kind: changed, when: ofACopy, why: noMaker},
	{where: regexp.MustCompile(`^anyone /version features$`), kind: changed, when: onlyMore, why: "the new server says what else it can do"},
	{where: regexp.MustCompile(`^an agent of \S+ \{id\} /responses next_step$`), kind: changed,
		when: func(d difference) bool {
			return strings.HasPrefix(d.is, `Nothing new for this session. Another session of yours`)
		},
		why: "an agent hears that another session of its own has not read what was sent (changelog)"},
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
