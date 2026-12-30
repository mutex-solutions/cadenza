package template

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	stdhtml "html"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// CustomBlock is an account's reusable web page fragment and its form.
type CustomBlock struct {
	Name   string          `json:"name"`
	Title  string          `json:"title,omitempty"` // what people read instead of the name
	UseFor string          `json:"use_for,omitempty"`
	Guide  string          `json:"guide,omitempty"`
	Fields []Field         `json:"fields"`
	HTML   string          `json:"html"`
	CSS    string          `json:"css,omitempty"`
	Script string          `json:"script,omitempty"`
	Sample json.RawMessage `json:"sample"`
	// digest is of the saved definition this was read from, if it was.
	digest [sha256.Size]byte
}

// Field defines one input. Only lists have nested fields.
type Field struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Label    string   `json:"label,omitempty"`
	Hint     string   `json:"hint,omitempty"`
	Required bool     `json:"required,omitempty"`
	Max      int      `json:"max,omitempty"`
	Choices  []string `json:"choices,omitempty"`
	Fields   []Field  `json:"fields,omitempty"`
}

// StoredBlock reads a saved definition without applying today's authoring
// limits. Its texts read clean, also when they are from before a check.
func StoredBlock(name string, raw json.RawMessage) (CustomBlock, error) {
	var b CustomBlock
	if json.Unmarshal(raw, &b) != nil || b.Name != name {
		return b, kernel.Invalid("invalid stored block")
	}
	b.clean(&cleaner{})
	b.digest = sha256.Sum256(raw)
	return b, nil
}

// BlockSample checks a block and returns the sample made during validation.
// A sample larger than limit is checked but not retained.
func BlockSample(raw json.RawMessage, limit int) (CustomBlock, []byte, error) {
	var b CustomBlock
	if len(raw) > MaxDataBytes || !utf8.Valid(raw) || !json.Valid(raw) {
		return b, nil, kernel.Invalid("pass one block of at most 256 KB")
	}
	if CheckFields(raw) != nil {
		return CustomBlock{}, nil, tooManyParts()
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return b, nil, kernel.Invalid("invalid block: %s", err)
	}
	if !CustomName(b.Name) {
		return b, nil, kernel.Invalid("choose a block name of 2 to 40 characters that is not built in")
	}
	title, ok := kernel.CatalogTitle(b.Title)
	if !ok {
		return b, nil, kernel.Invalid(titleProblem)
	}
	b.Title = title
	if err := b.checkCode(); err != nil {
		return b, nil, err
	}
	if !shortText(b.UseFor) || !validGuide(b.Guide) {
		return b, nil, kernel.Invalid("keep the description to one line of 200 characters and the guide to %d characters, "+unseenProblem, maxGuideChars)
	}
	total := 0
	if err := checkFields(b.Fields, false, &total); err != nil {
		return b, nil, err
	}
	page, _, err := fillPictures(b, b.Sample, limit, true)
	return b, page, err
}

// checkCode checks a block's HTML, CSS and script by themselves.
func (b CustomBlock) checkCode() error {
	switch {
	case len(b.HTML) == 0 || len(b.HTML) > 64<<10:
		return kernel.Invalid("use 1 byte to 64 KB of block HTML")
	case len(b.CSS) > 32<<10:
		return kernel.Invalid("use at most 32 KB of block CSS")
	case len(b.Script) > 64<<10:
		return kernel.Invalid("use at most 64 KB of block script")
	case strings.Contains(strings.ToLower(b.CSS), "</style") || strings.Contains(strings.ToLower(b.Script), "</script"):
		return kernel.Invalid("leave closing style and script tags out of the CSS and script")
	}
	return nil
}

// CustomName excludes all built-in names, including the author guide.
func CustomName(name string) bool {
	if len(name) < 2 || len(name) > 40 || !nameRE.MatchString(name) || Block(name).Valid() || name == "block" {
		return false
	}
	_, builtin := Builtin(name)
	return !builtin
}

// shortText checks a block's description and the texts of its fields.
func shortText(s string) bool {
	return utf8.RuneCountInString(s) <= maxUseForChars && seenLine(s)
}

func validGuide(s string) bool {
	return utf8.RuneCountInString(s) <= maxGuideChars && cleanLines(s)
}

// cleanLines is kernel.OneCleanLine for a text that may have several lines.
func cleanLines(s string) bool { return !strings.ContainsFunc(s, breaksGuide) }

// breaksGuide says which signs a guide may not have: it has lines, unlike a label.
func breaksGuide(r rune) bool {
	return r != '\n' && r != '\r' && r != '\t' && kernel.BreaksPlainLine(r)
}

