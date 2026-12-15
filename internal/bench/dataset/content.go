package dataset

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

var (
	verbs   = []string{"Fix", "Add", "Refactor", "Speed up", "Redesign", "Document", "Test", "Migrate", "Remove", "Investigate"}
	objects = []string{"checkout flow", "login page", "search index", "billing export", "image upload", "settings screen",
		"API rate limits", "nightly report", "onboarding emails", "cache layer", "dark mode", "audit log"}
	agents   = []string{"claude-code", "codex", "gemini", "claude-code", "hermes"}
	fileKind = []struct{ typ, ext string }{{media.TypeHTML, "html"}, {media.TypePNG, "png"}, {media.TypeWebP, "webp"}, {media.TypePDF, "pdf"}}
)

// content makes deterministic text, files and attachments from one random source.
type content struct {
	rng       *rand.Rand
	seed      uint64
	files     []media.FileRef
	templates []template
}

// template is a built-in template with example data that is valid as is.
type template struct {
	name string
	data json.RawMessage
}

func newContent(seed uint64, fileCount int) *content {
	c := &content{rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)), seed: seed} //nolint:gosec // deterministic test data, not security
	for i := range fileCount {
		k := fileKind[i%len(fileKind)]
		sum := sha256.Sum256(fmt.Appendf(nil, "cadenza-bench-%d-file-%d", seed, i))
		c.files = append(c.files, media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: 2048 + c.rng.Int64N(400_000),
			Type: k.typ, Name: fmt.Sprintf("file-%04d.%s", i, k.ext)})
	}
	return c
}

// loadTemplates keeps the built-in templates whose example passes the real
// check without files, so posts exercise template rendering.
func (c *content) loadTemplates(ctx context.Context, s *services, owner kernel.OwnerID) error {
	list, err := s.catalog.List(ctx, owner)
	if err != nil {
		return err
	}
	for _, t := range list.Templates {
		info, err := s.catalog.Get(ctx, owner, t.Name)
		if err != nil {
			return err
		}
		checked, err := s.catalog.Check(ctx, owner, t.Name, 0, info.Example)
		if err != nil || len(checked.Files) > 0 || checked.Question != nil {
			continue
		}
		c.templates = append(c.templates, template{name: t.Name, data: info.Example})
	}
	if len(c.templates) == 0 {
		return fmt.Errorf("no built-in template example is usable for the data set")
	}
	return nil
}

func (c *content) chance(p float64) bool { return c.rng.Float64() < p }

func (c *content) pick(list []string) string { return list[c.rng.IntN(len(list))] }

func (c *content) title(i int) string {
	return fmt.Sprintf("%s %s (#%d)", c.pick(verbs), c.pick(objects), i)
}

func (c *content) summary() string {
	return fmt.Sprintf("Changed the **%s**; %d tests pass and the %s is next.", c.pick(objects), 10+c.rng.IntN(400), c.pick(objects))
}

// attachments returns one to three attachments: mostly filled templates,
// sometimes a file.
func (c *content) attachments(blobs *knownBlobs) []library.AttachmentInput {
	n := 1 + c.rng.IntN(3)
	out := make([]library.AttachmentInput, 0, n)
	for range n {
		if c.chance(0.35) {
			f := c.files[c.rng.IntN(len(c.files))]
			blobs.add(f)
			out = append(out, library.AttachmentInput{File: &f})
			continue
		}
		t := c.templates[c.rng.IntN(len(c.templates))]
		out = append(out, library.AttachmentInput{Template: t.name, Data: t.data})
	}
	return out
}

// extraPosts is how many more versions a thread gets after its first post:
// mostly zero to two, sometimes many.
func (c *content) extraPosts() int {
	if c.chance(0.05) {
		return 5 + c.rng.IntN(15)
	}
	return c.rng.IntN(3)
}
