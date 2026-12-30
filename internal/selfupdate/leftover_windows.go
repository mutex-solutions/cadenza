package selfupdate

import (
	"errors"
	"io/fs"

	"golang.org/x/sys/windows"
)

// ownFile reports whether the file at path belongs to this user. A file that
// belongs to a group, as Windows can give those an administrator makes, does
// not tell whose it is.
func ownFile(path string, _ fs.FileInfo) bool {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	return err == nil && ownedBy(path, user.User.Sid)
}

// ownedBy reports whether the file at path surely belongs to the account sid.
func ownedBy(path string, sid *windows.SID) bool {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	return err == nil && owner != nil && owner.Equals(sid)
}

// processEnded reports whether the process is gone or has exited. Windows
// keeps an exited process openable until its last handle closes. If access
// is denied, leave the file alone.
func processEnded(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)) //nolint:gosec // newFileProcess reads 31 bits
	if err != nil {
		return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	state, err := windows.WaitForSingleObject(h, 0)
	_ = windows.CloseHandle(h)
	return err == nil && state == windows.WAIT_OBJECT_0
}
