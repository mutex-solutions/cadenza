// Package caller looks at the program that asks a key's helper to run a
// command. The command runs where the helper lives, and only for a caller that
// lives there too, under the same rules.
package caller

import "os"

// Above is what stood above the asking command when it began, nearest first.
// The command finds it, for its shell may be gone once the helper looks.
type Above struct {
	Steps []Step
	holds []*os.File // one for each step
}

// Step is one program above the asking command.
type Step struct {
	PID int
	// Passing is a shell, or a program that was only given the command to run.
	// Once that has ended with the asking, the one above it is the agent.
	Passing bool
}

// Files are the holds on the programs, for the helper to inherit.
func (a Above) Files() []*os.File { return a.holds }

// Inherit takes the holds that the helper got as files from number first on.
func (a *Above) Inherit(first int) {
	for i := range a.Steps {
		a.holds = append(a.holds, inherited(first+i))
	}
}

// Close lets the programs go.
func (a Above) Close() {
	for _, f := range a.holds {
		_ = f.Close()
	}
}
