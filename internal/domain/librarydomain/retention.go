package librarydomain

import (
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// RetentionChoices are the ways to keep archived artifacts, in days; 0
// keeps them for good (Settings, Data).
var RetentionChoices = []int{0, 30, 90}

// CheckRetention refuses a retention that is not one of RetentionChoices,
// wherever it comes from: a settings change or an imported export.
func CheckRetention(days int) error {
	if !slices.Contains(RetentionChoices, days) {
		return kernel.Invalid("keep archived artifacts for %d days is not a choice", days).
			WithFix("use 0 (keep them), 30 or 90")
	}
	return nil
}
