package searchtext

import "testing"

func TestPlainIsTheSameHoweverAccentsAreTyped(t *testing.T) {
	for in, want := range map[string]string{
		"Trần Thị Mai": "tran thi mai", "Tra\u0302\u0300n Thi\u0323 Mai": "tran thi mai", "Đinh Long": "dinh long", "Łukasz Øre": "lukasz ore",
	} {
		if got := Plain(in); got != want {
			t.Errorf("%q gives %q, want %q", in, got, want)
		}
	}
}
