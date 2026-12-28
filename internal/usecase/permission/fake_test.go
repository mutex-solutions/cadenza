package permission

import (
	"context"
	"maps"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// memStore is a hand-written in-memory Store for service tests. Its
// transactions roll back but are not isolated; the tests are sequential.
type memStore struct {
	artifacts fakeArtifacts
	mu        sync.Mutex
	levels    map[kernel.OwnerID]permissiondomain.Level
	// agentsEdit is what each owner's agents may edit without asking.
	agentsEdit map[kernel.OwnerID]permissiondomain.AgentsEdit
	settings   map[string]permissiondomain.Setting
	grants     map[string]permissiondomain.Grant
	requests   map[string]*Request
	mutes      map[string]Mute
	events     []eventlogdomain.Event
	lines      []librarydomain.TraceLine
	policies   int // PolicyFor calls
	// choices, refusals and lives count the reads of the choices, of the
	// refused requests to edit and of the live sessions.
	choices, refusals, lives int
	dead                     map[string]bool      // revoked sessions and removed machines
	sessions                 map[string]string    // the sessions SubjectLive knows, with their machine
	usedAt                   map[string]time.Time // when LiveSessions says each was last used; zero when not set
	machines                 map[string]bool      // the machines SubjectLive knows
	deleted                  map[string]bool      // deleted artifacts, for LockArtifact
	// staleRead, if set, changes what GetRequest returns: a copy read before
	// another transaction committed.
	staleRead func(*Request)
}

func newMemStore() *memStore {
	return &memStore{levels: map[kernel.OwnerID]permissiondomain.Level{}, settings: map[string]permissiondomain.Setting{}, grants: map[string]permissiondomain.Grant{},
		requests: map[string]*Request{}, mutes: map[string]Mute{}, agentsEdit: map[kernel.OwnerID]permissiondomain.AgentsEdit{}}
}

// InTx runs fn and, if it fails, puts back the grants, requests and mutes
// it changed, as a rollback would.
func (m *memStore) InTx(_ context.Context, fn func(Repo) error) error {
	grants, mutes := maps.Clone(m.grants), maps.Clone(m.mutes)
	requests := make(map[string]*Request, len(m.requests))
	for id, r := range m.requests {
		c := *r
		requests[id] = &c
	}
	err := fn(m)
	if err != nil {
		m.grants, m.requests, m.mutes = grants, requests, mutes
	}
	return err
}

func (m *memStore) PolicyFor(_ context.Context, v permissiondomain.Viewer, artifactIDs ...string) (permissiondomain.PolicyData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.policies++
	d := permissiondomain.PolicyData{Level: permissiondomain.DefaultLevel, AgentsEdit: m.agentsEdit[v.Owner], For: append([]string{}, artifactIDs...)}
	if l, ok := m.levels[v.Owner]; ok {
		d.Level = l
	}
	for id, s := range m.settings {
		if slices.Contains(artifactIDs, id) {
			d.Settings = append(d.Settings, s)
		}
	}
	for _, g := range m.grants {
		if slices.Contains(artifactIDs, g.ArtifactID) && g.Covers(v, g.ArtifactID) {
			d.Grants = append(d.Grants, g)
		}
	}
	for _, r := range m.requests {
		if r.Status == permissiondomain.RequestDenied && r.WantsEdit && r.SessionID == v.SessionID && slices.Contains(artifactIDs, r.ArtifactID) {
			d.Refused = append(d.Refused, permissiondomain.Refusal{ArtifactID: r.ArtifactID, SessionID: r.SessionID})
		}
	}
	return d, nil
}

func (m *memStore) Choices(ctx context.Context, owner kernel.OwnerID) (permissiondomain.Level, permissiondomain.AgentsEdit, error) {
	m.choices++
	l, err := m.GetLevel(ctx, owner)
	if v, ok := m.agentsEdit[owner]; ok {
		return l, v, err
	}
	return l, permissiondomain.AgentsEditOwn, err
}

func (m *memStore) SetAgentsEdit(_ context.Context, owner kernel.OwnerID, v permissiondomain.AgentsEdit, _ time.Time) error {
	m.agentsEdit[owner] = v
	return nil
}

func (m *memStore) EditRefusals(_ context.Context, _ kernel.OwnerID, artifactID string) ([]permissiondomain.Refusal, error) {
	m.refusals++
	var out []permissiondomain.Refusal
	for _, r := range m.requests {
		if r.Status == permissiondomain.RequestDenied && r.WantsEdit && r.ArtifactID == artifactID {
			out = append(out, permissiondomain.Refusal{ArtifactID: artifactID, SessionID: r.SessionID})
		}
	}
	return out, nil
}

func (m *memStore) LiveSessions(_ context.Context, owner kernel.OwnerID, _ time.Time) ([]LiveSession, error) {
	m.lives++
	var out []LiveSession
	for id, machine := range m.sessions {
		if !m.dead[id] && !m.dead[machine] {
			out = append(out, LiveSession{Viewer: permissiondomain.Viewer{Owner: owner, MachineID: machine, SessionID: id}, LastUsedAt: m.usedAt[id]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SessionID < out[j].SessionID })
	return out, nil
}

func (m *memStore) GetLevel(_ context.Context, owner kernel.OwnerID) (permissiondomain.Level, error) {
	if l, ok := m.levels[owner]; ok {
		return l, nil
	}
	return permissiondomain.DefaultLevel, nil
}

func (m *memStore) SetLevel(_ context.Context, owner kernel.OwnerID, l permissiondomain.Level, _ time.Time) error {
	m.levels[owner] = l
	return nil
}

func (m *memStore) GetArtifactSetting(_ context.Context, _ kernel.OwnerID, id string) (permissiondomain.Setting, error) {
	return m.settings[id], nil
}

func (m *memStore) SaveArtifactSetting(_ context.Context, _ kernel.OwnerID, s permissiondomain.Setting) error {
	if s.IsDefault() {
		delete(m.settings, s.ArtifactID)
		return nil
	}
	m.settings[s.ArtifactID] = s
	return nil
}

func (m *memStore) CreateGrant(_ context.Context, g *permissiondomain.Grant) error {
	for _, x := range m.grants {
		if x.ArtifactID == g.ArtifactID && x.Scope == g.Scope && x.SubjectID == g.SubjectID {
			return kernel.Conflict("grant exists")
		}
	}
	m.grants[g.ID] = *g
	return nil
}

func (m *memStore) GetGrant(_ context.Context, _ kernel.OwnerID, id string) (*permissiondomain.Grant, error) {
	g, ok := m.grants[id]
	if !ok {
		return nil, kernel.NotFound("grant not found")
	}
	return &g, nil
}

func (m *memStore) GrantFor(_ context.Context, _ kernel.OwnerID, artifactID, scope, subjectID string) (*permissiondomain.Grant, error) {
	for _, g := range m.grants {
		if g.ArtifactID == artifactID && g.Scope == scope && g.SubjectID == subjectID {
			return &g, nil
		}
	}
	return nil, kernel.NotFound("grant not found")
}

func (m *memStore) SetGrantEdit(_ context.Context, _ kernel.OwnerID, id string, canEdit bool) error {
	g, ok := m.grants[id]
	if !ok || g.Scope != permissiondomain.ScopeSession {
		return kernel.NotFound("grant %s not found", id)
	}
	g.CanEdit = canEdit
	m.grants[id] = g
	return nil
}

func (m *memStore) DeleteGrant(_ context.Context, _ kernel.OwnerID, id string) error {
	delete(m.grants, id)
	return nil
}

func (m *memStore) ListGrants(_ context.Context, _ kernel.OwnerID, artifactID string) ([]permissiondomain.Grant, error) {
	var out []permissiondomain.Grant
	for _, g := range m.grants {
		if artifactID == "" || g.ArtifactID == artifactID {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *memStore) LockOwner(context.Context, kernel.OwnerID) error { return nil }

func (m *memStore) LockRequests(context.Context, kernel.OwnerID, string) error { return nil }

func (m *memStore) LockArtifact(_ context.Context, _ kernel.OwnerID, id string) (bool, error) {
	return m.deleted[id], nil
}

func (m *memStore) LockRequestArtifact(ctx context.Context, person kernel.OwnerID, id string) (permissiondomain.Artifact, error) {
	if m.deleted[id] {
		return permissiondomain.Artifact{}, NotFound(id)
	}
	return m.artifacts.Artifact(ctx, person, id)
}

// SessionLive is true unless the session was revoked or its machine removed;
// a session it doesn't know is on no machine.
func (m *memStore) SessionLive(_ context.Context, _ kernel.OwnerID, id string) (bool, error) {
	return !m.dead[id] && !m.dead[m.sessions[id]], nil
}

// SubjectLive knows sessions and machines apart, as the stores do: an id is
// live only in its own scope.
func (m *memStore) SubjectLive(ctx context.Context, owner kernel.OwnerID, scope, id string) (bool, error) {
	switch scope {
	case permissiondomain.ScopeSession:
		_, known := m.sessions[id]
		live, err := m.SessionLive(ctx, owner, id)
		return known && live, err
	case permissiondomain.ScopeMachine:
		return m.machines[id] && !m.dead[id], nil
	}
	return false, kernel.Invalid("unknown scope %q", scope)
}

func (m *memStore) CreateRequest(_ context.Context, r *Request) error {
	for _, x := range m.requests {
		if x.SessionID == r.SessionID && x.ArtifactID == r.ArtifactID && x.Status == permissiondomain.RequestOpen {
			return kernel.Conflict("an open request exists")
		}
	}
	c := *r
	m.requests[r.ID] = &c
	return nil
}

func (m *memStore) GetRequest(_ context.Context, _ kernel.OwnerID, id string) (*Request, error) {
	r, ok := m.requests[id]
	if !ok {
		return nil, kernel.NotFound("request not found")
	}
	c := *r
	if m.staleRead != nil {
		m.staleRead(&c)
	}
	return &c, nil
}

// UpdateRequest changes only an open request, as the stores do.
func (m *memStore) UpdateRequest(_ context.Context, r *Request) error {
	if cur, ok := m.requests[r.ID]; !ok || cur.Status != permissiondomain.RequestOpen {
		return kernel.Conflict("the request was answered or closed meanwhile")
	}
	c := *r
	m.requests[r.ID] = &c
	return nil
}

func (m *memStore) ReopenRequest(_ context.Context, r *Request, was string) error {
	cur, ok := m.requests[r.ID]
	if !ok || cur.Status != was {
		return kernel.Conflict("the request changed meanwhile")
	}
	for _, o := range m.requests {
		if o.SessionID == r.SessionID && o.ArtifactID == r.ArtifactID && o.Status == permissiondomain.RequestOpen {
			return kernel.Conflict("the session asked again")
		}
	}
	c := *r
	m.requests[r.ID] = &c
	return nil
}

func (m *memStore) OpenRequest(_ context.Context, _ kernel.OwnerID, sessionID, artifactID string) (*Request, error) {
	for _, r := range m.requests {
		if r.SessionID == sessionID && r.ArtifactID == artifactID && r.Status == permissiondomain.RequestOpen {
			c := *r
			return &c, nil
		}
	}
	return nil, kernel.NotFound("request not found")
}

func (m *memStore) SetRequestReason(_ context.Context, r *Request) error {
	if cur, ok := m.requests[r.ID]; ok && cur.Status == permissiondomain.RequestOpen {
		cur.Reason, cur.WantsEdit = r.Reason, r.WantsEdit
	}
	return nil
}

func (m *memStore) DeniedRequest(_ context.Context, _ kernel.OwnerID, sessionID, artifactID string, edit bool) (*Request, error) {
	var last *Request
	for _, r := range m.requests {
		if r.SessionID == sessionID && r.ArtifactID == artifactID && r.Status == permissiondomain.RequestDenied &&
			(edit || !r.WantsEdit || r.ExpiresAt.After(*r.DecidedAt)) && (last == nil || r.DecidedAt.After(*last.DecidedAt)) {
			last = r
		}
	}
	if last == nil {
		return nil, kernel.NotFound("request not found")
	}
	c := *last
	return &c, nil
}

func (m *memStore) ForgetDenials(_ context.Context, _ kernel.OwnerID, artifactID string) error {
	for _, r := range m.requests {
		switch {
		case r.Status != permissiondomain.RequestDenied || artifactID != "" && r.ArtifactID != artifactID:
		case r.WantsEdit:
			r.ExpiresAt = *r.DecidedAt
		default:
			r.Status = permissiondomain.RequestExpired
		}
	}
	return nil
}

func (m *memStore) CountOpenRequests(_ context.Context, _ kernel.OwnerID, sessionID, machineID string, now time.Time) (int, int, error) {
	var s, mm int
	for _, r := range m.requests {
		if r.StatusAt(now) != permissiondomain.RequestOpen {
			continue
		}
		if r.SessionID == sessionID {
			s++
		}
		if r.MachineID == machineID {
			mm++
		}
	}
	return s, mm, nil
}

func (m *memStore) ListOpenRequests(_ context.Context, _ kernel.OwnerID, now time.Time) ([]RequestRow, error) {
	var out []RequestRow
	for _, r := range m.requests {
		if r.StatusAt(now) != permissiondomain.RequestOpen {
			continue
		}
		row := RequestRow{Request: *r}
		for _, d := range m.requests {
			if d.Status == permissiondomain.RequestDenied && d.ArtifactID == r.ArtifactID && d.MachineID == r.MachineID && d.DecidedAt != nil {
				row.DeniedAt = *d.DecidedAt
			}
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *memStore) CreateMute(_ context.Context, mu *Mute) error {
	for _, x := range m.mutes {
		if x.Owner == mu.Owner && x.Scope == mu.Scope && x.SubjectID == mu.SubjectID {
			return nil // like the database: an existing mute is left as it is
		}
	}
	m.mutes[mu.ID] = *mu
	return nil
}

func (m *memStore) DeleteMute(_ context.Context, _ kernel.OwnerID, id string) error {
	delete(m.mutes, id)
	return nil
}

func (m *memStore) GetMute(_ context.Context, _ kernel.OwnerID, id string) (*Mute, error) {
	mu, ok := m.mutes[id]
	if !ok {
		return nil, kernel.NotFound("mute not found")
	}
	return &mu, nil
}

func (m *memStore) ListMutes(context.Context, kernel.OwnerID) ([]Mute, error) {
	var out []Mute
	for _, mu := range m.mutes {
		out = append(out, mu)
	}
	return out, nil
}

func (m *memStore) Muted(_ context.Context, _ kernel.OwnerID, sessionID, machineID string) (bool, error) {
	for _, mu := range m.mutes {
		if (mu.Scope == permissiondomain.ScopeSession && mu.SubjectID == sessionID) || (mu.Scope == permissiondomain.ScopeMachine && mu.SubjectID == machineID) {
			return true, nil
		}
	}
	return false, nil
}

func (m *memStore) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	e.Seq = int64(len(m.events) + 1)
	m.events = append(m.events, *e)
	return nil
}

func (m *memStore) AppendEventForAll(ctx context.Context, e, _ eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	err := m.AppendEvent(ctx, &e)
	return []eventlogdomain.Event{e}, err
}

func (m *memStore) AddTrace(_ context.Context, l librarydomain.TraceLine) error {
	m.lines = append(m.lines, l)
	return nil
}

func (m *memStore) kinds() []string {
	var out []string
	for _, e := range m.events {
		out = append(out, e.Kind)
	}
	return out
}

type fakeArtifacts map[string]permissiondomain.Artifact

func (f fakeArtifacts) Artifact(_ context.Context, _ kernel.OwnerID, id string) (permissiondomain.Artifact, error) {
	a, ok := f[id]
	if !ok {
		return permissiondomain.Artifact{}, kernel.NotFound("artifact %s not found", id)
	}
	return a, nil
}

func (m *memStore) ExpireMemberRequests(context.Context, kernel.OwnerID, string, kernel.OwnerID) ([]MemberRequest, error) {
	return nil, nil
}
