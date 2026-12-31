package library

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// memberSees names every field of an artifact's view, and whether an invited
// person gets it. A new field belongs here with a decision: what is about the
// owner's account and not the artifact stays theirs.
var memberSees = map[string]bool{
	"Thread": true, "Posts": true, "Questions": true, "Replies": true, "Origin": false, "ArchivedBy": false, "Draft": false, "Titled": false,

	"Thread.ID": true, "Thread.Title": true, "Thread.Status": true, "Thread.Machine": false, "Thread.Agent": true, "Thread.Posts": true,
	"Thread.Open": true, "Thread.Unread": true, "Thread.UpdatedAt": true, "Thread.Kind": true, "Thread.Unpublished": false, "Thread.Summary": true,

	"Posts.SaveID":       true, // only filled for the writer by threadView
	"Posts.QuestionOnly": true, "Posts.ID": true, "Posts.Seq": true, "Posts.Title": true, "Posts.Lang": true, "Posts.Summary": true, "Posts.SummaryHTML": true,
	"Posts.Attachments": true, "Posts.CreatedAt": true, "Posts.MadeBy": true, "Posts.BaseVersion": true, "Posts.RestoredFrom": true,
	"Posts.MadeBy.Kind": true, "Posts.MadeBy.SessionID": false, "Posts.MadeBy.Agent": true, "Posts.MadeBy.Machine": false, "Posts.MadeBy.Ended": true, "Posts.MadeBy.From": false, "Posts.AuthorID": true, "Posts.AuthorAgent": true,
	"Posts.Attachments.Index": true, "Posts.Attachments.Template": true, "Posts.Attachments.Version": true, "Posts.Attachments.Data": true,
	"Posts.Attachments.File":                              true,
	"Posts.Attachments.File.Block":                        true,
	"Posts.Attachments.File.Block.Name":                   true,
	"Posts.Attachments.File.Block.Title":                  true,
	"Posts.Attachments.File.Block.Version":                true,
	"Posts.Attachments.File.Block.Data":                   false,
	"Posts.Attachments.File.Block.Pictures":               false,
	"Posts.Attachments.File.Drawing":                      true,
	"Posts.Attachments.File.Drawing.PNG":                  true,
	"Posts.Attachments.File.Drawing.SVG":                  true,
	"Posts.Attachments.File.Drawing.SVGDark":              true,
	"Posts.Attachments.File.Drawing.Box":                  true,
	"Posts.Attachments.File.Drawing.Shapes":               true,
	"Posts.Attachments.File.Drawing.Inside":               true,
	"Posts.Attachments.File.Drawing.Inside.SHA256":        true,
	"Posts.Attachments.File.Drawing.Inside.Size":          true,
	"Posts.Attachments.File.Drawing.Inside.Type":          true,
	"Posts.Attachments.File.Drawing.Inside.Name":          true,
	"Posts.Attachments.File.Drawing.Inside.PreviewSHA256": true,
	"Posts.Attachments.File.Drawing.Inside.Width":         true,
	"Posts.Attachments.File.Drawing.Inside.Height":        true,
	"Posts.Attachments.File.SHA256":                       true, "Posts.Attachments.File.Size": true, "Posts.Attachments.File.Type": true, "Posts.Attachments.File.Name": true, "Posts.Attachments.File.PreviewSHA256": true, "Posts.Attachments.File.Width": true, "Posts.Attachments.File.Height": true,

	"Questions.ID": true, "Questions.PostID": true, "Questions.TextHTML": true, "Questions.Choices": true, "Questions.Waiting": true,
	"Questions.Status": true, "Questions.ReplacedBy": true, "Questions.Review": true, "Questions.CreatedAt": true, "Questions.N": true,
	"Questions.Key": true, "Questions.Group": true, "Questions.At": true, "Questions.Recommend": true, "Questions.Reason": true,
	"Questions.AskHTML": true, "Questions.ProposalHTML": true, "Questions.ClosedAt": true, "Questions.AskedBy": true,
	"Questions.At.Attachment": true, "Questions.At.Page": true, "Questions.At.Block": true,
	"Questions.AskedBy.Agent": true, "Questions.AskedBy.SessionID": false, "Questions.AskedBy.Machine": false, "Questions.AskedBy.Ended": true,

	"Replies.Response": true, "Replies.AuthorID": true, "Replies.AuthorAgent": true, "Replies.Response.From": false, "Replies.AgentReply": true, "Replies.AgentReplyAt": true, "Replies.Delivered": true, "Replies.SessionEnded": true,
	"Replies.To": true, "Replies.To.Agent": true, "Replies.To.SessionID": false, "Replies.To.Machine": false, "Replies.To.Ended": true,
	"Replies.Response.ID": true, "Replies.Response.Kind": true, "Replies.Response.ThreadID": true, "Replies.Response.PostID": true,
	"Replies.Response.QuestionID": true, "Replies.Response.Question": true, "Replies.Response.Correction": true, "Replies.Response.Choice": true,
	"Replies.Response.Text": true, "Replies.Response.Verdict": true, "Replies.Response.Decision": true, "Replies.Response.Note": true,
	"Replies.Response.Skipped": true, "Replies.Response.Key": true, "Replies.Response.SendID": true, "Replies.Response.Spot": true,
	"Replies.Response.Files": true, "Replies.Response.Extra": true, "Replies.Response.Artifacts": true, "Replies.Response.CreatedAt": true,
	"Replies.Response.Files.FileRef.Block":                        true,
	"Replies.Response.Files.FileRef.Block.Name":                   true,
	"Replies.Response.Files.FileRef.Block.Title":                  true,
	"Replies.Response.Files.FileRef.Block.Version":                true,
	"Replies.Response.Files.FileRef.Block.Data":                   false,
	"Replies.Response.Files.FileRef.Block.Pictures":               false,
	"Replies.Response.Files.FileRef.Drawing":                      true,
	"Replies.Response.Files.FileRef.Drawing.PNG":                  true,
	"Replies.Response.Files.FileRef.Drawing.SVG":                  true,
	"Replies.Response.Files.FileRef.Drawing.SVGDark":              true,
	"Replies.Response.Files.FileRef.Drawing.Box":                  true,
	"Replies.Response.Files.FileRef.Drawing.Shapes":               true,
	"Replies.Response.Files.FileRef.Drawing.Inside":               true,
	"Replies.Response.Files.FileRef.Drawing.Inside.SHA256":        true,
	"Replies.Response.Files.FileRef.Drawing.Inside.Size":          true,
	"Replies.Response.Files.FileRef.Drawing.Inside.Type":          true,
	"Replies.Response.Files.FileRef.Drawing.Inside.Name":          true,
	"Replies.Response.Files.FileRef.Drawing.Inside.PreviewSHA256": true,
	"Replies.Response.Files.FileRef.Drawing.Inside.Width":         true,
	"Replies.Response.Files.FileRef.Drawing.Inside.Height":        true,
	"Replies.Response.Files.FileRef.SHA256":                       true, "Replies.Response.Files.FileRef.Size": true, "Replies.Response.Files.FileRef.Type": true, "Replies.Response.Files.FileRef.Name": true, "Replies.Response.Files.FileRef.PreviewSHA256": true, "Replies.Response.Files.FileRef.Width": true, "Replies.Response.Files.FileRef.Height": true, "Replies.Response.Files.FileRef": true,
	"Replies.Response.Files.URL": false, "Replies.Response.Files.Path": false,
	"Replies.Response.Spot.Attachment": true, "Replies.Response.Spot.Block": true, "Replies.Response.Spot.Line": true, "Replies.Response.Spot.Side": true, "Replies.Response.Spot.File": true, "Replies.Response.Spot.X": true, "Replies.Response.Spot.Y": true, "Replies.Response.Spot.W": true, "Replies.Response.Spot.H": true, "Replies.Response.Spot.TimeMS": true, "Replies.Response.Spot.Quote": true, "Replies.Response.Spot.Version": true,
}

