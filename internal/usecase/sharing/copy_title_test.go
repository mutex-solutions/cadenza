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
	try := func(letters int) error {
		_, err := sharing.NewCopy("o", sharingdomain.AudiencePublic, sharing.CopyContent{Title: strings.Repeat("ệ", letters), Version: 1},
			sharing.CopyOrigin{}, testkit.Start)
		return err
	}
	must(t, try(library.MaxTitle))
	wantKind(t, try(library.MaxTitle+1), kernel.KindInvalid, "a title no artifact may have")
}
