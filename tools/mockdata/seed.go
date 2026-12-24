package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// seeder loads one world into one running server.
type seeder struct {
	world *World
	base  string // the server's URL
	owner *api
	// The owner signed in from other phones and browsers, by name.
	clients  map[string]*api
	password string
	work     string  // machines' homes and configs
	mail     mailbox // nil: members can't sign up
	log      io.Writer
	result   Result

	machines   map[string]*machine // by world key
	machineIDs map[string]string   // world key -> server id
	sessions   map[string]Session
	posts      map[string]string // artifact key -> latest post id
	hosts      map[string]string // share host key -> server id
	members    map[string]*api
}

// Result is what a seed made: server ids for the world's keys, and what it skipped.
type Result struct {
	Server    string            `json:"server"`
	Password  string            `json:"owner_password,omitempty"`
	Machines  map[string]string `json:"machines"`
	Artifacts map[string]string `json:"artifacts"`
	Questions map[string]string `json:"questions"`
	Members   map[string]string `json:"members,omitempty"`
	Skipped   []string          `json:"skipped,omitempty"`
}

// seedOptions say how to reach and sign in to the server.
type seedOptions struct {
	Server   string
	Password string // the owner's; empty on a fresh server: the seed sets one up
	Work     string
	Mail     mailbox
	Log      io.Writer
}

func seed(ctx context.Context, w *World, o seedOptions) (*Result, error) {
	s := &seeder{world: w, base: strings.TrimRight(o.Server, "/"), work: o.Work, mail: o.Mail, log: o.Log,
		machines: map[string]*machine{}, machineIDs: map[string]string{}, sessions: map[string]Session{},
		posts: map[string]string{}, hosts: map[string]string{}, members: map[string]*api{}, clients: map[string]*api{}}
	if s.log == nil {
		s.log = io.Discard
	}
	s.result = Result{Server: s.base, Machines: map[string]string{}, Artifacts: map[string]string{}, Questions: map[string]string{}, Members: map[string]string{}}
	steps := []struct {
		name string
		run  func(context.Context) error
	}{
		{"sign in", func(ctx context.Context) error { return s.signIn(ctx, o.Password) }},
		{"settings", s.settings},
		{"members", s.signUpMembers},
		{"machines", s.pairMachines},
		{"agent artifacts", s.postArtifacts},
		{"uploads and canvases", s.ownArtifacts},
		{"access", s.access},
		{"share hosts and copies", s.shares},
		{"received shares", s.received},
		{"accounts", s.accounts},
		{"devices", s.devices},
		{"finish", s.finish},
	}
	for _, st := range steps {
		fmt.Fprintf(s.log, "mockdata: %s\n", st.name)
		if err := st.run(ctx); err != nil {
			return &s.result, fmt.Errorf("%s: %w", st.name, err)
		}
	}
	return &s.result, nil
}

func (s *seeder) skip(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	s.result.Skipped = append(s.result.Skipped, msg)
	fmt.Fprintln(s.log, "mockdata: skipped:", msg)
}

// signIn logs in with the owner password, or sets the owner up on a fresh server.
func (s *seeder) signIn(ctx context.Context, password string) error {
	anon := newAPI(s.base, "")
	var v spec.Version
	if err := anon.do(ctx, request{"GET", "/version", nil}, &v); err != nil {
		return err
	}
	var out spec.LoginOutput
	if v.SetupNeeded {
		if password == "" {
			password = randomPassword()
		}
		in := spec.SetupInput{Password: password, AcceptTerms: v.Legal.TermsVersion}
		if err := anon.do(ctx, request{"POST", "/auth/setup", in}, &out); err != nil {
			return fmt.Errorf("owner setup (a Public server, or one on another computer, needs its setup token: set it up first and pass --password): %w", err)
		}
		s.result.Password = password
	} else {
		if password == "" {
			return fmt.Errorf("the server already has an owner: pass --password")
		}
		if err := anon.do(ctx, request{"POST", "/auth/login", spec.LoginInput{Password: password}}, &out); err != nil {
			return err
		}
	}
	if out.Token == "" {
		return fmt.Errorf("no session token (the owner has a passkey: seed a server without one)")
	}
	s.owner, s.password = newAPI(s.base, out.Token), password
	return nil
}

