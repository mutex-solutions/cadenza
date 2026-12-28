package httpapi_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Every place where a call takes a word, found in the spec: a new call, a new
// field or a second id in a path is tried as soon as the spec has it.

// slot is one such place: a part of the path, or a text field of the body or
// the query.
type slot struct {
	// at is the call and the place: "grant-add.artifact_id".
	at string
	// id says that the place holds the id of something.
	id bool
	// ask makes the call with word in that place and things of the caller's
	// own in the others.
	ask func(h *harness, t *testing.T, token, word string) string
}

// unhurried is ask, asked again later when a rate limit answered: the longest
// one, for handles nobody has, is an hour.
func (p slot) unhurried(h *harness, t *testing.T, token, word string) string {
	got := p.ask(h, t, token, word)
	for range 6 {
		if !strings.HasPrefix(got, "429") {
			break
		}
		h.Clock.Advance(11 * time.Minute)
		got = p.ask(h, t, token, word)
	}
	return got
}

var (
	pathPlace = regexp.MustCompile(`\{([a-z0-9]+)\}`)
	idField   = regexp.MustCompile(`(^|[._])(id|ids|artifact|artifacts|thread|post|question|session|machine|sha256)$`)
	// ownWord are the words a caller makes up for a call it may repeat: they
	// name nothing, and are kept for each account.
	ownWord = regexp.MustCompile(`\.(send_id|save_id|retry_id)$`)
)

// notProbed are the calls that end the caller's session or wait, by why their
// ids are tried elsewhere or are none.
var notProbed = map[string]string{
	"logout": "takes nothing", "account-delete": "takes no id", "events-stream": "never ends; takes no id",
	"account-export": "a download, whose id is tried by account-export-status", "account-import": "takes a file",
}

// kindOf is the kind of the caller's own thing that a part of a path names.
var kindOf = map[string]string{"threads": "page", "artifacts": "page", "questions": "question", "drafts": "draft", "replies": "reply",
	"posts": "post", "machines": "machine", "sessions": "session", "copies": "copy",
	"incoming/copies": "incoming copy", "shared": "received copy", "shared-artifacts": "page", "share-links": "share link"}

// slotsOf are the places of a call. own are the caller's things by kind.
func slotsOf(e spec.Endpoint, own map[string]string) []slot {
	if notProbed[e.Name] != "" {
		return nil
	}
	var out []slot
	body := "{}"
	if e.Input != nil {
		b, _ := json.Marshal(whole(e.Name, reflect.TypeOf(e.Input), own))
		body = string(b)
	}
	for _, p := range pathPlace.FindAllString(e.Path, -1) {
		out = append(out, slot{e.Name + " " + p, !slices.Contains([]string{"{kind}", "{category}", "{name}"}, p), func(h *harness, t *testing.T, token, word string) string {
			return h.answerTo(t, e.Method, filled(strings.Replace(e.Path, p, word, 1), own), token, body)
		}})
	}
	// Build the surrounding request once per field, not once per id per field.
	const mark = "PROBE_WORD_HERE"
	path := filled(e.Path, own)
	add := func(in any, query bool) {
		if in == nil {
			return
		}
		ty := reflect.TypeOf(in)
		all := leaves(ty, mark, own)
		for _, at := range slices.Sorted(maps.Keys(all)) {
			v := all[at]
			if m, ok := v.(map[string]any); ok {
				base := whole(e.Name, ty, own)
				// A valid form creates a searchable page. Use it only to reach the
				// machine check; otherwise probes would save the test ids as titles.
				if e.Name == "page-new" && at == ".machine_id" {
					base = map[string]any{"template": "bug-fix", "data": map[string]string{"symptom": "x", "cause": "y"}, "title": "Trip", "rule": "machine"}
				}
				v = over(base, m, at)
			}
			var template string
			if query {
				template = queryOf(v)
			} else {
				b, err := json.Marshal(v)
				if err != nil {
					panic(err)
				}
				template = string(b)
			}
			if strings.Count(template, mark) != 1 {
				panic("expected one place for an id in " + e.Name + at)
			}
			out = append(out, slot{e.Name + at, idField.MatchString(strings.TrimSuffix(at, "[]")) && !ownWord.MatchString(at), func(h *harness, t *testing.T, token, word string) string {
				if query {
					return h.answerTo(t, e.Method, path+"?"+strings.Replace(template, mark, url.QueryEscape(word), 1), token, body)
				}
				return h.answerTo(t, e.Method, path, token, strings.Replace(template, `"`+mark+`"`, jsonOf(t, word), 1))
			}})
		}
	}
	add(e.Input, false)
	add(e.Query, true)
	return out
}

