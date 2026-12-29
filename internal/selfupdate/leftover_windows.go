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

// processEnded reports whether there is surely no process pid. Windows
// refuses to open another user's process, but says "invalid parameter" only
// for one that isn't there.
func processEnded(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)) //nolint:gosec // newFileProcess reads 31 bits
	if err != nil {
		return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	_ = windows.CloseHandle(h)
	return false
}
