package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Only a numbered release tells us which side of the change a server is on.
func serverRelease(seen map[string][]byte) string {
	var answer obj
	if json.Unmarshal(seen["anyone /version"], &answer) != nil {
		return ""
	}
	v := strings.TrimPrefix(answer.str("server"), "v")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return ""
	}
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || strconv.Itoa(n) != part {
			return ""
		}
	}
	return v
}

func (b before) answerRulesFor(release string, seen map[string][]byte) []rule {
	const fixed = "v0.3.28"
	rules := b.upgradeAnswers()
	was, now := serverRelease(b.seen), serverRelease(seen)
	if was != "" && was == strings.TrimPrefix(release, "v") && now != "" && !older(now, fixed) {
		rules = append(rules, rule{by: fixed, kind: changed,
			where: regexp.MustCompile(`^an agent of \S+ \{id\} /artifacts/\{id\} can_edit$`),
			when:  b.archivedEdit, why: "the agent now sees that it cannot edit archived work"})
	}
	return from(release, rules)
}

// Old answers did not say archived. Check the old thread and the new answer.
func (b before) archivedEdit(d difference) bool {
	_, id, ok := strings.Cut(d.asked, " /artifacts/")
	archived, present := d.row["archived"]
	return ok && (!present || archived == true) && b.rows["threads"].rows[id]["status"] == "archived" && d.now["archived"] == true &&
		d.row["can_edit"] == true && d.now["can_edit"] == false
}
