package library

import "github.com/mutex-solutions/cadenza/internal/media"

// Renderer turns short Markdown into sanitised HTML. Raw HTML in the input is
// dropped and only safe link schemes are kept. Implementation: adapter/markdown.
type Renderer interface {
	Render(markdown string) string
}

// FileScheme marks an image in a post's HTML that is one of the post's own
// files: cadenza-file:<sha256>. The apps resolve it to a signed link, as they
// do for attachments; a link to a bare file name would not load anywhere.
const FileScheme = "cadenza-file:"

// fileRenderer is a Renderer that can point images at a post's attached
// files (markdown.Renderer.RenderFiles).
type fileRenderer interface {
	RenderFiles(markdown string, files map[string]string) string
}

// RenderWithFiles renders a post's Markdown; an image naming one of its files
// points at that file (FileScheme). Everything that makes a post's HTML goes
// through here, so a published canvas, its copies and its import agree.
func RenderWithFiles(r Renderer, body string, files []media.FileRef) string {
	fr, ok := r.(fileRenderer)
	if !ok || len(files) == 0 {
		return r.Render(body)
	}
	return fr.RenderFiles(body, fileTargets(files))
}

// fileTargets maps what an image may be written as to the file's hash: its
// name, or its hash as cadenza-file:<sha256> or file:<sha256>. Of two files
// with one name the first has it, as in the editor's Preview
// (client/packages/app-state/src/artifact/markdown-preview.ts).
func fileTargets(files []media.FileRef) map[string]string {
	out := make(map[string]string, 3*len(files))
	for _, f := range files {
		out[FileScheme+f.SHA256] = f.SHA256
		out["file:"+f.SHA256] = f.SHA256
	}
	for _, f := range files {
		if _, taken := out[f.Name]; !taken {
			out[f.Name] = f.SHA256
		}
	}
	return out
}
