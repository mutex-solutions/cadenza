package media

import "testing"

func TestDisplayFileNamesStayOnOneLine(t *testing.T) {
	const ordinary = "\u200eẢnh  chụp 👩‍👩‍👧.txt"
	if ValidName(ordinary) != nil || NameOnOneLine(ordinary) != ordinary {
		t.Error("keep ordinary names and writing marks")
	}
	for _, mark := range []string{"\n", "\u2028", "\u202e"} {
		name := "Đề" + mark + "案.txt"
		if ValidName(name) == nil || NameOnOneLine(name) != "Đề_案.txt" {
			t.Errorf("unsafe display name %q", name)
		}
	}
}
