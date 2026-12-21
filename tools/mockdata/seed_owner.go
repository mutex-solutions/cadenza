package main

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// readersInput is who can read one of the owner's artifacts, with machine
// keys turned into server ids.
func readersInput(r *Readers, machineIDs map[string]string) spec.ArtifactAccessInput {
	if r == nil {
		return spec.ArtifactAccessInput{Rule: spec.RuleFollow}
	}
	in := spec.ArtifactAccessInput{Rule: r.Rule, Hidden: r.Hidden}
	if r.Machine != "" {
		in.MachineID = machineIDs[r.Machine]
	}
	return in
}

// uploadInput is the call that makes an upload artifact from stored files.
func uploadInput(u Upload, refs []media.FileRef, machineIDs map[string]string) spec.UploadArtifactInput {
	rd := readersInput(u.Readers, machineIDs)
	return spec.UploadArtifactInput{Title: u.Title, Files: refs, RetryID: "mockdata-" + u.Key, Rule: rd.Rule, MachineID: rd.MachineID, Hidden: rd.Hidden}
}

// canvasBody adds the canvas's files to a version's Markdown when it doesn't
// mention them, so they show in the reading view.
func canvasBody(body string, files []string) string {
	for _, f := range files {
		if !strings.Contains(body, "("+f+")") {
			body += "\n\n![" + f + "](" + f + ")"
		}
	}
	return body
}

// ownArtifacts makes the owner's uploads and canvases.
func (s *seeder) ownArtifacts(ctx context.Context) error {
	for _, u := range s.world.Uploads {
		owner, err := s.ownerOn(ctx, u.Client)
		if err != nil {
			return err
		}
		refs, err := owner.upload(ctx, u.Files)
		if err != nil {
			return fmt.Errorf("upload %s: %w", u.Key, err)
		}
		var out spec.PublishOutput
		if err := owner.do(ctx, request{"POST", "/artifacts/uploads", uploadInput(u, refs, s.machineIDs)}, &out); err != nil {
			return fmt.Errorf("upload %s: %w", u.Key, err)
		}
		s.result.Artifacts[u.Key] = out.ArtifactID
		if err := s.ownState(ctx, out.ArtifactID, u.Star, u.Archived, u.Unpublished); err != nil {
			return err
		}
	}
	for _, c := range s.world.Canvases {
		if err := s.canvas(ctx, c); err != nil {
			return fmt.Errorf("canvas %s: %w", c.Key, err)
		}
	}
	return nil
}

func (s *seeder) canvas(ctx context.Context, c Canvas) error {
	owner, err := s.ownerOn(ctx, c.Client)
	if err != nil {
		return err
	}
	refs, err := owner.upload(ctx, c.Files)
	if err != nil {
		return err
	}
	id := ""
	for _, body := range c.Versions {
		var d spec.DraftOutput
		in := spec.DraftInput{ArtifactID: id, Title: c.Title, Body: canvasBody(body, c.Files), Files: refs}
		if err := owner.do(ctx, request{"POST", "/drafts", in}, &d); err != nil {
			return err
		}
		var pub spec.PublishOutput
		if err := s.owner.do(ctx, request{"POST", "/drafts/" + d.ID + "/publish", nil}, &pub); err != nil {
			return err
		}
		id = pub.ArtifactID
	}
	s.result.Artifacts[c.Key] = id
	if c.Readers != nil {
		if err := s.owner.do(ctx, request{"POST", "/artifacts/" + id + "/access", readersInput(c.Readers, s.machineIDs)}, nil); err != nil {
			return err
		}
	}
	if c.Draft != "" {
		in := spec.DraftInput{ArtifactID: id, Title: c.Title, Body: canvasBody(c.Draft, c.Files), Files: refs}
		if err := owner.do(ctx, request{"POST", "/drafts", in}, nil); err != nil {
			return err
		}
	}
	return s.ownState(ctx, id, c.Star, false, false)
}

func (s *seeder) ownState(ctx context.Context, id string, star, archived, unpublished bool) error {
	if archived {
		if err := s.owner.do(ctx, request{"POST", "/threads/" + id + "/status", spec.ThreadStatusInput{Status: "archived"}}, nil); err != nil {
			return err
		}
	}
	if unpublished {
		if err := s.owner.do(ctx, request{"POST", "/artifacts/" + id + "/unpublish", nil}, nil); err != nil {
			return err
		}
	}
	return s.markArtifact(ctx, id, star, false)
}

