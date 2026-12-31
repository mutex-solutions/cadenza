package kernel_test

import (
	"strings"
	"testing"
	"unicode"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Every sign that ends a quote in some script, or looks like it, by itself. The
// apps' test names the same ones.
const quoteEnds = `" « » ʺ ˝ ˮ ˵ ˶ ״ ᳓ “ ” „ ‟ ″ ‴ ‶ ‷ ‹ › ⁗ ❝ ❞ ❠ ❮ ❯ ⸂ ⸃ ⸄ ⸅ ⸉ ⸊ ⸌ ⸍ ⸜ ⸝ ⸠ ⸡ ⹂ 〃 「 」 『 』 〝 〞 〟 ﹁ ﹂ ﹃ ﹄ ＂ ｢ ｣ 🙶 🙷 🙸`

// Those that do only where two or more stand together.
const singleQuotes = "' ` ´ ʹ ʻ ʼ ʽ ˈ ˊ ˋ ˴ \u0374 ΄ ՚ ՛ ՝ ׳ ߴ ߵ ᾽ ᾿ \u1fef \u1ffd ῾ ‘ ’ ‚ ‛ ′ ‵ ❛ ❜ ❟ Ꞌ ꞌ ＇ ｀"

func TestTheTableOfQuoteSignsIsWhole(t *testing.T) {
	for table, want := range map[string]string{kernel.QuoteEnds: quoteEnds, kernel.SingleQuotes: singleQuotes} {
		if got := strings.Join(strings.Split(table, ""), " "); got != want {
			t.Errorf("the table is %s, the test names %s", got, want)
		}
	}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.In(r, unicode.Quotation_Mark, unicode.Pi, unicode.Pf) && !strings.ContainsRune(kernel.QuoteEnds+kernel.SingleQuotes, r) {
			t.Errorf("%U %c is a quotation mark, and in no table", r, r)
		}
	}
}

func TestNothingWithinQuotesLooksLikeTheirEnd(t *testing.T) {
	for _, sign := range strings.Fields(quoteEnds) {
		if got := kernel.WithinQuotes("Mac" + sign + " and " + sign + sign + " more"); got != "Mac' and ' more" {
			t.Errorf("%s: %q", sign, got)
		}
	}
	for _, sign := range strings.Fields(singleQuotes) {
		for _, two := range []string{sign + sign, sign + "'", "’" + sign + sign, sign + "\u0301" + sign, sign + "\u200d\ufe0f" + sign, sign + "”"} {
			if got := kernel.WithinQuotes("Mac" + two + " more"); got != "Mac' more" {
				t.Errorf("%q: %q", two, got)
			}
		}
		if one := "Mac" + sign + "s own"; kernel.WithinQuotes(one) != one {
			t.Errorf("%s is no apostrophe any more: %q", sign, kernel.WithinQuotes(one))
		}
	}
}
