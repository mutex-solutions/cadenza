package httpapi_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// memberGets, memberNever and memberEditOnly decide about every field of every answer an
// invited person can get, by the call and the object that holds the field. A
// new call or field fails the test below until somebody puts it in one of
// them. What tells of the owner's account and not of the artifact is never
// theirs. Below a field they never get nothing is decided.
var memberGets = map[string]string{
	"artifacts":                                      "artifacts next",
	"artifacts artifacts":                            "notice shared_by id title author updated_at access kind version",
	"artifact":                                       "artifact version posts can_edit can_save_note",
	"artifact artifact":                              "notice shared_by id title author updated_at access kind version",
	"artifact posts":                                 "question_only id seq title lang made_by summary summary_html attachments created_at base_version restored_from",
	"artifact posts.made_by":                         "kind from",
	"artifact posts.attachments":                     "index template version data file",
	"artifact posts.attachments.file":                "sha256 size type name preview_sha256 width height drawing block",
	"artifact posts.attachments.file.block":          "name title version",
	"artifact posts.attachments.file.drawing":        "svg svg_dark png inside box shapes",
	"artifact posts.attachments.file.drawing.inside": "sha256 size type name preview_sha256 width height",
	"artifact-request":                               "status request_id wants",

	"thread-view":                                       "thread posts questions replies",
	"thread-view thread":                                "id title status agent posts open_questions unread updated_at kind summary",
	"thread-view posts":                                 "question_only id seq title lang summary summary_html attachments created_at made_by base_version restored_from author save_id",
	"thread-view posts.author":                          "handle name server looks_like was was_until used_before used_before_until agent you",
	"thread-view posts.attachments":                     "index template version data file",
	"thread-view posts.attachments.file":                "sha256 size type name preview_sha256 width height drawing block",
	"thread-view posts.attachments.file.block":          "name title version",
	"thread-view posts.attachments.file.drawing":        "svg svg_dark png inside box shapes",
	"thread-view posts.attachments.file.drawing.inside": "sha256 size type name preview_sha256 width height",
	"thread-view posts.made_by":                         "kind agent ended",
	"thread-view questions":                             "id post_id text_html choices waiting status replaced_by review created_at n key group at recommend reason ask_html proposal_html closed_at asked_by",
	"thread-view questions.at":                          "attachment page block",
	"thread-view questions.asked_by":                    "agent ended",
	"thread-view replies":                               "id kind thread post question question_text correction choice text verdict decision note skipped key spot files extra artifacts created_at agent_reply agent_reply_at delivered session_ended to author send_id mentions",
	"thread-view replies.mentions":                      "field start end",
	"thread-view replies.author":                        "handle name server looks_like was was_until used_before used_before_until agent you",
	"thread-view replies.spot":                          "attachment block line side file x y w h time_ms quote version",
	"thread-view replies.files":                         "sha256 size type name preview_sha256 width height drawing block",
	"thread-view replies.files.block":                   "name title version",
	"thread-view replies.files.drawing":                 "svg svg_dark png inside box shapes",
	"thread-view replies.files.drawing.inside":          "sha256 size type name preview_sha256 width height",
	"thread-view replies.to":                            "agent ended",
	"sharing":                                           "role owner people agents_off",
	"sharing owner":                                     "id handle name server looks_like was was_until used_before used_before_until",
	"sharing people":                                    "person role state",
	"sharing people.person":                             "handle name server looks_like was was_until used_before used_before_until",
	"member-file":                                       "url expires expires_in",
	"answer":                                            "reply to taken_back",
	"answer to":                                         "agent ended",
	"add-reply":                                         "reply to taken_back",
	"add-reply to":                                      "agent ended",
	"send-answers":                                      "replies open replayed send_id",
	"send-answers replies":                              "reply question_id to",
	"send-answers replies.to":                           "agent ended",
	"artifact-put-back":                                 "artifact_id post_id version",
	"note-text":                                         "artifact_id version title body files created_at",
	"shared-comment":                                    "reply mentions",
	"shared-comment mentions":                           "handle state",
	"shared-note-save":                                  "artifact_id post_id version",
	"drawing-save":                                      "artifact_id post_id version", "drawing-pictures": "",
	"note-save":                      "artifact_id post_id version",
	"note-text files":                "sha256 size type name preview_sha256 width height drawing block",
	"note-text files.block":          "name title version",
	"note-text files.drawing":        "svg svg_dark png inside box shapes",
	"note-text files.drawing.inside": "sha256 size type name preview_sha256 width height",
}

