package specmap

import (
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// CopyLinkInputFromSpec converts the contract's CopyLinkInput to the use case's.
func CopyLinkInputFromSpec(v spec.CopyLinkInput) sharing.CopyLinkInput {
	return sharing.CopyLinkInput(v)
}

// CopyReadersToSpec converts the use case's CopyReaders to the contract's.
func CopyReadersToSpec(v sharing.CopyReaders) spec.CopyReaders {
	out := spec.CopyReaders{State: v.State, OnePerson: v.OnePerson, Used: v.Used, People: make([]spec.CopyReader, 0, len(v.People)), Next: v.Next}
	for _, p := range v.People {
		out.People = append(out.People, spec.CopyReader(p))
	}
	return out
}
