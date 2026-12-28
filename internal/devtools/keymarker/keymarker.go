package keymarker

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

const (
	// shortest is the fewest bytes of a key: half of it must not turn up by chance.
	shortest = 32
	// largest is how much of one file is read, also unpacked. More is an
	// error: a place that was not looked at whole counts as not looked at.
	largest = 1 << 30
	// deepest is how many archives may lie inside one another.
	deepest = 5
)

// Marker is a made-up key in every form it is looked for.
type Marker struct{ forms []form }

type form struct {
	name string
	text []byte
}

// New takes the key. Each half of it is looked for on its own: a database or
// a stream may cut it in two.
func New(key string) (Marker, error) {
	if len(key) < shortest {
		return Marker{}, fmt.Errorf("a key to look for has at least %d bytes, this one has %d", shortest, len(key))
	}
	var m Marker
	for _, half := range []string{key[:len(key)/2], key[len(key)/2:]} {
		m.add(half)
	}
	return m, nil
}

func (m *Marker) add(part string) {
	put := func(name, text string) { m.forms = append(m.forms, form{name, []byte(text)}) }
	put("as it is", part)
	var back []byte
	for i := len(part) - 1; i >= 0; i-- {
		back = append(back, part[i])
	}
	put("backwards", string(back))
	small := hex.EncodeToString([]byte(part))
	put("in hex", small)
	put("in hex", strings.ToUpper(small))
	if text := url.QueryEscape(part); text != part {
		put("in an address", text)
	}
	// What stands before it moves base64 by one or two bytes. The letters at
	// both ends also hold its neighbours, so they are left out.
	for before := range 3 {
		all := base64.RawStdEncoding.EncodeToString(append(make([]byte, before), part...))
		inside := all[(before*8+5)/6 : (before+len(part))*8/6]
		put("in base64", inside)
		if other := strings.NewReplacer("+", "-", "/", "_").Replace(inside); other != inside {
			put("in base64", other)
		}
	}
	for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		var wide []byte
		for _, unit := range utf16.Encode([]rune(part)) {
			wide = order.AppendUint16(wide, unit)
		}
		put("in UTF-16", string(wide))
	}
}

// In says in which forms content has the key, and what is packed in it.
func (m Marker) In(name string, content []byte) (found []string, err error) {
	return m.in(name, content, 0)
}

func (m Marker) in(name string, content []byte, depth int) (found []string, err error) {
	said := map[string]bool{}
	for _, f := range m.forms {
		if !said[f.name] && bytes.Contains(content, f.text) {
			said[f.name] = true
			found = append(found, name+" has the key "+f.name)
		}
	}
	packed, err := unpack(name, content)
	if err != nil || len(packed) == 0 {
		return found, err
	}
	if depth == deepest {
		return found, fmt.Errorf("%s: too many archives inside one another", name)
	}
	for _, p := range packed {
		more, err := m.in(p.name, p.content, depth+1)
		found = append(found, more...)
		if err != nil {
			return found, err
		}
	}
	return found, nil
}

// Files looks through a file, or every file below a folder, and says how many
// it read. A link is looked at as a name only.
func (m Marker) Files(root string) (found []string, read int, err error) {
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path != root {
			return nil // a program cleaned up meanwhile
		}
		if err != nil {
			return err
		}
		named, err := m.in(path+" (its name)", []byte(path), deepest)
		found = append(found, named...)
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		f, err := os.Open(path) //nolint:gosec // G122: the folders are the caller's own
		if errors.Is(err, fs.ErrNotExist) && path != root {
			return nil
		}
		if err != nil {
			return err
		}
		defer f.Close()
		content, err := all(path, f)
		if err != nil {
			return err
		}
		read++
		inside, err := m.In(path, content)
		found = append(found, inside...)
		return err
	})
	return found, read, err
}

type file struct {
	name    string
	content []byte
}

func all(name string, r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, largest+1))
	if err == nil && len(b) > largest {
		err = errors.New("too large to look through")
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return b, nil
}

// unpack opens gzip, tar and zip, by how the content begins. What only begins
// like one is no archive; one that breaks off is an error.
func unpack(name string, content []byte) ([]file, error) {
	switch {
	case bytes.HasPrefix(content, []byte{0x1f, 0x8b, 8}):
		z, err := gzip.NewReader(bytes.NewReader(content))
		if err != nil {
			return nil, nil //nolint:nilerr // it only begins like one
		}
		b, err := all(name, z)
		return []file{{name + " unpacked", b}}, err
	case bytes.HasPrefix(content, []byte("PK\x03\x04")):
		return unzip(name, content)
	case len(content) > 262 && string(content[257:262]) == "ustar":
		return untar(name, content)
	}
	return nil, nil
}

func unzip(name string, content []byte) (files []file, err error) {
	z, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		b, err := all(name, r)
		if err != nil {
			return nil, err
		}
		files = append(files, file{name + ", " + f.Name, b})
	}
	return files, nil
}

func untar(name string, content []byte) (files []file, err error) {
	t := tar.NewReader(bytes.NewReader(content))
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		b, err := all(name, t)
		if err != nil {
			return nil, err
		}
		files = append(files, file{name + ", " + h.Name, b})
	}
}
