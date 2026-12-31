package library

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// Several agents add versions to one artifact, and to the owner's canvas.
// A version is never changed, so nothing is written over; what must not
// happen is a version made without seeing the one before it, which would
// drop that one's changes for every reader.

// NoteTemplate is the template the CLI wraps a Markdown file in. Posted to a
// canvas, its body is the canvas's new text.
const NoteTemplate = "note"

// VersionsSeen is what a post is checked against: the thread's latest
// version, the session's own latest and the latest somebody else made (the
// owner, another session, also one of the same agent). Posts that are only a
// question don't count.
type VersionsSeen struct {
	Latest, Own, Others int
}

// checkVersion refuses a version made without seeing the latest one, and
// turns a post to the owner's canvas into the canvas's next version. A post
// that is only a question replaces nothing, so it needs no base.
func (s *Service) checkVersion(ctx context.Context, r Repo, a Actor, to placed, pl *postPlan) error {
	t := to.t
	if to.created {
		if singleScene(pl.post) {
			t.Kind = librarydomain.KindDrawing
		}
		return nil
	}
	if err := s.checkPostBase(ctx, r, a, to, pl); err != nil {
		return err
	}
	if !t.OwnerMade() || t.Kind == librarydomain.KindDrawing {
		return nil
	}
	return s.canvasVersion(ctx, r, t, pl)
}

// beforePostDrawings checks the same access and version as the final write,
// then releases the lock before reading a scene, alone or among other files.
func (s *Service) beforePostDrawings(ctx context.Context, a Actor, pl *postPlan) error {
	if pl.target.id == "" {
		return nil
	}
	for _, attachment := range pl.post.Attachments {
		if attachment.File == nil || !sceneFile(*attachment.File) {
			continue
		}
		return s.checked(ctx, a, func(g *gate) error {
			tg := pl.target
			tg.gate = g
			return s.store.InTx(ctx, func(r Repo) error {
				to, err := s.place(ctx, r, a, tg)
				if err != nil {
					return err
				}
				return s.checkPostBase(ctx, r, a, to, pl)
			})
		})
	}
	return nil
}

func (s *Service) checkPostBase(ctx context.Context, r Repo, a Actor, to placed, pl *postPlan) error {
	t := to.t
	if t.OwnerMade() && (pl.onlyAsks() || len(pl.in.Questions) > 0) {
		// Asking with the post is asking: a canvas takes only versions.
		return onlyVersions(to.hand, t, "a question")
	}
	if !pl.onlyAsks() {
		if err := s.checkBase(ctx, r, a, to, pl.in.BaseVersion); err != nil {
			return err
		}
	}
	if t.Kind == librarydomain.KindDrawing {
		return drawingVersion(t, pl)
	}
	return nil
}

// checkBase refuses a post made without seeing a version somebody else
// added: every version after its base must be the session's own, which it has
// seen as it made them. A post that names no base passes only while the
// latest version is the session's own: what another session made, also its
// agent's earlier one, it has to open first.
func (s *Service) checkBase(ctx context.Context, r Repo, a Actor, to placed, base int) error {
	t := to.t
	seen, err := r.VersionsSeen(ctx, a.Owner, t.ID, a.SessionID)
	if err != nil {
		return err
	}
	if base < 0 || base > t.Version() {
		return kernel.Invalid("artifact %s has no version %d; it is at version %d", t.ID, base, t.Version()).
			WithFix("run `cadenza open %s` and post again", t.ID)
	}
	newest := seen.Latest
	known := base
	if base == 0 {
		known = seen.Own
	}
	if base > newest {
		return notAVersion(t, base, newest)
	}
	if known >= seen.Others {
		return nil
	}
	// Who is named made the last version the session has not seen; its own may follow.
	who, err := madeBy(ctx, r, t, seen.Others)
	if err != nil {
		return err
	}
	// Nothing here says whether the session opened it: over /api/mcp and from
	// an older CLI only base_version would.
	made := "your post doesn't name a version it builds on"
	if base > 0 {
		made = fmt.Sprintf("yours was made from version %d", known)
	}
	at := fmt.Sprintf("is at version %d, added by %s", newest, who)
	if seen.Others < newest {
		at = fmt.Sprintf("is at version %d; version %d was added by %s", newest, seen.Others, who)
	}
	fix := "run `cadenza open %s` " + newerCLI + ", bring the changes of version %d into yours, then post again"
	if t.OwnerMade() && stillWriting(ctx, r, t, s.clock.Now()) {
		made += "; your human is writing in this canvas now"
		fix = "try again in a minute: " + fix
	}
	return kernel.Conflict("artifact %s %s; %s", t.ID, at, made).
		WithFix(fix, t.ID, newest).
		WithArtifact(t.ID)
}

