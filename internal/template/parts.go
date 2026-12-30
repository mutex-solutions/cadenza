package template

import (
	"encoding/json"
	"errors"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/jsonlist"
)

// MaxViewParts allows every page a full set of slots.
const MaxViewParts = MaxPages * MaxSlots

// CheckParts counts the lists of a view or template definition on arrival,
// before even the file names are read. Stored views keep their original parts.
func CheckParts(raw []byte) error {
	slots := jsonlist.Bounded{Max: MaxViewParts}
	pages := jsonlist.Bounded{Max: MaxViewParts, Each: func(page []byte) error {
		return countParts(page, &struct{ Slots jsonlist.Bounded }{slots})
	}}
	return json.Unmarshal(raw, &struct{ Slots, Pages jsonlist.Bounded }{slots, pages})
}

func tooManyViewParts(raw []byte) bool { return errors.Is(CheckParts(raw), jsonlist.ErrTooLong) }

// CheckFields counts a block's fields and the fields of its lists.
func CheckFields(raw []byte) error {
	none := jsonlist.Bounded{Max: 0}
	nested := jsonlist.Bounded{Max: MaxViewParts, Each: func(field []byte) error {
		return countParts(field, &struct{ Fields jsonlist.Bounded }{none})
	}}
	fields := jsonlist.Bounded{Max: MaxViewParts, Each: func(field []byte) error {
		return countParts(field, &struct{ Fields jsonlist.Bounded }{nested})
	}}
	return countParts(raw, &struct{ Fields jsonlist.Bounded }{fields})
}

// Leave other errors to the reader, which can for instance use a view
// without its pages when their shape is unknown.
func countParts(raw []byte, lists any) error {
	if err := json.Unmarshal(raw, lists); errors.Is(err, jsonlist.ErrTooLong) {
		return err
	}
	return nil
}

func tooManyParts() error {
	return kernel.Invalid("too many parts in a template or block").WithFix("split it into smaller parts")
}
