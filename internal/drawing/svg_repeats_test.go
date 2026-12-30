package drawing

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/pace"
)

// tenfold is n groups, each made of ten of the one before it.
func tenfold(n int, one, ten string) string {
	var b strings.Builder
	b.WriteString(one)
	for i := range n {
		fmt.Fprintf(&b, ten, i+1, strings.Repeat(fmt.Sprintf(`<use href="#g%d"/>`, i), 10))
	}
	return b.String()
}

func TestAPictureMayRepeatItsPartsOnlySoOften(t *testing.T) {
	const group = `<g id="g%d">%s</g>`
	groups := tenfold(6, `<path id="g0" d="M0 0"/>`, group)
	hundred := `<g id="g">` + strings.Repeat(`<path d="M0 0"/>`, 300) + `</g>`
	paths := strings.Repeat(`<path d="M0 0"/>`, 300)
	// Six patterns of 50 shapes, each in a group filled with the one before.
	handed := `<pattern id="p0">` + strings.Repeat(`<rect/>`, 50) + `</pattern>`
	for i := range 6 {
		handed += fmt.Sprintf(`<g fill="url(#p%d)"><pattern id="p%d">%s</pattern></g>`, i, i+1, strings.Repeat(`<rect/>`, 50))
	}
	handed += `<rect fill="url(#p6)"/>`
	// Only id names a part. An empty group that seems to have the name of each group must not be counted for it.
	named := func(id string) string {
		var b strings.Builder
		for i := range 6 {
			fmt.Fprintf(&b, `<g %s="g%d"/>`, id, i+1)
		}
		return b.String()
	}
	for name, body := range map[string]string{
		"six times ten uses":  `<defs>` + groups + `</defs><use href="#g6"/>`,
		"the use comes first": `<use href="#g6"/><defs>` + groups + `</defs>`,
		"the same in symbols": `<defs>` + tenfold(6, `<symbol id="g0"><path d="M0 0"/></symbol>`, `<symbol id="g%d">%s</symbol>`) + `</defs><use href="#g6"/>`,
		"an escaped address":  strings.ReplaceAll(`<defs>`+groups+`</defs><use href="#g6"/>`, `href="#g`, `href=" #%67`),
		"patterns in patterns": `<pattern id="a">` + strings.Repeat(`<rect fill="url( '#b' )"/>`, 300) + `</pattern><pattern id="b">` +
			strings.Repeat(`<path d="M0 0"/>`, 300) + `</pattern><rect fill="url(#a)"/>`,
		"a fill its group hands down": `<pattern id="a">` + strings.Repeat(`<path d="M0 0"/>`, 300) + `</pattern><g style="fill:url(#a)">` + strings.Repeat(`<rect/>`, 300) + `</g>`,
		"a fill its use hands down":   `<pattern id="a">` + paths + `</pattern><g id="b">` + paths + `</g><use href="#b" fill="url(#a)"/>`,
		"a fill handed to a pattern":  `<pattern id="a">` + paths + `</pattern><g fill="url(#a)"><pattern id="b"><rect/><rect/></pattern></g>` + strings.Repeat(`<rect fill="url(#b)"/>`, 300),
		"patterns handed to patterns": handed,
		"a pattern handed to itself":  `<g fill="url(#a)"><pattern id="a"><rect/></pattern></g>`,
		"a fill on each marker":       `<pattern id="a">` + paths + `</pattern><marker id="m"><path fill="context-fill"/></marker><path fill="url(#a)" marker-mid="url(#m)" d="M0 0` + strings.Repeat(" 1 1", 300) + `"/>`,
		"a mask on many":              `<mask id="a">` + strings.Repeat(`<path d="M0 0"/>`, 300) + `</mask>` + strings.Repeat(`<g mask="url(#a)"/>`, 300),
		"a marker on a long line":     `<marker id="a"><path d="M0 0"/></marker><path marker-mid="url(#a)" d="M0 0` + strings.Repeat(" 1 1", 100_000) + `"/>`,
		"a group that uses itself":    `<g id="a"><use href="#b"/></g><g id="b"><use href="#a"/></g>`,
		"a style that names a part":   `<style>rect{fill:url(#a)}</style><pattern id="a"><path d="M0 0"/></pattern>`,
		"a drawing inside a picture":  `<image href="data:image/svg+xml;base64,PHN2Zy8+"/>`,
		"the same in another case":    `<image href="data:Image/SVG+xml,x"/>`,
		"the same with a line break":  `<image href="data:image/s&#10;vg+xml,x"/>`,
		"the same in a fill":          `<rect fill="url(data:image/svg+xml,x)"/>`,
		"the same in a style":         `<style>rect{background:url('data:image/svg+xml,x')}</style>`,
		"three hundred of 300":        hundred + strings.Repeat(`<use href="#g"/>`, 300),
		"names in capitals first":     `<defs>` + named("ID") + groups + `</defs><use href="#g6"/>`,
		"names of another kind":       `<defs xmlns:x="urn:x">` + named("x:id") + groups + `</defs><use href="#g6"/>`,
		"a bracket in a quoted name":  `<pattern id="a)">` + paths + `</pattern>` + strings.Repeat(`<rect fill='url("#a)")'/>`, 300),
		"a name with other quotes":    `<rect fill="url('#a&quot;)')"/>`,
		"names the old way":           `<defs>` + named("xml:id") + groups + `</defs><use href="#g6"/>`,
	} {
		if CheckSVG([]byte(`<svg>`+body+`</svg>`)) == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

// The largest drawings the editor makes: every shape in a frame, half of them
// arrows with a label, or the same photo each time.
func TestThePictureOfAFullDrawingIsAccepted(t *testing.T) {
	const frame = `<clipPath id="f"><rect/></clipPath>`
	arrows, photos := frame, frame+`<symbol id="image-1"><image href="data:image/png;base64,AAAA"/></symbol>`
	for i := range 2500 {
		arrows += fmt.Sprintf(`<g clip-path="url(#f)"><g mask="url(#m%d)"><g><path/></g><g><path/></g><g><path/></g></g><mask id="m%d"><rect/><rect/></mask></g><g clip-path="url(#f)"><text>a</text></g>`, i, i)
		photos += strings.Repeat(`<g clip-path="url(#f)"><use href="#image-1"/></g>`, 2)
	}
	for name, body := range map[string]string{"arrows": arrows, "photos": photos} {
		if err := CheckSVG([]byte(`<svg>` + body + `</svg>`)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCountingRepeatsIsFastOnALargePicture(t *testing.T) {
	chain := func(link string) string {
		var b strings.Builder
		for i := 0; b.Len() < MaxSVG-200; i++ {
			fmt.Fprintf(&b, link, i, i+1)
		}
		return b.String()
	}
	for name, body := range map[string]string{
		"a long chain of uses":     chain(`<use id="a%d" href="#a%d"/>`),
		"a long chain of fills":    chain(`<g id="a%d" fill="url(#a%d)"/>`),
		"one part used very often": `<g id="a"/>` + strings.Repeat(`<use href="#a"/>`, (MaxSVG-100)/16),
	} {
		start := time.Now()
		_ = CheckSVG([]byte(`<svg>` + body + `</svg>`))
		if took := time.Since(start); took > pace.Within(2*time.Second) {
			t.Errorf("%s: %v", name, took)
		}
	}
}
