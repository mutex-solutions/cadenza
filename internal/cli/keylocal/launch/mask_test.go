package launch

import (
	"bytes"
	"strings"
	"testing"
)

func TestMaskAcrossReadsAndOverlaps(t *testing.T) {
	for _, test := range []struct{ input, want string }{{"xababcababcy", "x..........y"}, {"xxabababa!", "xx.......!"}, {"xxaaa", "xx..."}, {"ab", ".b"}, {"x", "x"}} {
		for split := 0; split <= len(test.input); split++ {
			m := newMask([][]byte{[]byte("ababc"), []byte("ababa"), []byte("a")}, 64)
			var out bytes.Buffer
			m.feed([]byte(test.input[:split]))
			m.flush(&out, false, false)
			m.feed([]byte(test.input[split:]))
			m.flush(&out, true, false)
			if out.String() != test.want {
				t.Errorf("%d: %q expected %q", split, out.String(), test.want)
			}
		}
	}
}

func TestPromptDoesNotReplayPrefixes(t *testing.T) {
	for _, k := range []string{"abcd", "abcdefghi", strings.Repeat("a", 4096)} {
		m := newMask([][]byte{[]byte(k)}, 64)
		var out bytes.Buffer
		for i := range len(k) {
			m.feed([]byte{k[i]})
			m.flush(&out, false, true)
		}
		m.flush(&out, true, false)
		n := 2
		if len(k) < 8 {
			n = 1
		}
		if out.String() != k[:n]+strings.Repeat(".", len(k)-n) {
			t.Error("released too much or replayed")
		}
	}
}

func TestMaskEveryBoundary(t *testing.T) {
	values := [][]byte{[]byte("aaaaab"), []byte("aaabaa"), []byte("abcd"), []byte("bcdefg"), []byte("λzλ"), []byte("x")}
	input := []byte("xcaaaaaabaaabcdefgλzλ!xx")
	want := bytes.Clone(input)
	for _, v := range values {
		for i := 0; i <= len(input)-len(v); i++ {
			if bytes.Equal(input[i:i+len(v)], v) {
				for j := range v {
					want[i+j] = '.'
				}
			}
		}
	}
	for n := 1; n <= len(input); n++ {
		var out bytes.Buffer
		m := newMask(values, 64)
		for i := 0; i < len(input); i += n {
			m.feed(input[i:min(i+n, len(input))])
			if m.flush(&out, false, false) != nil {
				t.Fatal("write")
			}
		}
		if m.flush(&out, true, false) != nil || !bytes.Equal(out.Bytes(), want) {
			t.Errorf("wrong masking for %d-byte reads", n)
		}
	}
}

// What grows leaves its old copy behind, with the start of a value in it.
func TestMaskNeverGrows(t *testing.T) {
	value := bytes.Repeat([]byte("a"), 4096)
	m := newMask([][]byte{value}, 64)
	room := cap(m.pending)
	for range 200 {
		m.feed(value[:64])
		if m.flush(&bytes.Buffer{}, false, false) != nil || cap(m.pending) != room {
			t.Fatalf("grew from %d to %d", room, cap(m.pending))
		}
		if len(bytes.Trim(m.pending[len(m.pending):room], "\x00")) != 0 {
			t.Fatal("what was shown stays behind")
		}
	}
}
