package sharing_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

type afterActivityCheck struct {
	sharing.Artifacts
	after func()
}

func (a *afterActivityCheck) CheckRead(ctx context.Context, actor library.Actor, id string) error {
	err := a.Artifacts.CheckRead(ctx, actor, id)
	if err == nil && a.after != nil {
		fn := a.after
		a.after = nil
		fn()
	}
	return err
}

func TestAgentArtifactActivityUsesOneReadableSnapshot(t *testing.T) {
	for _, what := range []string{"people", "trace"} {
		t.Run(what, func(t *testing.T) {
			f := setup(t)
			_, reader := f.Session(t, f.Machine(t, "reader"), "reader")
			_, err := f.Permission.SetLevel(ctx, f.ana, permissiondomain.LevelAllAgents)
			must(t, err)
			// Commit both changes between the permission read and the activity read.
			a := &afterActivityCheck{Artifacts: f.Library, after: func() {
				_, err := f.Permission.SetLevel(ctx, f.ana, permissiondomain.LevelOwnWork)
				must(t, err)
				if f.Library.CheckRead(ctx, reader, f.artifact) == nil {
					t.Fatal("reader retained access")
				}
				f.gives(t, "@bao", "view")
				f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
			}}
			s := sharing.NewService(sharing.Deps{Artifacts: a, Store: f.Store.Sharing(), Clock: f.Clock})
			if what == "people" {
				people, err := s.AgentPeople(ctx, reader, f.artifact)
				if kernel.Is(err, kernel.KindNotFound) {
					return
				}
				must(t, err)
				for _, p := range people {
					if p.Handle == "bao" {
						t.Fatal("returned a person who joined after access ended")
					}
				}
				return
			}
			page, err := s.AgentTrace(ctx, reader, f.artifact, 0, 0)
			if kernel.Is(err, kernel.KindNotFound) {
				return
			}
			must(t, err)
			for _, line := range page.Lines {
				if line.Person != nil && line.Person.Handle == "bao" || line.About != nil && line.About.Handle == "bao" {
					t.Fatalf("returned %s after access ended", line.Action)
				}
			}
		})
	}
}
