package template

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// markdown marks a normalized string that Render turns into {"md", "html"}.
type markdown string

// checkBlock validates one filled slot and returns its normalized value, or
// nil when it has problems.
func checkBlock(c *checker, s Slot, v any) any {
	spec := specs[s.Block]
	lim := spec.max
	if s.Max > 0 {
		lim = s.Max
	}
	top := fmt.Sprintf("slot %q", s.Name)
	n := len(c.problems) + c.extra
	var out any
	switch s.Block {
	case BlockText:
		out = checkText(c, top, v, lim)
	case BlockCallout:
		out = checkCallout(c, top, v, lim)
	case BlockChecklist:
		out = checkChecklist(c, top, v, lim)
	case BlockList:
		out = checkList(c, top, v, lim)
	case BlockImage, BlockVideo, BlockWebpage, BlockFile:
		out = c.fileValue(top, v, s.Block)
	case BlockGallery:
		out = checkGallery(c, top, v, lim)
	case BlockCompare:
		out = checkCompare(c, top, v)
	case BlockChart:
		out = checkChart(c, top, v)
	case BlockTable:
		out = checkTable(c, top, v, lim)
	case BlockMetrics:
		out = checkMetrics(c, top, v, lim)
	case BlockCode:
		out = checkCode(c, top, v)
	case BlockDiff:
		out = checkDiff(c, top, v)
	case BlockDiagram:
		out = checkDiagram(c, top, v)
	case BlockLinks:
		out = checkLinks(c, top, v, lim)
	case BlockChoices:
		out = checkChoices(c, top, v, lim)
	}
	if len(c.problems)+c.extra != n {
		return nil
	}
	return out
}

// compact renders a JSON value briefly for error messages.
func compact(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // values here came from decodeJSON, so they always encode
	s := strings.TrimSpace(buf.String())
	if len(s) > 60 {
		s = s[:57] + "..."
	}
	return s
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