// newerCLI says which CLI a command in a fix needs: an older one remembers no
// version and can't ask to edit, so the same fix would lead it in a circle.
const newerCLI = "(CLI 0.3.5 or newer; `cadenza upgrade` updates an older one)"

// notAVersion refuses base, the number of a question asked after version
// newest of t.
func notAVersion(t *Thread, base, newest int) error {
	if newest == 0 {
		return kernel.Conflict("%d is the number of a question in artifact %s, which has no version yet", base, t.ID).
			WithFix("post again without base_version").WithArtifact(t.ID)
	}
	return kernel.Conflict("%d is the number of a question in artifact %s, not of a version; the latest is version %d", base, t.ID, newest).
		WithFix("run `cadenza open %s`, bring the changes of version %d into yours, then post again", t.ID, newest).WithArtifact(t.ID)
}

// maxMakerName is how much of an agent's or computer's name a refusal repeats.
const maxMakerName = 80

// madeBy names who made version seq of t, for an agent of its owner to read.
func madeBy(ctx context.Context, r Repo, t *Thread, seq int) (string, error) {
	posts, err := r.ListPosts(ctx, t.Owner, t.ID)
	if err != nil {
		return "", err
	}
	for i := range posts {
		if posts[i].Seq != seq {
			continue
		}
		switch p := posts[i]; {
		case p.Author != "":
			name, err := r.PersonName(ctx, t.Owner, p.Author)
			return name.toAgents(p.Author, p.AuthorAgent != ""), err
		case p.SessionID == "":
			return "your human", nil
		case p.ByAgent != "" && p.ByMachine != "":
			return kernel.OneLine(p.ByAgent, maxMakerName) + " on " + kernel.OneLine(p.ByMachine, maxMakerName), nil
		case p.ByAgent != "":
			return kernel.OneLine(p.ByAgent, maxMakerName), nil
		}
	}
	return "another agent", nil
}

// canvasVersion makes pl the next version of the owner's canvas t: its
// Markdown text, the pictures it posts and those the version before had. The
// canvas keeps its name, which is the owner's to change. A private draft is
// not read or touched; it meets the new version when the owner publishes. A
// canvas that saves itself (note.go) must hold no text that is no version yet.
func (s *Service) canvasVersion(ctx context.Context, r Repo, t *Thread, pl *postPlan) error {
	if pl.question != nil {
		return kernel.Invalid("a version of your human's canvas can't ask for review").
			WithFix("leave out --review; your human sees the new version")
	}
	if err := ownerIsWriting(ctx, r, t); err != nil {
		return err
	}
	if pl.canvasErr != nil {
		return pl.canvasErr
	}
	// Even another post by this session may have changed the inherited files.
	if pl.canvasSeq != t.Version() {
		return notFromLatest(t, pl.canvasSeq)
	}
	pl.post.Title = t.Title
	return nil
}

