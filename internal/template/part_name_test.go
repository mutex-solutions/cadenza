package template

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

const addedParts = `{"template":"weekly","version":1,"slots":[` +
	`{"added":true,"name":"added_1","block":"webpage","label":"","value":{"file":{"name":"weekly-numbers-1.block.html","type":"text/html","size":10,"sha256":"` + sha + `","block":{"name":"weekly-numbers","version":2,"data":{"title":"Seven"}}}}},` +
	`{"added":true,"name":"added_2","block":"metrics","label":"","value":[{"label":"Sales","value":12345678901234567890}]},` +
	`{"name":"block","block":"text","label":"","value":{"md":"Hello","html":"<p>Hello</p>"}},` +
	`{"name":"value","block":"checklist","label":"Mine","value":[]},` +
	`{"name":"summary","block":"text","label":"","value":{"md":"Short","html":"<p>Short</p>"}}]}`

func TestReadersGetTheNamesOfAddedParts(t *testing.T) {
	for name, view := range map[string]func(json.RawMessage) (json.RawMessage, error){"people": ForViewer, "older servers": WithoutBlocks} {
		got, err := view(json.RawMessage(addedParts))
		if err != nil {
			t.Fatal(err)
		}
		var v View
		if err := v.read(got, true); err != nil {
			t.Fatal(err)
		}
		labels, keys := "", ""
		for _, s := range v.Slots {
			labels += s.Label + "|"
			keys += s.Name + "|"
		}
		if labels != "Weekly numbers|Key numbers|Text|Mine||" {
			t.Errorf("%s: labels %q", name, labels)
		}
		if keys != "added_1|added_2|block|value|summary|" {
			t.Errorf("%s: the keys changed: %q", name, keys)
		}
		if !strings.Contains(string(got), "12345678901234567890") {
			t.Errorf("%s: a number was rounded: %s", name, got)
		}
	}
}

func TestTextNamesAddedParts(t *testing.T) {
	got := ViewText(json.RawMessage(addedParts))
	for _, want := range []string{"Weekly numbers\ntitle: Seven", "Key numbers\nSales", "Text\nHello"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "added_") {
		t.Errorf("shows a key:\n%s", got)
	}
}

// The apps have the same names: a public page and the app must agree.
func TestBlockTitlesMatchTheApps(t *testing.T) {
	src, err := os.ReadFile("../../client/packages/app-state/src/templates/words.ts")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(src), "const BLOCKS")
	table, _, _ := strings.Cut(rest, "};")
	rows := regexp.MustCompile(`(\w+): "([^"]+)"`).FindAllStringSubmatch(table, -1)
	if len(rows) != len(blockTitles) {
		t.Errorf("the apps name %d blocks, the server %d", len(rows), len(blockTitles))
	}
	for _, r := range rows {
		if blockTitles[r[1]] != r[2] {
			t.Errorf("%s: the apps say %q, the server %q", r[1], r[2], blockTitles[r[1]])
		}
	}
	for in, want := range map[string]string{"weekly-numbers": "Weekly numbers", "ui-map": "UI map", "week_of": "Week of", "élan": "Élan", "": ""} {
		if got := BlockTitle(in); got != want {
			t.Errorf("BlockTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
