package template

import "strings"

// question reads the question and choice titles from the checked slots.
func (d Definition) question(vals map[string]any) (text string, choices []string) {
	q := d.Ask
	if q == nil {
		return "", nil
	}
	items, _ := vals[q.FromSlot].([]any)
	for _, it := range items {
		m, _ := it.(map[string]any)
		if t, _ := m["title"].(string); t != "" {
			choices = append(choices, t)
		}
	}
	if len(choices) == 0 {
		return "", nil
	}
	if q.TextSlot != "" {
		if md, isMD := vals[q.TextSlot].(markdown); isMD {
			text = strings.TrimSpace(string(md))
		}
	}
	if text == "" {
		text = q.Text
	}
	if text == "" {
		text = DefaultQuestion
	}
	return text, choices
}