// prepareEdit keeps the owner's latest text before rendering the agent's
// version. Report canvas errors only after the locked access and base checks.
func (s *Service) prepareEdit(ctx context.Context, a Actor, pl *postPlan) error {
	g, id := pl.target.gate, pl.target.id
	if id == "" || id == LatestThread || g.policy == nil {
		return nil
	}
	t, err := s.store.GetThread(ctx, a.Owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	if err != nil || !t.OwnerMade() || !g.policy.MayEdit(t.Artifact()) {
		return err
	}
	if err := s.KeepNote(ctx, a.Owner, id); err != nil {
		return err
	}
	if t.isNote() && pl.question == nil && len(pl.in.Questions) == 0 {
		pl.canvasErr = s.renderCanvas(ctx, t, pl)
	}
	return nil
}

func (s *Service) renderCanvas(ctx context.Context, t *Thread, pl *postPlan) error {
	body, files, err := canvasContent(pl.post)
	if err != nil {
		return err
	}
	if pl.noteDrawingErr != nil {
		return pl.noteDrawingErr
	}
	if err := checkText("the text", body, true, MaxCanvasBody); err != nil {
		return err
	}
	latest, err := latestPost(ctx, s.store, t)
	if err != nil {
		return err
	}
	if latest != nil {
		pl.canvasSeq = latest.Seq
		files = canvasFiles(attachedFiles(*latest), files, body)
	}
	if len(files) > MaxAttachments {
		return kernel.Invalid("the canvas would have %d files; the limit is %d", len(files), MaxAttachments).
			WithFix("post the text without new pictures")
	}
	p := pl.post
	p.Summary, p.SummaryHTML = body, NoteHTML(s.render, body, files)
	p.Attachments = version{files: files}.attachments()
	pl.files = withPreviews(files)
	p.Files = hashes(pl.files)
	return nil
}

// keptName tells the agent that its title did not become the canvas's name:
// p, the version it made, has another one than it sent.
func keptName(p *Post, sent string) []string {
	if p.Title == textform.Title(sent) {
		return nil
	}
	return []string{fmt.Sprintf("the canvas keeps its name %q; only your human renames it, so your title was not used", p.Title)}
}

// canvasContent reads a canvas's new text and pictures out of a post: the
// body of its one note, or without a note its summary, and its files. Other
// templates have no place in a canvas.
func canvasContent(p *Post) (string, []media.FileRef, error) {
	body, notes := p.Summary, 0
	var files []media.FileRef
	for _, at := range p.Attachments {
		switch {
		case at.File != nil && media.KindOf(at.File.Type) != media.KindImage && !sceneFile(*at.File):
			return "", nil, kernel.Invalid("%s is not a picture; you can add Markdown text and pictures to your human's canvas", at.File.Name).
				WithFix("post other files in an artifact of your own: leave out --artifact")
		case at.File != nil:
			files = append(files, *at.File)
		case at.Template == NoteTemplate && notes == 0:
			var note struct {
				Body string `json:"body"`
			}
			if err := json.Unmarshal(at.Data, &note); err != nil {
				return "", nil, kernel.Invalid("the note's data is not JSON")
			}
			body, notes = note.Body, 1
		default:
			return "", nil, kernel.Invalid("a canvas takes Markdown text and pictures, not the %s template", orMore(at.Template)).
				WithFix("post one Markdown file: `cadenza post notes.md --title \"…\" --artifact <id>`")
		}
	}
	if strings.TrimSpace(body) == "" {
		return "", nil, kernel.Invalid("a canvas version needs its text").
			WithFix("post one Markdown file: `cadenza post notes.md --title \"…\" --artifact <id>`")
	}
	return body, files, nil
}

// orMore names a second note, which canvasContent refuses like any other template.
func orMore(template string) string {
	if template == NoteTemplate {
		return "second " + NoteTemplate
	}
	return template
}

// attachedFiles are the files a version shows.
func attachedFiles(p Post) []media.FileRef {
	var out []media.FileRef
	for _, at := range p.Attachments {
		if at.File != nil {
			out = append(out, *at.File)
		}
	}
	return out
}

// canvasFiles are the files of a canvas version with text body: those of the
// version before, then the added ones. An added file takes the place of one
// with its contents, and of one with its name, which the text now shows; the
// old one stays, after it, only while the text names it by its hash.
func canvasFiles(before, added []media.FileRef, body string) []media.FileRef {
	names, replaced := map[string]bool{}, map[int]bool{}
	for _, f := range added {
		names[f.Name] = true
		replaced[sameContents(before, f, replaced)] = true
	}
	var kept, named []media.FileRef
	for i, f := range before {
		switch {
		case replaced[i]:
		case !names[f.Name]:
			kept = append(kept, f)
		case strings.Contains(body, "file:"+f.SHA256):
			named = append(named, f)
		}
	}
	kept = joinFiles(kept, added, func(a, b media.FileRef) bool { return a.SHA256 == b.SHA256 && a.Name == b.Name })
	return joinFiles(kept, named, func(a, b media.FileRef) bool { return a.SHA256 == b.SHA256 })
}

// sameContents is where files has f: under its name, else the first one with
// its contents that isn't taken yet, else -1. Two files can have the same
// contents under two names.
func sameContents(files []media.FileRef, f media.FileRef, taken map[int]bool) int {
	at := -1
	for i, was := range files {
		switch {
		case was.SHA256 != f.SHA256:
		case was.Name == f.Name:
			return i
		case at < 0 && !taken[i]:
			at = i
		}
	}
	return at
}

// joinFiles is kept followed by the added files it doesn't have yet.
func joinFiles(kept, added []media.FileRef, same func(a, b media.FileRef) bool) []media.FileRef {
	for _, f := range added {
		if !slices.ContainsFunc(kept, func(k media.FileRef) bool { return same(k, f) }) {
			kept = append(kept, f)
		}
	}
	return kept
}

// maxDecisions is how many of the owner's answers and comments a session
// that can edit reads back with the artifact at a time.
const maxDecisions = 200

// decisions are the answers and comments of the owner and invited people in t that their agent has
// picked up, oldest first: the latest maxDecisions of them, or of those before
// the one with the id before. older is the id to pass for the ones before
// these, "" when there are none.
func (s *Service) decisions(ctx context.Context, a Actor, t *Thread, posts []Post, before string) (out []Decision, older string, err error) {
	picked, err := s.store.PickedUp(ctx, a.Owner, t.ID, before, maxDecisions+1)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, "", kernel.Invalid("%q is no decision on this artifact", before).
			WithFix("pass the decisions_before that opening it gave, or open it without")
	}
	if err != nil || len(picked) == 0 {
		return nil, "", err
	}
	if len(picked) > maxDecisions {
		picked = picked[1:]
		older = picked[0].ID
	}
	version := map[string]int{}
	for i := range posts {
		version[posts[i].ID] = posts[i].Seq
	}
	out = make([]Decision, 0, len(picked))
	who := s.sayersTo(a.Owner)
	for i := range picked {
		r := &picked[i]
		from, err := who.of(ctx, r.Author, r.AuthorAgent)
		if err != nil {
			return nil, "", err
		}
		text, note := said(from, &r.Reply)
		d := Decision{ID: r.ID, Kind: r.Kind, Question: r.Question, Key: r.Key, Choice: r.Choice, From: from, Text: text, Verdict: r.Verdict,
			Decision: r.Decision, Note: note, Skipped: r.Skipped, PostID: r.PostID, Version: version[r.PostID],
			ForAgent: r.ForAgent, ForMachine: r.ForMachine, Mine: r.SessionID == a.SessionID, CreatedAt: kernel.Millis(r.CreatedAt)}
		if r.Asked {
			d.QuestionID = r.QuestionID
		}
		out = append(out, d)
	}
	return out, older, nil
}
