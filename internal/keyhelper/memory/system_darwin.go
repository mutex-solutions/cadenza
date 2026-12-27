package memory

// macOS has no mark for a process or for pages; the limit on core files is
// all there is.
func undumpable() error { return nil }

func leaveOut([]byte) error { return nil }

// drop does nothing: a wiped page is unlocked, and the system may swap it out.
func drop([]byte) {}
