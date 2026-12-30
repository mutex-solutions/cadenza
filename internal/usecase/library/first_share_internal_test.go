package library

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

func textFile(n int) *media.FileRef {
	return &media.FileRef{SHA256: fmt.Sprintf("%064d", n), Size: 1, Type: media.TypeOctetStream, Name: "a.txt"}
}

func versionOf(seq int, files ...*media.FileRef) *Post {
	p := &Post{Seq: seq, Title: "Plan"}
	for i, f := range files {
		p.Attachments = append(p.Attachments, Attachment{Index: i, File: f})
	}
	return p
}

func opens(content string) func(context.Context, string) (io.ReadCloser, error) {
	return func(context.Context, string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(content)), nil
	}
}

// A file is read a window at a time, whatever its size, and a secret that
// lies across two windows is found.
func TestAFileIsLookedThroughInWindows(t *testing.T) {
	key := "AKIA" + "IOSFODNN7EXAMPLQ"
	for _, at := range []int{0, scanWindow - 10, scanWindow, scanWindow - scanOverlap, 3*scanWindow - 7} {
		text := strings.Repeat(" ", at) + key + strings.Repeat(" ", scanWindow)
		for name, r := range map[string]io.Reader{"whole": strings.NewReader(text), "in halves": iotest.HalfReader(strings.NewReader(text))} {
			l := newSecretLook("Plan", func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(r), nil })
			if err := l.post(t.Context(), versionOf(3, textFile(1))); err != nil {
				t.Fatal(err)
			}
			if got, want := l.result(), (SecretCheck{State: CheckFound, Version: 3, Kind: "aws-access-key", Where: SecretInFile}); got != want {
				t.Errorf("a key at %d, %s: %+v, want %+v", at, name, got, want)
			}
		}
	}
	largest := 0
	l := newSecretLook("Plan", func(context.Context, string) (io.ReadCloser, error) {
		return io.NopCloser(readerFunc(func(p []byte) (int, error) {
			largest = max(largest, len(p))
			if l := copy(p, bytes.Repeat([]byte(" "), len(p))); largest > 0 && l > 0 {
				return l, nil
			}
			return 0, io.EOF
		})), nil
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := l.inFile(ctx, "x"); !errors.Is(err, context.Canceled) || largest > scanWindow {
		t.Errorf("a file without an end: %v, %d bytes at once", err, largest)
	}
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// When the time is over the look says which version it stopped at.
func TestTheLookStopsWhenTheTimeIsOver(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opened := 0
	l := newSecretLook("Plan", func(context.Context, string) (io.ReadCloser, error) {
		if opened++; opened == 3 {
			cancel()
		}
		return io.NopCloser(strings.NewReader("clean")), nil
	})
	seq := 200
	for ; seq > 0; seq-- {
		if l.post(ctx, versionOf(seq, textFile(seq))) != nil {
			break
		}
	}
	l.unfinished()
	if got, want := l.result(), (SecretCheck{State: CheckUnfinished, Version: 198}); got != want || opened != 3 {
		t.Errorf("%+v after %d files, want %+v after 3", got, opened, want)
	}
}

// Storage that doesn't answer ends the look, not the call: the files are
// still counted. Bytes that are gone are nothing anybody can see.
func TestStorageThatDoesNotAnswer(t *testing.T) {
	for _, c := range []struct {
		err  error
		want SecretCheck
	}{
		{kernel.Unavailable("down"), SecretCheck{State: CheckUnfinished, Version: 2}},
		{kernel.NotFound("gone"), SecretCheck{State: CheckClean}},
	} {
		l := newSecretLook("Plan", func(context.Context, string) (io.ReadCloser, error) { return nil, c.err })
		for seq := 2; seq > 0; seq-- {
			if err := l.post(t.Context(), versionOf(seq, textFile(seq))); err != nil {
				t.Fatal(err)
			}
		}
		if got := l.result(); got != c.want || len(l.files) != 2 {
			t.Errorf("%v: %+v and %d files, want %+v and 2", c.err, got, len(l.files), c.want)
		}
	}
}

// A file several versions show is read once, and one that is no text isn't.
func TestAFileIsReadOnce(t *testing.T) {
	reads := 0
	l := newSecretLook("Plan", func(ctx context.Context, sha string) (io.ReadCloser, error) {
		reads++
		return opens("zip\x00password="+"hunter2hunter2")(ctx, sha)
	})
	picture := textFile(2)
	picture.Type, picture.Name = media.TypePNG, "a.png"
	for seq := 5; seq > 0; seq-- {
		if err := l.post(t.Context(), versionOf(seq, textFile(1), picture)); err != nil {
			t.Fatal(err)
		}
	}
	if got := l.result(); reads != 1 || got.State != CheckClean || len(l.files) != 2 {
		t.Errorf("%d reads, %+v, %d files", reads, got, len(l.files))
	}
}

// A question is looked at as it is shown: marks inside a word don't hide it, a
// link counts, and Markdown that rendering dropped is not there.
func TestAQuestionIsReadAsItIsShown(t *testing.T) {
	val := "hunter2" + "hunter2"
	for name, c := range map[string]struct {
		q    Question
		want string
	}{
		"marked up": {Question{TextHTML: "<p>password=<code>" + val + "</code></p>"}, "assignment"},
		"quoted":    {Question{TextHTML: "<p>{&quot;password&quot;: &quot;" + val + "&quot;}</p>"}, "assignment"},
		"a link":    {Question{TextHTML: `<p><a href="https://a.example/?token=` + val + `">here</a></p>`}, "assignment"},
		"no tag":    {Question{TextHTML: "<p>1 &lt; 2</p> < password=" + val}, "assignment"},
		"dropped":   {Question{Text: "OK? <!-- password=" + val + " -->", TextHTML: "<p>OK? <!-- raw HTML omitted --></p>"}, ""},
	} {
		if got := secretInQuestion(&c.q); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Every field of a reply and a question that an invited person gets is read,
// each for itself.
func TestEachShownFieldIsRead(t *testing.T) {
	val := "password=" + "hunter2" + "hunter2"
	for name, r := range map[string]Reply{
		"choice": {Choice: val}, "note": {Note: val}, "the name of a file": {Files: []media.FileRef{{Name: val + ".txt"}}},
	} {
		if got := secretInReply(&r); got != "assignment" {
			t.Errorf("a reply's %s: %q", name, got)
		}
	}
	for name, set := range map[string]func(*Question){
		"what is asked":    func(q *Question) { q.Detail.AskHTML = "<p>" + val + "</p>" },
		"what it proposes": func(q *Question) { q.Detail.ProposalHTML = "<p>" + val + "</p>" },
		"why":              func(q *Question) { q.Detail.Reason = val },
		"its group":        func(q *Question) { q.Detail.Group = val },
		"what is advised":  func(q *Question) { q.Detail.Recommend = val },
	} {
		q := Question{TextHTML: "<p>OK?</p>"}
		set(&q)
		if got := secretInQuestion(&q); got != "assignment" {
			t.Errorf("a question's %s: %q", name, got)
		}
	}
}

// A long history costs one version's memory at a time and little time.
func BenchmarkLookThrough300Versions(b *testing.B) {
	words := strings.Repeat("The quick brown fox jumps over the lazy dog, token by token. ", 330) // 20 KB
	rendered := "<p>" + strings.ReplaceAll(words, ". ", ".</p>\n<p>") + "</p>"
	b.ReportAllocs()
	for b.Loop() {
		l := newSecretLook("Plan", opens("clean"))
		for seq := 300; seq > 0; seq-- {
			p := versionOf(seq)
			p.Summary, p.SummaryHTML = words, rendered
			if err := l.post(b.Context(), p); err != nil {
				b.Fatal(err)
			}
		}
	}
}
