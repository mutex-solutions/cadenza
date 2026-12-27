package control

import "testing"

func TestUserOfXucred(t *testing.T) {
	for name, c := range map[string]struct {
		version, user uint32
		groups        int16
		ok            bool
	}{
		"a user":          {0, 501, 1, true},
		"with all groups": {0, 501, 16, true},
		"root":            {0, 0, 1, true},
		"not filled in":   {0, 0, 0, false},
		"another version": {1, 501, 1, false},
		"no group":        {0, 501, 0, false},
		"too many groups": {0, 501, 17, false},
		"fewer than none": {0, 501, -1, false},
	} {
		user, err := userOfXucred(c.version, c.user, c.groups)
		if (err == nil) != c.ok || (c.ok && user != c.user) || (!c.ok && user != 0) {
			t.Errorf("%s: %d, %v", name, user, err)
		}
	}
}
