package catalog

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// summary is what a list says of a stored version. The version itself may be
// 256 KB, and a list has hundreds.
type summary struct {
	title, useFor, source string
	blocks                []string // of the owner, that a template has slots for
	invalid               bool
}

// summaryKey names a version. A stored definition never changes; created
// tells a name from the same one in an account that was deleted.
type summaryKey struct {
	owner      kernel.OwnerID
	kind, name string
	version    int
	created    int64
}

// summaries keeps what lists showed last, so asking again reads no version.
type summaries struct {
	mu   sync.Mutex
	kept map[summaryKey]summary
}

const (
	maxSummaries    = 2048
	maxSummaryBytes = 2 << 10 // one from before a limit may be longer, and isn't kept
)

func (s *summaries) get(k summaryKey) (summary, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.kept[k]
	return v, ok
}

func (s *summaries) keep(k summaryKey, v summary) {
	if len(v.title)+len(v.useFor) > maxSummaryBytes {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept == nil {
		s.kept = map[summaryKey]summary{}
	}
	for old := range s.kept {
		if len(s.kept) < maxSummaries {
			break
		}
		delete(s.kept, old)
	}
	s.kept[k] = v
}

// summary describes the version of h in use. With a sample it also draws a
// template's example, which is not kept.
func (s *Service) summary(ctx context.Context, owner kernel.OwnerID, h catalogdomain.Head, sample bool) (out summary, html string, err error) {
	key := summaryKey{owner, h.Kind, h.Name, h.Use, h.Created}
	if v, ok := s.seen.get(key); ok && (!sample || h.Kind == "block" || v.invalid) {
		return v, "", nil
	}
	get := s.repo.GetTemplate
	if h.Kind == "block" {
		get = s.repo.GetBlock
	}
	r, err := get(ctx, owner, h.Name, h.Use)
	if err != nil {
		return out, "", err
	}
	out.source = r.Source
	if h.Kind == "block" {
		// Definitions are checked on save. Lists need only the description.
		var b struct {
			Title  string `json:"title"`
			UseFor string `json:"use_for"`
		}
		out.invalid = json.Unmarshal(r.Definition, &b) != nil
		out.title, out.useFor = kernel.StoredCatalogTitle(b.Title), template.CleanLine(b.UseFor)
	} else {
		// Check the stored definition without loading each block. A removed
		// block is still named by entry so the owner can repair the template.
		d, err := template.StoredDefinition(r.Definition, anyBlock)
		out.invalid = err != nil
		out.title, out.useFor, out.blocks = d.Title, d.UseFor, customBlocks(d)
		if sample && !out.invalid {
			html = sampleHTML(d)
		}
	}
	s.seen.keep(key, out)
	return out, html, nil
}
