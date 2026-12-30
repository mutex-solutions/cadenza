//go:build !linux

package backup

// There is no Linux syncfs here. On macOS restore flushes each path instead.
func syncDisk(string) error { return nil }
