package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// UnpublishOutputToSpec converts the use case's Unpublished to the contract's.
func UnpublishOutputToSpec(v sharing.Unpublished) spec.UnpublishOutput {
	return spec.UnpublishOutput{People: v.People, Copies: v.Copies, Links: v.Links, ClosedLinks: v.ClosedLinks,
		Closed: mapSlice(v.Closed, func(c sharing.SentCopy) spec.ClosedPage { return spec.ClosedPage{ID: c.ID, Host: c.Host} })}
}
