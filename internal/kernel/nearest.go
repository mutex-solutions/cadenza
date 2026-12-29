package kernel

// Nearest is the word in words that name was most likely meant to be, "" when
// none is close: at most two letters wrong, missing, added or swapped, and
// fewer than half of the word. Nobody mistypes a name longer than maxNear, and
// comparing two long ones takes the product of their lengths.
func Nearest(name string, words []string) string {
	const maxNear = 64
	best, at := "", 3
	if len(name) > maxNear {
		return best
	}
	for _, w := range words {
		if len(w) > maxNear {
			continue
		}
		if d := typos(name, w); d < at && 2*d < len(w) {
			best, at = w, d
		}
	}
	return best
}

// typos counts the single-letter mistakes between a and b; two neighbours
// that changed places are one.
func typos(a, b string) int {
	before, last := []int(nil), make([]int, len(b)+1)
	for j := range last {
		last[j] = j
	}
	for i := 1; i <= len(a); i++ {
		row := make([]int, len(b)+1)
		row[0] = i
		for j := 1; j <= len(b); j++ {
			wrong := 1
			if a[i-1] == b[j-1] {
				wrong = 0
			}
			row[j] = min(last[j]+1, row[j-1]+1, last[j-1]+wrong)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				row[j] = min(row[j], before[j-2]+1)
			}
		}
		before, last = last, row
	}
	return last[len(b)]
}
