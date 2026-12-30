package mention

import "strings"

// MaxMarks is the most runs of *, _ and ~ in one block that are drawn as bold,
// italic and struck text; past it they stay as typed. Each one that closes
// nothing is compared with all before it: 50,000 took 8 s.
const MaxMarks = 10_000

// TooManyMarks reports whether a page draws text without bold, italic and
// struck text: more than MaxMarks runs may be in one paragraph, counted
// between two blank lines. Find names nobody in it, since a mark may then be
// a letter of the name.
func TooManyMarks(text string) bool {
	runs := 0
	for line := range strings.Lines(text) {
		if strings.TrimSpace(line) == "" {
			runs = 0
			continue
		}
		var last byte
		for i := range len(line) {
			if c := line[i]; c != last {
				if c == '*' || c == '_' || c == '~' {
					runs++
				}
				last = c
			}
		}
		if runs > MaxMarks {
			return true
		}
	}
	return false
}