var memberNever = map[string]string{
	"artifacts artifacts":    "agent machine",
	"artifact":               "decisions decisions_before archived", // whether they archived it is the owner's
	"artifact artifact":      "agent machine",
	"artifact posts":         "author save_id",
	"artifact posts.made_by": "session_id agent machine ended",

	"thread-view":                           "origin archived_by draft titled",
	"thread-view thread":                    "machine unpublished",
	"thread-view posts.made_by":             "session_id machine from",
	"thread-view posts.author":              "id",
	"thread-view replies.author":            "id",
	"answer":                                "mentions", // of the owner's own words; an editor's are for the owner to decide
	"answer to":                             "session_id machine",
	"send-answers replies.to":               "session_id machine",
	"add-reply":                             "mentions",
	"add-reply to":                          "session_id machine",
	"artifact-put-back":                     "rule machine_id hidden",
	"thread-view questions.asked_by":        "session_id machine",
	"thread-view replies.to":                "session_id machine",
	"thread-view replies":                   "from",
	"thread-view replies.files":             "url path",
	"artifact posts.attachments.file.block": "data pictures",
	"sharing":                               "copies links taken_down",
	"sharing people":                        "at came_by closed to link_id taken_down",
	"sharing people.person":                 "id",
}

// A person who can edit can reopen the form. Can view gets only its name, title
// and version, plus the same filled file. Invited agents can only read.
var memberEditOnly = map[string]string{
	"thread-view posts.attachments.file.block": "data pictures",
	"thread-view replies.files.block":          "data pictures",
	"note-text files.block":                    "data pictures",
}

// decision is whether an invited person gets a field, and whether that is
// decided at all, and once.
func decision(in, field string) (gets, decided bool) {
	gets = slices.Contains(strings.Fields(memberGets[in]), field)
	never := slices.Contains(strings.Fields(memberNever[in]), field)
	edit := slices.Contains(strings.Fields(memberEditOnly[in]), field)
	if edit {
		return false, !gets && !never
	}
	return gets, gets != never
}

// under is the name of the object that field of in holds.
func under(in, field string) string {
	if strings.Contains(in, " ") {
		return in + "." + field
	}
	return in + " " + field
}

// decidedAbout notes every field of ty in seen, and fails for one without a
// decision.
func decidedAbout(t *testing.T, seen map[string]bool, ty reflect.Type, in string) {
	t.Helper()
	for ty.Kind() == reflect.Pointer || ty.Kind() == reflect.Slice || ty.Kind() == reflect.Map {
		if ty == reflect.TypeFor[json.RawMessage]() {
			return
		}
		ty = ty.Elem()
	}
	if ty.Kind() != reflect.Struct {
		return
	}
	for name, f := range jsonFields(ty) {
		seen[in+"/"+name] = true
		gets, decided := decision(in, name)
		if !decided {
			t.Errorf("%s: %q has no decision, or two: does an invited person get it?", in, name)
		}
		if gets {
			decidedAbout(t, seen, f, under(in, name))
		}
	}
}

