package template

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// ViewFiles are the stored files a View's blocks show, once each, in order. A
// chart's rows are free-form and never read as files.
func ViewFiles(view json.RawMessage) []media.FileRef {
	var v View
	if json.Unmarshal(view, &v) != nil {
		return nil
	}
	var fs foundFiles
	for _, s := range v.Slots {
		fs.block(s.Block, s.Value)
	}
	return fs.refs
}

// DataFiles are the stored files in the data a View was made from, once
// each. The View names each slot's block; the data alone does not, unless
// it is a layout, whose blocks name themselves.
func DataFiles(view, data json.RawMessage) []media.FileRef {
	var v View
	var slots map[string]any
	if json.Unmarshal(data, &slots) != nil {
		return nil
	}
	if _, ok := slots[PagesKey]; ok {
		var fs foundFiles
		eachLayoutBlock(any(slots), func(b Block, m map[string]any) { fs.block(b, m["value"]) })
		return fs.refs
	}
	// A View that can't be read names no blocks, so every slot is searched.
	_ = json.Unmarshal(view, &v)
	blocks := map[string]Block{}
	for _, s := range v.Slots {
		blocks[s.Name] = s.Block
	}
	var fs foundFiles
	for _, name := range sortedKeys(slots) {
		fs.block(blocks[name], slots[name])
	}
	return fs.refs
}

type foundFiles struct {
	refs []media.FileRef
	seen map[string]bool
}

func (fs *foundFiles) block(b Block, v any) {
	switch b {
	case BlockImage, BlockVideo, BlockFile, BlockWebpage:
		fs.file(v)
	case BlockGallery:
		items, _ := v.([]any)
		for _, it := range items {
			fs.file(it)
		}
	case BlockCompare:
		m, _ := v.(map[string]any)
		fs.file(m["before"])
		fs.file(m["after"])
	default:
		if b.mayShowFiles() {
			fs.anywhere(v)
		}
	}
}

// mayShowFiles reports whether b's value may point at files. An unknown block
// may: a file missed there could be deleted as unused.
func (b Block) mayShowFiles() bool {
	switch b {
	case BlockImage, BlockVideo, BlockFile, BlockWebpage, BlockGallery, BlockCompare:
		return true
	}
	return !b.Valid()
}

func (fs *foundFiles) file(v any) {
	m, _ := v.(map[string]any)
	f, ok := m["file"].(map[string]any)
	if !ok {
		return
	}
	var ref media.FileRef
	if b, err := json.Marshal(f); err != nil || json.Unmarshal(b, &ref) != nil || ref.SHA256 == "" || fs.seen[ref.SHA256] {
		return
	}
	if fs.seen == nil {
		fs.seen = map[string]bool{}
	}
	fs.seen[ref.SHA256] = true
	fs.refs = append(fs.refs, ref)
}

func (fs *foundFiles) anywhere(v any) {
	switch x := v.(type) {
	case map[string]any:
		fs.file(x)
		for _, k := range sortedKeys(x) {
			fs.anywhere(x[k])
		}
	case []any:
		for _, e := range x {
			fs.anywhere(e)
		}
	}
}
