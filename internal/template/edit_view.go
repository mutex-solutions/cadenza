package template

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// EditView inserts a single filled slot, or carries earlier additions over
// to a re-filled form. An added file is never rendered again.
func EditView(old, change json.RawMessage, add bool, at int) (json.RawMessage, error) {
	var before, after View
	if before.read(old, true) != nil || after.read(change, true) != nil {
		return nil, kernel.Invalid("choose a page")
	}
	if add {
		if len(after.Slots) != 1 {
			return nil, kernel.Invalid("add one block at a time")
		}
		if err := before.insert(after.Slots[0], at); err != nil {
			return nil, err
		}
		return encode(before)
	}
	for i, slot := range before.Slots {
		// The sentence for the rest was about the view before this one.
		if slot.Added && !slot.isRestNotice() {
			if err := after.insert(slot, min(i, len(after.Slots))); err != nil {
				return nil, err
			}
		}
	}
	return encode(after)
}

func (v *View) insert(slot ViewSlot, at int) error {
	if at < 0 || at > len(v.Slots) || len(v.Slots) >= MaxLayoutBlocks {
		return kernel.Invalid("choose a place for one block")
	}
	if fullPage(*v) {
		return kernel.Invalid("use at most 20 custom blocks")
	}
	slot.Added = true
	for i := 1; ; i++ {
		slot.Name = fmt.Sprintf("added_%d", i)
		if !slices.ContainsFunc(v.Slots, func(s ViewSlot) bool { return s.Name == slot.Name }) {
			break
		}
	}
	v.Slots = slices.Insert(v.Slots, at, slot)
	for i, p := range v.Pages {
		if at < len(p.Slots) || i == len(v.Pages)-1 {
			if len(p.Slots) >= MaxSlots {
				return kernel.Invalid("page full")
			}
			v.Pages[i].Slots = slices.Insert(p.Slots, at, slot.Name)
			break
		}
		at -= len(p.Slots)
	}
	return nil
}

func fullPage(v View) bool {
	count := 0
	for _, slot := range v.Slots {
		if slot.Block != BlockWebpage {
			continue
		}
		m, _ := slot.Value.(map[string]any)
		f, _ := m["file"].(map[string]any)
		if f["block"] != nil {
			count++
		}
	}
	return count >= 20
}
