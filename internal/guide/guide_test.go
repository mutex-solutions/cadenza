package guide

import (
	"strings"
	"testing"
)

func TestStampedForms(t *testing.T) {
	if f := File("1.2.3"); f != Stamp("1.2.3")+"\n"+Markdown || !strings.Contains(Stamp("1.2.3"), "cadenza 1.2.3") {
		t.Fatalf("File: %.200s", f)
	}
	s := SkillFile("1.2.3")
	if !strings.HasPrefix(s, "---\nname: cadenza\n") {
		t.Fatal("the frontmatter must stay first")
	}
	front, rest, _ := strings.Cut(s, frontmatterEnd)
	if strings.Contains(front, "cadenza 1.2.3") || rest != Stamp("1.2.3")+"\n"+Markdown {
		t.Fatalf("SkillFile: %.400s", s)
	}
}
