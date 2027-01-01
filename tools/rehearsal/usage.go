package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Check both views of usage against each person's drafts on the old server.
// A draft of a published canvas already has its place in the count.
func (b before) upgradeAnswers() []rule {
	owners := map[string]string{}
	reserved := map[string]int{}
	for key, body := range b.seen {
		person, ok := strings.CutSuffix(key, " /me")
		if !ok {
			continue
		}
		var me, drafts obj
		if json.Unmarshal(body, &me) != nil || json.Unmarshal(b.seen[person+" /drafts"], &drafts) != nil {
			continue
		}
		id := me.str("owner_id")
		if id == "" {
			continue
		}
		owners[person] = id
		for _, draft := range drafts.list("drafts") {
			if draft.str("id") != "" && draft.str("artifact_id") == "" {
				reserved[id]++
			}
		}
	}
	countsDrafts := func(d difference) bool {
		id := d.itemID
		if person, ok := strings.CutSuffix(d.where, " /account/usage artifacts"); ok {
			id = owners[person]
		}
		old, err := strconv.Atoi(d.was)
		return err == nil && old >= 0 && reserved[id] > 0 && d.is == strconv.Itoa(old+reserved[id])
	}
	return append([]rule{
		{by: "v0.4.2", where: regexp.MustCompile(`^\S+ /(account/usage|accounts accounts\[\] usage) bytes$`), kind: changed,
			when: func(d difference) bool { return b.leavesUnusedFilesOut(d, owners) },
			why:  "usage leaves out files that nothing needs"},
		{by: "v0.4.2", where: regexp.MustCompile(`^\S+ /(account/usage|accounts accounts\[\] usage) bytes$`), kind: changed,
			when: func(d difference) bool { return b.leavesDefinitionsOut(d, owners) },
			why:  "usage leaves out templates and blocks, which take no room of the files"},
		{by: "v0.3.22", where: regexp.MustCompile(`^\S+( probing \S+)? /artifacts/\{id\}/copies left copies$`), kind: changed,
			when: func(d difference) bool {
				who, _, _ := strings.Cut(d.asked, " ")
				return b.countsPages(d, owners[who])
			}, why: "the public pages of the last hour count as sent, as many as this account made"},
		{by: "v0.3.17", where: regexp.MustCompile(`^an agent of \S+ \{id\} /threads threads\[\]$`), kind: gained, when: b.ownOpenWork,
			why: "an agent's list has all its own open work; before, only what was among its computer's latest (changelog)"},
		{by: "v0.3.12", where: regexp.MustCompile(`^\S+ /(account/usage|accounts accounts\[\] usage) artifacts$`), kind: changed,
			when: countsDrafts, why: "each unpublished draft reserves one artifact"},
		{by: "v0.3.12", where: regexp.MustCompile(`^\S+ /admin/status storage detail$`), kind: changed,
			when: func(d difference) bool {
				return d.was == "disk" && d.is == "disk · Server secrets are not wrapped. Set CADENZA_SECRET_KEY."
			}, why: "the administrator sees a warning when the server has no secret key"},
	}, answerRules...)
}

// leavesDefinitionsOut says that the usage of an account went down by exactly
// its templates and blocks, by the old database.
func (b before) leavesDefinitionsOut(d difference, owners map[string]string) bool {
	id := usageOwner(d, owners)
	size := b.definitions(id)
	was, is := number(d.was), number(d.is)
	return id != "" && size > 0 && is >= 0 && was-is == size
}

// leavesUnusedFilesOut says that the usage of an account went down by exactly
// the files nothing names in the old database, and from a release that still
// counted them also by its templates and blocks.
func (b before) leavesUnusedFilesOut(d difference, owners map[string]string) bool {
	id := usageOwner(d, owners)
	named := map[string]bool{}
	for _, r := range b.rows["artifact_files"].rows {
		if sha, _ := r["sha256"].(string); r["owner_id"] == id {
			named[sha] = true
		}
	}
	// Of a draft its list of files counts, not what its text says.
	for name, column := range map[string]string{"drafts": "files", "deleted_artifacts": "snapshot", "copies": "content",
		"templates": "definition", "blocks": "definition"} {
		for _, r := range b.rows[name].rows {
			if text, _ := r[column].(string); r["owner_id"] == id {
				for _, sha := range fileHash.FindAllString(text, -1) {
					named[sha] = true
				}
			}
		}
	}
	size := 0
	for _, r := range b.rows["files"].rows {
		if sha, _ := r["sha256"].(string); r["owner_id"] == id && !named[sha] {
			n, _ := r["size"].(int64)
			size += int(n)
		}
	}
	was, is := number(d.was), number(d.is)
	return id != "" && size > 0 && is >= 0 && (was-is == size || was-is == size+b.definitions(id))
}

var fileHash = regexp.MustCompile(`[0-9a-f]{64}`)

func usageOwner(d difference, owners map[string]string) string {
	if person, ok := strings.CutSuffix(d.where, " /account/usage bytes"); ok {
		return owners[person]
	}
	return d.itemID
}

// definitions is the size of an account's templates and blocks in the old database.
func (b before) definitions(id string) int {
	size := 0
	for _, name := range []string{"templates", "blocks"} {
		for _, r := range b.rows[name].rows {
			if definition, _ := r["definition"].(string); r["owner_id"] == id {
				size += len(definition)
			}
		}
	}
	return size
}

// countsPages says that an account may send fewer copies by exactly the public
// pages it made in the last hour, by the old database. The hour ended at some
// moment while everybody looked again.
func (b before) countsPages(d difference, owner string) bool {
	made := func(until time.Time) int {
		n := 0
		for _, c := range b.rows["copies"].rows {
			at, _ := c["created_at"].(int64)
			if c["owner_id"] == owner && c["audience"] == "public" && at >= until.Add(-time.Hour).UnixMilli() {
				n++
			}
		}
		return n
	}
	was, is := number(d.was), number(d.is)
	if owner == "" || was < 0 || is < 0 || is >= was {
		return false
	}
	// The later the hour ends, the fewer pages are in it. What is left never goes below 0.
	return is >= max(0, was-made(b.lookedFrom)) && is <= max(0, was-made(b.lookedTo))
}

// ownOpenWork says that a session's list has a new artifact which that same
// session made, by the old database, and which is still open.
func (b before) ownOpenWork(d difference) bool {
	var item obj
	if json.Unmarshal([]byte(d.is), &item) != nil || item.str("status") == "archived" {
		return false
	}
	who, _, _ := strings.Cut(d.asked, " /")
	session := who[strings.LastIndex(who, " ")+1:]
	for _, t := range b.rows["threads"].rows {
		if t["id"] == item.str("id") {
			return session != "" && t["session_id"] == session
		}
	}
	return false
}

// On its first start the notification worker starts at the end of the old log.
func (b before) upgradeRows() []rule {
	var last int64
	for _, event := range b.rows["events"].rows {
		seq, _ := event["seq"].(int64)
		last = max(last, seq)
	}
	return append([]rule{
		{by: "v0.3.12", where: regexp.MustCompile(`^settings$`), kind: gained,
			when: func(d difference) bool {
				return d.now["key"] == "notifications_after" && d.now["value"] == strconv.FormatInt(last, 10)
			}, why: "notifications remember the last event so they can resume after restart"},
	}, rowRules...)
}
