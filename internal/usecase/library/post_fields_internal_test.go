package library

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/artifactlang"
)

type firstPostStore struct{ Store }

func (firstPostStore) GetPostByRetry(context.Context, kernel.OwnerID, string, string, ...string) (*Post, error) {
	return nil, kernel.NotFound("first try")
}

func TestPostChecksLanguageOnce(t *testing.T) {
	// Stop at the first attachment, after field validation but before storage.
	s := &Service{store: firstPostStore{}}
	in := ShowInput{Title: "Plan", RetryID: "try", Attachments: []AttachmentInput{{}}}
	cost := func(lang string) float64 {
		in.Lang = lang
		return testing.AllocsPerRun(100, func() {
			if _, err := s.Show(t.Context(), Actor{}, in); !kernel.Is(err, kernel.KindInvalid) {
				t.Fatalf("empty attachment: %v", err)
			}
		})
	}
	const tag = "en-GB"
	once := testing.AllocsPerRun(100, func() {
		if err := artifactlang.Check(tag); err != nil {
			t.Fatal(err)
		}
	})
	// Halfway to a second check: the race detector empties pools at random,
	// which adds an allocation now and then.
	if extra := cost(tag) - cost(""); extra > once*1.5 {
		t.Errorf("post language added %.0f allocations, one check takes %.0f", extra, once)
	}
}