// bodies are what the calls need that plausible isn't enough for: without them
// the server refuses a call before it looks up the id in it.
var bodies = map[string]func(own map[string]string) any{
	"post": func(own map[string]string) any {
		return spec.ShowInput{Title: "Trip", RetryID: "r-0001", Attachments: []spec.Attachment{{File: ownFile(own)}}}
	},
	"ask": func(own map[string]string) any {
		return spec.AskInput{Text: "Ship it?", PostID: own["post"], RetryID: "r-0001"}
	},
	"thread-status": func(own map[string]string) any {
		return spec.ThreadStatusInput{Status: "approved", PostID: own["post"]}
	},
	"send-answers": func(own map[string]string) any {
		return spec.SendAnswersInput{SendID: "send-0001", Answers: []spec.QueuedAnswer{{QuestionID: own["question"], Text: "yes"}}}
	},
	"artifact-upload": func(own map[string]string) any {
		return spec.UploadArtifactInput{Title: "Trip", Files: []media.FileRef{*ownFile(own)}, Rule: "machine", MachineID: own["machine"]}
	},
	"shared-comment":   func(map[string]string) any { return spec.SharedCommentInput{Text: "hello"} },
	"shared-note-save": func(map[string]string) any { return spec.NoteSaveInput{BaseVersion: 1, Body: "hello"} },
	"drawing-new": func(own map[string]string) any {
		return spec.DrawingNewInput{DrawingInput: ownDrawing(own), Title: "Map", Rule: "machine", MachineID: own["machine"]}
	},
	"drawing-save": func(own map[string]string) any {
		return spec.DrawingSaveInput{DrawingInput: ownDrawing(own), BaseVersion: 1}
	},
	"drawing-pictures": func(own map[string]string) any {
		return spec.DrawingPicturesInput{DrawingViews: ownDrawing(own).DrawingViews, Version: 1}
	},
	"note-save": func(own map[string]string) any {
		return spec.NoteSaveInput{BaseVersion: 1, Body: "x", Files: []media.FileRef{*ownFile(own)}}
	},
	"artifact-put-back": func(map[string]string) any { return spec.PutBackInput{Version: 1, BaseVersion: 1} },
	"artifact-access-set": func(own map[string]string) any {
		return spec.ArtifactAccessInput{Rule: "machine", MachineID: own["machine"]}
	},
	"access-request-decide":  func(map[string]string) any { return spec.DecideInput{Decision: spec.DecisionAllow} },
	"publish-request-decide": func(map[string]string) any { return spec.PublishDecisionInput{Decision: spec.DecisionDeny} },
	"copy-publish":           func(own map[string]string) any { return spec.PublishInput{HostID: own["host"]} },
	"share-give":             func(map[string]string) any { return spec.ShareGiveInput{To: "@bao", Role: spec.RoleView} },
	"share-person-set":       func(map[string]string) any { return spec.SharePersonInput{Role: spec.RoleView} },
	"copy-send":              func(own map[string]string) any { return spec.SendInput{To: "@bao", HostID: own["host"]} },
	"copy-link-create":       func(own map[string]string) any { return spec.CopyLinkInput{HostID: own["host"], SendID: "send-0001"} },
	"share-link-create":      func(map[string]string) any { return spec.ShareLinkInput{Role: spec.RoleView, SendID: "send-0001"} },
	"incoming-copy":          incoming,
	"incoming-copy-update":   incoming,
	"incoming-copy-set":      func(map[string]string) any { return map[string]any{"on": true} },
}

func incoming(own map[string]string) any {
	return spec.IncomingCopy{ID: own["incoming copy"], Audience: "public", Content: spec.CopyContent{Title: "Trip", Kind: "canvas", Version: 1,
		Post: spec.PostView{ID: "p_1", Seq: 1, Title: "Trip", Summary: "x"}}, Origin: spec.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1}}
}

// fileSize is how long each file of things is.
const fileSize = 16

func ownFile(own map[string]string) *media.FileRef {
	return &media.FileRef{SHA256: own["file"], Size: fileSize, Type: media.TypePNG, Name: "a.png"}
}

