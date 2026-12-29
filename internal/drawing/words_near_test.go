package drawing

import (
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// A mistyped id is asked about with a whole id of the drawing: a long one,
// shown without its end, would name a shape that isn't there.
func TestAMistypedIDIsAskedAboutWithAWholeOne(t *testing.T) {
	long := "the-box-where-somebody-signs-in-with-a-password"
	viet := "hộp-đăng-nhập"
	scene := []byte(`{"type":"excalidraw","elements":[` +
		`{"id":"login-box","type":"rectangle","x":0,"y":0,"width":20,"height":20},` +
		`{"id":"` + viet + `","type":"rectangle","x":30,"y":0,"width":20,"height":20},` +
		`{"id":"` + long + `","type":"rectangle","x":60,"y":0,"width":20,"height":20}]}`)
	for _, tc := range []struct{ id, meant string }{
		{"login_box", "login-box"},
		{"logni-box", "login-box"},
		{"hộp-đăng-nhậ", viet},
		{"hộp-dăng-nhập", viet},
		{"another", ""},
		{long + "s", ""},
		{long[:len(long)-1], ""},
	} {
		for list, change := range map[string]func() ([]byte, error){
			"remove": func() ([]byte, error) { return Apply(scene, nil, nil, []string{tc.id}) },
			"set":    func() ([]byte, error) { return Apply(scene, nil, []object{{"id": tc.id, "x": 5.}}, nil) },
		} {
			_, err := change()
			var refused *kernel.Error
			if !errors.As(err, &refused) {
				t.Fatalf("%s %q: %v", list, tc.id, err)
			}
			asked, _, found := strings.Cut(refused.Fix, "? ")
			if !found {
				asked = ""
			}
			want := ""
			if tc.meant != "" {
				want = `did you mean "` + tc.meant + `"`
			}
			if asked != want {
				t.Errorf("%s %q: asked %q, want %q", list, tc.id, asked, want)
			}
		}
	}
}
