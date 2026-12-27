package store

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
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
