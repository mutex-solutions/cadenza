package template

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// BlockLookup resolves a name once per page. A nil definition with ok true
// lets readers check the shape of a template without its author's catalog.
type BlockLookup func(string) (*CustomBlock, int, bool)

// SingleBlock treats an entire form as the value of one slot.
func SingleBlock(name string, version int, lookup BlockLookup) Definition {
	title := ""
	if b, _, ok := lookup(name); ok && b != nil {
		title = b.Title
	}
	return Definition{Name: name, Title: title, Version: version, Slots: []Slot{{Name: "block", Block: Block(name), Required: true}}, blocks: lookup, single: true}
}

// WithBlocks is d filled with the blocks that lookup finds.
func (d Definition) WithBlocks(lookup BlockLookup) Definition {
	d.blocks = lookup
	return d
}

func (c *checker) custom(lookup BlockLookup, s Slot, v any) any {
	b, version, ok := lookup(string(s.Block))
	if !ok {
		c.add("unknown block "+string(s.Block), "choose a block in use")
		return nil
	}
	if b == nil {
		if c.mode == Remote {
			c.add("missing block "+string(s.Block), "choose another block")
		}
		return v
	}
	if c.mode == Local {
		c.localPictures(b.Fields, v)
	}
	if len(c.res.Refs) >= 20 {
		c.add("too many blocks", "use at most 20")
		return nil
	}
	data, _ := encode(v)
	if c.example {
		if err := fitting.check(*b, data); err != nil {
			c.add(err.Error(), "check the fields of "+b.Name)
			return nil
		}
		c.res.Refs = append(c.res.Refs, media.FileRef{})
		return nil
	}
	page, pics, err := FillPictures(*b, data)
	if err != nil {
		c.add(err.Error(), "check the fields of "+b.Name)
		return nil
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(page))
	ref := media.FileRef{Name: fmt.Sprintf("%s-%d.block.html", b.Name, len(c.res.Refs)+1), Size: int64(len(page)), SHA256: hash, Type: media.TypeHTML, Block: &media.BlockUse{Name: b.Name, Title: b.Title, Version: version, Data: data, Pictures: pics}}
	if c.res.HTML == nil {
		c.res.HTML = map[string]string{}
	}
	c.res.HTML[hash] = string(page)
	c.res.Refs = append(c.res.Refs, ref)
	return map[string]any{"file": ref}
}

// A local picture uses the usual {"file":"path"}. Validate the remaining
// fields with a stand-in; ReplacePaths operates on the original data.
func (c *checker) localPictures(fields []Field, v any) {
	obj, _ := v.(map[string]any)
	for _, f := range fields {
		switch f.Type {
		case "list":
			rows, _ := obj[f.Name].([]any)
			for _, row := range rows {
				c.localPictures(f.Fields, row)
			}
		case "picture":
			val, _ := obj[f.Name].(map[string]any)
			if path, ok := val["file"].(string); ok {
				c.localPath(f.Name, path, BlockImage)
				obj[f.Name] = media.DrawingImage{Name: "sample.webp", Type: media.TypeWebP, Size: 1, SHA256: strings.Repeat("0", 64)}
			}
		}
	}
}
