package template

import (
	"encoding/json"
	"strings"
	"testing"
)

// Every block's example shape (Block.Shape, shown in the templates reference
// and in fix texts) passes validation as the data of a slot of that block.
func TestEveryBlockShapeValidates(t *testing.T) {
	files := map[Block]string{BlockVideo: "./demo.mp4", BlockWebpage: "./page.html", BlockFile: "./notes.pdf"}
	for _, b := range Blocks() {
		file := files[b]
		if file == "" {
			file = "./after.webp"
		}
		shape := strings.ReplaceAll(b.Shape(), "<path>", file)
		d := Definition{Name: "shape-check", Slots: []Slot{{Name: "s", Block: b, Required: true}}}
		data := json.RawMessage(`{"s": ` + shape + `}`)
		if _, err := d.Validate(data, Local); err != nil {
			t.Errorf("block %s: its shape %s does not validate: %v", b, shape, err)
		}
	}
}
