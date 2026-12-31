package mention

import "strings"

// Apart stands in a page's HTML between an @ and the word behind it when the
// two are no name, as in "\@mai". The apps light a name only in one piece, and
// can't see how the page was written. A reader sees no difference.
const Apart = "<!-- -->"

// Together is html without Apart, for a text that never names anybody or
// whose tags become spaces.
func Together(html string) string { return strings.ReplaceAll(html, Apart, "") }
