package template

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestViewText(t *testing.T) {
	view := json.RawMessage(`{"template":"note","slots":[
		{"name":"summary","block":"text","label":"Summary","value":{"md":"It **works**.","html":"<p>It <b>works</b>.</p>"}},
		{"name":"shots","block":"gallery","label":"Screens","value":[{"file":{"sha256":"aa","name":"home.webp"},"caption":"Home"}]},
		{"name":"empty","block":"text","label":"Empty","value":null}]}`)
	want := "Summary\nIt **works**.\n\nScreens\nHome\n"
	if got := ViewText(view); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := ViewText(json.RawMessage(`not json`)); got != "" {
		t.Errorf("unreadable view: %q", got)
	}
}

// Figures are what a report is for: they stay in its text, as posted, next to
// what they count.
func TestViewTextKeepsTheFigures(t *testing.T) {
	view := json.RawMessage(`{"template":"data-report","slots":[
		{"name":"m","block":"metrics","label":"Key numbers","value":[
			{"label":"Orders","value":951},{"label":"p95","value":120.50,"before":340,"unit":"ms","good":"down"},{"label":"Plan","value":"Pro"},
			{"label":"Revenue","value":120,"delta":"+20% YoY"},{"label":"Errors","value":3,"before":3,"delta":0}]},
		{"name":"t","block":"table","label":"By country","value":{"columns":["Country","Sales","Open"],
			"rows":[["DE",12345678901234567890,true],["FR",0,false],["two\nlines",null,{"md":"**7**","html":"<b>7</b>"}]]}},
		{"name":"c","block":"checklist","label":"Steps","value":[{"text":{"md":"Build","html":"<p>Build</p>"},"done":true},{"text":"Ship"}]},
		{"name":"g","block":"chart","label":"Chart","value":{"title":{"text":"Sales","anchor":"start"},"width":400,
			"data":{"values":[{"x":"May","y":-3.5},{"x":"June","z":true}]},
			"encoding":{"y":{"field":"y","type":"quantitative","title":"EUR (thousands)","scale":{"zero":false}}}}}]}`)
	want := "Key numbers\nOrders: 951\np95: 120.50 ms (before 340 ms)\nPlan: Pro\nRevenue: 120 (change +20% YoY)\nErrors: 3 (before 3, change 0)\n\n" +
		"By country\nCountry | Sales | Open\nDE | 12345678901234567890 | yes\nFR | 0 | no\ntwo lines |  | **7**\n\n" +
		"Steps\n[x] Build\n[ ] Ship\n\n" +
		"Chart\nSales\nx | y | z\nMay | -3.5 | \nJune |  | yes\nEUR (thousands)\n"
	if got := ViewText(view); got != want {
		t.Errorf("got %q,\nwant %q", got, want)
	}
}

func TestCustomBlockFieldsWithoutScript(t *testing.T) {
	view := json.RawMessage(`{"slots":[{"name":"one","label":"Totals","block":"webpage","value":{"file":{
        "sha256":"abc","name":"private.html","block":{"name":"weekly","version":1,
        "data":{"week":"Monday","items":[{"name":"<Tea>","value":2.50}]}}}}}]}`)
	if got := ViewText(view); got != "Totals\nitems: <Tea> 2.50\nweek: Monday\n" {
		t.Fatalf("custom fields: %q", got)
	}
}

func TestCustomBlockTextKeepsNamesNotPictureMetadata(t *testing.T) {
	got := CustomBlockText(json.RawMessage(`{"logo":{"name":"logo.png","type":"image/png","size":45,"sha256":"abcdef"},"links":[{"file":"Notes","html":"Text"}]}`))
	if got != "links: Notes Text\nlogo: logo.png" {
		t.Fatalf("custom text: %q", got)
	}
}

// chartOf is a view with one chart of n rows, each with a name of its own.
func chartOf(n int) json.RawMessage {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = fmt.Sprintf(`{"k%d":%d}`, i, i)
	}
	return json.RawMessage(`{"slots":[{"name":"g","block":"chart","value":{"data":{"values":[` + strings.Join(rows, ",") + `]}}}]}`)
}

