package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/links"
)

// LinkResolutionToSpec converts the use case's LinkResolution to the contract's.
func LinkResolutionToSpec(v links.LinkResolution) spec.LinkResolution {
	return spec.LinkResolution(v)
}
