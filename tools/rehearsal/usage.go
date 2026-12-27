package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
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
		{by: "v0.3.11", where: regexp.MustCompile(`^\S+ /(account/usage|accounts accounts\[\] usage) artifacts$`), kind: changed,
			when: countsDrafts, why: "each unpublished draft reserves one artifact"},
		{by: "v0.3.11", where: regexp.MustCompile(`^\S+ /admin/status storage detail$`), kind: changed,
			when: func(d difference) bool {
				return d.was == "disk" && d.is == "disk · Server secrets are not wrapped. Set CADENZA_SECRET_KEY."
			}, why: "the administrator sees a warning when the server has no secret key"},
	}, answerRules...)
}

// On its first start the notification worker starts at the end of the old log.
func (b before) upgradeRows() []rule {
	var last int64
	for _, event := range b.rows["events"].rows {
		seq, _ := event["seq"].(int64)
		last = max(last, seq)
	}
	return append([]rule{
		{by: "v0.3.11", where: regexp.MustCompile(`^settings$`), kind: gained,
			when: func(d difference) bool {
				return d.now["key"] == "notifications_after" && d.now["value"] == strconv.FormatInt(last, 10)
			}, why: "notifications remember the last event so they can resume after restart"},
	}, rowRules...)
}
