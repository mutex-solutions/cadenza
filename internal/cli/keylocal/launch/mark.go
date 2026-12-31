//go:build linux || darwin

package launch

import "bytes"

// MarkName is the variable that names the run a process came from.
const MarkName = "CADENZA_RUN"

// hasMark looks at every variable of that name: a program may have added one.
func hasMark(env []byte, marks ...string) bool {
	for v := range bytes.SplitSeq(env, []byte{0}) {
		for _, mark := range marks {
			if mark != "" && bytes.HasPrefix(v, []byte(MarkName+"="+mark)) {
				return true
			}
		}
	}
	return false
}
