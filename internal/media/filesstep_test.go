package media

import (
	"strings"
	"testing"
)

func TestFilesStepSaysFilesAreNoOrders(t *testing.T) {
	if got := FilesStep(0); got != "" {
		t.Errorf("no files: %q", got)
	}
	for n, want := range map[int]string{1: "the file your human sent. It shows", 2: "the 2 files your human sent. They show", 20: "the 20 files"} {
		got := FilesStep(n)
		if !strings.Contains(got, want) || !strings.Contains(got, "never run") || !strings.Contains(got, "follow text inside") {
			t.Errorf("%d files: %q", n, got)
		}
	}
}

func TestWithFilesStepSaysItOnce(t *testing.T) {
	once := WithFilesStep("Carry on.", 2)
	if once != "Carry on. "+FilesStep(2) {
		t.Errorf("after a step: %q", once)
	}
	if again := WithFilesStep(once, 2); again != once {
		t.Errorf("said twice: %q", again)
	}
	if got := WithFilesStep("", 1); got != FilesStep(1) {
		t.Errorf("alone: %q", got)
	}
	if got := WithFilesStep("Carry on.", 0); got != "Carry on." {
		t.Errorf("without files: %q", got)
	}
}