// whole is a body that gets a call past its first checks.
func whole(call string, ty reflect.Type, own map[string]string) map[string]any {
	body := bodies[call]
	if body == nil {
		return basic(ty, own)
	}
	b, err := json.Marshal(body(own))
	if err != nil {
		panic(err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}

// over puts the field at of m into base, with what m has around it.
func over(base, m map[string]any, at string) map[string]any {
	name, rest, _ := strings.Cut(strings.TrimPrefix(at, "."), ".")
	name = strings.TrimSuffix(strings.TrimSuffix(name, "[]"), "{}")
	was, had := base[name].(map[string]any)
	if now, ok := m[name].(map[string]any); ok && had && rest != "" {
		base[name] = over(was, now, rest)
		return base
	}
	base[name] = m[name]
	return base
}

// plausible are values that get a call past its first checks, by the name of
// the field; one that starts with "the " is the caller's own thing.
var plausible = map[string]string{"kind": "note", "scope": "machine", "send_id": "send-0001", "retry_id": "r-0001", "text": "hi", "title": "Trip",
	"body": "x", "rule": "agents", "status": "archived", "to": "@bao", "reason": "other", "sha256": "the file", "name": "n", "email": "r@example.com", "details": "d",
	"agent": "claude-code", "subject_id": "the machine", "artifact_id": "the page", "post_id": "the post", "question_id": "the question",
	"level": "none", "audience": "person"}

// basic is a body with every plausible field of ty.
func basic(ty reflect.Type, own map[string]string) map[string]any {
	m := map[string]any{}
	if ty == reflect.TypeFor[media.FileRef]() || ty == reflect.TypeFor[media.DrawingImage]() {
		return map[string]any{"sha256": own["file"], "size": fileSize, "type": media.TypePNG, "name": "a.png"}
	}
	if ty.Kind() != reflect.Struct {
		return m
	}
	for name, f := range jsonFields(ty) {
		v, ok := plausible[name]
		if !ok || f.Kind() != reflect.String {
			continue
		}
		if kind, mine := strings.CutPrefix(v, "the "); mine {
			v = own[kind]
		}
		m[name] = v
	}
	return m
}

// leaves are the bodies of a call that hold mark in one text field each, by
// the path of the field.
func leaves(ty reflect.Type, mark string, own map[string]string) map[string]any {
	out := map[string]any{}
	for ty.Kind() == reflect.Pointer {
		ty = ty.Elem()
	}
	switch ty.Kind() {
	case reflect.String:
		out[""] = mark
	case reflect.Slice:
		for at, v := range leaves(ty.Elem(), mark, own) {
			out["[]"+at] = []any{v}
		}
	case reflect.Map:
		for at, v := range leaves(ty.Elem(), mark, own) {
			out["{}"+at] = map[string]any{"x": v}
		}
	case reflect.Struct:
		for name, f := range jsonFields(ty) {
			for at, v := range leaves(f, mark, own) {
				m := basic(ty, own)
				m[name] = v
				if ty == reflect.TypeFor[media.FileRef]() && name == "block" && strings.HasPrefix(at, ".pictures") {
					m["type"], m["name"] = media.TypeHTML, "numbers.html"
					block := v.(map[string]any)
					block["name"], block["version"], block["data"] = "weekly-numbers", 1, map[string]any{}
				}
				out["."+name+at] = m
			}
		}
	default:
	}
	return out
}

func jsonFields(ty reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for i := range ty.NumField() {
		f := ty.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" {
			maps.Copy(out, jsonFields(f.Type))
		} else if name != "" && name != "-" && f.Type != reflect.TypeFor[json.RawMessage]() {
			out[name] = f.Type
		}
	}
	return out
}

var (
	someID   = regexp.MustCompile(`(?i)\b[a-z]+_[a-z0-9]{12,}\b`)
	someHash = regexp.MustCompile(`(?i)\b([0-9a-f]{64}|[0-9a-f]{12})\b`) // also as an error shortens it
	someTime = regexp.MustCompile(`\d{10,}`)
	someSize = regexp.MustCompile(`"size":\d+`)                                                                                     // of a file that holds the word
	someReq  = regexp.MustCompile(`"(request_id|attempt|key|secret|token|code|session_key|confirm_url|slug|link|address)":"[^"]*"`) // made anew by each call
)

// theirNames are the profile names of people: the probe gives Eve and Ana new
// ones, which is theirs to do.
// What Chi may still send this hour is left out too: time passes meanwhile.
var theirNames = regexp.MustCompile(`"name":"[^"]*","server"|"left":\{[^}]*\}`)

// plain is an answer without what no two calls share.
func plain(s string) string {
	for _, x := range []*regexp.Regexp{someReq, someHash, someID, someTime, someSize} {
		s = x.ReplaceAllString(s, "")
	}
	return s
}

// madeUp is an id of the same kind that names nothing.
func madeUp(id string) string {
	if media.ValidSHA256(id) {
		return sha(kernel.NewID("x"))
	}
	return kernel.NewID(strings.SplitN(id, "_", 2)[0])
}

// noIDs are places for a word that is no secret, because it is meant to be
// known to everybody on the server, or that the caller makes up.
var noIDs = map[string]string{"people-set.handle": "a handle is taken or free for everybody",
	"copy-link-create.send_id":  "kept for each account, and every other word makes one more link, up to the most allowed",
	"share-link-create.send_id": "made up by the caller, for their own links: each word makes one more, up to the most there may be"}

// filled is a path with the caller's own ids in its places.
func filled(path string, own map[string]string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		switch p {
		case "{id}":
			parts[i] = own[cmp.Or(kindOf[parts[i-2]+"/"+parts[i-1]], kindOf[parts[i-1]])]
			if slices.Contains(parts, "drawing") {
				parts[i] = own["drawing"]
			}
			if parts[len(parts)-1] == "note" {
				parts[i] = own["note"] // no other artifact has a text to read and save
			}
		case "{sha256}":
			parts[i] = own["file"]
			if slices.Contains(parts, "shared") {
				parts[i] = own["received file"]
			}
		}
		if parts[i] == "" && i > 0 {
			parts[i] = "none"
		}
	}
	return strings.Join(parts, "/")
}

