package launch

import "os"

func self() (string, error) { return os.Executable() }

func realOwners() bool { return true }
