package template

import (
	"encoding/json"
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