func queryOf(fields any) string {
	v := url.Values{}
	if m, ok := fields.(map[string]any); ok {
		for k, x := range m {
			if s, ok := x.(string); ok {
				v.Set(k, s)
			}
		}
	}
	return v.Encode()
}

type fieldProbe struct {
	h       *harness
	group   int
	foreign map[string]string
}

// probe puts every foreign id into this group's places for the caller.
func (f fieldProbe) probe(t *testing.T, who, token string, auths []spec.Auth, own map[string]string) {
	t.Helper()
	tried, place := 0, 0
	for _, e := range spec.Endpoints {
		if !slices.Contains(auths, e.Auth) {
			continue
		}
		for _, p := range slotsOf(e, own) {
			if e.Guard == spec.GuardShared && strings.HasSuffix(p.at, " {id}") {
				continue // open to them: TestEverySharedCallByEverybody
			}
			if who == "eve" && p.at == "add-reply.post_id" {
				continue // she may edit it; ana, who may view, is asked
			}
			if noIDs[p.at] != "" {
				continue
			}
			place++
			if (place-1)%probeGroups != f.group {
				continue
			}
			p.compare(t, f.h, who, token, f.foreign)
			tried += len(f.foreign)
		}
	}
	t.Logf("%s: %d combinations", who, tried)
	if tried == 0 {
		t.Errorf("%s: nothing tried", who)
	}
}

func (p slot) compare(t *testing.T, h *harness, who, token string, foreign map[string]string) {
	t.Helper()
	nones := map[string]string{}
	for kind, id := range foreign {
		prefix, _, _ := strings.Cut(id, "_")
		if media.ValidSHA256(id) {
			prefix = "a hash"
		}
		if _, asked := nones[prefix]; !asked {
			// Asked once before, for what only the first call does.
			p.unhurried(h, t, token, madeUp(id))
			nones[prefix] = p.unhurried(h, t, token, madeUp(id))
		}
		none, theirs := nones[prefix], p.unhurried(h, t, token, id)
		if plain(theirs) != plain(none) {
			t.Errorf("%s: %s with %s\n of the owner: %.400s\n made up:      %.400s", who, p.at, kind, theirs, none)
		}
	}
}

