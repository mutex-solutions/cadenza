package template

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// textsOf is a template with one text of each kind, as JSON strings.
func textsOf(texts map[string]string) json.RawMessage {
	get := func(key, usual string) string {
		if s, ok := texts[key]; ok {
			usual = s
		}
		b, _ := json.Marshal(usual)
		return string(b)
	}
	return json.RawMessage(fmt.Sprintf(`{"name":"week","use_for":%s,"guide":%s,"slots":[{"name":"options","block":"choices","required":true,"label":%s,"hint":%s}],
		"question":{"from_slot":"options","text":%s},"example":{"options":[{"title":"A"},{"title":"B"}]}}`,
		get("use_for", "Mondays"), get("guide", "Fill it."), get("label", "Options"), get("hint", "Two or more"), get("question", "Which one?")))
}

func TestATemplateTakesOnlyCleanTexts(t *testing.T) {
	for _, field := range []string{"use_for", "guide", "label", "hint", "question"} {
		for _, bad := range []string{"\x1b[31mred", "a\u202eb", "a\u2066b", "a\u2028b", "a\u0085b", "a\x7fb"} {
			if _, err := ParseDefinition(textsOf(map[string]string{field: bad})); err == nil {
				t.Errorf("%s takes %q", field, bad)
			}
		}
		_, err := ParseDefinition(textsOf(map[string]string{field: "one\ntwo"}))
		if lines := field == "guide" || field == "question"; lines != (err == nil) {
			t.Errorf("%s with two lines: %v", field, err)
		}
		if _, err := ParseDefinition(textsOf(map[string]string{field: "Báo cáo tuần 👩🏽\u200d💻, “می\u200cخواهم”"})); err != nil {
			t.Errorf("%s: %v", field, err)
		}
	}
}

// A template saved before its texts were checked opens, and reads clean.
func TestASavedTemplateReadsClean(t *testing.T) {
	raw := textsOf(map[string]string{"use_for": "Mondays\n\nand \u202eFridays", "guide": "# Fill\n\n\tit \x1b[31m", "label": "Title\n\nmore", "hint": "one\ntwo", "question": "Which\none?\x1b"})
	d, err := StoredDefinition(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{d.UseFor, d.Guide, d.Slots[0].Label, d.Slots[0].Hint, d.Ask.Text}
	want := []string{"Mondays and Fridays", "# Fill\n\n\tit [31m", "Title more", "one two", "Which\none?"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("reads %q, want %q", got[i], want[i])
		}
	}
	again, _ := json.Marshal(d)
	if _, err := ParseDefinition(again); err != nil {
		t.Errorf("can't be saved again: %v", err)
	}
	if _, err := ParseDefinition(ShownDefinition(raw)); err != nil {
		t.Errorf("as shown it can't be saved again: %v", err)
	}
}

func TestASavedTemplateWithNothingToReadStillOpens(t *testing.T) {
	d, err := StoredDefinition(textsOf(map[string]string{"use_for": "\x1b", "guide": "\u202e", "label": "\x1b"}), nil)
	if err != nil || d.UseFor != "week" || d.Guide != "week" || d.Slots[0].Label != "Options" {
		t.Errorf("%q %q %+v %v", d.UseFor, d.Guide, d.Slots, err)
	}
}

func TestASavedBlockReadsClean(t *testing.T) {
	raw := json.RawMessage(`{"name":"card","use_for":"a\nb","guide":"c\u001b\nd","fields":[{"name":"rows","type":"list","label":"e\nf","fields":[{"name":"x","type":"text","hint":"g\u202eh"}]}],"html":"<b>{{#rows}}{{x}}{{/rows}}</b>","sample":{"rows":[{"x":"1"}]}}`)
	b, err := StoredBlock("card", raw)
	if err != nil || b.UseFor != "a b" || b.Guide != "c\nd" || b.Fields[0].Label != "e f" || b.Fields[0].Fields[0].Hint != "gh" {
		t.Errorf("%+v %v", b, err)
	}
	if _, err := ParseBlock(ShownDefinition(raw)); err != nil {
		t.Errorf("as shown it can't be saved again: %v", err)
	}
}

func TestACleanDefinitionIsShownAsSaved(t *testing.T) {
	for _, raw := range []string{string(textsOf(nil)), everyPlace, `{"name":1}`, `[]`, ``} {
		if got := ShownDefinition(json.RawMessage(raw)); string(got) != raw {
			t.Errorf("%s became %s", raw, got)
		}
	}
}

func TestAViewFromElsewhereHasLabelsOnOneLine(t *testing.T) {
	view, err := Rerender(json.RawMessage(`{"template":"week","version":1,"slots":[{"name":"a","block":"text","label":"Title\n\n\u202emore","value":{"md":"x"}}]}`), asIs{})
	if err != nil || !strings.Contains(string(view), `"label":"Title more"`) {
		t.Errorf("%s %v", view, err)
	}
}

var unseenSigns = []string{"\u200b", "\u200e", "\u200f", "\u3164", "\ufeff", "\u00ad", "\u2060"}

