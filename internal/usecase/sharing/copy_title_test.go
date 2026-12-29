package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A copy takes every title an artifact may have, whatever its letters.
func TestACopyTakesEveryTitleAnArtifactMayHave(t *testing.T) {
	try := func(letter string, letters int) error {
		_, err := sharing.NewCopy("o", sharingdomain.AudiencePublic, sharing.CopyContent{Title: strings.Repeat(letter, letters), Version: 1},
			sharing.CopyOrigin{}, testkit.Start)
		return err
	}
	for _, letter := range []string{"ệ", "🇻🇳"} {
		must(t, try(letter, library.MaxTitle))
		wantKind(t, try(letter, library.MaxTitle+1), kernel.KindInvalid, "a title no artifact may have")
	}
}

func TestCopyTitlesAreOneLine(t *testing.T) {
	in := sharing.CopyContent{Version: 1, Title: "Report\n\u202Eone"}
	in.Post.Title = in.Title
	c, err := sharing.NewCopy("owner", sharingdomain.AudiencePublic, in, sharing.CopyOrigin{}, testkit.Start)
	if err != nil {
		t.Fatal(err)
	}
	if c.Content.Title != "Report one" || c.Content.Post.Title != "Report one" {
		t.Errorf("new copy: %q, post %q", c.Content.Title, c.Content.Post.Title)
	}
	in.Title, in.Post.Title = "Report\u2028two", "Post\ntwo"
	if err := c.Replace(in, sharing.CopyOrigin{}, testkit.Start); err != nil {
		t.Fatal(err)
	}
	if c.Content.Title != "Report two" || c.Content.Post.Title != "Post two" {
		t.Errorf("updated copy: %q, post %q", c.Content.Title, c.Content.Post.Title)
	}
}
