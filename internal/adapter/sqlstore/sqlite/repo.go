package sqlite

// This file is the source of postgres/repo.go: `make gen` copies it with the
// package name and import path changed. Edit it here only.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/adapter/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/catalog"
	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/files"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/notify"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Store is the database. Its domain views (Access, Library, …) satisfy each
// domain's Store interface.
type Store struct {
	db *sql.DB
	q  *db.Queries
}

// DB exposes the underlying handle (for health checks and tests).
func (s *Store) DB() *sql.DB { return s.db }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Ping checks the database is reachable.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// repo runs queries on the database or inside one transaction.
type repo struct{ q *db.Queries }

func (s *Store) base() *repo { return &repo{q: s.q} }

func (s *Store) inTx(ctx context.Context, fn func(*repo) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return kernel.Internal(err, "begin transaction")
	}
	if err := fn(&repo{q: s.q.WithTx(tx)}); err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return kernel.Internal(err, "commit")
	}
	return nil
}

type accessStore struct {
	*repo
	s *Store
}

func (a accessStore) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return a.s.inTx(ctx, func(r *repo) error { return fn(r) })
}

type libraryStore struct {
	*repo
	s *Store
}

func (a libraryStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return a.s.inTx(ctx, func(r *repo) error { return fn(r) })
}

// Access returns the store for package access.
func (s *Store) Access() access.Store { return accessStore{s.base(), s} }

// Library returns the store for package library.
func (s *Store) Library() library.Store { return libraryStore{s.base(), s} }

// Files returns the repo for package files.
func (s *Store) Files() files.Repo { return s.base() }

// Catalog returns the repo for package catalog.
func (s *Store) Catalog() catalog.Repo { return s.base() }

// Notify returns the repo for package notify.
func (s *Store) Notify() notify.Repo { return s.base() }

// Events returns the event log reader.
func (s *Store) Events() eventlog.Reader { return s.base() }

// Settings returns the key-value settings store.
func (s *Store) Settings() sqlstore.Settings { return s.base() }

var (
	_ access.Repo     = (*repo)(nil)
	_ library.Repo    = (*repo)(nil)
	_ files.Repo      = (*repo)(nil)
	_ catalog.Repo    = (*repo)(nil)
	_ notify.Repo     = (*repo)(nil)
	_ eventlog.Reader = (*repo)(nil)
)

// ---- helpers

func notFound(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return kernel.NotFound("%s not found", what)
	}
	if err != nil {
		return kernel.Internal(err, "read %s", what)
	}
	return nil
}

func wrap(err error, what string) error {
	if err != nil {
		return kernel.Internal(err, "%s", what)
	}
	return nil
}

func ms(t time.Time) int64 { return kernel.Millis(t) }

func tm(v int64) time.Time { return kernel.FromMillis(v) }

func nullMS(t *time.Time) sql.NullInt64 {
	if t == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: kernel.Millis(*t), Valid: true}
}

func nullTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := kernel.FromMillis(v.Int64)
	return &t
}