// machineOf pairs a machine with an account.
func (h *harness) machineOf(t *testing.T, owner kernel.OwnerID, name string) string {
	t.Helper()
	start, err := h.Access.PairStart(t.Context(), name, access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Access.PairApprove(t.Context(), owner, start.Code, name); err != nil {
		t.Fatal(err)
	}
	poll, err := h.Access.PairPoll(t.Context(), start.PairID, start.Secret)
	if err != nil {
		t.Fatal(err)
	}
	return poll.MachineKey
}

// things makes one of everything as owner and an agent of theirs.
func (h *harness) things(t *testing.T, owner kernel.OwnerID, token string, actor library.Actor, word string) map[string]string {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ref := h.UploadAs(t, actor, word+".png", media.TypePNG, fmt.Appendf(nil, "%-*s", fileSize, word))
	shown, err := h.Library.Show(t.Context(), actor, library.ShowInput{Title: word + " plan", Summary: word, RetryID: "r1",
		Attachments: []library.AttachmentInput{{File: &ref}}})
	must(err)
	ask, err := h.Library.Ask(t.Context(), actor, library.AskInput{Text: word + " ship it?", PostID: shown.PostID, RetryID: "q1"})
	must(err)
	reply, err := h.Library.AddReply(t.Context(), owner, library.ReplyInput{PostID: shown.PostID, Kind: spec.ReplyNote, Text: word + " nice"})
	must(err)
	sent, err := h.Sharing.Send(t.Context(), owner, shown.ThreadID, sharing.SendInput{To: "@bao"})
	must(err)
	note, _ := h.sharedNote(t, token, word+" note")
	gone, _ := h.sharedNote(t, token, word+" deleted")
	must(h.Library.Delete(t.Context(), owner, gone))
	var d spec.DraftOutput
	h.mustCall(t, "POST", "/api/v1/drafts", token, spec.DraftInput{ArtifactID: note, Title: word + " draft", Body: word + " unfinished"}, &d)
	h.mustCall(t, "POST", "/api/v1/grants", token, spec.GrantInput{ArtifactID: note, Scope: "machine", SubjectID: actor.MachineID}, nil)
	var mute spec.Mute
	h.mustCall(t, "POST", "/api/v1/mutes", token, spec.MuteInput{Scope: "session", SubjectID: actor.SessionID}, &mute)
	var g spec.GrantOutput
	h.mustCall(t, "POST", "/api/v1/grants", token, spec.GrantInput{ArtifactID: note, Scope: "session", SubjectID: actor.SessionID}, &g)
	var key spec.HostKeyOutput
	h.mustCall(t, "POST", "/api/v1/host-keys", token, spec.HostKeyInput{Label: word}, &key)
	var in spec.IncomingCopyOutput
	h.mustCall(t, "POST", "/api/v1/incoming/copies", key.Key, incoming(map[string]string{"incoming copy": kernel.NewID("sc")}), &in)
	var dev spec.DeviceOutput
	h.mustCall(t, "POST", "/api/v1/devices", token, spec.DeviceInput{Provider: "webpush", Token: []byte(`{"endpoint":"https://push.test/` + word + `"}`)}, &dev)
	var host spec.ShareHost
	h.mustCall(t, "POST", "/api/v1/share-hosts/here", token, nil, &host)
	var opening spec.ShareLink
	h.mustCall(t, "POST", "/api/v1/artifacts/"+note+"/links", token, spec.ShareLinkInput{Name: word, Role: spec.RoleView, SendID: "press-" + word}, &opening)
	out := map[string]string{"page": shown.ThreadID, "note": note, "deleted note": gone, "post": shown.PostID, "question": ask.QuestionID, "reply": reply.ReplyID,
		"draft": d.ID, "session": actor.SessionID, "machine": actor.MachineID, "copy": sent.ID, "mute": mute.ID, "host key": key.ID,
		"grant": g.GrantID, "incoming copy": in.ID, "device": dev.DeviceID, "host": host.ID, "file": ref.SHA256, "share link": opening.ID}
	for kind, id := range h.ownIDs(t, token) {
		if strings.HasPrefix(kind, "o ") || slices.Contains(slices.Collect(maps.Values(out)), id) {
			continue // a person's id is no secret: whoever has a profile can be found by their handle
		}
		out["one "+kind] = id
	}
	return out
}

const probeGroups = 4

// Keep each field's warm-up and comparisons together. Groups have separate
// accounts and clocks so a write in one cannot affect another. The enclosing
// subtest waits for every group so the test's time includes all their work.
func parallelFields(t *testing.T, run func(*testing.T, int)) {
	t.Helper()
	t.Parallel()
	t.Run("fields", func(t *testing.T) {
		for group := range probeGroups {
			t.Run(fmt.Sprint(group), func(t *testing.T) {
				t.Parallel()
				run(t, group)
			})
		}
	})
}

// No call, whoever makes it, tells an id of an artifact somebody was let into
// from a made-up one, whichever field or place of the path it is in, and none
// changes anything.
func TestNoFieldOfAnyCallReachesTheOwnersThings(t *testing.T) {
	parallelFields(t, probeGroup)
}

func probeGroup(t *testing.T, group int) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	ana, anaToken := h.Public(t)
	h.Handle(t, ana, "ana")
	h.Person(t, "bao")
	chi, chiToken := h.Person(t, "chi")
	eve, eveToken := h.Person(t, "eve")
	anaKey, anaActor := h.Session(t, h.Machine(t, "ana-box"), "s-1")
	_, chiActor := h.Session(t, h.machineOf(t, chi, "chi-box"), "s-2")
	eveMachine := h.machineOf(t, eve, "eve-box")
	eveKey, eveActor := h.Session(t, eveMachine, "s-3")
	anas := h.thingsWithDrawing(t, ana, anaToken, anaActor, "Ananas")
	chis := h.thingsWithDrawing(t, chi, chiToken, chiActor, "Chicory")
	eves := h.thingsWithDrawing(t, eve, eveToken, eveActor, "Evergreen")
	var hostKey spec.HostKeyOutput
	h.mustCall(t, "POST", "/api/v1/host-keys", eveToken, spec.HostKeyInput{Label: "Eve's server"}, &hostKey)
	h.place(t, chi, chis["page"], ana, librarydomain.RoleView, librarydomain.ShareIn)
	h.place(t, chi, chis["note"], ana, librarydomain.RoleEdit, librarydomain.ShareIn)
	h.place(t, chi, chis["page"], eve, librarydomain.RoleEdit, librarydomain.ShareIn)
	h.place(t, chi, chis["note"], eve, librarydomain.RoleView, librarydomain.ShareIn)
	state := func() string {
		var b strings.Builder
		for _, p := range []string{"/api/v1/threads/" + chis["page"], "/api/v1/threads/" + chis["note"], "/api/v1/artifacts/" + chis["page"] + "/trace",
			"/api/v1/artifacts/" + chis["note"] + "/trace", "/api/v1/library", "/api/v1/drafts", "/api/v1/grants", "/api/v1/mutes", "/api/v1/host-keys",
			"/api/v1/artifacts/" + chis["page"] + "/access", "/api/v1/artifacts/" + chis["page"] + "/sharing", "/api/v1/artifacts/" + chis["page"] + "/copies"} {
			b.WriteString(h.answer(t, http.MethodGet, p, chiToken) + "\n")
		}
		return theirNames.ReplaceAllString(asOf.ReplaceAllString(b.String(), ""), "")
	}
	before := state()
	f := fieldProbe{h, group, chis}
	f.probe(t, "eve", eveToken, []spec.Auth{spec.AuthOwner, spec.AuthAny}, eves)
	f.probe(t, "eve's agent", eveKey, []spec.Auth{spec.AuthSession, spec.AuthAny}, eves)
	f.probe(t, "eve's computer", eveMachine, []spec.Auth{spec.AuthMachine}, eves)
	f.probe(t, "eve's server", hostKey.Key, []spec.Auth{spec.AuthHostKey}, eves)
	f.probe(t, "ana, who runs the server", anaToken, []spec.Auth{spec.AuthOwner, spec.AuthAny}, anas)
	f.probe(t, "ana's agent", anaKey, []spec.Auth{spec.AuthSession, spec.AuthAny}, anas)
	f.probe(t, "nobody", "", []spec.Auth{spec.AuthNone}, eves)
	if after := state(); after != before {
		t.Errorf("Chi's things changed:\n%s\nwere\n%s", after, before)
	}
}