func TestChartAsTextNamesTheValuesOfALargeTable(t *testing.T) {
	got := ViewText(chartOf(4000))
	if want := 4000; strings.Count(got, "\n") != want || !strings.HasPrefix(got, "k0: 0\nk1: 1\n") || !strings.HasSuffix(got, "\nk3999: 3999\n") {
		t.Errorf("%d bytes, %d lines, starts %.60q", len(got), strings.Count(got, "\n"), got)
	}
	if got := ViewText(chartOf(122)); !strings.HasPrefix(got, "k0 | k1 | k10 | ") { // 14,884 cells
		t.Errorf("a table below the limit: %.60q", got)
	}
	if got := ViewText(chartOf(123)); !strings.HasPrefix(got, "k0: 0\n") { // 15,129 cells
		t.Errorf("a table above the limit: %.60q", got)
	}
}

// The limit is for the whole chart, however many tables its data is in.
func TestChartAsTextCountsAllItsTables(t *testing.T) {
	var one View
	if err := json.Unmarshal(chartOf(100), &one); err != nil {
		t.Fatal(err)
	}
	rows, _ := json.Marshal(one.Slots[0].Value.(map[string]any)["data"].(map[string]any)["values"])
	view := fmt.Sprintf(`{"slots":[{"name":"g","block":"chart","value":{"datasets":{"a":%s,"b":%s,"c":[{"x":"May","y":[1,2],"z":null},7]}}}]}`, rows, rows)
	got := ViewText(json.RawMessage(view))
	if !strings.HasPrefix(got, "k0 | k1 | ") || !strings.Contains(got, "\nk0: 0\nk1: 1\n") || !strings.HasSuffix(got, "\nx | y | z\nMay | 1 2 | \n7\n") {
		t.Errorf("starts %.40q, ends %q", got, got[max(0, len(got)-60):])
	}
}

// So is one for all charts of a view, which they use in order.
func TestChartsAsTextShareTheirCells(t *testing.T) {
	var one View
	if err := json.Unmarshal(chartOf(122), &one); err != nil { // 14,884 cells
		t.Fatal(err)
	}
	chart, _ := json.Marshal(one.Slots[0])
	small := `{"name":"g","block":"chart","value":{"data":{"values":[{"x":1,"y":2}]}}}`
	view := `{"slots":[` + strings.Repeat(string(chart)+",", 5) + small + `]}`
	got := ViewText(json.RawMessage(view))
	if tables, lists := strings.Count(got, "k0 | k1 | "), strings.Count(got, "k0: 0\nk1: 1\n"); tables != 4 || lists != 1 {
		t.Errorf("%d tables and %d lists of values", tables, lists)
	}
	if !strings.HasSuffix(got, "\nx | y\n1 | 2\n") {
		t.Errorf("a small one after them ends %q", got[len(got)-40:])
	}
}

// Each Markdown field is there as rendered; other blocks have none.
func TestRenderedFields(t *testing.T) {
	view := []byte(`{"slots":[{"name":"a","block":"text","value":{"md":"x","html":"<p>x</p>"}},
		{"name":"b","block":"list","value":[{"md":"y","html":"<p>y</p>"},{"md":"z","html":"<p>z</p>"}]},
		{"name":"c","block":"code","value":{"code":"\"html\"","html":"no"}}]}`)
	if got := strings.Join(RenderedFields(view), ""); got != "<p>x</p><p>y</p><p>z</p>" {
		t.Errorf("rendered fields: %s", got)
	}
	for _, none := range []string{``, `{}`, `{"html":1`, `{"slots":[{"name":"a","block":"text","value":{"md":"x"}}]}`} {
		if got := RenderedFields([]byte(none)); got != nil {
			t.Errorf("%s: %q", none, got)
		}
	}
}
