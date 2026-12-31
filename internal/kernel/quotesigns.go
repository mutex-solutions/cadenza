package kernel

import "regexp"

// The signs that end a quote, or look like it, in any script. The apps read the
// same table: cadenza-gen writes it to client/packages/app-state/src/keys/quoteSigns.gen.ts.
const (
	// QuoteEnds are those that look like it by themselves.
	QuoteEnds = "\"\u00ab\u00bb\u02ba\u02dd\u02ee\u02f5\u02f6\u05f4\u1cd3\u201c\u201d\u201e\u201f\u2033\u2034\u2036\u2037\u2039\u203a\u2057\u275d\u275e\u2760\u276e\u276f" +
		"\u2e02\u2e03\u2e04\u2e05\u2e09\u2e0a\u2e0c\u2e0d\u2e1c\u2e1d\u2e20\u2e21\u2e42\u3003\u300c\u300d\u300e\u300f\u301d\u301e\u301f\ufe41\ufe42\ufe43\ufe44\uff02\uff62\uff63\U0001f676\U0001f677\U0001f678"
	// SingleQuotes do where two or more stand together. One is an apostrophe too.
	SingleQuotes = "'`\u00b4\u02b9\u02bb\u02bc\u02bd\u02c8\u02ca\u02cb\u02f4\u0374\u0384\u055a\u055b\u055d\u05f3\u07f4\u07f5\u1fbd\u1fbf\u1fef\u1ffd\u1ffe\u2018\u2019\u201a\u201b\u2032\u2035\u275b\u275c\u275f\ua78b\ua78c\uff07\uff40"
)

var (
	quoteEnd    = regexp.MustCompile("[" + QuoteEnds + "]")
	manySingles = regexp.MustCompile("[" + SingleQuotes + "](?:[\\p{M}\\p{Cf}]*[" + SingleQuotes + "])+")
)

// WithinQuotes is s as it may stand between quotes of Cadenza's own: no sign of
// it looks like their end.
func WithinQuotes(s string) string {
	return manySingles.ReplaceAllString(quoteEnd.ReplaceAllString(s, "'"), "'")
}