// ownerOn is the owner signed in from the phone or browser with that name,
// so what it uploads is listed under it. No name is the seed's own browser.
func (s *seeder) ownerOn(ctx context.Context, client string) (*api, error) {
	if client == "" {
		return s.owner, nil
	}
	if a := s.clients[client]; a != nil {
		return a, nil
	}
	var out spec.LoginOutput
	in := spec.LoginInput{Password: s.password, DeviceName: client}
	if err := newAPI(s.base, "").do(ctx, request{"POST", "/auth/login", in}, &out); err != nil {
		return nil, fmt.Errorf("sign in on %s: %w", client, err)
	}
	s.clients[client] = newAPI(s.base, out.Token)
	return s.clients[client], nil
}

func randomPassword() string {
	b := make([]byte, 15)
	_, _ = rand.Read(b)
	return "mock-" + base64.RawURLEncoding.EncodeToString(b)
}

// settings: the owner's name and handle, the access level, notifications and retention.
func (s *seeder) settings(ctx context.Context) error {
	w := s.world
	reqs := settingsRequests(w)
	for _, r := range reqs {
		if err := s.owner.do(ctx, r, nil); err != nil {
			return err
		}
	}
	return nil
}

// settingsRequests are the calls that apply the world's server settings.
func settingsRequests(w *World) []request {
	name, handle := w.Owner.Name, w.Owner.Handle
	reqs := []request{{"POST", "/people", spec.PeopleInput{Name: &name, Handle: &handle}}}
	if w.Server.AccessLevel != 0 {
		reqs = append(reqs, request{"POST", "/access/level", spec.AccessLevelInput{Level: w.Server.AccessLevel}})
	}
	if len(w.Server.Notifications) > 0 {
		reqs = append(reqs, request{"POST", "/notifications/settings", w.Server.Notifications})
	}
	if w.Server.RetentionDays != nil {
		reqs = append(reqs, request{"POST", "/retention", spec.RetentionInput{ArchivedDays: *w.Server.RetentionDays}})
	}
	return reqs
}

// pairMachines pairs each machine through the real login flow.
func (s *seeder) pairMachines(ctx context.Context) error {
	for _, m := range s.world.Machines {
		pm, err := pairMachine(ctx, s.owner, s.base, s.work, m.Name)
		if err != nil {
			return err
		}
		s.machines[m.Key] = pm
	}
	var list spec.MachineList
	if err := s.owner.do(ctx, request{"GET", "/machines", nil}, &list); err != nil {
		return err
	}
	for _, m := range s.world.Machines {
		for _, sm := range list.Machines {
			if sm.Name == m.Name {
				s.machineIDs[m.Key] = sm.ID
				s.result.Machines[m.Key] = sm.ID
			}
		}
	}
	for _, se := range s.world.Sessions {
		s.sessions[se.Key] = se
	}
	return nil
}

// artifactID is the server id of any world artifact, upload or canvas.
func (s *seeder) artifactID(key string) (string, error) {
	if id, ok := s.result.Artifacts[key]; ok {
		return id, nil
	}
	return "", fmt.Errorf("artifact %q was not seeded", key)
}

// finish: session revokes and the server mode the world ends in.
func (s *seeder) finish(ctx context.Context) error {
	for _, se := range s.world.Sessions {
		if se.Revoked {
			if err := s.revoke(ctx, se); err != nil {
				return err
			}
		}
	}
	if m := s.world.Server.Mode; m != "" {
		var cur spec.ServerMode
		if err := s.owner.do(ctx, request{"GET", "/server/mode", nil}, &cur); err != nil {
			return err
		}
		if cur.Mode != m {
			if err := s.owner.do(ctx, request{"POST", "/server/mode", spec.ServerModeInput{Mode: m}}, nil); err != nil {
				s.skip("server mode %s: %v", m, err)
			}
		}
	}
	return nil
}

func (s *seeder) revoke(ctx context.Context, se Session) error {
	var list spec.SessionList
	if err := s.owner.do(ctx, request{"GET", "/sessions", nil}, &list); err != nil {
		return err
	}
	dir := path.Join(s.machines[se.Machine].home, sessionDir(se))
	for _, x := range list.Sessions {
		if x.MachineID == s.machineIDs[se.Machine] && x.Agent == se.Agent && (x.Cwd == dir || strings.HasSuffix(x.Cwd, sessionDir(se))) {
			return s.owner.do(ctx, request{"DELETE", "/sessions/" + x.ID, nil}, nil)
		}
	}
	s.skip("revoke session %s: not found", se.Key)
	return nil
}

// writeResult saves the ids as JSON for test agents.
func writeResult(file string, r *Result) error {
	b, err := json.MarshalIndent(r, "", "  ") //nolint:gosec // the seeded owner's password is part of the result on purpose
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(b, '\n'), 0o600)
}