func checkFields(fields []Field, nested bool, total *int) error {
	*total += len(fields)
	if *total > 30 {
		return kernel.Invalid("use at most 30 fields including list fields")
	}
	seen := map[string]bool{}
	for _, f := range fields {
		if err := f.checkDefinition(); err != nil {
			return err
		}
		if seen[f.Name] {
			return kernel.Invalid("use field %q only once", f.Name)
		}
		seen[f.Name] = true
		switch f.Type {
		case "text", "long", "date", "number", "picture", "link", "choice":
		case "list":
			if nested || len(f.Fields) == 0 {
				return kernel.Invalid("give list %q at least 1 field and do not nest lists", f.Name)
			}
			if f.Max > 100 {
				return kernel.Invalid("list %q allows at most 100 rows", f.Name)
			}
			if err := checkFields(f.Fields, true, total); err != nil {
				return err
			}
		default:
			return kernel.Invalid("choose a known type for field %q", f.Name)
		}
	}
	return nil
}

func (f Field) checkDefinition() error {
	switch {
	case len(f.Name) > 40 || !slotNameRE.MatchString(f.Name):
		return kernel.Invalid("use a field name of 1 to 40 lowercase letters, digits or underscores starting with a letter")
	case f.Max < 0:
		return kernel.Invalid("set the maximum for %q to 0 or more", f.Name)
	case f.Type != "list" && len(f.Fields) > 0:
		return kernel.Invalid("only lists can have fields: check %q", f.Name)
	case !shortText(f.Label):
		return kernel.Invalid("keep the label for %q to one line of at most %d characters, "+unseenProblem, f.Name, maxUseForChars)
	case !shortText(f.Hint):
		return kernel.Invalid("keep the hint for %q to one line of at most %d characters, "+unseenProblem, f.Name, maxUseForChars)
	case len(f.Choices) > 100 || f.Type == "choice" && len(f.Choices) == 0:
		return kernel.Invalid("give %q 1 to 100 choices", f.Name)
	}
	for _, choice := range f.Choices {
		if !shortText(choice) {
			return kernel.Invalid("keep each choice for %q to one line of at most %d characters, "+unseenProblem, f.Name, maxUseForChars)
		}
	}
	return nil
}

