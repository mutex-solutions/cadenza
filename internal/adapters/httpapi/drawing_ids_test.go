package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func ownDrawing(own map[string]string) spec.DrawingInput {
	svg := media.FileRef{Name: "map.svg", Type: media.TypeOctetStream, SHA256: own["svg"], Size: 64}
	scene := media.FileRef{Name: "map.excalidraw", Type: media.TypeOctetStream, SHA256: own["scene"], Size: 128}
	return spec.DrawingInput{DrawingViews: spec.DrawingViews{Box: []float64{0, 0, 20, 20}, PNG: *ownFile(own), SVG: svg, SVGDark: svg}, File: scene, Inside: []media.FileRef{*ownFile(own)}}
}

func (h *harness) drawingIDs(t *testing.T, token string, actor library.Actor, word string, own map[string]string) {
	t.Helper()
	svg := fmt.Sprintf("%-64s", "<svg><text>"+word+"</text></svg>")
	scene := fmt.Sprintf("%-128s", `{"type":"excalidraw","elements":[],"source":"`+word+`"}`)
	own["svg"], own["scene"] = sha(svg), sha(scene)
	d := ownDrawing(own)
	h.upload(t, token, d.SVG, []byte(svg))
	h.upload(t, token, d.File, []byte(scene))
	f := h.UploadAs(t, actor, "map.excalidraw", media.TypeOctetStream, []byte(drawingScene+" "))
	out, err := h.Library.Show(t.Context(), actor, library.ShowInput{Title: word + " drawing", RetryID: "map", NewThread: true, Attachments: []library.AttachmentInput{{File: &f}}})
	if err != nil {
		t.Fatal(err)
	}
	own["drawing"] = out.ThreadID
}

// FileRef.Drawing is an output on the editor and upload calls. Only a copy
// from another server supplies it. The top-level inputs are tried separately.
func init() {
	paths := []string{"add-reply.files[]", "answer.files[]", "artifact-file-open.file", "artifact-upload.files[]", "draft-save.files[]", "incoming-upload.files[]", "note-save.files[]", "post.attachments[].file", "send-answers.answers[].files[]", "send-answers.comments[].files[]", "send-answers.review.files[]", "upload.files[]"}
	for _, call := range []string{"drawing-save", "drawing-new", "drawing-pictures"} {
		fields := []string{"png", "svg", "svg_dark"}
		if call != "drawing-pictures" {
			fields = append(fields, "file", "inside[]")
		}
		for _, field := range fields {
			paths = append(paths, call+"."+field)
			if field != "png" && field != "inside[]" {
				notReached[call+"."+field+".preview_sha256"] = "a scene or vector file cannot have a preview"
			}
		}
	}
	for _, path := range paths {
		for _, field := range []string{"sha256", "preview_sha256"} {
			notReached[path+".drawing.inside[]."+field] = "drawing metadata is made by the server, not accepted from this caller"
		}
	}
	for _, call := range []string{"incoming-copy", "incoming-copy-update"} {
		notReached[call+".content.post.attachments[].file.drawing.inside[].preview_sha256"] = latePreview
	}
}

// Keep the extra artifact local to the field tests. Other fixtures assert
// the exact contents of a library assembled by things.
func (h *harness) thingsWithDrawing(t *testing.T, owner kernel.OwnerID, token string, actor library.Actor, word string) map[string]string {
	t.Helper()
	out := h.things(t, owner, token, actor, word)
	h.drawingIDs(t, token, actor, word, out)
	return out
}