// fill puts text in place at of the n places of a definition, and "ok" in the others.
func fill(shape string, n, at int, text string) json.RawMessage {
	args := make([]any, n)
	for i := range args {
		args[i] = "ok"
	}
	args[at] = text
	return json.RawMessage(fmt.Sprintf(shape, args...))
}

// The short texts of a template or block follow its title: what nobody sees is
// refused in a new one, and a saved one reads without it.
func TestShortTextsOfATemplateHideNothing(t *testing.T) {
	for _, sign := range unseenSigns {
		for _, field := range []string{"use_for", "label", "hint"} {
			raw := textsOf(map[string]string{field: "Pass" + sign + "word"})
			if _, err := ParseDefinition(raw); err == nil || !strings.Contains(err.Error(), "invisible") {
				t.Errorf("a %s with %q: %v", field, sign, err)
			}
			d, err := StoredDefinition(raw, nil)
			if err != nil || !strings.Contains(d.UseFor+d.Slots[0].Label+d.Slots[0].Hint, "Password") {
				t.Errorf("a saved %s with %q: %v %+v", field, sign, err, d)
			}
		}
	}
}

func TestPageTitlesOfATemplateHideNothing(t *testing.T) {
	const paged = `{"name":"week","use_for":"u","guide":"g","slots":[{"name":"a","block":"text","required":true}],"pages":[{"id":"one","title":"%s","group":"%s","slots":["a"]}],"example":{"a":"x"}}`
	for _, sign := range unseenSigns {
		for at := range 2 {
			raw := fill(paged, 2, at, "Pass"+sign+"word")
			if _, err := ParseDefinition(raw); err == nil {
				t.Errorf("text %d takes %q", at, sign)
			}
			d, err := StoredDefinition(raw, nil)
			if err != nil || !strings.Contains(d.Pages[0].Title+d.Pages[0].Group, "Password") {
				t.Errorf("saved text %d with %q: %v %+v", at, sign, err, d.Pages)
			}
		}
	}
	d, err := StoredDefinition(fill(paged, 2, 0, "\u200b"), nil)
	if err != nil || d.Pages[0].Title != "one" {
		t.Errorf("a saved title with nothing to read: %+v %v", d.Pages, err)
	}
}

// A saved choice stays as it is: filled pages hold it.
func TestShortTextsOfABlockHideNothing(t *testing.T) {
	const block = `{"name":"card","use_for":"%s","fields":[{"name":"x","type":"choice","label":"%s","hint":"%s","choices":["a","%s"]}],"html":"<b>{{x}}</b>","sample":{"x":"a"}}`
	for _, sign := range unseenSigns {
		text := "Pass" + sign + "word"
		for at := range 4 {
			raw := fill(block, 4, at, text)
			if _, err := ParseBlock(raw); err == nil || !strings.Contains(err.Error(), "invisible") {
				t.Errorf("text %d with %q: %v", at, sign, err)
			}
			b, err := StoredBlock("card", raw)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"ok", "ok", "ok", "ok"}
			want[at] = "Password"
			if at == 3 {
				want[at] = text
			}
			if got := []string{b.UseFor, b.Fields[0].Label, b.Fields[0].Hint, b.Fields[0].Choices[1]}; !slices.Equal(got, want) {
				t.Errorf("saved texts with %q read %q, want %q", sign, got, want)
			}
		}
	}
}

// Pages an agent lays out keep the signs their author typed.
func TestALayoutKeepsDirectionMarks(t *testing.T) {
	if _, err := ParseLayout(json.RawMessage(`{"$pages":[{"id":"one","title":"C\u200f","blocks":[{"block":"text","label":"C\u200e","value":"x"}]}]}`)); err != nil {
		t.Error(err)
	}
}

// A saved text is cleaned until a new one could say the same: a character
// nobody sees may have stayed only for the one after it.
func TestASavedTextIsCleanedToTheEnd(t *testing.T) {
	signs := []rune{'a', ' ', 'ก', 'ក', 'ی', '❤', '\u200b', '\u200c', '\u200d', '\ufe0f', '\u3164', '\u17b4', '\u202e', '\n'}
	var try func(text []rune, more int)
	try = func(text []rune, more int) {
		if c := CleanLine(string(text)); !seenLine(c) {
			t.Fatalf("%+q reads %+q, which a new text may not be", string(text), c)
		}
		for _, r := range signs {
			if more > 0 {
				try(append(text[:len(text):len(text)], r), more-1)
			}
		}
	}
	try(nil, 4)
	for _, text := range []string{"ก\u200b\u3164", "می\u200c\u3164", "รายงาน\u200b\ufe0f ประจำ"} {
		for _, field := range []string{"use_for", "label", "hint"} {
			raw := textsOf(map[string]string{field: text})
			if _, err := StoredDefinition(raw, nil); err != nil {
				t.Errorf("a saved %s %+q: %v", field, text, err)
			}
			if _, err := ParseDefinition(ShownDefinition(raw)); err != nil {
				t.Errorf("a %s %+q as shown can't be saved again: %v", field, text, err)
			}
		}
	}
}