// notReached are the places for an id where the probe above can't show that
// the server looks the id up, by why. One that is looked up may not be here.
var notReached = map[string]string{
	"access-request-wait {id}":    noRequest,
	"access-request-decide {id}":  noRequest,
	"access-request-undo {id}":    noRequest,
	"share-wait {id}":             noRequest,
	"publish-request-decide {id}": noRequest,
	"publish-request-undo {id}":   noRequest,

	"pair-poll {id}":             signingIn,
	"trusted-device-poll {id}":   signingIn,
	"trusted-device-cancel {id}": signingIn,
	"trusted-device-remove {id}": signingIn,
	"connection-status {id}":     signingIn,
	"connection-poll {id}":       signingIn,
	"connection-pending {code}":  signingIn,

	"upload.files[].preview_sha256":          formOnly,
	"incoming-upload.files[].preview_sha256": formOnly,
	"artifact-file-open.file.preview_sha256": formOnly,

	"passkey-login-finish.ceremony_id": signingIn,
	"passkey-add-finish.ceremony_id":   signingIn,
	"passkey-remove {id}":              signingIn,

	"responses-ack.versions[].artifact": silent,
	"archived-seen.rows[].id":           silent,
	"host-key-remove {id}":              silent,

	"person-always-remove {id}":      aPerson,
	"person-unblock {id}":            aPerson,
	"person-take-back {id}":          aPerson,
	"person {id}":                    aPerson,
	"copy-reader-remove {person}":    aPerson,
	"share-person-set {person}":      aPerson,
	"mention-decide {person}":        aPerson,
	"copy-recipient-remove {person}": aPerson,
	"person-always {id}":             aPerson,
	"person-block {id}":              aPerson,

	"incoming-copy.content.post.author.id":                                aCopysOwn,
	"incoming-copy-update.content.post.author.id":                         aCopysOwn,
	"incoming-copy.content.post.id":                                       aCopysOwn,
	"incoming-copy.content.post.made_by.machine":                          aCopysOwn,
	"incoming-copy.content.post.made_by.session_id":                       aCopysOwn,
	"incoming-copy.id":                                                    "the server makes its own id of it and the key, so it names nothing of another key's",
	"incoming-copy.content.post.attachments[].file.preview_sha256":        latePreview,
	"incoming-copy-update.content.post.attachments[].file.preview_sha256": latePreview,
	"incoming-copy.origin.artifact_id":                                    aCopysOwn,
	"incoming-copy-update.id":                                             "the id in the path counts",
	"incoming-copy-update.content.post.id":                                aCopysOwn,
	"incoming-copy-update.content.post.made_by.machine":                   aCopysOwn,
	"incoming-copy-update.content.post.made_by.session_id":                aCopysOwn,
	"incoming-copy-update.origin.artifact_id":                             aCopysOwn,

	"session-key.agent_session_id":      theirName,
	"trusted-device-request.install_id": theirName,

	"send-answers.review.files[].sha256":         "it needs a question that is a review; send-answers.answers[].files[] reaches the same check",
	"send-answers.review.files[].preview_sha256": "it needs a question that is a review; send-answers.answers[].files[] reaches the same check",
	"send-answers.review.post_id":                "it needs a question that is a review; answer.post_id reaches the same check",
	"send-answers.review.session_id":             "it needs a question that is a review; send-answers.answers[].session_id reaches the same check",
	"draft-save.new_id":                          "a new id of the caller's own making: TestTakenIDsAnswerLikeFreeOnes",
	"report-counter {id}":                        "about a copy that was taken down, by whoever has the report's number",
	"account-export-status.id":                   "it answers the same while no export runs",
	"incoming-copy.content.post.attachments[].file.block.pictures[].preview_sha256":        latePreview,
	"incoming-copy-update.content.post.attachments[].file.block.pictures[].preview_sha256": latePreview,
}

