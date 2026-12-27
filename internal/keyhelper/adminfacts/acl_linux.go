package adminfacts

import (
	"errors"
	"syscall"
)

// hasACL reports whether a file has rights beside its mode, or might.
func hasACL(file string) bool {
	_, err := syscall.Getxattr(file, "system.posix_acl_access", nil)
	return !errors.Is(err, syscall.ENODATA) && !errors.Is(err, syscall.ENOTSUP)
}
