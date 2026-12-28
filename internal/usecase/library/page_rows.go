package library

import (
	"context"
	"path"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// Access modes (RowAccess.Mode).
const (
	AccessOnlyYou = "only_you"
	AccessAll     = "all"
	AccessMachine = "machine"
	AccessCreator = "creator"
)

// rowExtras turns the store's facts into what the row shows. Access is
// said only for your own artifacts; a copy shared with you has none.
func rowExtras(r PageRow, f RowFacts) RowExtras {
	x := RowExtras{Template: f.Template, TemplateTitle: f.TemplateTitle, Public: f.Public, WantsRead: f.WantsRead, WantsPublish: f.WantsPublish, WantsOK: f.WantsOK, AskedBy: f.AskedBy, SharedWith: f.SharedWith, Invited: f.Invited, Links: f.Links, Sent: f.Sent,
		QuestionPosts: r.QuestionPosts}
	if x.Template == template.LayoutName {
		// A row is named by its template; pages laid out directly are "pages".
		x.Template = "pages"
	}
	if f.Template != "" {
		only := r.Posts > 0 && r.Posts == r.QuestionPosts
		x.QuestionOnly = &only
	}
	switch r.Kind {
	case librarydomain.KindUpload:
		x.Files = rowFiles(f.Files)
	case librarydomain.KindDrawing:
		x.Files = rowFiles(f.Files)
		v := r.Posts - r.QuestionPosts
		x.CanvasVersion = &v
	case librarydomain.KindCanvas:
		v := r.Posts - r.QuestionPosts
		x.CanvasVersion = &v
	default:
		// A post of plain files ("cadenza post shot.png") is named by them, like an upload.
		if f.Template == "" {
			x.Files = rowFiles(f.Files)
		}
	}
	if !f.PublicUntil.IsZero() {
		x.PublicUntil = kernel.Millis(f.PublicUntil)
	}
	if f.PublishedBy != "" {
		x.PublishedBy = &RowPublished{Agent: f.PublishedBy, At: kernel.Millis(f.PublishedAt)}
	}
	if f.ArchivedBy != "" && r.Archived() {
		x.ArchivedBy = &ArchivedBy{Agent: f.ArchivedBy, At: kernel.Millis(f.ArchivedAt)}
	}
	if r.Author != permissiondomain.AuthorShared {
		x.Access = rowAccess(r, f)
	}
	return x
}

// rowFiles sums up an upload's files; nil when it has none.
func rowFiles(files []media.FileRef) *RowFiles {
	if len(files) == 0 {
		return nil
	}
	first := files[0]
	out := &RowFiles{Count: len(files), Type: first.Type, Ext: fileExt(first)}
	for _, f := range files {
		out.Size += f.Size
	}
	return out
}

// nameEnding is an ending that says what a file is, as on its card
// (fileKind in the apps): "report.2026" has none.
var nameEnding = regexp.MustCompile(`^\.[0-9]*[a-z][a-z0-9]*$`)

// fileExt is a file's extension without the dot, from its name, else its type.
func fileExt(f media.FileRef) string {
	if e := strings.ToLower(path.Ext(f.Name)); len(e) <= 9 && nameEnding.MatchString(e) {
		return e[1:]
	}
	if _, sub, ok := strings.Cut(f.Type, "/"); ok && sub != "octet-stream" {
		return sub
	}
	return "file"
}

// rowAccess says who can read one of your artifacts: an explicit choice
// first, else what the level gives agents (the owner's own work is read
// only at Everything). Unpublished, no agent reads it or sees its title,
// whatever was chosen: that counts again once it is published.
func rowAccess(r PageRow, f RowFacts) *RowAccess {
	if r.Unpublished {
		f.Rule, f.Grants, f.Hidden = permissiondomain.RuleOwnerOnly, nil, true
	}
	a := &RowAccess{Mode: AccessOnlyYou, Grants: len(f.Grants)}
	if len(f.Grants) > 0 {
		a.FirstGrant = granteeName(f.Grants[0])
	}
	own := r.Author != permissiondomain.AuthorAgent
	mode, machine := levelAccess(r, f.Level, own)
	switch {
	case f.Rule == permissiondomain.RuleOwnerOnly:
	case f.Rule == permissiondomain.RuleMachine:
		a.Mode, a.Machine = AccessMachine, f.RuleMachine
	case f.Rule == permissiondomain.RuleAllAgents:
		a.Mode = AccessAll
	case f.Hidden:
	default:
		a.Mode, a.Machine = mode, machine
	}
	usual := a.Grants == 0 && (a.Mode == mode && a.Machine == machine || own && a.Mode == AccessOnlyYou)
	a.Usual = &usual
	if own && a.Mode == AccessOnlyYou && a.Grants == 0 {
		listed := !f.Hidden && r.Posts > r.QuestionPosts
		a.TitleOnly = &listed
	}
	return a
}

// levelAccess is who can read it when nobody chose: a mode, and its machine.
func levelAccess(r PageRow, level int, own bool) (mode, machine string) {
	switch {
	case own && level < permissiondomain.LevelEverything:
		return AccessOnlyYou, ""
	case own:
		return AccessAll, ""
	case level <= permissiondomain.LevelOwnWork:
		return AccessCreator, ""
	case level == permissiondomain.LevelSameMachine:
		return AccessMachine, r.MachineName
	}
	return AccessAll, ""
}

// granteeName is how the row names who got a grant: the machine, or the agent.
func granteeName(g Grantee) string {
	if g.Machine != "" {
		return g.Machine
	}
	return accessdomain.AgentLabel(g.Agent)
}

// thumbable is the first file of an upload or of a post of plain files when
// it is an image, which the row shows small: its preview when it has one, so
// the row loads, and the phone keeps, a small file.
func thumbable(r PageRow, f RowFacts) (media.FileRef, bool) {
	if r.Kind == librarydomain.KindCanvas || (r.Kind != librarydomain.KindUpload && f.Template != "") {
		return media.FileRef{}, false
	}
	if r.SharedPicture != nil {
		f.Files = []media.FileRef{*r.SharedPicture}
	}
	if len(f.Files) == 0 || media.KindOf(f.Files[0].Type) != media.KindImage {
		return media.FileRef{}, false
	}
	if f.Files[0].PreviewSHA256 != "" {
		return media.FileRef{SHA256: f.Files[0].PreviewSHA256, Type: media.TypeWebP, Name: "preview-" + f.Files[0].Name}, true
	}
	return f.Files[0], true
}

func (s *Service) thumbnail(ctx context.Context, r PageRow, f RowFacts) string {
	ref, ok := thumbable(r, f)
	if !ok || s.files == nil {
		return ""
	}
	// A copy can arrive without its preview. Only the main picture is required.
	if picture := r.SharedPicture; picture != nil && picture.PreviewSHA256 != "" {
		if r.From != nil {
			if u, err := s.files.DownloadURL(ctx, kernel.OwnerID(r.From.ID), picture.PreviewSHA256, ref.Name); err == nil {
				return u.URL
			}
		}
		ref = *picture
	}
	u, err := s.files.RowURL(ctx, ref)
	if err != nil {
		return ""
	}
	return u.URL
}
