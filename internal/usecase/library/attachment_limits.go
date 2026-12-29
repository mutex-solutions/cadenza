package library

import (
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/drawing"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// How much one version of an artifact has attached, whichever way it came in:
// posted or uploaded, as a copy, from a .cadenza file or in an account import.
// What one filled template holds is template.CheckBounds. A new way in uses
// these, and is added to the ways in of TestEveryWayInHasTheSameLimits.

// MaxAttachments is how many files and filled templates, counted together, a
// version has.
const MaxAttachments = 20

// AttachmentLimit is the most attachments a version with these has: files, in
// their order, and so many filled templates. Only an opened drawing has more
// than MaxAttachments: its photos came beside its picture and its scene.
func AttachmentLimit(files []media.FileRef, templates int) int {
	switch {
	case templates > 0:
	case len(files) >= 2 && (files[0].Type == media.TypePNG || files[0].Type == media.TypeWebP) && sceneWithPhotos(files[1:]):
		return 2 + drawing.MaxImages
	case sceneWithPhotos(files): // nobody has opened it yet, so it has no picture
		return 1 + drawing.MaxImages
	}
	return MaxAttachments
}

func checkAttachmentCount(n, limit int) error {
	if n > limit {
		return kernel.Invalid("at most %d attachments per artifact, got %d", limit, n)
	}
	return nil
}

// CheckAttachments refuses more attachments than a version has, and a filled
// template with more in it than one filled here.
func CheckAttachments(atts []AttachmentView) error {
	if err := checkAttachmentCount(len(atts), viewLimit(atts)); err != nil {
		return err
	}
	for _, a := range atts {
		if utf8.RuneCountInString(a.Template) > template.MaxShortChars {
			return kernel.Invalid("the name of a filled template has more than %d characters", template.MaxShortChars)
		}
		if len(a.Data) > 0 {
			if err := template.CheckBounds(a.Data); err != nil {
				return err
			}
		}
	}
	return nil
}

// WithinLimit is as many of the attachments as a version has, for one stored
// before they were counted. cut says that there were others.
func WithinLimit(atts []AttachmentView) (kept []AttachmentView, cut bool) {
	limit := viewLimit(atts)
	if len(atts) <= limit {
		return atts, false
	}
	return atts[:limit], true
}

func viewLimit(atts []AttachmentView) int {
	var files []media.FileRef
	for _, a := range atts {
		if a.File != nil {
			files = append(files, *a.File)
		}
	}
	return AttachmentLimit(files, len(atts)-len(files))
}
