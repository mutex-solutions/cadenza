package publicpage

import (
	"bytes"
	"compress/flate"
	"io"
	"strings"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

const (
	// maxKept is how many bytes of drawn pages are kept in memory, compressed.
	maxKept = 4 << 20
	// keptOverhead is about what one page takes besides its text.
	keptOverhead = 512
)

// keptPages keeps the drawn part of public pages, so that a version is drawn
// once and not for each visitor: those who come meanwhile wait for the one
// drawing. The page opened longest ago goes first. Whether a visitor may open
// the page is asked each time, before this.
type keptPages struct {
	most   int
	mu     sync.Mutex
	pages  map[string]*keptPage // by the copy's id
	size   int                  // of all pages
	opened uint64
}

func newKeptPages(most int) *keptPages { return &keptPages{most: most, pages: map[string]*keptPage{}} }

// keptPage is what every visitor of one version of a page gets.
type keptPage struct {
	of    keptVersion
	drawn chan struct{} // closed once the page is drawn, or its drawing failed
	// body is what writeCopy made, compressed; nil when drawing it failed.
	body []byte
	dark bool // view.Drawn
	// opened and size belong to keptPages.mu. size is 0 until the page is drawn.
	opened uint64
	size   int
}

// keptVersion is what a drawn page depends on.
type keptVersion struct {
	base   string
	digest [32]byte
}

// page is the drawn part of c at base, from draw if it isn't kept.
func (k *keptPages) page(c *sharing.Copy, base string, draw func() view) (*keptPage, error) {
	of := keptVersion{base: base, digest: c.StoredDigest}
	k.mu.Lock()
	k.opened++
	if p := k.pages[c.ID]; p != nil && p.of == of {
		p.opened = k.opened
		k.mu.Unlock()
		if <-p.drawn; p.body != nil {
			return p, nil
		}
		alone := &keptPage{}
		return alone, alone.fill(draw())
	}
	p := &keptPage{of: of, drawn: make(chan struct{}), opened: k.opened}
	k.drop(c.ID)
	k.pages[c.ID] = p
	k.mu.Unlock()
	defer k.settle(c.ID, p) // also when drawing panics, or the others would wait forever
	return p, p.fill(draw())
}

func (p *keptPage) fill(v view) error {
	var b strings.Builder
	writeCopy(&b, v)
	var packed bytes.Buffer
	z, err := flate.NewWriter(&packed, flate.BestSpeed)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(z, b.String()); err != nil {
		return err
	}
	if err := z.Close(); err != nil {
		return err
	}
	p.dark, p.body = v.Drawn, bytes.Clone(packed.Bytes())
	return nil
}

func (p *keptPage) writeTo(w io.Writer) error {
	_, err := io.Copy(w, flate.NewReader(bytes.NewReader(p.body)))
	return err
}

// settle lets those who wait for p go on, and makes room for it.
func (k *keptPages) settle(id string, p *keptPage) {
	close(p.drawn)
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.pages[id] != p {
		return // another version took its place meanwhile
	}
	size := len(p.body) + keptOverhead
	if p.body == nil || size > k.most {
		k.drop(id)
		return
	}
	p.size = size
	k.size += size
	for k.size > k.most {
		oldest := id
		for other, o := range k.pages {
			if o.size > 0 && o.opened < k.pages[oldest].opened {
				oldest = other
			}
		}
		k.drop(oldest)
	}
}

func (k *keptPages) drop(id string) {
	if p := k.pages[id]; p != nil {
		k.size -= p.size
		delete(k.pages, id)
	}
}
