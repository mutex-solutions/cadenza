package httpapi

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// linksAt says where the links this request gets point. In Local mode pages
// are at the address the client used (linkbase), as their links are. It is nil
// when the file storage or the server's settings don't say: a client then
// judges links by itself.
func (a *API) linksAt(ctx context.Context) *spec.LinkPlaces {
	if len(a.d.PageOrigins) == 0 {
		return nil
	}
	files, err := a.d.Files.LinkOrigin(ctx)
	if err != nil {
		a.d.Log.WarnContext(ctx, "can't tell apps where files are", "err", err)
		return nil
	}
	pages := []string{}
	for _, p := range append([]string{linkbase.From(ctx)}, a.d.PageOrigins...) {
		if p != "" && !slices.Contains(pages, p) {
			pages = append(pages, p)
		}
	}
	return &spec.LinkPlaces{Files: []string{files}, Pages: pages}
}
