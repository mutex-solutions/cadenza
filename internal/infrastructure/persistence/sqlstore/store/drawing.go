package store

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// AddDrawingPictures runs with the artifact locked. The only attachment
// becomes the second one, behind the new picture.
func (r *repo) AddDrawingPictures(ctx context.Context, p *library.Post) error {
	n, err := r.q.SetDrawingPNG(ctx, db.SetDrawingPNGParams{PostID: p.ID, File: toJSON(p.Attachments[0].File)})
	if err != nil {
		return wrap(err, "set drawing picture")
	}
	if n != 1 {
		return kernel.NotFound("drawing not found")
	}
	if err = r.q.CreateAttachment(ctx, db.CreateAttachmentParams{PostID: p.ID, Idx: 1, File: toJSON(p.Attachments[1].File)}); err != nil {
		return wrap(err, "store drawing file")
	}
	return r.addArtifactFiles(ctx, p.Owner, p.ThreadID, p.Files)
}

// One read for the page, from the frozen copies rather than the originals.
func (a libraryStore) drawingCopies(ctx context.Context, owner kernel.OwnerID, page []library.PageRow) error {
	var ids []string
	byID := map[string]*library.PageRow{}
	for i := range page {
		row := &page[i]
		if row.SharedSlug != "" && row.Kind == librarydomain.KindDrawing {
			ids = append(ids, row.ID)
			byID[row.ID] = row
		}
	}
	if len(ids) == 0 {
		return nil
	}
	query, args := sqlstore.SharedPicturesSQL(a.s.dialect, string(owner), ids)
	rows, err := a.s.p.QueryContext(ctx, query, args...)
	if err != nil {
		return wrap(err, "read drawing copies")
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var picture *string
		if err := rows.Scan(&id, &picture); err != nil {
			return wrap(err, "read drawing picture")
		}
		if picture != nil {
			// A broken preview need not cost the row.
			byID[id].SharedPicture, _ = fromJSON[*media.FileRef](*picture)
		}
	}
	return wrap(rows.Err(), "read drawing copies")
}