// access: agents asking to read, the owner's answers, grants and mutes.
func (s *seeder) access(ctx context.Context) error {
	for _, r := range s.world.AccessRequests {
		if err := s.accessRequest(ctx, r); err != nil {
			return err
		}
	}
	for _, g := range s.world.Grants {
		id, err := s.artifactID(g.Artifact)
		if err != nil {
			return err
		}
		scope, subject := s.subject(ctx, g.Subject)
		if err := s.owner.do(ctx, request{"POST", "/grants", spec.GrantInput{ArtifactID: id, Scope: scope, SubjectID: subject}}, nil); err != nil {
			return err
		}
	}
	for _, m := range s.world.Mutes {
		scope, subject := s.subject(ctx, m)
		if err := s.owner.do(ctx, request{"POST", "/mutes", spec.MuteInput{Scope: scope, SubjectID: subject}}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) accessRequest(ctx context.Context, r AccessRequest) error {
	id, err := s.artifactID(r.Artifact)
	if err != nil {
		return err
	}
	sess := s.sessions[r.Session]
	m := s.machines[sess.Machine]
	stdout, code := m.run(ctx, &sess, nil, "open", id, "--reason", r.Reason)
	if code != 2 { // 2: waiting for the owner; 0: it could read it already
		s.skip("access request %s -> %s: cadenza open exited %d (%s)", r.Session, r.Artifact, code, lastLines(stdout, 1))
		return nil
	}
	if r.Decision == "" {
		return nil
	}
	var list spec.AccessRequestList
	if err := s.owner.do(ctx, request{"GET", "/access-requests", nil}, &list); err != nil {
		return err
	}
	for _, q := range list.Requests {
		if q.ArtifactID == id && q.MachineID == s.machineIDs[sess.Machine] {
			return s.owner.do(ctx, request{"POST", "/access-requests/" + q.ID + "/decide", spec.DecideInput{Decision: r.Decision}}, nil)
		}
	}
	s.skip("access request %s -> %s: not in the list", r.Session, r.Artifact)
	return nil
}

// subject is a grant's or mute's scope and server id. A session's id comes
// from the server's session list, matched by machine and agent.
func (s *seeder) subject(ctx context.Context, sub Subject) (string, string) {
	if sub.Machine != "" {
		return spec.ScopeMachine, s.machineIDs[sub.Machine]
	}
	se := s.sessions[sub.Session]
	var list spec.SessionList
	if err := s.owner.do(ctx, request{"GET", "/sessions", nil}, &list); err == nil {
		for _, x := range list.Sessions {
			if x.MachineID == s.machineIDs[se.Machine] && x.Agent == se.Agent && strings.HasSuffix(x.Cwd, sessionDir(se)) {
				return spec.ScopeSession, x.ID
			}
		}
	}
	return spec.ScopeSession, ""
}

// devices registers notification devices, device requests and test notifications.
func (s *seeder) devices(ctx context.Context) error {
	for i, d := range s.world.Devices {
		in := spec.DeviceInput{Provider: "webpush", Name: d.Name, Token: webPushToken(i)}
		if err := s.owner.do(ctx, request{"POST", "/devices", in}, nil); err != nil {
			return err
		}
	}
	anon := newAPI(s.base, "")
	for _, name := range s.world.DeviceRequests {
		if err := anon.do(ctx, request{"POST", "/trusted-devices/requests", spec.DeviceRequestInput{Name: name}}, nil); err != nil {
			s.skip("device request %q: %v", name, err)
		}
	}
	for range s.world.TestNotifications {
		// These devices can't receive anything, so the server answers 503
		// "no device received it" and logs each try: that is the point.
		err := s.owner.do(ctx, request{"POST", "/notifications/test", nil}, nil)
		if err != nil && !strings.Contains(err.Error(), ": 503 ") {
			s.skip("test notification: %v", err)
			break
		}
	}
	return nil
}

// mockP256DH is a fresh P-256 public key, the shape a browser's
// subscription carries; nothing ever encrypts to it.
func mockP256DH() string {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes())
}

// webPushToken is a web push subscription nothing can deliver to: the
// endpoint is this computer, which the server refuses to call.
func webPushToken(i int) json.RawMessage {
	sub := map[string]any{
		"endpoint": fmt.Sprintf("https://127.0.0.1:9/push/mock-%d", i),
		"keys": map[string]string{
			"p256dh": mockP256DH(),
			"auth":   base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("mock-auth-%04d", i))),
		},
	}
	b, _ := json.Marshal(sub)
	return b
}
