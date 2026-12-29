package harness

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// eventsBehind is how far behind the latest event a catching-up client is.
const eventsBehind = 100

// readActions are the owner's reads: the library, an artifact, files, events.
// Expected load: the owner's web app and phone browsing a busy library.
func readActions() []Action {
	return []Action{
		{Name: "library", Endpoint: "threads", Rate: 0.5, Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/threads", Token: w.owner}
		}},
		{Name: "library-archived", Endpoint: "threads", Rate: 0.1, Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/threads?archived=1", Token: w.owner}
		}},
		{Name: "thread-view", Endpoint: "thread-view", Rate: 2, Call: func(w *World, i int) Call {
			return Call{Method: "GET", Path: "/api/v1/threads/" + w.thread(i).ID, Token: w.owner}
		}},
		{Name: "thread-read", Endpoint: "thread-read", Rate: 0.5, Setup: readOnce, Call: readThread},
		{Name: "thread-status", Endpoint: "thread-status", Setup: latestFixturePosts, Call: func(w *World, i int) Call {
			f := w.fixtureFor(i)
			return Call{Method: "POST", Path: "/api/v1/threads/" + f.id + "/status", Token: w.owner,
				Body: spec.ThreadStatusInput{Status: spec.ThreadApproved, PostID: w.latestPosts[f.id]}}
		}},
		{Name: "file-url", Endpoint: "file-url", Rate: 2, Call: func(w *World, i int) Call {
			return Call{Method: "GET", Path: "/api/v1/files/" + w.m.Files[i%len(w.m.Files)].SHA256, Token: w.owner}
		}},
		agentAction("upload", "upload", 0.5, uploadCall),
		{Name: "events", Endpoint: "events", Rate: 1, Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: fmt.Sprintf("/api/v1/events?after=%d", max(0, w.latest-eventsBehind)), Token: w.owner}
		}},
		{Name: "catalog", Endpoint: "catalog", Rate: 0.1, Call: func(w *World, _ int) Call { return Call{Method: "GET", Path: "/api/v1/catalog", Token: w.owner} }},
		{Name: "catalog-item", Endpoint: "catalog-item", Rate: 0.1, Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/catalog/template/progress", Token: w.owner}
		}},
		{Name: "templates", Endpoint: "templates", Rate: 0.1, Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/templates", Token: w.owner}
		}},
		{Name: "template", Endpoint: "template", Rate: 0.1, Call: func(w *World, _ int) Call {
			return Call{Method: "GET", Path: "/api/v1/templates/progress", Token: w.owner}
		}},
		ownerGet("machines", "/api/v1/machines", 0.1),
		ownerGet("sessions", "/api/v1/sessions", 0.1),
		ownerGet("devices", "/api/v1/devices", 0),
		ownerGet("notifications", "/api/v1/notifications", 0),
		ownerGet("push-config", "/api/v1/push/config", 0),
		ownerGet("me", "/api/v1/me", 0.5),
		ownerGet("server-mode", "/api/v1/server/mode", 0),
		ownerGet("usage", "/api/v1/account/usage", 0.05),
		ownerGet("accounts", "/api/v1/accounts", 0),
		ownerGet("invites", "/api/v1/invites", 0),
		ownerGet("account-reports", "/api/v1/admin/reports", 0),
		ownerGet("admin-log", "/api/v1/admin/log", 0),
		{Name: "version", Endpoint: "version", Rate: 0.2, Call: func(*World, int) Call {
			return Call{Method: "GET", Path: "/api/v1/version"}
		}},
	}
}

func ownerGet(endpoint, path string, rate float64) Action {
	return Action{Name: endpoint, Endpoint: endpoint, Rate: rate, Call: func(w *World, _ int) Call {
		return Call{Method: "GET", Path: path, Token: w.owner}
	}}
}

func readThread(w *World, i int) Call {
	return Call{Method: "POST", Path: "/api/v1/threads/" + w.thread(i).ID + "/read", Token: w.owner}
}

// readOnce reads the artifacts the next n calls read. The first read of an
// unread artifact also tells the owner's other devices; the calls measure the
// read of what is read already, which costs the same in a small library and
// a large one.
func readOnce(ctx context.Context, w *World, n int) error {
	for i := range n {
		if _, err := w.c.Do(ctx, readThread(w, i), nil); err != nil {
			return err
		}
	}
	return nil
}

// latestFixturePosts learns each fixture's latest round after earlier
// actions have posted to them, so thread-status approves a real round.
func latestFixturePosts(ctx context.Context, w *World, _ int) error {
	w.latestPosts = make(map[string]string)
	for _, f := range w.fixtures {
		var v spec.ThreadView
		if _, err := w.c.Do(ctx, Call{Method: "GET", Path: "/api/v1/threads/" + f.id, Token: w.owner}, &v); err != nil {
			return err
		}
		if len(v.Posts) == 0 {
			return fmt.Errorf("fixture %s has no posts", f.id)
		}
		w.latestPosts[f.id] = v.Posts[len(v.Posts)-1].ID
	}
	return nil
}

// uploadCall asks about three files, as `cadenza post` does before uploading:
// two the server has and one it does not.
func uploadCall(w *World, a agent, _ string, i int) Call {
	files := w.m.Files
	fresh := media.FileRef{SHA256: fmt.Sprintf("%064x", w.seq.Add(1)), Size: 4096, Type: media.TypePNG, Name: "shot.png"}
	refs := []media.FileRef{files[i%len(files)], files[(i+1)%len(files)], fresh}
	return Call{Method: "POST", Path: "/api/v1/uploads", Token: a.key, Body: spec.UploadRequest{Files: refs}}
}
