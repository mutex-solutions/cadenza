package library

import (
	"sort"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// Groups returns the row's group keys for each Group by choice (R87).
func (r PageRow) Groups() GroupKeys {
	switch r.Author {
	case permissiondomain.AuthorOwner:
		return GroupKeys{Machine: librarydomain.GroupYours, Author: librarydomain.GroupYours}
	case permissiondomain.AuthorShared:
		return GroupKeys{Machine: librarydomain.GroupShared, Author: librarydomain.GroupShared}
	}
	return GroupKeys{Machine: librarydomain.GroupMachinePrefix + r.MachineID, Author: librarydomain.GroupAgents}
}

// Item converts a row to its wire form.
func (r PageRow) Item() Item {
	return Item{ThreadSummary: r.Summary(), MachineID: r.MachineID, SessionID: r.SessionID, Repo: r.Repo,
		Author: r.Author, Starred: r.Starred, NeedsYou: r.NeedsYou, Groups: r.Groups()}
}

// FoldCounts adds up the store's counts per machine and author into the
// page header. Groups keep their fixed order (R86): Group by Machine is
// yours, then machines in the order they were paired, then shared with you;
// Group by Author is yours, agents, shared. A group with no artifacts is
// left out, one with artifacts but no matches stays (its heading can say so).
func FoldCounts(rows []CountRow) Counts {
	c := Counts{Machines: []GroupCount{}, Authors: []GroupCount{}}
	machines := map[string]*GroupCount{}
	paired := map[string]int64{}
	authors := map[string]*GroupCount{}
	for _, r := range rows {
		c.Total += r.Total
		c.Matching += r.Matching
		c.NeedsYou += r.NeedsYou
		c.Starred += r.Starred
		row := PageRow{ThreadRow: ThreadRow{Thread: Thread{MachineID: r.MachineID, Author: r.Author}}}
		g := row.Groups()
		m := group(machines, g.Machine)
		if r.Author != permissiondomain.AuthorOwner {
			m.Name = r.MachineName
			paired[g.Machine] = r.PairedAt
		}
		add(m, r)
		add(group(authors, g.Author), r)
	}
	var keys []string
	for k := range machines {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return machineBefore(keys[i], keys[j], paired) })
	for _, k := range keys {
		c.Machines = append(c.Machines, *machines[k])
	}
	for _, k := range []string{librarydomain.GroupYours, librarydomain.GroupAgents, librarydomain.GroupShared} {
		if a, ok := authors[k]; ok {
			c.Authors = append(c.Authors, *a)
		}
	}
	return c
}

func group(m map[string]*GroupCount, key string) *GroupCount {
	g, ok := m[key]
	if !ok {
		g = &GroupCount{Key: key}
		m[key] = g
	}
	return g
}

func add(g *GroupCount, r CountRow) {
	g.Total += r.Total
	g.Matching += r.Matching
	g.NeedsYou += r.MatchingNeedsYou
}

// machineBefore orders Group by Machine: yours first, shared last, machines
// between by when they were paired (then by key, for machines paired in
// the same millisecond or no longer known).
func machineBefore(a, b string, paired map[string]int64) bool {
	rank := func(k string) int {
		switch k {
		case librarydomain.GroupYours:
			return 0
		case librarydomain.GroupShared:
			return 2
		}
		return 1
	}
	if ra, rb := rank(a), rank(b); ra != rb {
		return ra < rb
	}
	if paired[a] != paired[b] {
		return paired[a] < paired[b]
	}
	return a < b
}
