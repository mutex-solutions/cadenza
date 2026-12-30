//go:build linux || darwin

package launch

import "bytes"

// MarkName is the variable that names the run a process came from.
const MarkName = "CADENZA_RUN"

// markIn is the mark in an environment, "" if there is none.
func markIn(env []byte) string {
	for v := range bytes.SplitSeq(env, []byte{0}) {
		if mark, ok := bytes.CutPrefix(v, []byte(MarkName+"=")); ok {
			return string(mark)
		}
	}
	return ""
}

func hasMark(env []byte, mark string) bool {
	return mark != "" && bytes.HasPrefix([]byte(markIn(env)), []byte(mark))
}