func TestEveryFieldAnInvitedPersonGetsIsDecided(t *testing.T) {
	// Raw JSON fields are skipped by jsonFields.
	seen := map[string]bool{
		"artifact posts.attachments/data": true, "thread-view posts.attachments/data": true, "thread-view replies/extra": true,
		"artifact posts.attachments.file.block/data": true, "thread-view posts.attachments.file.block/data": true,
		"note-text files.block/data": true, "thread-view replies.files.block/data": true,
	}
	for _, e := range spec.Endpoints {
		if (e.Guard == spec.GuardShared || e.Name == "artifacts" || e.Name == "artifact" || e.Name == "artifact-request") && e.Output != nil {
			decidedAbout(t, seen, reflect.TypeOf(e.Output), e.Name)
		}
	}
	for _, decided := range []map[string]string{memberGets, memberNever, memberEditOnly} {
		for in, fields := range decided {
			for _, name := range strings.Fields(fields) {
				if !seen[in+"/"+name] {
					t.Errorf("%s: %q is decided about and is no field", in, name)
				}
			}
		}
	}
}

// hold notes in held every field of a decoded answer that isn't empty.
func hold(v any, in string, held map[string]bool) {
	switch v := v.(type) {
	case []any:
		for _, one := range v {
			hold(one, in, held)
		}
	case map[string]any:
		for name, one := range v {
			if zero(one) {
				continue
			}
			held[in+"/"+name] = true
			if memberGets[under(in, name)] != "" {
				hold(one, under(in, name), held)
			}
		}
	}
}

// What the server really answers an invited person follows the decisions: the
// owner has something in every field that is never theirs.
func TestAnAnswerToAnInvitedPersonHoldsOnlyWhatIsDecided(t *testing.T) {
	w := newOwnersArtifact(t)
	mai, _ := w.Person(t, "mai")
	w.place(t, w.owner, w.page, mai, librarydomain.RoleView, librarydomain.ShareIn)
	pic := w.Upload("reply.png", media.TypePNG, []byte("reply"))
	if _, err := w.Library.Answer(t.Context(), w.owner, w.question, library.AnswerInput{Text: "yes", Files: []media.FileRef{pic}}); err != nil {
		t.Fatal(err)
	}
	var l spec.ShareLink
	w.mustCall(t, "POST", "/api/v1/artifacts/"+w.page+"/links", w.ownerToken, spec.ShareLinkInput{Role: spec.RoleView, SendID: "press-0001"}, &l)
	_, danToken := w.Person(t, "dan")
	w.mustCall(t, "POST", "/api/v1/share-links/accept", danToken, spec.ShareLinkTokenInput{Token: l.Address}, nil)
	ownerHeld := map[string]bool{}
	for _, e := range spec.Endpoints {
		if e.Guard != spec.GuardShared || e.Output == nil || e.Role == spec.RoleEdit { // those: TestWhoWritesInAnArtifact
			continue
		}
		for id, file := range map[string]string{w.page: w.file, w.note: sha("pixels of Trip")} {
			path := strings.NewReplacer("{id}", id, "{sha256}", file).Replace(e.Path)
			if e.Name == "note-text" && id == w.page {
				continue
			}
			held := map[string]bool{}
			var own, theirs any
			w.mustCall(t, e.Method, path, w.ownerToken, nil, &own)
			w.mustCall(t, e.Method, path, w.eveToken, nil, &theirs)
			hold(own, e.Name, ownerHeld)
			hold(theirs, e.Name, held)
			if len(held) == 0 {
				t.Errorf("%s: Eve gets nothing", e.Name)
			}
			for at := range held {
				in, name, _ := strings.Cut(at, "/")
				if gets, _ := decision(in, name); !gets {
					t.Errorf("Eve gets %q of %s, which is never theirs", name, in)
				}
			}
		}
	}
	for _, at := range []string{"thread-view/draft", "thread-view thread/machine", "thread-view posts.made_by/session_id", "thread-view replies.to/session_id",
		"sharing/copies", "sharing people/at", "sharing people/came_by", "sharing people.person/id",
		"sharing/links", "sharing people/link_id"} {
		if !ownerHeld[at] {
			t.Errorf("the owner has nothing in %s, so this proves nothing about it", at)
		}
	}
}

// zero says that a decoded value is empty.
func zero(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case bool:
		return !v
	case float64:
		return v == 0
	case []any:
		return len(v) == 0
	}
	return false
}
