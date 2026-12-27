//go:build !linux

package adminfacts

// hasACL can't tell here; macOS is asked with ls instead.
func hasACL(string) bool { return true }
