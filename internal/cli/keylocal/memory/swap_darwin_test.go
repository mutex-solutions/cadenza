package memory

import "testing"

func TestSwapIsSafeOnlyWhenTheSystemSaysItIsEncrypted(t *testing.T) {
	on := make([]byte, 32)
	on[28] = 1
	if !swapIsEncrypted(on) || swapIsEncrypted(make([]byte, 32)) || swapIsEncrypted(on[:28]) {
		t.Error("misread the system's answer")
	}
}