func field(fields []Field, name string) (Field, bool) {
	for _, f := range fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

func empty(v any) bool { list, ok := v.([]any); return v == nil || v == "" || ok && len(list) == 0 }
func values(fields []Field, data map[string]any, pictures *[]media.DrawingImage) error {
	if data == nil {
		return kernel.Invalid("fill a block with an object")
	}
	for k := range data {
		if _, ok := field(fields, k); !ok {
			return kernel.Invalid("unknown field %q", k)
		}
	}
	for _, f := range fields {
		v := data[f.Name]
		if empty(v) {
			if f.Required {
				return kernel.Invalid("fill the required field %q", f.Name)
			}
			if v == nil || v == "" || f.Type == "list" {
				continue
			}
			return kernel.Invalid("use a %s value for %q, not a list", f.Type, f.Name)
		}
		if err := checkValue(f, v, data, pictures); err != nil {
			return err
		}
	}
	return nil
}

const (
	maxFilled       = 512 << 10
	maxPlacesFilled = 20000
)

var placeRE = regexp.MustCompile(`\{\{([#^/]?)([a-z][a-z0-9_]*)\}\}`)

// Fill produces a standalone file. JSON marshaling escapes HTML delimiters,
// including a closing script tag, even for data never shown in the markup.
func Fill(b CustomBlock, raw json.RawMessage) ([]byte, error) {
	p, _, e := FillPictures(b, raw)
	return p, e
}

// FillPictures also returns the pictures to pass to the frame.
func FillPictures(b CustomBlock, raw json.RawMessage) ([]byte, []media.DrawingImage, error) {
	return fillPictures(b, raw, maxFilled, false)
}

// Count every byte even when checking a sample without retaining it.
type fillBuffer struct {
	buf         bytes.Buffer
	size, limit int
}

func (b *fillBuffer) add(s string) {
	b.size += len(s)
	if b.size <= b.limit {
		b.buf.WriteString(s)
	}
}

func fillPictures(b CustomBlock, raw json.RawMessage, limit int, saving bool) ([]byte, []media.DrawingImage, error) {
	if len(raw) > MaxDataBytes || !utf8.Valid(raw) {
		return nil, nil, kernel.Invalid("block data must fit in 256 KB")
	}
	v, err := decodeJSON(raw)
	if err != nil {
		return nil, nil, kernel.Invalid("invalid block data")
	}
	m, _ := v.(map[string]any)
	var pics []media.DrawingImage
	if err = values(b.Fields, m, &pics); err != nil {
		return nil, nil, err
	}
	s, err := normalize(b.HTML)
	if err != nil {
		return nil, nil, err
	}
	places, err := parsePlaces(s, saving)
	if err != nil {
		return nil, nil, err
	}
	out := fillBuffer{limit: limit}
	if b.CSS != "" {
		out.add("<style>" + b.CSS + "</style>")
	}
	left := maxPlacesFilled
	if err := expand(&out, places, b.Fields, m, &left); err != nil {
		return nil, nil, err
	}
	data, _ := json.Marshal(m)
	out.add(`<script type="application/json" id="cz-data">`)
	out.add(string(data))
	out.add("</script>")
	if b.Script != "" {
		out.add("<script>" + b.Script + "</script>")
	}
	if out.size > maxFilled {
		return nil, nil, kernel.Invalid("filled block exceeds 512 KB")
	}
	if out.size > limit {
		return nil, pics, nil
	}
	return out.buf.Bytes(), pics, nil
}

func (b *fillBuffer) addField(f Field, prefix string, v any) error {
	if f.wrongPlace(prefix) {
		return kernel.Invalid("check the place for %q", f.Name)
	}
	switch value := v.(type) {
	case string:
		b.add(stdhtml.EscapeString(value))
	case json.Number:
		b.add(value.String())
	}
	return nil
}

func checkValue(f Field, v any, data map[string]any, pictures *[]media.DrawingImage) error {
	switch f.Type {
	case "list":
		return checkRows(f, v, pictures)
	case "number":
		if _, ok := v.(json.Number); !ok {
			return kernel.Invalid("use a number for %q", f.Name)
		}
	case "picture":
		p, ok := picture(v)
		if len(*pictures) >= 10 {
			return kernel.Invalid("use at most 10 pictures in the block, including %q", f.Name)
		}
		if !ok {
			return kernel.Invalid("use an image file for %q", f.Name)
		}
		*pictures = append(*pictures, p)
		data[f.Name] = p.SHA256
	default:
		limit := MaxTextChars
		if f.Max > 0 {
			limit = min(limit, f.Max)
		}
		if text, ok := v.(string); ok && utf8.RuneCountInString(text) > limit {
			return kernel.Invalid("use at most %d characters for %q", limit, f.Name)
		}
		return f.checkText(v)
	}
	return nil
}

func checkRows(f Field, v any, pictures *[]media.DrawingImage) error {
	rows, ok := v.([]any)
	if !ok {
		return kernel.Invalid("use a list of rows for %q", f.Name)
	}
	limit := 100
	if f.Max > 0 {
		limit = min(limit, f.Max)
	}
	if len(rows) > limit {
		return kernel.Invalid("use at most %d rows for %q", limit, f.Name)
	}
	for _, row := range rows {
		obj, _ := row.(map[string]any)
		if err := values(f.Fields, obj, pictures); err != nil {
			return err
		}
	}
	return nil
}

// picture reads {"file": {...}} or the picture itself. The value is stored as
// it was sent and read again for the files a page shows (DataFiles), so
// neither part of it may name another file.
func picture(v any) (media.DrawingImage, bool) {
	around, ok := v.(map[string]any)
	if ok && around["file"] != nil {
		v = around["file"]
		around = maps.Clone(around)
		delete(around, "file")
	}
	var p, also media.DrawingImage
	raw, _ := json.Marshal(v)
	err := json.Unmarshal(raw, &p)
	inside, _ := v.(map[string]any)
	if err != nil || nests(inside) || nests(around) || p.Ref().Validate() != nil || media.KindOf(p.Type) != media.KindImage {
		return p, false
	}
	raw, _ = json.Marshal(around)
	_ = json.Unmarshal(raw, &also)
	return p, (also.SHA256 == "" || also.SHA256 == p.SHA256) && (also.PreviewSHA256 == "" || also.PreviewSHA256 == p.PreviewSHA256)
}

// nests says whether a value of m is itself an object or a list.
func nests(m map[string]any) bool {
	for _, v := range m {
		switch v.(type) {
		case map[string]any, []any:
			return true
		}
	}
	return false
}

func (f Field) checkText(v any) error {
	text, ok := v.(string)
	if !ok {
		return kernel.Invalid("use text for %q", f.Name)
	}
	switch f.Type {
	case "choice":
		if !slices.Contains(f.Choices, text) {
			return kernel.Invalid("use one of the listed choices for %q", f.Name)
		}
	case "date":
		if _, err := time.Parse(time.DateOnly, text); err != nil {
			return kernel.Invalid("use a date in YYYY-MM-DD format for %q", f.Name)
		}
	case "link":
		u, err := url.Parse(text)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return kernel.Invalid("use a full http or https address for %q", f.Name)
		}
	}
	return nil
}

func (f Field) wrongPlace(prefix string) bool {
	return f.Type == "list" || strings.HasSuffix(prefix, ` href="`) && f.Type != "link" || strings.HasSuffix(prefix, ` data-cz-file="`) && f.Type != "picture"
}