// toJSON encodes v, or "" for nil values, so empty columns stay empty.
func toJSON(v any) string {
	switch x := v.(type) {
	case json.RawMessage:
		return string(x)
	case *spec.Spot:
		if x == nil {
			return ""
		}
	case *media.FileRef:
		if x == nil {
			return ""
		}
	case []media.FileRef:
		if len(x) == 0 {
			return ""
		}
	case []string:
		if len(x) == 0 {
			return ""
		}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func fromJSON[T any](s string) (T, error) {
	var v T
	if s == "" {
		return v, nil
	}
	err := json.Unmarshal([]byte(s), &v)
	return v, err
}

func raw(s string) json.RawMessage {
	if s == "" {
		return nil
	}
	return json.RawMessage(s)
}

// ---- access

func (r *repo) GetOwner(ctx context.Context) (*access.Owner, error) {
	o, err := r.q.GetOwner(ctx)
	if err := notFound(err, "owner"); err != nil {
		return nil, err
	}
	return &access.Owner{ID: kernel.OwnerID(o.ID), PasswordHash: o.PasswordHash, CreatedAt: tm(o.CreatedAt)}, nil
}

func (r *repo) SaveOwner(ctx context.Context, o *access.Owner) error {
	return wrap(r.q.UpsertOwner(ctx, db.UpsertOwnerParams{ID: string(o.ID), PasswordHash: o.PasswordHash, CreatedAt: ms(o.CreatedAt)}), "save owner")
}

func (r *repo) CreateWebSession(ctx context.Context, s *access.WebSession) error {
	return wrap(r.q.CreateWebSession(ctx, db.CreateWebSessionParams{TokenHash: s.TokenHash, OwnerID: string(s.Owner),
		CreatedAt: ms(s.CreatedAt), ExpiresAt: ms(s.ExpiresAt)}), "create web session")
}

func (r *repo) GetWebSession(ctx context.Context, tokenHash string) (*access.WebSession, error) {
	s, err := r.q.GetWebSession(ctx, tokenHash)
	if err := notFound(err, "web session"); err != nil {
		return nil, err
	}
	return &access.WebSession{TokenHash: s.TokenHash, Owner: kernel.OwnerID(s.OwnerID), CreatedAt: tm(s.CreatedAt), ExpiresAt: tm(s.ExpiresAt)}, nil
}

func (r *repo) DeleteWebSession(ctx context.Context, tokenHash string) error {
	return wrap(r.q.DeleteWebSession(ctx, tokenHash), "delete web session")
}

func toMachine(m db.Machine) *access.Machine {
	return &access.Machine{ID: m.ID, Owner: kernel.OwnerID(m.OwnerID), Name: m.Name, KeyHash: m.KeyHash,
		CreatedAt: tm(m.CreatedAt), LastSeenAt: tm(m.LastSeenAt), RemovedAt: nullTime(m.RemovedAt)}
}

func (r *repo) CreateMachine(ctx context.Context, m *access.Machine) error {
	return wrap(r.q.CreateMachine(ctx, db.CreateMachineParams{ID: m.ID, OwnerID: string(m.Owner), Name: m.Name, KeyHash: m.KeyHash,
		CreatedAt: ms(m.CreatedAt), LastSeenAt: ms(m.LastSeenAt), RemovedAt: nullMS(m.RemovedAt)}), "create machine")
}

func (r *repo) GetMachine(ctx context.Context, owner kernel.OwnerID, id string) (*access.Machine, error) {
	m, err := r.q.GetMachine(ctx, db.GetMachineParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "machine"); err != nil {
		return nil, err
	}
	return toMachine(m), nil
}

func (r *repo) GetMachineByKeyHash(ctx context.Context, keyHash string) (*access.Machine, error) {
	m, err := r.q.GetMachineByKeyHash(ctx, keyHash)
	if err := notFound(err, "machine"); err != nil {
		return nil, err
	}
	return toMachine(m), nil
}

func (r *repo) UpdateMachine(ctx context.Context, m *access.Machine) error {
	return wrap(r.q.UpdateMachine(ctx, db.UpdateMachineParams{ID: m.ID, Name: m.Name, KeyHash: m.KeyHash,
		LastSeenAt: ms(m.LastSeenAt), RemovedAt: nullMS(m.RemovedAt)}), "update machine")
}

func (r *repo) ListMachines(ctx context.Context, owner kernel.OwnerID) ([]access.MachineRow, error) {
	rows, err := r.q.ListMachines(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list machines")
	}
	out := make([]access.MachineRow, 0, len(rows))
	for _, m := range rows {
		mm := toMachine(db.Machine{ID: m.ID, OwnerID: m.OwnerID, Name: m.Name, KeyHash: m.KeyHash, CreatedAt: m.CreatedAt,
			LastSeenAt: m.LastSeenAt, RemovedAt: m.RemovedAt})
		out = append(out, access.MachineRow{Machine: *mm, Sessions: int(m.SessionCount)})
	}
	return out, nil
}

func toPairing(p db.Pairing) *access.Pairing {
	return &access.Pairing{ID: p.ID, Code: p.Code, SecretHash: p.SecretHash, Hostname: p.Hostname, Status: p.Status,
		Owner: kernel.OwnerID(p.OwnerID), MachineID: p.MachineID, MachineName: p.MachineName, CreatedAt: tm(p.CreatedAt), ExpiresAt: tm(p.ExpiresAt)}
}

func (r *repo) CreatePairing(ctx context.Context, p *access.Pairing) error {
	return wrap(r.q.CreatePairing(ctx, db.CreatePairingParams{ID: p.ID, Code: p.Code, SecretHash: p.SecretHash, Hostname: p.Hostname,
		Status: p.Status, OwnerID: string(p.Owner), MachineID: p.MachineID, MachineName: p.MachineName,
		CreatedAt: ms(p.CreatedAt), ExpiresAt: ms(p.ExpiresAt)}), "create pairing")
}

func (r *repo) GetPairing(ctx context.Context, id string) (*access.Pairing, error) {
	p, err := r.q.GetPairing(ctx, id)
	if err := notFound(err, "pairing"); err != nil {
		return nil, err
	}
	return toPairing(p), nil
}

func (r *repo) GetPendingPairingByCode(ctx context.Context, code string) (*access.Pairing, error) {
	p, err := r.q.GetPendingPairingByCode(ctx, code)
	if err := notFound(err, "pairing"); err != nil {
		return nil, err
	}
	return toPairing(p), nil
}

func (r *repo) UpdatePairing(ctx context.Context, p *access.Pairing) error {
	return wrap(r.q.UpdatePairing(ctx, db.UpdatePairingParams{ID: p.ID, Status: p.Status, OwnerID: string(p.Owner),
		MachineID: p.MachineID, MachineName: p.MachineName}), "update pairing")
}

func toSession(s db.AgentSession) *access.AgentSession {
	return &access.AgentSession{ID: s.ID, Owner: kernel.OwnerID(s.OwnerID), MachineID: s.MachineID, Agent: s.Agent,
		ExternalID: s.ExternalID, Cwd: s.Cwd, Repo: s.Repo, KeyHash: s.KeyHash, CreatedAt: tm(s.CreatedAt),
		LastUsedAt: tm(s.LastUsedAt), RevokedAt: nullTime(s.RevokedAt)}
}

func (r *repo) GetAgentSessionByExternal(ctx context.Context, machineID, agent, externalID string) (*access.AgentSession, error) {
	s, err := r.q.GetAgentSessionByExternal(ctx, db.GetAgentSessionByExternalParams{MachineID: machineID, Agent: agent, ExternalID: externalID})
	if err := notFound(err, "agent session"); err != nil {
		return nil, err
	}
	return toSession(s), nil
}

func (r *repo) GetAgentSessionByKeyHash(ctx context.Context, keyHash string) (*access.AgentSession, error) {
	s, err := r.q.GetAgentSessionByKeyHash(ctx, keyHash)
	if err := notFound(err, "agent session"); err != nil {
		return nil, err
	}
	return toSession(s), nil
}

func (r *repo) GetAgentSession(ctx context.Context, owner kernel.OwnerID, id string) (*access.AgentSession, error) {
	s, err := r.q.GetAgentSession(ctx, db.GetAgentSessionParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "agent session"); err != nil {
		return nil, err
	}
	return toSession(s), nil
}

func (r *repo) CreateAgentSession(ctx context.Context, s *access.AgentSession) error {
	return wrap(r.q.CreateAgentSession(ctx, db.CreateAgentSessionParams{ID: s.ID, OwnerID: string(s.Owner), MachineID: s.MachineID,
		Agent: s.Agent, ExternalID: s.ExternalID, Cwd: s.Cwd, Repo: s.Repo, KeyHash: s.KeyHash, CreatedAt: ms(s.CreatedAt),
		LastUsedAt: ms(s.LastUsedAt), RevokedAt: nullMS(s.RevokedAt)}), "create agent session")
}

func (r *repo) UpdateAgentSession(ctx context.Context, s *access.AgentSession) error {
	return wrap(r.q.UpdateAgentSession(ctx, db.UpdateAgentSessionParams{ID: s.ID, Cwd: s.Cwd, Repo: s.Repo, KeyHash: s.KeyHash,
		LastUsedAt: ms(s.LastUsedAt), RevokedAt: nullMS(s.RevokedAt)}), "update agent session")
}

func (r *repo) ListAgentSessions(ctx context.Context, owner kernel.OwnerID) ([]access.SessionRow, error) {
	rows, err := r.q.ListAgentSessions(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list agent sessions")
	}
	out := make([]access.SessionRow, 0, len(rows))
	for _, x := range rows {
		s := toSession(db.AgentSession{ID: x.ID, OwnerID: x.OwnerID, MachineID: x.MachineID, Agent: x.Agent, ExternalID: x.ExternalID,
			Cwd: x.Cwd, Repo: x.Repo, KeyHash: x.KeyHash, CreatedAt: x.CreatedAt, LastUsedAt: x.LastUsedAt, RevokedAt: x.RevokedAt})
		out = append(out, access.SessionRow{AgentSession: *s, MachineName: x.MachineName})
	}
	return out, nil
}

// ---- files

func (r *repo) GetFile(ctx context.Context, owner kernel.OwnerID, sha256 string) (*files.Record, error) {
	f, err := r.q.GetFile(ctx, db.GetFileParams{OwnerID: string(owner), Sha256: sha256})
	if err := notFound(err, "file"); err != nil {
		return nil, err
	}
	return &files.Record{Owner: kernel.OwnerID(f.OwnerID), SHA256: f.Sha256, Size: f.Size, Type: f.Type, Name: f.Name, CreatedAt: tm(f.CreatedAt)}, nil
}

func (r *repo) SaveFile(ctx context.Context, f *files.Record) error {
	return wrap(r.q.SaveFile(ctx, db.SaveFileParams{OwnerID: string(f.Owner), Sha256: f.SHA256, Size: f.Size, Type: f.Type,
		Name: f.Name, CreatedAt: ms(f.CreatedAt)}), "save file")
}

// ---- catalog

func toStored(t db.Template) catalog.Stored {
	return catalog.Stored{Owner: kernel.OwnerID(t.OwnerID), Name: t.Name, Version: int(t.Version), Source: t.Source,
		Definition: raw(t.Definition), CreatedAt: tm(t.CreatedAt)}
}

func (r *repo) CreateTemplate(ctx context.Context, t *catalog.Stored) error {
	return wrap(r.q.CreateTemplate(ctx, db.CreateTemplateParams{OwnerID: string(t.Owner), Name: t.Name, Version: int64(t.Version),
		Source: t.Source, Definition: string(t.Definition), CreatedAt: ms(t.CreatedAt)}), "create template")
}

func (r *repo) GetTemplate(ctx context.Context, owner kernel.OwnerID, name string, version int) (*catalog.Stored, error) {
	t, err := r.q.GetTemplate(ctx, db.GetTemplateParams{OwnerID: string(owner), Name: name, Version: int64(version)})
	if err := notFound(err, "template"); err != nil {
		return nil, err
	}
	s := toStored(t)
	return &s, nil
}

func (r *repo) LatestTemplate(ctx context.Context, owner kernel.OwnerID, name string) (*catalog.Stored, error) {
	t, err := r.q.LatestTemplate(ctx, db.LatestTemplateParams{OwnerID: string(owner), Name: name})
	if err := notFound(err, "template"); err != nil {
		return nil, err
	}
	s := toStored(t)
	return &s, nil
}

func (r *repo) ListLatestTemplates(ctx context.Context, owner kernel.OwnerID) ([]catalog.Stored, error) {
	ts, err := r.q.ListLatestTemplates(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list templates")
	}
	out := make([]catalog.Stored, 0, len(ts))
	for _, t := range ts {
		out = append(out, toStored(t))
	}
	return out, nil
}

// ---- notify

func toDevice(d db.Device) notify.Device {
	return notify.Device{ID: d.ID, Owner: kernel.OwnerID(d.OwnerID), Provider: d.Provider, Token: raw(d.Token), Name: d.Name,
		CreatedAt: tm(d.CreatedAt), LastOKAt: tm(d.LastOkAt), DisabledAt: nullTime(d.DisabledAt)}
}

func (r *repo) CreateDevice(ctx context.Context, d *notify.Device) error {
	return wrap(r.q.CreateDevice(ctx, db.CreateDeviceParams{ID: d.ID, OwnerID: string(d.Owner), Provider: d.Provider,
		Token: string(d.Token), Name: d.Name, CreatedAt: ms(d.CreatedAt), LastOkAt: ms(d.LastOKAt), DisabledAt: nullMS(d.DisabledAt)}), "create device")
}

func (r *repo) GetDevice(ctx context.Context, owner kernel.OwnerID, id string) (*notify.Device, error) {
	d, err := r.q.GetDevice(ctx, db.GetDeviceParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "device"); err != nil {
		return nil, err
	}
	dd := toDevice(d)
	return &dd, nil
}

func (r *repo) GetDeviceByToken(ctx context.Context, owner kernel.OwnerID, provider string, token json.RawMessage) (*notify.Device, error) {
	d, err := r.q.GetDeviceByToken(ctx, db.GetDeviceByTokenParams{OwnerID: string(owner), Provider: provider, Token: string(token)})
	if err := notFound(err, "device"); err != nil {
		return nil, err
	}
	dd := toDevice(d)
	return &dd, nil
}

func (r *repo) UpdateDevice(ctx context.Context, d *notify.Device) error {
	return wrap(r.q.UpdateDevice(ctx, db.UpdateDeviceParams{ID: d.ID, Name: d.Name, LastOkAt: ms(d.LastOKAt), DisabledAt: nullMS(d.DisabledAt)}), "update device")
}

func (r *repo) ListActiveDevices(ctx context.Context, owner kernel.OwnerID) ([]notify.Device, error) {
	ds, err := r.q.ListActiveDevices(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list devices")
	}
	out := make([]notify.Device, 0, len(ds))
	for _, d := range ds {
		out = append(out, toDevice(d))
	}
	return out, nil
}

func (r *repo) CreateNotification(ctx context.Context, e *notify.Entry) error {
	return wrap(r.q.CreateNotification(ctx, db.CreateNotificationParams{ID: e.ID, OwnerID: string(e.Owner), DeviceID: e.DeviceID,
		Provider: e.Provider, Title: e.Title, Body: e.Body, ThreadID: e.ThreadID, Status: e.Status, Error: e.Error,
		CreatedAt: ms(e.CreatedAt)}), "log notification")
}

func (r *repo) ListNotifications(ctx context.Context, owner kernel.OwnerID, limit int) ([]notify.Entry, error) {
	ns, err := r.q.ListNotifications(ctx, db.ListNotificationsParams{OwnerID: string(owner), RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list notifications")
	}
	out := make([]notify.Entry, 0, len(ns))
	for _, n := range ns {
		out = append(out, notify.Entry{ID: n.ID, Owner: kernel.OwnerID(n.OwnerID), DeviceID: n.DeviceID, Provider: n.Provider,
			Title: n.Title, Body: n.Body, ThreadID: n.ThreadID, Status: n.Status, Error: n.Error, CreatedAt: tm(n.CreatedAt)})
	}
	return out, nil
}

func (r *repo) LastSentForThread(ctx context.Context, owner kernel.OwnerID, threadID string) (time.Time, error) {
	v, err := r.q.LastNotificationForThread(ctx, db.LastNotificationForThreadParams{OwnerID: string(owner), ThreadID: threadID})
	if err != nil {
		return time.Time{}, wrap(err, "last notification")
	}
	if v == 0 {
		return time.Time{}, nil
	}
	return tm(v), nil
}

// ---- settings

// GetSetting returns a stored setting, or a NotFound error.
func (r *repo) GetSetting(ctx context.Context, key string) (string, error) {
	v, err := r.q.GetSetting(ctx, key)
	if err := notFound(err, "setting "+key); err != nil {
		return "", err
	}
	return v, nil
}

// SetSetting stores a setting.
func (r *repo) SetSetting(ctx context.Context, key, value string) error {
	return wrap(r.q.SetSetting(ctx, db.SetSettingParams{Key: key, Value: value}), "set setting")
}
