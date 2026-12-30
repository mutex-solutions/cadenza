// Package launch runs one approved program and masks its output.
package launch

import "io"

// Each literal has its own KMP cursor. The longest unfinished match is
// all that must wait. Intervals mark even overlapping matches in linear time.
type literal struct {
	value   []byte
	back    []int
	matched int
}

type mask struct {
	keys         []literal
	pending      []byte
	intervals    []int
	depth, shown int
}

// newMask is for reads of at most size bytes. It takes all the room it will
// ever need: what grows leaves its old copy behind.
func newMask(values [][]byte, size int) *mask {
	longest := 0
	for _, v := range values {
		longest = max(longest, len(v))
	}
	m := &mask{pending: make([]byte, 0, longest+size), intervals: []int{0}}
	for _, v := range values {
		l := literal{value: v, back: make([]int, len(v))}
		for i := 1; i < len(v); i++ {
			l.advance(v[i])
			l.back[i] = l.matched
		}
		l.matched = 0
		m.keys = append(m.keys, l)
	}
	return m
}

func (l *literal) advance(c byte) {
	for l.matched > 0 && l.value[l.matched] != c {
		l.matched = l.back[l.matched-1]
	}
	if l.value[l.matched] == c {
		l.matched++
	}
}

func (m *mask) feed(data []byte) {
	for _, c := range data {
		m.pending = append(m.pending, c)
		m.intervals = append(m.intervals, 0)
		end := len(m.pending)
		for i := range m.keys {
			l := &m.keys[i]
			l.advance(c)
			if l.matched == len(l.value) {
				m.intervals[end-l.matched]++
				m.intervals[end]--
				l.matched = l.back[l.matched-1]
			}
		}
	}
}

func (m *mask) flush(w io.Writer, eof, idle bool) error {
	keep, release := 0, 2
	if !eof {
		for _, l := range m.keys {
			keep = max(keep, l.matched)
			if len(l.value) < 8 {
				release = 1
			}
		}
	}
	end := len(m.pending) - keep
	if idle && keep <= release {
		end = len(m.pending)
	}
	depth := m.depth
	for i := 0; i < end; i++ {
		depth += m.intervals[i]
		if depth > 0 {
			m.pending[i] = '.'
		}
	}
	if end > m.shown {
		if _, err := w.Write(m.pending[m.shown:end]); err != nil {
			return err
		}
	}
	// Keep already shown prefix positions for matching but never replay them.
	discard := len(m.pending) - keep
	m.shown = max(m.shown, end) - discard
	for _, d := range m.intervals[:discard] {
		m.depth += d
	}
	kept := copy(m.pending, m.pending[discard:])
	clear(m.pending[kept:])
	m.pending = m.pending[:kept]
	m.intervals = m.intervals[:copy(m.intervals, m.intervals[discard:])]
	return nil
}
