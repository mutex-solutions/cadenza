//go:build linux || darwin

package memory

import (
	"fmt"
	"runtime/debug"
	"strings"
	"testing"
	"unsafe"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// keeper holds a secret the way a part of the helper does: in fields of its
// own, which fmt reads without asking the secret how it prints.
type keeper struct {
	key  keyhelper.Secret
	keys []keyhelper.Secret
}

func TestSecretIsNotPrintedFromAPrivateField(t *testing.T) {
	s := room(t, 6)
	copy(s.Bytes(), "marker")
	var out strings.Builder
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%c", "%U", "%b", "%o"} {
		for _, held := range []any{keeper{key: s}, &keeper{keys: []keyhelper.Secret{s}}} {
			fmt.Fprintf(&out, verb+"\n", held)
		}
	}
	for _, shape := range []string{"marker", "109 97 114", "6d61726b6572", "6D61726B6572", "0x6d, 0x61", "m a r", "U+006D"} {
		if strings.Contains(out.String(), shape) {
			t.Errorf("the value is printed as %q", shape)
		}
	}
}

// A reader that still holds the bytes of a wiped secret must fault, not read
// or change the secret made after it.
func TestAWipedSecretLeavesItsPlaceToNoOther(t *testing.T) {
	first, err := New(8)
	if err != nil {
		t.Fatal(err)
	}
	was := unsafe.SliceData(first.Bytes())
	first.Wipe()
	next := room(t, 8)
	if unsafe.SliceData(next.Bytes()) == was {
		t.Error("the next secret lies where the wiped one lay: a late reader reads it, a late writer changes it")
	}
}

func TestALateReaderOfAWipedSecretFaults(t *testing.T) {
	s := room(t, 8)
	late := s.Bytes()
	s.Wipe()
	room(t, 8) // the next one, which the late reader must not get
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if recover() == nil {
			t.Error("a late reader reads on after the wipe")
		}
	}()
	t.Logf("read %d", late[0])
}
