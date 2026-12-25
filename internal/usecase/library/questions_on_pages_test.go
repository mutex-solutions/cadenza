package library_test

import (
	"reflect"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A question names its place on an artifact with pages as a page, a page and
// a part, or a part alone; a place that isn't there warns and goes to the top.
func TestQuestionsFindTheirPlaceOnPages(t *testing.T) {
	f := setup(t)
	pages := `{"$pages":[
		{"id":"start","title":"Start","blocks":[{"name":"intro","block":"text","value":"Hello"}]},
		{"id":"plan","title":"Plan","blocks":[{"name":"steps","block":"text","value":"One"},{"name":"risks","block":"text","value":"Few"}]}]}`
	at := func(v string) library.PostQuestion { return library.PostQuestion{Text: "OK?", At: v} }
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Pages", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: template.LayoutName, Version: template.LayoutVersion, Data: []byte(pages)}},
		Questions:   []library.PostQuestion{at("plan"), at("plan/risks"), at("intro"), at("plan/intro")}})
	if err != nil {
		t.Fatal(err)
	}
	v := f.thread(t, out.ThreadID)
	var got []*library.Place
	for _, q := range v.Questions {
		got = append(got, q.At)
	}
	want := []*library.Place{{Page: "plan"}, {Page: "plan", Block: "risks"}, {Page: "start", Block: "intro"}, nil}
	if !reflect.DeepEqual(got, want) || len(out.Warnings) != 1 {
		t.Fatalf("places %+v, warnings %q", got, out.Warnings)
	}
}
