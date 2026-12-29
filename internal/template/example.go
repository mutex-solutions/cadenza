package template

import "encoding/json"

// StoredExample is the example of a saved template, read once to try block
// versions on it.
type StoredExample struct {
	d      Definition
	values map[string]json.RawMessage
}

// OpenStored reads a saved definition without its blocks, and its example.
func OpenStored(raw json.RawMessage) (Definition, StoredExample, error) {
	d, err := StoredDefinition(raw, func(name string) (*CustomBlock, int, bool) { return nil, 0, CustomName(name) })
	if err != nil {
		return Definition{}, StoredExample{}, err
	}
	e := StoredExample{d: d}
	_ = json.Unmarshal(d.Example, &e.values) // StoredDefinition read it as an object
	return d, e, nil
}

// Fits says whether the example fills b wherever the template has a slot for
// it. Only those slots are read, so trying each block of a template once
// reads its example once.
func (e StoredExample) Fits(b CustomBlock) bool {
	c := &checker{mode: Local, example: true}
	for _, s := range e.d.Slots {
		value, filled := e.values[s.Name]
		if string(s.Block) != b.Name || !filled {
			continue
		}
		v, err := decodeJSON(value)
		if err != nil {
			return false
		}
		if v != nil {
			c.slot, c.block = s.Name, s.Block
			c.custom(func(string) (*CustomBlock, int, bool) { return &b, 0, true }, s, v)
		}
	}
	return c.ok() && !e.d.tooManyFiles(e.d.exampleFiles+c.files())
}

func (c *checker) files() int { return len(c.res.Paths) + len(c.res.Refs) }

func (d Definition) tooManyFiles(n int) bool { return len(d.Pages) > 0 && n > MaxPagedFiles }
