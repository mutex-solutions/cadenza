package store

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type catalogStore struct {
	catalogdomain.CatalogReader
	s *Store
}

func (c catalogStore) Change(ctx context.Context, owner kernel.OwnerID, fn func(catalogdomain.Writer) error) error {
	return c.s.runTx(ctx, func(r *repo) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if err := r.CheckAccount(ctx, owner); err != nil {
			return err
		}
		return fn(r)
	})
}

// The account lock and name checks precede this call. An older import may
// have versions without a head. Never replace those with a new version one.
func (r *repo) StartTemplate(ctx context.Context, t *catalogdomain.Stored) (bool, error) {
	if r.dialect == sqlstore.Postgres {
		// Only Postgres supports a write inside a CTE. Check the history and
		// write both rows in one round trip under the account lock.
		const start = `WITH first_version AS (
  INSERT INTO templates (owner_id, name, version, source, definition, created_at, blocks)
  SELECT $1, $2, 1, $3, $4, $5, $6
  WHERE NOT EXISTS (SELECT 1 FROM templates WHERE owner_id = $1 AND name = $2)
  RETURNING owner_id, name, version, created_at
)
INSERT INTO catalog_heads (owner_id, kind, name, use_version, created_at)
SELECT owner_id, 'template', name, version, created_at FROM first_version`
		res, err := r.write.ExecContext(ctx, start, string(t.Owner), t.Name, t.Source, string(t.Definition), ms(t.CreatedAt), templateBlocks(t))
		if err != nil {
			return false, wrap(err, "start template")
		}
		n, err := res.RowsAffected()
		return n == 1, wrap(err, "count new templates")
	}
	if _, err := r.LatestTemplate(ctx, t.Owner, t.Name); !kernel.Is(err, kernel.KindNotFound) {
		return false, err
	}
	if err := r.CreateTemplate(ctx, t); err != nil {
		return false, err
	}
	err := r.PutHead(ctx, t.Owner, catalogdomain.Head{Kind: "template", Name: t.Name, Use: 1, Created: ms(t.CreatedAt)})
	return err == nil, err
}

func (r *repo) CreateBlock(ctx context.Context, t *catalogdomain.Stored) error {
	return wrap(r.q.CreateBlock(ctx, db.CreateBlockParams{OwnerID: string(t.Owner), Name: t.Name, Version: int64(t.Version), Source: t.Source, Definition: string(t.Definition), CreatedAt: ms(t.CreatedAt)}), "add block")
}

func toHead(h db.CatalogHead) catalogdomain.Head {
	return catalogdomain.Head{Kind: h.Kind, Name: h.Name, Use: int(h.UseVersion), Waiting: int(h.WaitingVersion), Used: h.UsedAt, Deleted: h.DeletedAt, Created: h.CreatedAt}
}

func (r *repo) Head(ctx context.Context, owner kernel.OwnerID, kind, name string) (catalogdomain.Head, error) {
	h, err := r.q.CatalogHead(ctx, db.CatalogHeadParams{OwnerID: string(owner), Kind: kind, Name: name})
	return toHead(h), notFound(err, "catalog entry")
}

func (r *repo) Heads(ctx context.Context, owner kernel.OwnerID) ([]catalogdomain.Head, error) {
	rows, err := r.q.CatalogHeads(ctx, string(owner))
	out := make([]catalogdomain.Head, len(rows))
	for i, h := range rows {
		out[i] = toHead(h)
	}
	return out, wrap(err, "list catalog")
}

func (r *repo) PutHead(ctx context.Context, owner kernel.OwnerID, h catalogdomain.Head) error {
	// Retain proof of selection when an agent proposal leaves use. The
	// source marker travels with an account export, not in the definition.
	if h.Kind == "block" {
		if err := r.q.RememberBlockSelection(ctx, db.RememberBlockSelectionParams{OwnerID: string(owner), Name: h.Name, NextVersion: int64(h.Use)}); err != nil {
			return wrap(err, "remember selected block")
		}
	}
	return wrap(r.q.PutCatalogHead(ctx, db.PutCatalogHeadParams{OwnerID: string(owner), Kind: h.Kind, Name: h.Name, UseVersion: int64(h.Use), WaitingVersion: int64(h.Waiting), UsedAt: h.Used, DeletedAt: h.Deleted, CreatedAt: h.Created}), "save catalog entry")
}

func (r *repo) Versions(ctx context.Context, owner kernel.OwnerID, kind, name string) ([]catalogdomain.Stored, error) {
	var out []catalogdomain.Stored
	if kind == "block" {
		rows, err := r.q.BlockVersions(ctx, db.BlockVersionsParams{OwnerID: string(owner), Name: name})
		if err != nil {
			return nil, wrap(err, "block versions")
		}
		for _, v := range rows {
			block := catalogdomain.Stored{Owner: owner, Name: name, Version: int(v.Version), Source: v.Source, CreatedAt: tm(v.CreatedAt)}
			out = append(out, blockSource(block))
		}
	} else {
		rows, err := r.q.TemplateVersions(ctx, db.TemplateVersionsParams{OwnerID: string(owner), Name: name})
		if err != nil {
			return nil, wrap(err, "template versions")
		}
		for _, v := range rows {
			out = append(out, catalogdomain.Stored{Owner: owner, Name: name, Version: int(v.Version), Source: v.Source, CreatedAt: tm(v.CreatedAt)})
		}
	}
	return out, nil
}

func (r *repo) Threads(ctx context.Context, owner kernel.OwnerID, name string, limit int) ([]catalogdomain.Thread, error) {
	rows, err := r.q.CatalogThreads(ctx, db.CatalogThreadsParams{OwnerID: string(owner), Name: name, MaxRows: int64(limit)})
	out := make([]catalogdomain.Thread, len(rows))
	for i, row := range rows {
		out[i] = catalogdomain.Thread(row)
	}
	return out, wrap(err, "find uses")
}

func (r *repo) GetBlock(ctx context.Context, owner kernel.OwnerID, name string, version int) (*catalogdomain.Stored, error) {
	row, err := r.q.GetBlock(ctx, db.GetBlockParams{OwnerID: string(owner), Name: name, Version: int64(version)})
	if err != nil {
		return nil, notFound(err, "block")
	}
	v := blockSource(catalogdomain.Stored{Owner: kernel.OwnerID(row.OwnerID), Name: row.Name, Version: int(row.Version), Source: row.Source,
		Definition: raw(row.Definition), CreatedAt: tm(row.CreatedAt)})
	return &v, nil
}

func blockSource(v catalogdomain.Stored) catalogdomain.Stored {
	if v.Source == "agent-selected" {
		v.Source = catalogdomain.SourceAgent
		v.Selected = true
	}
	return v
}

func (r *repo) MarkCatalogUsed(ctx context.Context, owner kernel.OwnerID, kind, name string, at time.Time) error {
	return wrap(r.q.MarkCatalogUsed(ctx, db.MarkCatalogUsedParams{OwnerID: string(owner), Kind: kind, Name: name, UsedAt: ms(at)}), "record catalog use")
}
