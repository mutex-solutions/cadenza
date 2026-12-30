// Package textform composes names and titles before validation and storage.
package textform

import (
	"golang.org/x/text/unicode/norm"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Compose joins letters with their combining marks where Unicode permits it.
func Compose(s string) string { return norm.NFC.String(s) }

// Plain writes letters of another width or style as the usual ones, to compare names.
func Plain(s string) string { return norm.NFKC.String(s) }

// Name leaves an omitted name unchanged and never writes through the caller's pointer.
func Name(name *string) *string {
	if name == nil {
		return nil
	}
	s := Compose(*name)
	return &s
}

// Title is a composed, one-line title.
func Title(s string) string { return kernel.CleanTitle(Compose(s)) }
