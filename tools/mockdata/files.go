package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// sample.mp4 is a real, playable one-second H.264 clip (160x90, 2 KB), the
// same one internal/e2e posts, so video slots work without an encoder.
//
//go:embed files/sample.mp4
var sampleMP4 []byte

var (
	sizeSuffix  = regexp.MustCompile(`-(\d{2,4})x(\d{2,4})\.(png|jpg)$`)
	pagesSuffix = regexp.MustCompile(`-(\d{1,3})p\.pdf$`)
)

// contentType is what the server stores a generated file as.
func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg":
		return "image/jpeg"
	case ".pdf":
		return "application/pdf"
	case ".html":
		return "text/html"
	case ".mp4":
		return "video/mp4"
	default:
		return "application/octet-stream"
	}
}

// makeFile generates a file's bytes from its name and a salt, so the same
// name is always the same file (and is stored once). Agents' files are salted
// with their session: a session may only post files it uploaded itself.
func makeFile(name, salt string) ([]byte, error) {
	seed := nameSeed(salt + name)
	switch ext := strings.ToLower(path.Ext(name)); ext {
	case ".png", ".jpg":
		w, h := 1200, 750
		if m := sizeSuffix.FindStringSubmatch(name); m != nil {
			w, _ = strconv.Atoi(m[1])
			h, _ = strconv.Atoi(m[2])
		}
		return gradient(w, h, seed, ext == ".jpg")
	case ".pdf":
		pages := 3
		if m := pagesSuffix.FindStringSubmatch(name); m != nil {
			pages, _ = strconv.Atoi(m[1])
		}
		return pdfDoc(strings.TrimSuffix(name, ext)+salt, max(pages, 1)), nil
	case ".mp4":
		return saltedMP4(salt), nil
	case ".html":
		return []byte(htmlPage(strings.TrimSuffix(name, ext)) + "<!-- " + salt + " -->"), nil
	case ".csv":
		return []byte(csvRows(seed)), nil
	case ".docx", ".xlsx", ".zip":
		return zipFile(name, salt)
	case ".json":
		return []byte(fmt.Sprintf("{\n  \"name\": %q,\n  \"rows\": %d\n}\n", name, 10+seed%90)), nil
	default: // .txt, .md, .log
		return []byte(textFile(name, seed)), nil
	}
}

// saltedMP4 is the sample clip with a trailing "free" box holding the salt,
// which players skip, so each session's clip has its own bytes.
func saltedMP4(salt string) []byte {
	if salt == "" {
		return sampleMP4
	}
	out := append([]byte{}, sampleMP4...)
	out = binary.BigEndian.AppendUint32(out, uint32(8+len(salt))) //nolint:gosec // a short salt
	out = append(out, "free"...)
	return append(out, salt...)
}

func nameSeed(name string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return int(h.Sum32() % 997)
}

// gradient is a diagonal two-colour gradient with a few bands, distinct per seed.
func gradient(w, h, seed int, asJPEG bool) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	a := color.RGBA{uint8(seed * 7 % 256), uint8(seed * 13 % 256), uint8(seed * 29 % 256), 255} //nolint:gosec // wrapping is the pattern
	b := color.RGBA{255 - a.R, 255 - a.G/2, 255 - a.B/3, 255}
	for y := range h {
		for x := range w {
			t := float64(x+y) / float64(w+h)
			if (y*12/h)%3 == 0 && x < w/3 {
				t = 1 - t // a few bands, so the image has something to look at
			}
			img.Set(x, y, color.RGBA{mix(a.R, b.R, t), mix(a.G, b.G, t), mix(a.B, b.B, t), 255})
		}
	}
	var buf bytes.Buffer
	var err error
	if asJPEG {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80})
	} else {
		err = png.Encode(&buf, img)
	}
	return buf.Bytes(), err
}

func mix(a, b uint8, t float64) uint8 { return uint8(float64(a)*(1-t) + float64(b)*t) }

// pdfDoc is a valid PDF with one line of text per page.
func pdfDoc(title string, pages int) []byte {
	objs := []string{"<< /Type /Catalog /Pages 2 0 R >>"}
	kids := make([]string, pages)
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 3+i*2)
	}
	objs = append(objs, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), pages))
	font := 3 + pages*2
	esc := strings.NewReplacer(`(`, `\(`, `)`, `\)`, `\`, `\\`)
	for i := range pages {
		s := fmt.Sprintf("BT /F1 24 Tf 72 760 Td (%s, page %d of %d) Tj ET", esc.Replace(asciiOnly(title)), i+1, pages)
		objs = append(objs,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents %d 0 R /Resources << /Font << /F1 %d 0 R >> >> >>", 4+i*2, font),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(s), s))
	}
	objs = append(objs, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, body := range objs {
		offs[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, o := range offs {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return out.Bytes()
}

func asciiOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return '?'
		}
		return r
	}, s)
}

func htmlPage(title string) string {
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>` + title + `</title>
<style>:root{color-scheme:light dark;background:Canvas;color:CanvasText}body{font:16px system-ui;margin:24px;max-width:640px}h1{font-size:24px}section{min-height:100vh}.here{display:none}:target .here{display:block}td,th{padding:4px 12px;border-bottom:1px solid #ddd}</style>
</head><body><section id="summary"><h1>` + title + `</h1><p>951 orders this quarter across three countries.</p>
<p><button type="button" id="count">Count the orders</button> <output id="counted"></output></p>
<a href="#countries"><strong>Orders by country</strong></a></section>
<section id="countries"><h2>Orders by country</h2><p class="here">You opened the countries.</p>
<table><tr><th>Country</th><th>Orders</th></tr><tr><td>DE</td><td>412</td></tr><tr><td>VN</td><td>288</td></tr><tr><td>BR</td><td>251</td></tr></table>
<p><a href="#summary">Back to summary</a> · <a href="https://example.org/">Data source</a></p></section>
<script>document.getElementById("count").onclick = () => {
  const cells = [...document.querySelectorAll("td:last-child")];
  document.getElementById("counted").textContent = cells.reduce((sum, cell) => sum + Number(cell.textContent), 0) + " orders counted";
};</script>
</body></html>`
}

func csvRows(seed int) string {
	var b strings.Builder
	b.WriteString("country,order,amount_usd\n")
	for i := range 200 + seed {
		fmt.Fprintf(&b, "%s,%d,%d.%02d\n", []string{"DE", "VN", "BR", "JP", "US"}[i%5], 1000+i, (i*37+seed)%200+5, i%100)
	}
	return b.String()
}

// zipFile is a small valid zip; Office files get the parts Word and Excel need to open them.
func zipFile(name, salt string) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	parts := map[string]string{"README.txt": "Generated by tools/mockdata for " + name + " " + salt + "\n"}
	switch path.Ext(name) {
	case ".docx":
		parts = map[string]string{
			"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
			"_rels/.rels":         `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="r1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`,
			"word/document.xml":   `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>` + name + `</w:t></w:r></w:p></w:body></w:document>`,
		}
	case ".xlsx":
		parts["xl/workbook.xml"] = `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"/>`
	}
	for _, k := range sortedKeys(parts) {
		f, err := z.Create(k)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write([]byte(parts[k])); err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return buf.Bytes(), err
}

func textFile(name string, seed int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", name)
	for i := range 20 + seed%30 {
		fmt.Fprintf(&b, "%02d:%02d:%02d line %d of the mock file %s\n", 9+i/60%12, i%60, (i*7)%60, i+1, name)
	}
	return b.String()
}
