package template

import (
	"encoding/json"
	"slices"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// CheckStoredBlock refuses a definition that came with an export and that no
// version ever saved: its name, code, markup or fields break the rules. How
// long its words are, how many places and choices it has and what its sample
// holds is left alone, since blocks from before those limits stay in use.
func CheckStoredBlock(name string, raw json.RawMessage) error {
	if len(raw) > MaxDataBytes || !utf8.Valid(raw) {
		return kernel.Invalid("a block is at most 256 KB")
	}
	b, err := StoredBlock(name, raw)
	if err != nil {
		return err
	}
	if !CustomName(b.Name) {
		return kernel.Invalid("choose a block name of 2 to 40 characters that is not built in")
	}
	if err := b.checkCode(); err != nil {
		return err
	}
	total := 0
	if err := checkFields(withinLimits(b.Fields), false, &total); err != nil {
		return err
	}
	if !plainChoices(b.Fields) {
		return kernel.Invalid("a block's choices are plain text")
	}
	markup, err := normalize(b.HTML)
	if err != nil {
		return err
	}
	places, err := parsePlaces(markup, false)
	if err != nil {
		return err
	}
	left := maxPlacesFilled
	return expand(&fillBuffer{}, places, b.Fields, nil, &left)
}

// withinLimits is fields with their words and choices cut to today's limits.
func withinLimits(fields []Field) []Field {
	out := make([]Field, len(fields))
	for i, f := range fields {
		f.Label, f.Hint = cut(f.Label, maxUseForChars), cut(f.Hint, maxUseForChars)
		choices := make([]string, min(len(f.Choices), 100))
		for j := range choices {
			choices[j] = cut(f.Choices[j], maxUseForChars)
		}
		f.Choices, f.Fields = choices, withinLimits(f.Fields)
		out[i] = f
	}
	return out
}

// plainChoices says whether every choice is one clean line, however long it is
// and however many there are. Other words read clean (CustomBlock.clean); a
// choice is a value that filled pages hold.
func plainChoices(fields []Field) bool {
	for _, f := range fields {
		if !plainChoices(f.Fields) || slices.ContainsFunc(f.Choices, func(c string) bool { return !kernel.OneCleanLine(c) }) {
			return false
		}
	}
	return true
}

func cut(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit])
}
