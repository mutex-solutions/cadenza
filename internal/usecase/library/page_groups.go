package library

import (
	"sort"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
)

// Groups returns the row's group keys for each Group by choice. The owner's
// own artifacts group under the phone or browser they came from, by its
// name; without one they are just theirs.
func (r PageRow) Groups() GroupKeys {
	switch r.Author {
	case permissiondomain.AuthorOwner:
		if r.ClientName != "" {
			return GroupKeys{Client: librarydomain.GroupClientPrefix + r.ClientName, Author: librarydomain.GroupYours}
		}
		return GroupKeys{Client: librarydomain.GroupYours, Author: librarydomain.GroupYours}
	case permissiondomain.AuthorShared:
		return GroupKeys{Client: librarydomain.GroupShared, Author: librarydomain.GroupShared}
	}
	return GroupKeys{Client: librarydomain.GroupMachinePrefix + r.MachineID, Author: librarydomain.GroupAgents}
}

// Item converts a row to its wire form.
func (r PageRow) Item() Item {
	it := Item{ThreadSummary: r.Summary(), MachineID: r.MachineID, SessionID: r.SessionID, Repo: r.Repo,
		Author: r.Author, Starred: r.Starred, NeedsYou: r.NeedsYou, ReviewMentions: r.ReviewMentions, Role: r.Role, From: r.From, Groups: r.Groups()}
	if r.ClientName != "" {
		it.ClientID, it.ClientName = r.ClientID, r.ClientName
	}
	return it
}

// FoldCounts adds up the store's counts per machine, client and author into
// the page header. Groups keep their fixed order: Group by Client is yours,
// then the owner's phones and browsers by name, then machines in the order
// they were paired, then shared with you; Group by Author is yours, agents,
// shared. A group with no artifacts is left out, one with artifacts but no
// matches stays (its heading can say so).
func FoldCounts(rows []CountRow) Counts {
	c := Counts{Clients: []GroupCount{}, Authors: []GroupCount{}}
	clients := map[string]*GroupCount{}
	paired := map[string]int64{}
	authors := map[string]*GroupCount{}
	for _, r := range rows {
		c.Total += r.Total
		c.Matching += r.Matching
		c.NeedsYou += r.NeedsYou
		c.Starred += r.Starred
		row := PageRow{ThreadRow: ThreadRow{Thread: Thread{MachineID: r.MachineID, Author: r.Author, ClientName: r.ClientName}}}
		g := row.Groups()
		m := group(clients, g.Client)
		switch {
		case strings.HasPrefix(g.Client, librarydomain.GroupClientPrefix):
			m.Name = r.ClientName
		case strings.HasPrefix(g.Client, librarydomain.GroupMachinePrefix):
			m.Name = r.MachineName
			paired[g.Client] = r.PairedAt
		}
		add(m, r)
		add(group(authors, g.Author), r)
	}
	var keys []string
	for k := range clients {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return clientBefore(keys[i], keys[j], paired) })
	for _, k := range keys {
		c.Clients = append(c.Clients, *clients[k])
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

// clientBefore orders Group by Client: yours first, then the owner's phones
// and browsers by name, then machines by when they were paired (then by key,
// for machines paired in the same millisecond or no longer known), shared
// last.
func clientBefore(a, b string, paired map[string]int64) bool {
	rank := func(k string) int {
		switch {
		case k == librarydomain.GroupYours:
			return 0
		case strings.HasPrefix(k, librarydomain.GroupClientPrefix):
			return 1
		case k == librarydomain.GroupShared:
			return 3
		}
		return 2
	}
	if ra, rb := rank(a), rank(b); ra != rb {
		return ra < rb
	}
	if paired[a] != paired[b] {
		return paired[a] < paired[b]
	}
	return a < b
}
