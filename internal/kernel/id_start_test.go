package kernel

import "testing"

func TestRandomStart(t *testing.T) {
	seen := map[int64]bool{}
	for range 1000 {
		n := RandomStart()
		if n < 1 || n > 1<<52 || seen[n] {
			t.Fatalf("%d is out of range or came twice", n)
		}
		seen[n] = true
	}
}
