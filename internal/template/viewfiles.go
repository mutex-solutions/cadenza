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

// CheckViewFiles checks every occurrence, even when two have the same hash.
func CheckViewFiles(raw json.RawMessage, check func(media.FileRef) error) error {
	var v View
	if err := v.read(raw, true); err != nil {
		return kernel.Invalid("invalid attachment view")
	}
	var err error
	for _, s := range v.Slots {
		fileVisitor(func(_ map[string]any, f media.FileRef) {
			if err == nil {
				err = check(f.Stored())
			}
		}).block(s.Block, s.Value)
	}
	return err
}

// DataFiles are the stored files in the data a View was made from, once
// each. The View names each slot's block; the data alone does not, unless
// it is a layout, whose blocks name themselves. What a file is made of stands
// only in the View: the data is as somebody sent it.
func DataFiles(view, data json.RawMessage) []media.FileRef {
	value, err := decodeJSON(data)
	slots, _ := value.(map[string]any)
	if err != nil || slots == nil {
		return nil
	}
	var fs foundFiles
	fileVisitor(func(m map[string]any, ref media.FileRef) {
		ref.Block, ref.Drawing = nil, nil
		fs.add(m, ref)
	}).data(view, slots)
	return fs.refs
}

// EachFile calls fn for every file the view shows and the data names, also for
// one with the hash of another: they may differ in their pictures.
func EachFile(view, data json.RawMessage, fn func(media.FileRef)) {
	visit := fileVisitor(func(_ map[string]any, f media.FileRef) { fn(f) })
	var v View
	if json.Unmarshal(view, &v) == nil {
		for _, s := range v.Slots {
			visit.block(s.Block, s.Value)
		}
	}
	if value, err := decodeJSON(data); err == nil {
		slots, _ := value.(map[string]any)
		visit.data(view, slots)
	}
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
	if ref.SHA256 == "" || fs.seen[ref.SHA256] {
		return
	}
	if fs.seen == nil {
		fs.seen = map[string]bool{}
	}
	fs.seen[ref.SHA256] = true
	fs.refs = append(fs.refs, ref)
}

// fileVisitor is called with every file value it finds, {"file": {...}}, and
// the reference in it. A malformed file gets a zero reference so validators
// can reject it while indexers keep ignoring it.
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
	f, ok := m["file"]
	if !ok {
		return
	}
	var ref media.FileRef
	if b, err := json.Marshal(f); err != nil || json.Unmarshal(b, &ref) != nil {
		ref = media.FileRef{}
	}
	visit(m, ref)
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

// WithoutBlocks leaves just the HTML file in a view sent to older hosts, with
// a label for each part they would show by its key.
func WithoutBlocks(raw json.RawMessage) (json.RawMessage, error) {
	return filterBlocks(raw, true)
}

// ForViewer leaves only the name and version on a filled file, and gives a
// label to a part an older app would show by its key.
func ForViewer(raw json.RawMessage) (json.RawMessage, error) { return filterBlocks(raw, false) }

func filterBlocks(raw json.RawMessage, remove bool) (json.RawMessage, error) {
	var v View
	if err := v.read(raw, true); err != nil {
		return nil, err
	}
	// Before the blocks go: their names are what the parts are called.
	changed := v.nameParts()
	for _, slot := range v.Slots {
		fileVisitor(func(m map[string]any, f media.FileRef) {
			if f.Block != nil {
				if remove {
					f.Block = nil
				} else {
					f = f.ForViewer()
				}
				m["file"] = f
				changed = true
			}
		}).block(slot.Block, slot.Value)
	}
	if !changed {
		return raw, nil
	}
	return encode(v)
}
