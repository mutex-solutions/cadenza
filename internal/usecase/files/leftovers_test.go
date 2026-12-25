package files

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type listOf []StoredObject

func (l listOf) ListStored(_ context.Context, fn func(StoredObject) error) error {
	for _, o := range l {
		if err := fn(o); err != nil {
			return err
		}
	}
	return nil
}

func hexRun(c string) string { return strings.Repeat(c, 64) }

// One file of each kind: what is listed, why, and what is left out.
func TestLeftoversReasons(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	if LeftoverAge != 7*24*time.Hour {
		t.Fatalf("a file is listed after %v, want 7 days: as long as a delete can be undone", LeftoverAge)
	}
	old, fresh := now.Add(-LeftoverAge), now.Add(-LeftoverAge+time.Millisecond)
	storage := listOf{
		{SHA256: hexRun("a"), Size: 10, Modified: old}, // on record, unused
		{SHA256: hexRun("b"), Size: 20, Modified: old}, // upload never used
		{SHA256: hexRun("c"), Size: 30, Modified: old}, // nothing known
		{SHA256: hexRun("d"), Size: 40, Modified: old}, // named
		{SHA256: hexRun("e"), Size: 50, Modified: old}, // record posted again lately
		{SHA256: hexRun("f"), Size: 60, Modified: fresh},
		{SHA256: hexRun("1"), Size: 70, Modified: old}, // two uploads
		{SHA256: hexRun("2"), Size: 80, Modified: old}, // posted lately, no record
		{UploadID: "up_old", Size: 1, Modified: old},
		{UploadID: "up_held", Size: 2, Modified: old},
		{UploadID: "up_new", Size: 3, Modified: fresh},
	}
	var asked []string
	read := func(_ context.Context, also []string) (Traces, error) {
		asked = also
		return Traces{
			Records: []RecordTrace{{Owner: "o_1", SHA256: hexRun("a"), Size: 10, At: old}, {Owner: "o_2", SHA256: hexRun("a"), Size: 10, At: old},
				{Owner: "o_1", SHA256: hexRun("d"), Size: 40, At: old}, {Owner: "o_1", SHA256: hexRun("e"), Size: 50, At: fresh}},
			Grants: []GrantTrace{{Owner: "o_1", SHA256: hexRun("b"), UploadID: "up_b", At: old},
				{Owner: "o_1", SHA256: hexRun("1"), UploadID: "up_held", At: old}, {Owner: "o_2", SHA256: hexRun("1"), UploadID: "up_2", At: old},
				{Owner: "o_1", SHA256: hexRun("9"), UploadID: "up_9", At: old}},
			// The last one is neither stored nor on record: a post alone is no file.
			Posted:  map[string]time.Time{hexRun("a"): old, hexRun("2"): fresh, hexRun("7"): fresh},
			Pending: []string{hexRun("c"), hexRun("8")},
			Named:   map[string]bool{hexRun("d"): true},
		}, nil
	}
	rep, err := Leftovers(context.Background(), storage, read, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 8 {
		t.Fatalf("asked the database about %d stored files, want 8", len(asked))
	}
	var got []string
	for _, l := range rep.Files {
		line := l.Reason + " " + l.SHA256[:min(1, len(l.SHA256))] + l.UploadID + " " + l.Account
		if l.Pending {
			line += " pending"
		}
		got = append(got, line)
	}
	want := []string{"bytes c  pending", "record a o_1", "record a o_2", "staged up_old ", "upload 1 ", "upload b o_1"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("listed %q, want %q", got, want)
	}
	if rep.Bytes != 10+20+30+70+1 || rep.KeptNamed != 1 || rep.KeptNew != 5 || len(rep.AtRisk) != 0 || !rep.At.Equal(now) {
		t.Fatalf("report %+v", rep)
	}
}

// A report is whole or not there.
func TestLeftoversNeedEverything(t *testing.T) {
	broken := errors.New("gone")
	read := func(context.Context, []string) (Traces, error) { return Traces{}, nil }
	failing := lister(func(_ context.Context, fn func(StoredObject) error) error {
		_ = fn(StoredObject{SHA256: hexRun("a"), Size: 1, Modified: time.Unix(1, 0)})
		return broken
	})
	if rep, err := Leftovers(context.Background(), failing, read, time.Now()); !errors.Is(err, broken) || rep.Files != nil {
		t.Fatalf("storage failed: %+v, %v", rep, err)
	}
	noRead := func(context.Context, []string) (Traces, error) { return Traces{}, broken }
	storage := listOf{{SHA256: hexRun("a"), Size: 1, Modified: time.Unix(1, 0)}}
	if rep, err := Leftovers(context.Background(), storage, noRead, time.Now()); !errors.Is(err, broken) || rep.Files != nil {
		t.Fatalf("database failed: %+v, %v", rep, err)
	}
}

type lister func(context.Context, func(StoredObject) error) error

func (l lister) ListStored(c context.Context, fn func(StoredObject) error) error { return l(c, fn) }
