package cli

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// madeSocket is one as a Mac describes it, connected over IPv4.
func madeSocket(own, their string) []byte {
	is := binary.LittleEndian
	b := make([]byte, 792)
	at, to := netip.MustParseAddrPort(own), netip.MustParseAddrPort(their)
	is.PutUint32(b[256:], 2)
	binary.BigEndian.PutUint16(b[264:], to.Port())
	binary.BigEndian.PutUint16(b[268:], at.Port())
	b[288] = 1
	copy(b[308:], to.Addr().AsSlice())
	copy(b[324:], at.Addr().AsSlice())
	is.PutUint32(b[344:], 4)
	return b
}

func TestConnectionOf(t *testing.T) {
	const program, port = "127.0.0.1:50001", "127.0.0.2:40000"
	change := func(at int, to byte) []byte {
		b := madeSocket(program, port)
		b[at] = to
		return b
	}
	for state := range byte(12) {
		at, to, ok := connectionOf(change(344, state))
		if want := state >= 2 && state <= 9; ok != want || ok && (at.String() != program || to.String() != port) {
			t.Errorf("state %d: %s, %s, %v", state, at, to, ok)
		}
	}
	for about, b := range map[string][]byte{"ended meanwhile": nil, "cut off": madeSocket(program, port)[:791],
		"a unix socket": change(256, 3), "over IPv6": change(288, 2)} {
		if at, to, ok := connectionOf(b); ok {
			t.Errorf("%s: %s, %s", about, at, to)
		}
	}
}

func FuzzConnectionOf(f *testing.F) {
	f.Add(madeSocket("127.0.0.1:50001", "127.0.0.1:40000"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if at, to, ok := connectionOf(b); ok && (!at.Addr().Is4() || !to.Addr().Is4()) {
			t.Errorf("%s, %s", at, to)
		}
	})
}

// madeSystem is this user's processes, each with its sockets.
type madeSystem struct {
	of    map[int32][][]byte
	list  func() // before the processes are listed
	calls int
	saw   []int32 // the processes looked into
}

func (s *madeSystem) processes() []int32 {
	s.calls++
	if s.list != nil {
		s.list()
	}
	var pids []int32
	for pid := range s.of {
		pids = append(pids, pid)
	}
	return pids
}

func (s *madeSystem) sockets(pid int32) []int32 {
	s.calls++
	s.saw = append(s.saw, pid)
	var numbers []int32
	for i := range s.of[pid] {
		numbers = append(numbers, int32(i))
	}
	return numbers
}

func (s *madeSystem) socket(pid, number int32) []byte {
	s.calls++
	return s.of[pid][number]
}

var (
	madeAt = netip.MustParseAddrPort("127.0.0.1:50001")
	madeTo = netip.MustParseAddrPort("127.0.0.1:40000")
)

func TestFinderKnowsOnlyWhatItSees(t *testing.T) {
	const program, port = "127.0.0.1:50001", "127.0.0.1:40000"
	others := [][]byte{nil, madeSocket(port, program), madeSocket("127.0.0.1:50002", port), madeSocket(program, "127.0.0.1:40001"),
		madeSocket("127.0.0.2:50001", port), madeSocket(program, "127.0.0.2:40000")}
	for about, c := range map[string]struct {
		of   map[int32][][]byte
		want bool
	}{
		"nothing at all":       {nil, false},
		"only others":          {map[int32][][]byte{7: others, 8: nil}, false},
		"one ended meanwhile":  {map[int32][][]byte{7: {madeSocket(program, port)}, 8: nil, 9: {nil}}, true},
		"beside other sockets": {map[int32][][]byte{7: append(slices.Clone(others), madeSocket(program, port)), 8: others}, true},
		"in two processes":     {map[int32][][]byte{7: {madeSocket(program, port)}, 8: {madeSocket(program, port)}}, true},
	} {
		synctest.Test(t, func(t *testing.T) {
			if got := (&socketFinder{system: &madeSystem{of: c.of}}).find(madeAt, madeTo); got != c.want {
				t.Errorf("%s: %v", about, got)
			}
		})
	}
}

// The first look sees a moment in which no process has the socket.
func TestFinderLooksASecondTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &madeSystem{of: map[int32][][]byte{}}
		looks := 0
		s.list = func() {
			if looks++; looks == 2 {
				s.of[7] = [][]byte{madeSocket(madeAt.String(), madeTo.String())}
			}
		}
		if !(&socketFinder{system: s}).find(madeAt, madeTo) || looks != 2 {
			t.Errorf("not found in %d looks", looks)
		}
	})
}

// A program's next connection costs no walk through everything that runs, and
// a new program is looked at before the old ones.
func TestFinderBeginsWhereItFound(t *testing.T) {
	s := &madeSystem{of: map[int32][][]byte{}}
	for pid := range int32(500) {
		for i := range 20 {
			s.of[pid+1] = append(s.of[pid+1], madeSocket(fmt.Sprintf("127.0.0.1:%d", 1000+i), "127.0.0.3:9"))
		}
	}
	s.of[77] = [][]byte{madeSocket(madeAt.String(), madeTo.String())}
	f := &socketFinder{system: s}
	find := func(about string, calls int, first int32) {
		t.Helper()
		s.calls, s.saw = 0, nil
		if left := f.look([]*socketAsk{{at: madeAt, to: madeTo, found: make(chan bool, 1)}}); len(left) != 0 || s.calls != calls || s.saw[0] != first {
			t.Errorf("%s: %d not found, %d calls, want %d; first %d", about, len(left), s.calls, calls, first)
		}
	}
	find("the first time", 1+423*21+2, 500)
	find("again", 3, 77)
	s.of[501], s.of[77] = s.of[77], nil
	find("a new one", 1+1+2, 77)
	// Nobody's costs one call for the list, one for each process, one for each socket.
	s.calls = 0
	if left := f.look([]*socketAsk{{at: madeTo, to: madeAt, found: make(chan bool, 1)}}); len(left) != 1 || s.calls != 1+501+499*20+1 {
		t.Errorf("%d not found, %d calls", len(left), s.calls)
	}
}

// Whoever asks while one look runs shares the next one. That one began after
// they asked, and the unknown among them hold up nobody.
func TestFinderLooksOnceForACrowd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &madeSystem{of: map[int32][][]byte{7: {madeSocket(madeAt.String(), madeTo.String())}}}
		may, looks := make(chan struct{}), 0
		s.list = func() {
			looks++
			<-may
		}
		f := &socketFinder{system: s}
		first := f.ask(madeAt, madeTo)
		synctest.Wait()
		var crowd []<-chan bool
		var all sync.WaitGroup
		for range 100 {
			crowd = append(crowd, f.ask(madeTo, madeAt))
		}
		all.Go(func() {
			if !f.find(madeAt, madeTo) {
				t.Error("not found beside a crowd")
			}
		})
		synctest.Wait()
		may <- struct{}{}
		if !<-first {
			t.Error("not found")
		}
		may <- struct{}{}
		for _, c := range crowd {
			if <-c {
				t.Error("somebody unknown was found")
			}
		}
		all.Wait()
		synctest.Wait()
		if looks != 2 || f.looking {
			t.Errorf("%d looks, still looking: %v", looks, f.looking)
		}
	})
}

// Nobody waits long for the answer that nothing is known.
func TestFinderGivesUpSoon(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		if (&socketFinder{system: &madeSystem{}}).find(madeAt, madeTo) || time.Since(began) != 20*time.Millisecond {
			t.Errorf("after %s", time.Since(began))
		}
	})
}
