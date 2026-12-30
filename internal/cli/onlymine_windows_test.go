package cli

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// onlyMine fails unless nobody but this user, the system and its administrators
// can read the file at path. Windows has no file modes: a file gets the rights
// of its folder, here one in this user's profile, as the settings are.
func onlyMine(t *testing.T, path string) {
	t.Helper()
	me, err := windows.GetCurrentProcessToken().GetTokenUser()
	must(t, err)
	mayRead := []*windows.SID{me.User.Sid}
	for _, known := range []windows.WELL_KNOWN_SID_TYPE{windows.WinLocalSystemSid, windows.WinBuiltinAdministratorsSid} {
		sid, err := windows.CreateWellKnownSid(known)
		must(t, err)
		mayRead = append(mayRead, sid)
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	must(t, err)
	acl, _, err := sd.DACL()
	must(t, err)
	if acl == nil {
		t.Fatalf("everybody may do everything with %s", path)
	}
	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		must(t, windows.GetAce(acl, i, &ace))
		if ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		who := (*windows.SID)(unsafe.Pointer(&ace.SidStart)) //nolint:gosec // where Windows puts it
		known := false
		for _, sid := range mayRead {
			known = known || who.Equals(sid)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || !known {
			t.Errorf("%s: %s has rights to it: %s", path, who, sd)
		}
	}
}
