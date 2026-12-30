//go:build !linux

package caller

// Look finds nothing here: nothing asks for it.
func Look() Above { return Above{} }
