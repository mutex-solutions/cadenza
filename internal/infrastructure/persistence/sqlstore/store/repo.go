package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Engine is what a database engine tells the shared code about itself.
type Engine struct {
	Dialect sqlstore.Dialect
	// FillHold is how long reading older artifacts for search keeps the one
	// writer before it lets others write.
	FillHold time.Duration
	// Statement is the engine's SQL for a query of package db, by its name;
	// nil on SQLite, whose SQL package db has.
	Statement func(name string) string
	// Fence refuses write transactions on engines whose writer claim can be
	// lost (Postgres). Close closes it when it is an io.Closer.
	Fence sqlstore.WriterFence
}

// Store is the open database. Its domain views (Access, Library, …) satisfy
// each domain's Store interface. The engines embed it.
type Store struct {
	vault   *sqlstore.Vault
	p       *sqlstore.Pools // reads, writes and transactions, each to its pool
	q       *db.Queries
	engine  Engine
	dialect sqlstore.Dialect
	fill    *sqlstore.SearchFill
	shared  atomic.Pointer[sharedPage]
	copies  copyReads
}

// New is the store on pools, which it closes.
func New(p *sqlstore.Pools, e Engine) *Store {
	s := &Store{p: p, engine: e, dialect: e.Dialect}
	s.q = s.queries(p)
	s.fill = s.newSearchFill()
	return s
}

// queries runs package db's queries on conn, in the engine's SQL.
func (s *Store) queries(conn db.DBTX) *db.Queries {
	if s.engine.Statement == nil {
		return db.New(conn)
	}
	return db.New(translated{conn, s.engine.Statement})
}

// SearchFill reads the artifacts search can't look inside yet.
func (s *Store) SearchFill() *sqlstore.SearchFill { return s.fill }

func (s *Store) newSearchFill() *sqlstore.SearchFill {
	return sqlstore.NewSearchFill(s.dialect, s.engine.FillHold, s.p, func(ctx context.Context, fn func(*sql.Tx) error) error {
		return s.runTx(ctx, func(r *repo) error { return fn(r.tx) })
	})
}

// Close closes the database and releases any writer lock still held by the
// store's fence.
func (s *Store) Close() error {
	if c, ok := s.engine.Fence.(io.Closer); ok {
		return errors.Join(c.Close(), s.p.Close())
	}
	return s.p.Close()
}

// Ping checks the database is reachable.
func (s *Store) Ping(ctx context.Context) error { return s.p.Ping(ctx) }

type repo struct {
	vault   *sqlstore.Vault
	dialect sqlstore.Dialect
	q       *db.Queries
	tx      *sql.Tx // set inside InTx, so engine-specific locks run in the transaction
	// read runs the queries sqlc can't write: in the transaction inside InTx.
	read sqlstore.Querier
	// write runs the statements sqlc can't write, likewise.
	write sqlstore.Execer
}

func (s *Store) base() *repo {
	return &repo{vault: s.vault, dialect: s.dialect, q: s.q, read: s.p, write: s.p}
}

func (s *Store) inTx(ctx context.Context, fn func(*repo) error) error {
	err := s.runTx(ctx, fn)
	if err == nil {
		s.fill.Soon(ctx) // it may have left artifacts waiting for their row
	}
	return err
}

// runTx is inTx for the search fill, which doesn't have to tell itself.
func (s *Store) runTx(ctx context.Context, fn func(*repo) error) error {
	tx, done, err := s.p.Begin(ctx)
	if err != nil {
		return kernel.Internal(err, "begin transaction")
	}
	defer done()
	write := sqlstore.NewDocsOnce(tx, s.dialect)
	err = fn(&repo{vault: s.vault, dialect: s.dialect, q: s.queries(tx), tx: tx, read: tx, write: write})
	if err == nil {
		err = wrap(write.Mark(ctx), "mark the artifacts for search")
	}
	if err != nil {
		tx.Rollback()
		return retryable(err)
	}
	return retryable(s.commit(ctx, tx, "commit"))
}

