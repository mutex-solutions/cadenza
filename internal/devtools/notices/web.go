package notices

import (
	_ "embed"
	"strings"
)

// These MIT packages omit a licence file from npm. The first two texts are
// LICENSE from excalidraw/excalidraw and radix-ui/primitives. The last two
// are the License sections of the distributed packages' README.md files.
//
//go:embed web/excalidraw.txt
var excalidraw string

//go:embed web/primitives.txt
var primitives string

//go:embed web/fastdom.txt
var fastdom string

//go:embed web/strictdom.txt
var strictdom string

// From the name tables of the editor's bundled fonts.
//
//go:embed web/fonts.txt
var editorFonts string

func webTexts(c Component) []Text {
	if c.Ecosystem != "npm" || c.License != "MIT" || len(c.Texts) > 0 {
		return c.Texts
	}
	switch {
	case c.Name == "@excalidraw/excalidraw" && c.Version == "0.18.1":
		return []Text{{"LICENSE", excalidraw}, {"fonts", editorFonts}}
	case strings.HasPrefix(c.Name, "@radix-ui/"):
		return []Text{{"primitives/LICENSE", primitives}}
	case c.Name == "fastdom" && c.Version == "1.0.12":
		return []Text{{"README.md", fastdom}}
	case c.Name == "strictdom" && c.Version == "1.0.1":
		return []Text{{"README.md", strictdom}}
	default:
		return nil
	}
}
