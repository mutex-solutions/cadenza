package cli

import (
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// A picture is sent as WebP, so flow.png arrives as flow.webp. Markdown posted
// with it still says flow.png, and an image that names no sent file shows
// nothing.

// mdImage is a Markdown image up to the end of its address, which is written
// plain or between < and >.
var mdImage = regexp.MustCompile(`(!\[[^\]\n]*\]\(\s*)(<[^<>\n]+>|[^\s<>()]+)`)

// nameSentPictures points the images of a Markdown text that name a posted
// file at the name it was sent as.
func nameSentPictures(text string, files []prepared) string {
	sent := map[string]string{}
	for _, p := range files {
		if base := filepath.Base(p.path); !p.Inline && p.File.Name != "" {
			sent[base] = p.File.Name
		}
	}
	if len(sent) == 0 || !strings.Contains(text, "![") {
		return text
	}
	return mdImage.ReplaceAllStringFunc(text, func(image string) string {
		m := mdImage.FindStringSubmatch(image)
		address := strings.Trim(m[2], "<>")
		if name, err := url.PathUnescape(address); err == nil && !strings.Contains(address, ":") {
			if to, ok := sent[path.Base(name)]; ok {
				return m[1] + strings.ReplaceAll(m[2], address, url.PathEscape(to))
			}
		}
		return image
	})
}
