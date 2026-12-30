package memory

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
)

// maxSize is far more than a key needs; the system lets a program lock little.
const maxSize = 4096

var errSize = errors.New("a secret has 1 to 4096 bytes")

// secret is one value in pages of its own. It keeps their bare address and no
// slice: fmt, asked with a wrong verb or for a struct that holds a secret in a
// private field, prints the fields without asking Format.
type secret struct {
	mu     sync.Mutex
	at     unsafe.Pointer // whole pages; nil once wiped
	room   int            // their length
	size   int            // the value's length
	retire func(page []byte)
}

func hold(page []byte, size int, retire func(page []byte)) *secret {
	return &secret{at: unsafe.Pointer(unsafe.SliceData(page)), room: len(page), size: size, retire: retire}
}

// New gives room for a secret of n bytes, all zero. It refuses when the
// system doesn't lock the memory.
func New(n int) (keylocal.Secret, error) {
	if n < 1 || n > maxSize {
		return nil, errSize
	}
	page, err := take(n)
	if err != nil {
		return nil, err
	}
	return hold(page, n, retire), nil
}

// Bytes is the memory itself, not a copy; nil once wiped. Nobody may touch it
// after Wipe: the program would crash.
func (s *secret) Bytes() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at == nil {
		return nil
	}
	return unsafe.Slice((*byte)(s.at), s.size)
}

// Wipe overwrites the value and gives up the memory, but not its address: a
// late reader must not find the next secret there. Again does nothing.
func (s *secret) Wipe() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at == nil {
		return
	}
	page := unsafe.Slice((*byte)(s.at), s.room)
	clear(page)
	s.retire(page)
	s.at = nil
}

// Format says what it is in place of an address. What keeps the value out of
// anything printed is that no field leads fmt to it.
func (s *secret) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte("[secret]")) // fmt has no use for the error
}
