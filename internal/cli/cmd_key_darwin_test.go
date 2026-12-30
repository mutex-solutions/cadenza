package cli

// readableByOthers is for Linux: macOS has no mark for it.
func readableByOthers() bool { return false }

// macOS tells nobody whether another program is in a sandbox.
func shutIn() {}
