package kernel

import "strconv"

// ArtifactUsage gives the current count and the limit, including when the limit was lowered.
func ArtifactUsage(used, limit int64) string {
	return count(used) + " of " + count(limit) + " used"
}

func count(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
