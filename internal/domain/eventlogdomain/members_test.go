package eventlogdomain_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
)

// forMembers is what other people on an artifact are told of each kind of
// event: the kind they get, "" for nothing.
var forMembers = map[string]string{
	"thread.status": "thread.status", "thread.ready": "thread.ready", "post.added": "post.added",
	"question.asked": "question.asked", "question.changed": "question.changed",
	"reply.added": "reply.added", "reply.delivered": "reply.delivered", "reply.taken_back": "reply.taken_back",
	"reply.agent_replied": "reply.agent_replied", "artifact.published": "artifact.published", "artifact.renamed": "artifact.renamed",
	"artifact.deleted": "shared.changed", // gone, as if they had been removed
	// Nobody else is on a new artifact, nor on one that comes back.
	"thread.created": "", "artifact.restored": "",
	// The owner's own: what agents may do, drafts, stars, devices, computers, copies.
	"artifact.unpublished": "", "draft.changed": "", "star.changed": "", "device.changed": "", "device.signed_in": "", "machine.changed": "",
	"access.level": "", "access.changed": "", "access.granted": "", "access.revoked": "", "access.requested": "", "access.decided": "",
	"copy.shared": "", "copy.published": "", "publish.requested": "", "copy.taken_down": "",
	"shared.changed": "", "sharing.changed": "",
}

// kindsInSource are the kinds of events the package names, also ones added
// later.
func kindsInSource(t *testing.T) []string {
	t.Helper()
	var kinds []string
	for _, file := range []string{"names.go", "members.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			v, ok := n.(*ast.ValueSpec)
			if ok && len(v.Values) == 1 && strings.HasPrefix(v.Names[0].Name, "Event") {
				kind, err := strconv.Unquote(v.Values[0].(*ast.BasicLit).Value)
				if err != nil {
					t.Fatal(err)
				}
				kinds = append(kinds, kind)
			}
			return true
		})
	}
	return kinds
}

// Every kind of event is decided.
func TestWhatMembersAreTold(t *testing.T) {
	kinds := kindsInSource(t)
	if len(kinds) != len(forMembers) {
		t.Errorf("%d kinds in the source, %d decided", len(kinds), len(forMembers))
	}
	for _, kind := range kinds {
		want, decided := forMembers[kind]
		if !decided {
			t.Errorf("%s: say in forMembers whether other people on the artifact are told of it", kind)
		}
		e := eventlogdomain.Event{Seq: 7, Owner: "o_1", Kind: kind, ThreadID: "t_1", RefID: "x_1", SessionID: "s_1"}
		got, told := e.ForMembers()
		if told != (want != "") || told && got.Kind != want {
			t.Errorf("%s: told %v as %q, want %q", kind, told, got.Kind, want)
		}
		if told && (got.SessionID != "" || got.Owner != "" || got.Seq != 0 || got.ThreadID != "t_1") {
			t.Errorf("%s: %+v", kind, got)
		}
	}
}

func TestWhatMembersAreNotToldOfAnEvent(t *testing.T) {
	again := eventlogdomain.Event{Kind: eventlogdomain.EventArtifactPublished, ThreadID: "t_1", RefID: "t_1"}
	if _, told := again.ForMembers(); told {
		t.Error("that agents may see the artifact again is the owner's own")
	}
	read := eventlogdomain.Event{Kind: eventlogdomain.EventReplyDelivered, ThreadID: "t_1", RefID: "4711"}
	if m, _ := read.ForMembers(); m.RefID != "replies" {
		t.Errorf("how far an agent has read is the owner's own: %+v", m)
	}
	if _, told := (eventlogdomain.Event{Kind: eventlogdomain.EventPostAdded}).ForMembers(); told {
		t.Error("an event about no artifact is for its owner only")
	}
}
