package library

import "github.com/mutex-solutions/cadenza/internal/kernel"

// A send reaches the agent whole. The inbox reads a page of replies, and the
// page ends where the bus has released events; either end could fall inside
// a send, so the page is cut back to before that send, which then comes whole
// with the next read.

const (
	// inboxPage is how many replies one inbox read gives.
	inboxPage = 200
	// maxSend is the most replies one send stores.
	maxSend = MaxSendAnswers + MaxSendComments + 1
)

// sendKey is one send: two people's may have the same id.
type sendKey struct {
	author kernel.OwnerID
	id     string
}

func (rep *Reply) sendKey() sendKey { return sendKey{rep.Author, rep.SendID} }

// wholeSends is how many of all, the session's unread replies in order, one
// inbox read gives, when the first released of them may be given.
func wholeSends(all []Reply, released int) int {
	end := min(released, inboxPage, len(all))
	first := map[sendKey]int{}
	for i := 0; i < end; i++ {
		if id := all[i].sendKey(); id.id != "" {
			if _, ok := first[id]; !ok {
				first[id] = i
			}
		}
	}
	cut := end
	for {
		before := cut
		for i := cut; i < len(all); i++ {
			if j, ok := first[all[i].sendKey()]; ok && j < cut {
				cut = j
			}
		}
		if cut == before {
			break
		}
	}
	if cut > 0 || end == 0 {
		return cut
	}
	// The first send is larger than what is left of a page: give it alone,
	// once all of it is released.
	last := 0
	for i := range all {
		if all[i].sendKey() == all[0].sendKey() {
			last = i
		}
	}
	if last < released {
		return last + 1
	}
	return 0
}
