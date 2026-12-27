package sharing

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestCopyShowsOnlyFilledBlock(t *testing.T) {
	f := media.FileRef{SHA256: strings.Repeat("a", 64), Block: &media.BlockUse{Name: "weekly-numbers", Version: 2, Data: json.RawMessage(`{"title":"One"}`), Pictures: []media.DrawingImage{{Name: "one.png"}}}}
	data, _ := json.Marshal(map[string]any{"slots": []any{map[string]any{"block": "webpage", "value": map[string]any{"file": f}}}})
	c := &Copy{}
	c.Content.Post.Attachments = []library.AttachmentView{{File: &f}, {Data: data}}
	got, _ := json.Marshal((&Service{}).viewable(c))
	if strings.Contains(string(got), "One") || strings.Contains(string(got), "one.png") || strings.Count(string(got), "weekly-numbers") != 2 {
		t.Fatalf("wrong fields on a copy: %s", got)
	}
	if len(f.Block.Data) == 0 {
		t.Fatal("changed the original")
	}
}

func TestCopyChecksEachFileInView(t *testing.T) {
	good := media.FileRef{Name: "weekly.html", Type: media.TypeHTML, Size: 10, SHA256: strings.Repeat("a", 64)}
	for _, bad := range []any{map[string]any{"file": map[string]any{"sha256": good.SHA256, "block": "wrong type"}}, map[string]any{"file": media.FileRef{SHA256: good.SHA256}}} {
		slots := []any{map[string]any{"block": "webpage", "value": map[string]any{"file": good}}, map[string]any{"block": "webpage", "value": bad}}
		data, _ := json.Marshal(map[string]any{"slots": slots})
		if err := template.CheckViewFiles(data, checkCopyRef); err == nil {
			t.Error("accepted a malformed second file")
		}
	}
}
