package media

import "testing"

func TestAFileIsShownByWhatItsNameSays(t *testing.T) {
	for _, c := range []struct{ name, stored, shown string }{
		{"notes.md", TypeOctetStream, "text/markdown"},
		{"NOTES.TXT", TypeOctetStream, "text/plain"},
		{"rows.csv", TypeOctetStream, "text/csv"},
		{"Makefile", TypeOctetStream, TypeOctetStream},
		{"core.bin", TypeOctetStream, TypeOctetStream},
		{"spec.pdf", TypePDF, TypePDF},
		{"page.md", TypeHTML, TypeHTML},
	} {
		f := FileRef{SHA256: sha, Size: 1, Type: c.stored, Name: c.name}
		if got := f.Shown().Type; got != c.shown {
			t.Errorf("%s stored as %s is shown as %s, want %s", c.name, c.stored, got, c.shown)
		}
		if got := f.Shown().Stored(); got != f {
			t.Errorf("%s given back is %+v, want %+v", c.name, got, f)
		}
	}
	// Any other type stays as sent, so it is still refused.
	if f := (FileRef{SHA256: sha, Size: 1, Type: "image/gif", Name: "a.md"}); f.Stored() != f {
		t.Error("a type that doesn't fit the name was taken")
	}
}

// A type Cadenza stores would change what the file is when it is given back.
func TestShownTypesAreNeverStoredOnes(t *testing.T) {
	for ext, typ := range shownTypes {
		if Allowed(typ) {
			t.Errorf("%s is shown as %s, which is stored", ext, typ)
		}
	}
}