// atEach calls fn with the name and the value of every field of the view,
// down to the plain values. Below a field that no invited person gets there is
// nothing to decide.
func atEach(v reflect.Value, name string, fn func(name string, v reflect.Value)) {
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Slice {
		if v.IsNil() || v.Kind() == reflect.Slice && v.Len() == 0 {
			return
		}
		if v.Kind() == reflect.Slice {
			v = v.Index(0)
		} else {
			v = v.Elem()
		}
	}
	if v.Kind() != reflect.Struct {
		return
	}
	for i := range v.NumField() {
		at := strings.TrimPrefix(name+"."+v.Type().Field(i).Name, ".")
		fn(at, v.Field(i))
		if sees, decided := memberSees[at]; sees || !decided {
			atEach(v.Field(i), at, fn)
		}
	}
}

// fill gives every field a value.
func fill(v reflect.Value, depth int) {
	switch v.Kind() {
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(7)
	case reflect.Float64:
		v.SetFloat(7)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), depth)
	case reflect.Slice:
		if v.Type() == reflect.TypeFor[json.RawMessage]() {
			v.SetBytes([]byte("{}"))
			return
		}
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0), depth)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Field(i).CanSet() && depth < 8 {
				fill(v.Field(i), depth+1)
			}
		}
	default:
	}
}

// Every field of the view has a decision, and the view an invited person gets
// follows it.
func TestAnInvitedPersonGetsOnlyWhatIsDecided(t *testing.T) {
	var v ThreadView
	fill(reflect.ValueOf(&v).Elem(), 0)
	seen := map[string]bool{}
	atEach(reflect.ValueOf(v), "", func(name string, _ reflect.Value) {
		seen[name] = true
		if _, ok := memberSees[name]; !ok {
			t.Errorf("%s has no decision: does an invited person get it?", name)
		}
	})
	for name := range memberSees {
		if !seen[name] {
			t.Errorf("%s is decided about and is no field", name)
		}
	}
	edited, err := memberView(v, Marks{}, map[string]bool{"x": true}, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []*media.BlockUse{edited.Posts[0].Attachments[0].File.Block, edited.Replies[0].Files[0].Block} {
		if b == nil || len(b.Data) == 0 || len(b.Pictures) == 0 {
			t.Error("an editor needs the form and its pictures")
		}
	}
	got, err := memberView(v, Marks{}, map[string]bool{"x": true}, false)
	if err != nil {
		t.Fatal(err)
	}
	kept := map[string]bool{}
	atEach(reflect.ValueOf(got), "", func(name string, v reflect.Value) { kept[name] = !v.IsZero() })
	for name, sees := range memberSees {
		if kept[name] != sees {
			t.Errorf("%s: an invited person gets it: %v, decided %v", name, kept[name], sees)
		}
	}
	if got, err := memberView(v, Marks{ReadAt: time.UnixMilli(7)}, nil, false); err != nil || got.Thread.Unread || len(got.Replies[0].Artifacts) != 0 {
		t.Errorf("read, and with an artifact they can't open: %+v", got)
	}
}
