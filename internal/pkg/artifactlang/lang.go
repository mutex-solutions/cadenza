// Package artifactlang checks optional BCP 47 tags without choosing a language.
package artifactlang

import (
	"strings"

	"golang.org/x/text/language"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Check accepts a missing tag. Parse also accepts locale names with underscores, which HTML does not.
func Check(tag string) error {
	if tag == "" {
		return nil
	}
	if len(tag) <= 255 && !strings.Contains(tag, "_") {
		if _, err := language.Parse(tag); err == nil && !repeatsSubtag(tag) {
			return nil
		}
	}
	return kernel.Invalid("lang must be a BCP 47 language tag").WithFix("use a language such as vi or en-GB, or omit lang")
}

// Parse can silently combine repeated variants or extensions. We keep the original spelling.
func repeatsSubtag(tag string) bool {
	seen := make(map[string]bool)
	inExtension := false
	for part := range strings.SplitSeq(strings.ToLower(tag), "-") {
		if part == "x" {
			break // private use permits repetition
		}
		if len(part) == 1 {
			inExtension = true
		} else if inExtension || !isVariant(part) {
			continue
		}
		if seen[part] {
			return true
		}
		seen[part] = true
	}
	return false
}

func isVariant(part string) bool {
	return len(part) >= 5 || (len(part) == 4 && part[0] >= '0' && part[0] <= '9')
}
