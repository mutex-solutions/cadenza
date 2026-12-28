package notices

import (
	_ "embed"
	"strings"
)

// These MIT packages omit a licence file from npm. The texts are LICENSE from
// excalidraw/excalidraw and radix-ui/primitives.
//
//go:embed web/excalidraw.txt
var excalidraw string

//go:embed web/primitives.txt
var primitives string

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
	default:
		return nil
	}
}
