package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/links"
)

// LinkResolutionFromSpec converts the contract's LinkResolution to the use case's.
func LinkResolutionFromSpec(v spec.LinkResolution) links.LinkResolution {
	return links.LinkResolution(v)
}

// LinkResolutionToSpec converts the use case's LinkResolution to the contract's.
func LinkResolutionToSpec(v links.LinkResolution) spec.LinkResolution {
	return spec.LinkResolution(v)
}