// retryable turns a transaction the database rolled back for a deadlock or
// a serialization failure into a Conflict a caller may retry.
func retryable(err error) error {
	if err == nil || !sqlstore.IsRetryable(err) {
		return err
	}
	c := kernel.Conflict("the database was busy with another change")
	c.Err = err
	return c.WithFix("try again")
}

// commit runs the engine's writer fence, if any, and commits tx. A refused
// fence rolls the transaction back and returns its error.
func (s *Store) commit(ctx context.Context, tx *sql.Tx, what string) error {
	if s.engine.Fence != nil {
		if err := s.engine.Fence.VerifyTx(ctx, tx); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return kernel.Internal(err, "%s", what)
	}
	return nil
}

// The stores with transactions embed their port, not *repo: Go writes a wrapper
// for each method of what is embedded, and *repo has those of every domain
// (1 MB in the binary).

type accessStore struct {
	access.Repo
	s *Store
}

func (a accessStore) InTx(ctx context.Context, fn func(access.Repo) error) error {
	return a.s.inTx(ctx, func(r *repo) error { return fn(r) })
}

type libraryStore struct {
	library.Repo
	s *Store
}

func (a libraryStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return a.s.inTx(ctx, func(r *repo) error { return fn(r) })
}

// FilesNamed looks in everything stored, as it is at one moment of its own.
func (r *repo) FilesNamed(ctx context.Context, sha256s []string) (map[string]bool, error) {
	p, ok := r.read.(*sqlstore.Pools)
	if !ok {
		return nil, kernel.Internal(nil, "look for named files inside a transaction")
	}
	return sqlstore.FilesNamed(ctx, p, r.dialect, sha256s)
}

// Access returns the store for package access.
func (s *Store) Access() access.Store { return accessStore{s.base(), s} }

// Library returns the store for package library.
func (s *Store) Library() library.Store { return libraryStore{s.base(), s} }

// Files returns the repo for package files.
func (s *Store) Files() files.Repo { return s.base() }

// Catalog returns the repo for package catalog.
func (s *Store) Catalog() catalogdomain.Repo { return s.base() }

// Notify returns the repo for package notify.
func (s *Store) Notify() notifydomain.Repo { return s.base() }

// Events returns the event log reader.
func (s *Store) Events() eventlogdomain.Reader { return eventReader{s} }

// Settings returns the key-value settings store.
func (s *Store) Settings() sqlstore.Settings { return s.base() }

var (
	_ access.Repo           = (*repo)(nil)
	_ library.Repo          = (*repo)(nil)
	_ files.Repo            = (*repo)(nil)
	_ catalogdomain.Repo    = (*repo)(nil)
	_ notifydomain.Repo     = (*repo)(nil)
	_ eventlogdomain.Reader = eventReader{}
)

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

