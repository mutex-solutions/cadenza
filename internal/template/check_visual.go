// Checks for the visual blocks: gallery, compare and chart.

package template

import (
	"fmt"
	"strings"
)

func checkGallery(c *checker, where string, v any, lim int) any {
	shape := c.galleryShape()
	a, ok := c.arr(where, v, specs[BlockGallery].noun, shape, lim)
	if !ok {
		return nil
	}
	itemShape := strings.TrimSuffix(strings.TrimPrefix(shape, "["), "]")
	out := make([]any, 0, len(a))
	for i, it := range a {
		w := item(where, i)
		m, ok := c.obj(w, it, "an image with an optional caption", itemShape, "file", "alt", "caption")
		if !ok {
			continue
		}
		o := map[string]any{}
		if f, ok := c.field(m, w, "file", itemShape); ok {
			if t := c.fileTarget(w, f, BlockImage); t != nil {
				o["file"] = t
			}
		}
		c.optStr(m, o, w, "alt")
		c.optStr(m, o, w, "caption")
		out = append(out, o)
	}
	return out
}

func checkCompare(c *checker, where string, v any) any {
	shape := c.compareShape()
	m, ok := c.obj(where, v, specs[BlockCompare].noun, shape, "before", "after", "caption")
	if !ok {
		return nil
	}
	out := map[string]any{}
	for _, side := range []string{"before", "after"} {
		if f, ok := c.field(m, where, side, shape); ok {
			if fv := c.fileValue(fmt.Sprintf("%s field %q", where, side), f, BlockImage); fv != nil {
				out[side] = fv
			}
		}
	}
	c.optStr(m, out, where, "caption")
	return out
}

func checkChart(c *checker, where string, v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		c.need(where, specs[BlockChart].noun, specs[BlockChart].shape)
		return nil
	}
	if len(m) == 0 {
		c.add(where+" is an empty chart", "pass a Vega-Lite spec, e.g. "+specs[BlockChart].shape)
		return nil
	}
	// usermeta.embedOptions would override the viewer's own options;
	// a chart never needs usermeta to draw.
	delete(m, "usermeta")
	return m
}
