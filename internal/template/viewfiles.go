package template

import (
	"encoding/json"

	"github.com/mutex-solutions/cadenza/internal/kernel"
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
		fileVisitor(fs.add).block(s.Block, s.Value)
	}
	return fs.refs
}

// DataFiles are the stored files in the data a View was made from, once
// each. The View names each slot's block; the data alone does not, unless
// it is a layout, whose blocks name themselves.
func DataFiles(view, data json.RawMessage) []media.FileRef {
	var slots map[string]any
	if json.Unmarshal(data, &slots) != nil {
		return nil
	}
	var fs foundFiles
	fileVisitor(fs.add).data(view, slots)
	return fs.refs
}

// StoredData is data with each file's stored type, as the View made from it
// has: an agent may send the type it read (media.FileRef.Shown). Data that
// needs no change stays as it was sent.
func StoredData(view, data json.RawMessage) (json.RawMessage, error) {
	v, err := decodeJSON(data)
	if err != nil {
		return nil, kernel.Internal(err, "template: decoding checked data")
	}
	slots, _ := v.(map[string]any)
	changed := false
	fileVisitor(func(value map[string]any, ref media.FileRef) {
		if stored := ref.Stored(); stored != ref {
			value["file"], changed = stored, true
		}
	}).data(view, slots)
	if !changed {
		return data, nil
	}
	out, err := encode(v)
	if err != nil {
		return nil, kernel.Internal(err, "template: encoding data")
	}
	return out, nil
}

type foundFiles struct {
	refs []media.FileRef
	seen map[string]bool
}

func (fs *foundFiles) add(_ map[string]any, ref media.FileRef) {
	if fs.seen[ref.SHA256] {
		return
	}
	if fs.seen == nil {
		fs.seen = map[string]bool{}
	}
	fs.seen[ref.SHA256] = true
	fs.refs = append(fs.refs, ref)
}

// fileVisitor is called with every file value it finds, {"file": {...}}, and
// the reference in it.
type fileVisitor func(value map[string]any, ref media.FileRef)

// data visits the files in the data a View was made from (DataFiles).
func (visit fileVisitor) data(view json.RawMessage, slots map[string]any) {
	if _, ok := slots[PagesKey]; ok {
		eachLayoutBlock(any(slots), func(b Block, m map[string]any) { visit.block(b, m["value"]) })
		return
	}
	// A View that can't be read names no blocks, so every slot is searched.
	var v View
	_ = json.Unmarshal(view, &v)
	blocks := map[string]Block{}
	for _, s := range v.Slots {
		blocks[s.Name] = s.Block
	}
	for _, name := range sortedKeys(slots) {
		visit.block(blocks[name], slots[name])
	}
}

func (visit fileVisitor) block(b Block, v any) {
	switch b {
	case BlockImage, BlockVideo, BlockFile, BlockWebpage:
		visit.file(v)
	case BlockGallery:
		items, _ := v.([]any)
		for _, it := range items {
			visit.file(it)
		}
	case BlockCompare:
		m, _ := v.(map[string]any)
		visit.file(m["before"])
		visit.file(m["after"])
	default:
		if b.mayShowFiles() {
			visit.anywhere(v)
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

func (visit fileVisitor) file(v any) {
	m, _ := v.(map[string]any)
	f, ok := m["file"].(map[string]any)
	if !ok {
		return
	}
	var ref media.FileRef
	if b, err := json.Marshal(f); err == nil && json.Unmarshal(b, &ref) == nil && ref.SHA256 != "" {
		visit(m, ref)
	}
}

func (visit fileVisitor) anywhere(v any) {
	switch x := v.(type) {
	case map[string]any:
		visit.file(x)
		for _, k := range sortedKeys(x) {
			visit.anywhere(x[k])
		}
	case []any:
		for _, e := range x {
			visit.anywhere(e)
		}
	}
}