func init() {
	// Block pictures are looked up on incoming copies and draft saves. Note edits first require
	// a matching fill. Other calls take no block or only use the outer file.
	for _, at := range []string{
		"add-reply.files[]", "answer.files[]", "artifact-file-open.file", "artifact-upload.files[]", "note-save.files[]",
		"drawing-new.file", "drawing-new.inside[]", "drawing-new.png", "drawing-new.svg", "drawing-new.svg_dark",
		"drawing-pictures.png", "drawing-pictures.svg", "drawing-pictures.svg_dark",
		"drawing-save.file", "drawing-save.inside[]", "drawing-save.png", "drawing-save.svg", "drawing-save.svg_dark",
		"incoming-upload.files[]", "post.attachments[].file", "send-answers.answers[].files[]", "send-answers.comments[].files[]", "send-answers.review.files[]", "upload.files[]",
	} {
		for _, hash := range []string{"sha256", "preview_sha256"} {
			notReached[at+".block.pictures[]."+hash] = "no independent lookup of block pictures here"
		}
	}
}

const (
	noRequest   = "no agent has asked for anything here; what waits for an answer belongs to one account"
	signingIn   = "a sign-in or a connection that waits: whoever started it holds its secret"
	formOnly    = "only the form of a preview's hash is checked here; the file itself is looked up by sha256"
	latePreview = "a preview that never came is no reason to refuse a copy; its link is looked up among the copy owner's files"
	silent      = "it answers {} whatever the id is; that the owner's things stay is checked above"
	aPerson     = "a person's id is no secret, and the probe leaves accounts out"
	theirName   = "the caller's own name for itself; it looks up nothing of anybody else's"
	aCopysOwn   = "part of the text of a copy: stored as it came, never looked up"
)

