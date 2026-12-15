//go:build !unix

package backup

// freeBytes cannot tell the free space here; the check is skipped.
func freeBytes(string) (uint64, error) { return 0, errSpaceUnknown }