// updated turns an update scoped to its owner into an error: NotFound when
// no row of that owner has the id, so a write can never reach another
// account's row.
func updated(n int64, err error, what, id string) error {
	if err != nil {
		return kernel.Internal(err, "update %s", what)
	}
	if n == 0 {
		return kernel.NotFound("%s %s not found", what, id)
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
	case *library.Spot:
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

func toStored(t db.Template) catalogdomain.Stored {
	return catalogdomain.Stored{Owner: kernel.OwnerID(t.OwnerID), Name: t.Name, Version: int(t.Version), Source: t.Source,
		Definition: raw(t.Definition), CreatedAt: tm(t.CreatedAt)}
}

func (r *repo) CreateTemplate(ctx context.Context, t *catalogdomain.Stored) error {
	return wrap(r.q.CreateTemplate(ctx, db.CreateTemplateParams{OwnerID: string(t.Owner), Name: t.Name, Version: int64(t.Version),
		Source: t.Source, Definition: string(t.Definition), CreatedAt: ms(t.CreatedAt)}), "create template")
}

func (r *repo) GetTemplate(ctx context.Context, owner kernel.OwnerID, name string, version int) (*catalogdomain.Stored, error) {
	t, err := r.q.GetTemplate(ctx, db.GetTemplateParams{OwnerID: string(owner), Name: name, Version: int64(version)})
	if err := notFound(err, "template"); err != nil {
		return nil, err
	}
	s := toStored(t)
	return &s, nil
}

func (r *repo) LatestTemplate(ctx context.Context, owner kernel.OwnerID, name string) (*catalogdomain.Stored, error) {
	t, err := r.q.LatestTemplate(ctx, db.LatestTemplateParams{OwnerID: string(owner), Name: name})
	if err := notFound(err, "template"); err != nil {
		return nil, err
	}
	s := toStored(t)
	return &s, nil
}

func (r *repo) ListLatestTemplates(ctx context.Context, owner kernel.OwnerID) ([]catalogdomain.Stored, error) {
	ts, err := r.q.ListLatestTemplates(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list templates")
	}
	out := make([]catalogdomain.Stored, 0, len(ts))
	for _, t := range ts {
		out = append(out, toStored(t))
	}
	return out, nil
}

func (r *repo) openDevice(d db.Device) (*notifydomain.Device, error) {
	var err error
	d.Token, err = r.vault.Open("devices:"+d.ID, d.Token)
	if err != nil {
		return nil, err
	}
	return &notifydomain.Device{ID: d.ID, Owner: kernel.OwnerID(d.OwnerID), Provider: d.Provider, Token: raw(d.Token), Name: d.Name,
		CreatedAt: tm(d.CreatedAt), LastOKAt: tm(d.LastOkAt), DisabledAt: nullTime(d.DisabledAt), SignIn: d.SigninRef,
		BadgeOthers: int(d.BadgeOthers)}, nil
}

func (r *repo) CreateDevice(ctx context.Context, d *notifydomain.Device) error {
	return wrap(r.q.CreateDevice(ctx, db.CreateDeviceParams{ID: d.ID, OwnerID: string(d.Owner), Provider: d.Provider,
		Token: r.vault.Seal("devices:"+d.ID, string(d.Token)), Name: d.Name, CreatedAt: ms(d.CreatedAt), LastOkAt: ms(d.LastOKAt), DisabledAt: nullMS(d.DisabledAt), SigninRef: d.SignIn}), "create device")
}

func (r *repo) GetDevice(ctx context.Context, owner kernel.OwnerID, id string) (*notifydomain.Device, error) {
	d, err := r.q.GetDevice(ctx, db.GetDeviceParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, "device"); err != nil {
		return nil, err
	}
	return r.openDevice(d)
}

func (r *repo) GetDeviceByToken(ctx context.Context, owner kernel.OwnerID, provider string, token json.RawMessage) (*notifydomain.Device, error) {
	if r.vault != nil {
		id, err := r.deviceForToken(ctx, owner, provider, string(token))
		if err != nil {
			return nil, err
		}
		return r.GetDevice(ctx, owner, id)
	}
	d, err := r.q.GetDeviceByToken(ctx, db.GetDeviceByTokenParams{OwnerID: string(owner), Provider: provider, Token: string(token)})
	if err := notFound(err, "device"); err != nil {
		return nil, err
	}
	return r.openDevice(d)
}

func (r *repo) EnableDevice(ctx context.Context, owner kernel.OwnerID, id, name, signIn string) error {
	return wrap(r.q.EnableDevice(ctx, db.EnableDeviceParams{OwnerID: string(owner), ID: id, Name: name, SigninRef: signIn}), "enable device")
}

func (r *repo) DisableDevice(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	return wrap(r.q.DisableDevice(ctx, db.DisableDeviceParams{OwnerID: string(owner), ID: id, DisabledAt: nullMS(&at)}), "disable device")
}

func (r *repo) DisableSignInDevice(ctx context.Context, owner kernel.OwnerID, id, signIn string, at time.Time) error {
	return wrap(r.q.DisableSignInDevice(ctx, db.DisableSignInDeviceParams{OwnerID: string(owner), ID: id, SigninRef: signIn,
		DisabledAt: nullMS(&at)}), "disable device")
}

func (r *repo) MarkDeviceReached(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	return wrap(r.q.MarkDeviceReached(ctx, db.MarkDeviceReachedParams{OwnerID: string(owner), ID: id, LastOkAt: ms(at)}), "update device")
}

func (r *repo) SetDeviceBadgeOthers(ctx context.Context, owner kernel.OwnerID, id string, n int) error {
	rows, err := r.q.SetDeviceBadgeOthers(ctx, db.SetDeviceBadgeOthersParams{OwnerID: string(owner), ID: id, BadgeOthers: int64(n)})
	if err != nil {
		return wrap(err, "set device badge")
	}
	if rows == 0 {
		return kernel.NotFound("no device %s", id)
	}
	return nil
}

func (r *repo) ListActiveDevices(ctx context.Context, owner kernel.OwnerID) ([]notifydomain.Device, error) {
	ds, err := r.q.ListActiveDevices(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list devices")
	}
	return openRows(ds, r.openDevice)
}

func (r *repo) CreateNotification(ctx context.Context, e *notifydomain.Entry) error {
	return wrap(r.q.CreateNotification(ctx, db.CreateNotificationParams{ID: e.ID, OwnerID: string(e.Owner), DeviceID: e.DeviceID,
		Provider: e.Provider, Title: e.Title, Body: e.Body, ThreadID: e.ThreadID, Status: e.Status, Error: e.Error,
		CreatedAt: ms(e.CreatedAt), Kind: e.Kind}), "log notification")
}

func (r *repo) ListNotifications(ctx context.Context, owner kernel.OwnerID, limit int) ([]notifydomain.Entry, error) {
	ns, err := r.q.ListNotifications(ctx, db.ListNotificationsParams{OwnerID: string(owner), RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list notifications")
	}
	out := make([]notifydomain.Entry, 0, len(ns))
	for _, n := range ns {
		out = append(out, notifydomain.Entry{ID: n.ID, Owner: kernel.OwnerID(n.OwnerID), DeviceID: n.DeviceID, Provider: n.Provider,
			Title: n.Title, Body: n.Body, ThreadID: n.ThreadID, Status: n.Status, Error: n.Error, CreatedAt: tm(n.CreatedAt), Kind: n.Kind})
	}
	return out, nil
}

func (r *repo) LastSentForThread(ctx context.Context, owner kernel.OwnerID, threadID, kind string) (time.Time, error) {
	v, err := r.q.LastNotificationForThread(ctx, db.LastNotificationForThreadParams{OwnerID: string(owner), ThreadID: threadID, Kind: kind})
	if err != nil {
		return time.Time{}, wrap(err, "last notification")
	}
	if v == 0 {
		return time.Time{}, nil
	}
	return tm(v), nil
}

// LastFailedForDevice is when a device last had a failed notification of one
// kind, or the zero time if none.
func (r *repo) LastFailedForDevice(ctx context.Context, owner kernel.OwnerID, deviceID, kind string) (time.Time, error) {
	v, err := r.q.LastFailedNotificationForDevice(ctx, db.LastFailedNotificationForDeviceParams{OwnerID: string(owner),
		DeviceID: deviceID, Kind: kind})
	if err != nil {
		return time.Time{}, wrap(err, "last failed notification")
	}
	if v == 0 {
		return time.Time{}, nil
	}
	return tm(v), nil
}

// GetSetting returns a stored setting, or a NotFound error.
func (r *repo) GetSetting(ctx context.Context, key string) (string, error) {
	v, err := r.q.GetSetting(ctx, key)
	if err := notFound(err, "setting "+key); err != nil {
		return "", err
	}
	if sqlstore.SecretSetting(key) {
		return r.vault.Open("settings:"+key, v)
	}
	return v, nil
}

// SetSetting stores a setting.
func (r *repo) SetSetting(ctx context.Context, key, value string) error {
	return wrap(r.q.SetSetting(ctx, db.SetSettingParams{Key: key, Value: r.setting(key, value)}), "set setting")
}
