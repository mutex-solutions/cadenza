package dataset

import (
	"context"
	"fmt"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type builder struct {
	s        *services
	c        *content
	m        *Manifest
	owner    kernel.OwnerID
	machines []*accessdomain.Principal // one per Manifest.Machines entry
	actors   []library.Actor           // one per Manifest.Sessions entry
	people   []person                  // who sends the owner copies
	received int                       // artifacts received so far
}

// Build fills an empty store with the library described by shape and returns
// its manifest.
func Build(ctx context.Context, st Store, shape Shape) (Manifest, error) {
	began := time.Now()
	digest, err := sqlstore.SchemaDigest()
	if err != nil {
		return Manifest{}, err
	}
	b := &builder{s: wire(st), c: newContent(shape.Seed, max(10, shape.Artifacts/3)),
		m: &Manifest{Generator: GeneratorVersion, Schema: digest, Shape: shape}}
	if err := b.setupOwner(ctx); err != nil {
		return Manifest{}, fmt.Errorf("owner: %w", err)
	}
	if err := b.c.loadTemplates(ctx, b.s, b.owner); err != nil {
		return Manifest{}, err
	}
	for i := range shape.Machines {
		if err := b.pairMachine(ctx, i); err != nil {
			return Manifest{}, fmt.Errorf("machine %d: %w", i, err)
		}
	}
	if err := b.meetPeople(ctx); err != nil {
		return Manifest{}, fmt.Errorf("people: %w", err)
	}
	for i := range shape.Artifacts {
		if err := b.artifact(ctx, i); err != nil {
			return Manifest{}, fmt.Errorf("artifact %d: %w", i, err)
		}
		if err := b.receiveUntil(ctx, (i+1)*shape.Received/shape.Artifacts); err != nil {
			return Manifest{}, err
		}
	}
	b.m.Files = b.usedFiles(ctx, sampleFiles)
	b.m.Counts.Files = len(b.s.blobs.sizes)
	b.m.BuildSeconds = time.Since(began).Seconds()
	return *b.m, nil
}

func (b *builder) usedFiles(ctx context.Context, n int) []media.FileRef {
	var out []media.FileRef
	for _, f := range b.c.files {
		if _, ok, _ := b.s.blobs.Stat(ctx, f.SHA256); ok && len(out) < n {
			out = append(out, f)
		}
	}
	return out
}

func (b *builder) setupOwner(ctx context.Context) error {
	if err := b.s.access.Setup(ctx, Password); err != nil {
		return err
	}
	g, _, err := b.s.signin.PasswordLogin(ctx, access.Client{}, Password)
	if err != nil {
		return err
	}
	p, err := b.s.access.Authenticate(ctx, g.Token)
	if err != nil {
		return err
	}
	b.owner = p.Owner
	return nil
}

// pairMachine pairs machine i the way `cadenza login` does and starts its
// agent sessions.
func (b *builder) pairMachine(ctx context.Context, i int) error {
	name := MachineName(i)
	start, err := b.s.access.PairStart(ctx, name, access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		return err
	}
	if _, err := b.s.access.PairApprove(ctx, b.owner, start.Code, name); err != nil {
		return err
	}
	poll, err := b.s.access.PairPoll(ctx, start.PairID, start.Secret)
	if err != nil {
		return err
	}
	b.m.Machines = append(b.m.Machines, Machine{Name: name, Key: poll.MachineKey})
	machine, err := b.s.access.Authenticate(ctx, poll.MachineKey)
	if err != nil {
		return err
	}
	b.machines = append(b.machines, machine)
	for j := range b.m.Shape.SessionsPerMachine {
		b.m.Sessions = append(b.m.Sessions, Session{Machine: i, Agent: b.c.pick(agents), External: fmt.Sprintf("bench-%d-%d", i, j)})
		a, err := b.startSession(ctx, len(b.m.Sessions)-1)
		if err != nil {
			return err
		}
		b.actors = append(b.actors, a)
	}
	return nil
}

// startSession gives session sess a new key, as when its agent goes on after
// a break: a key nobody uses for a week ends, and nothing is sent to it then.
func (b *builder) startSession(ctx context.Context, sess int) (library.Actor, error) {
	s := b.m.Sessions[sess]
	out, err := b.s.access.MintSessionKey(ctx, b.machines[s.Machine], access.SessionKeyInput{Agent: s.Agent, AgentSessionID: s.External,
		Cwd: fmt.Sprintf("/home/dev/project-%d", sess%b.m.Shape.SessionsPerMachine)})
	if err != nil {
		return library.Actor{}, err
	}
	p, err := b.s.access.Authenticate(ctx, out.SessionKey)
	if err != nil {
		return library.Actor{}, err
	}
	return library.Actor{Owner: p.Owner, SessionID: p.SessionID, MachineID: p.MachineID, MachineName: p.MachineName, Agent: p.Agent}, nil
}

// post is agent a posting in with generated attachments. Its files count as
// its own uploads, as when an agent uploads bytes it made, so a file that
// many sessions post is usable by each (agents may post only files they
// uploaded or can read).
func (b *builder) post(ctx context.Context, a library.Actor, in library.ShowInput) (library.ShowOutput, error) {
	in.Attachments = b.c.attachments(b.s.blobs)
	for _, at := range in.Attachments {
		if at.File == nil {
			continue
		}
		now := b.s.clock.Now()
		uploadID := kernel.NewID("u")
		if err := b.s.files.GrantUpload(ctx, a.Owner, at.File.SHA256, files.Grant{Size: at.File.Size, UploadID: uploadID, SessionID: a.SessionID},
			now, now.Add(-files.UploadGrantTTL)); err != nil {
			return library.ShowOutput{}, err
		}
		b.s.blobs.prove(at.File.SHA256, uploadID)
		if err := b.s.files.RecordUpload(ctx, a.Owner, at.File.SHA256, a.SessionID, now); err != nil {
			return library.ShowOutput{}, err
		}
	}
	return b.s.library.Show(ctx, a, in)
}

// artifact makes thread i: its versions, the conversation on it and how it ended.
func (b *builder) artifact(ctx context.Context, i int) error {
	sess := b.c.rng.IntN(len(b.actors))
	b.s.clock.Advance(time.Duration(1+b.c.rng.IntN(20)) * time.Minute)
	a, err := b.startSession(ctx, sess)
	if err != nil {
		return err
	}
	first, err := b.post(ctx, a, library.ShowInput{NewThread: true, Title: b.c.title(i), Summary: b.c.summary(),
		RetryID: fmt.Sprintf("a%d-p0", i)})
	if err != nil {
		return err
	}
	posts := []string{first.PostID}
	for j := range b.c.extraPosts() {
		b.s.clock.Advance(time.Duration(1+b.c.rng.IntN(10)) * time.Minute)
		out, err := b.post(ctx, a, library.ShowInput{ThreadID: first.ThreadID, Title: fmt.Sprintf("Round %d", j+2),
			Summary: b.c.summary(), RetryID: fmt.Sprintf("a%d-p%d", i, j+1)})
		if err != nil {
			return err
		}
		posts = append(posts, out.PostID)
	}
	b.m.Counts.Threads++
	b.m.Counts.Posts += len(posts)
	if err := b.converse(ctx, i, sess, first.ThreadID, posts); err != nil {
		return err
	}
	if len(b.m.Threads) < sampleThreads {
		b.m.Threads = append(b.m.Threads, ThreadRef{ID: first.ThreadID, Session: sess, Posts: posts})
	}
	return b.finish(ctx, a, first.ThreadID, posts[len(posts)-1])
}

// MachineName is the name of machine i (from 0) in every library.
func MachineName(i int) string { return fmt.Sprintf("vm-%02d", i+1) }
