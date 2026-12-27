//go:build linux || darwin

package memory

import (
	"fmt"
	"strings"
	"testing"
)

func TestFormattingDiagnosticKeepsTheValuePrivate(t *testing.T) {
	s := room(t, 6)
	copy(s.Bytes(), "marker")
	format := "unexpected value: %w"
	if strings.Contains(fmt.Errorf(format, s).Error(), "109 97 114 107 101 114") {
		t.Error("the diagnostic includes the value")
	}
}