// somebody new has one thing of every kind, and a copy Bao sent them; token
// signs them in as auth asks.
func (h *harness) somebody(t *testing.T, auth spec.Auth, word string, bao kernel.OwnerID, baoActor library.Actor) (token string, own map[string]string) {
	t.Helper()
	who, token := h.Person(t, word)
	machine := h.machineOf(t, who, word)
	key, actor := h.Session(t, machine, "s-"+word)
	own = h.thingsWithDrawing(t, who, token, actor, word)
	pic := h.UploadAs(t, baoActor, word+".png", media.TypePNG, []byte("from bao "+word))
	out, err := h.Library.Show(t.Context(), baoActor, library.ShowInput{Title: "From Bao", Summary: word, RetryID: word,
		Attachments: []library.AttachmentInput{{File: &pic}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.Sharing.Send(t.Context(), bao, out.ThreadID, sharing.SendInput{To: "@" + word}); err != nil {
		t.Fatal(err)
	}
	var got spec.SharedList
	h.mustCall(t, "GET", "/api/v1/shared", token, nil, &got)
	if len(got.Items) != 1 {
		t.Fatalf("%s got %d copies from Bao, want 1", word, len(got.Items))
	}
	own["received copy"], own["received file"] = got.Items[0].ID, pic.SHA256
	h.mustCall(t, "POST", "/api/v1/shared/"+got.Items[0].ID+"/decide", token, spec.ShareDecisionInput{Decision: spec.ShareAcceptOnce}, nil)
	switch auth {
	case spec.AuthSession:
		return key, own
	case spec.AuthMachine:
		return machine, own
	case spec.AuthNone:
		return "", own
	case spec.AuthHostKey:
		var k spec.HostKeyOutput
		h.mustCall(t, "POST", "/api/v1/host-keys", token, spec.HostKeyInput{Label: "server"}, &k)
		var in spec.IncomingCopyOutput
		h.mustCall(t, "POST", "/api/v1/incoming/copies", k.Key, incoming(map[string]string{"incoming copy": kernel.NewID("sc")}), &in)
		own["incoming copy"] = in.ID // a key reaches only what it made
		return k.Key, own
	case spec.AuthOwner, spec.AuthAny:
	}
	return token, own
}

// The probe proves something only where the server looks the id up: there, one
// of the caller's own things answers in another way than a made-up one. A new
// place for an id has to pass this, or say in notReached why it can't.
func TestTheProbeReachesEveryID(t *testing.T) {
	parallelFields(t, reachGroup)
}

func reachGroup(t *testing.T, group int) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	h.Public(t)
	bao, baoToken := h.Person(t, "bao")
	_, baoActor := h.Session(t, h.machineOf(t, bao, "bao-box"), "s-bao")
	n, seen := 0, map[string]bool{}
	for _, e := range spec.Endpoints {
		if e.Guard == spec.GuardAdmin {
			continue // about the server, not about anybody's things
		}
		for i, p := range slotsOf(e, nil) {
			if !p.id {
				continue
			}
			n++
			seen[p.at] = true
			if (n-1)%probeGroups != group {
				continue
			}
			word := "own" + strings.Repeat("x", n%7) + string(rune('a'+n%26)) + string(rune('a'+n/26))
			h.Clock.Advance(2 * time.Minute) // so many copies an hour
			token, own := h.somebody(t, e.Auth, word, bao, baoActor)
			if e.Name == "shared-comment" || e.Name == "shared-note-save" {
				person := h.accountOf(t, token)
				id, _ := h.sharedNote(t, baoToken, word)
				h.place(t, bao, id, person, spec.RoleEdit, librarydomain.ShareIn)
				if err := h.Store.Permission().SetLevel(t.Context(), person, permissiondomain.LevelEverything, h.Clock.Now()); err != nil {
					t.Fatal(err)
				}
				own["editable original"] = id
			}
			ask := slotsOf(e, own)[i].ask
			reached := slices.ContainsFunc(slices.Sorted(maps.Keys(own)), func(kind string) bool {
				return plain(ask(h, t, token, madeUp(own[kind]))) != plain(ask(h, t, token, own[kind]))
			})
			why, listed := notReached[p.at]
			switch {
			case reached && listed:
				t.Errorf("%s is looked up: take it out of notReached (%s)", p.at, why)
			case !reached && !listed:
				t.Errorf("%s: no id of the caller's own answers otherwise than a made-up one, so the probe proves nothing here: %s", p.at,
					ask(h, t, token, own["page"]))
			}
		}
	}
	for at := range notReached {
		if !seen[at] {
			t.Errorf("notReached has %q, which is no place for an id", at)
		}
	}
}

// ownMarks are the calls that change only the caller's own marks and place:
// whoever may view may make them.
var ownMarks = []string{"member-agents-set", "star", "unstar", "thread-read", "shared-leave", "shared-artifact-report"}

// Somebody who may only view changes nothing but their own marks. A new call
// that changes the artifact has to refuse them.
func TestSomebodyWhoMayViewChangesNothing(t *testing.T) {
	h := newHarnessWith(t, func(d *httpapi.Deps) { d.Clock = &hurriedClock{} })
	h.Public(t)
	chi, chiToken := h.Person(t, "chi")
	eve, eveToken := h.Person(t, "eve")
	note, file := h.sharedNote(t, chiToken, "Trip")
	h.place(t, chi, note, eve, librarydomain.RoleView, librarydomain.ShareIn)
	for _, e := range spec.Endpoints {
		if e.Guard != spec.GuardShared || e.Method == http.MethodGet || slices.Contains(ownMarks, e.Name) || whoEdits[e.Name].call != "" { // those: TestWhoWritesInAnArtifact
			continue
		}
		if got := h.answer(t, e.Method, strings.NewReplacer("{id}", note, "{sha256}", file).Replace(e.Path), eveToken); !strings.HasPrefix(got, "403") && !strings.HasPrefix(got, "404") {
			t.Errorf("%s by somebody who may view: %s", e.Name, got)
		}
	}
}
