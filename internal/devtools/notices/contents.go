package notices

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"runtime/debug"
	"slices"
	"strings"
)

// File is the name of the file with the third-party licences.
const File = "THIRD_PARTY_LICENSES"

// Files are what a package with one of Cadenza's programs holds, as they are
// in the repository. A package without a program carries nothing of others and
// holds only the first two.
var Files = []string{"LICENSE", "NOTICE", File}

// folders are where a package keeps them: an archive at its top, an image in
// /licenses.
var folders = []string{".", "licenses"}

// Check reads a release archive (.tar.gz or .zip) or an image exported with
// `docker export` (.tar) and returns what its licence files lack. want has the
// repository's Files by name.
func Check(archive string, want map[string][]byte) ([]string, error) {
	got := map[string][]byte{}
	var problems, programs []string
	err := walk(archive, func(name string, open func() ([]byte, error)) error {
		dir, base := path.Split(name)
		isFile := slices.Contains(Files, base) && slices.Contains(folders, path.Clean(dir))
		isProgram := strings.HasPrefix(base, "cadenza") && !strings.Contains(strings.TrimSuffix(base, ".exe"), ".")
		if !isFile && !isProgram {
			return nil
		}
		body, err := open()
		if err != nil {
			return err
		}
		if isFile {
			got[base] = body
			return nil
		}
		programs = append(programs, name)
		info, err := buildinfo.Read(bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		for _, m := range uncredited(info.Deps, want[File]) {
			problems = append(problems, fmt.Sprintf("%s links %s, which %s does not credit", name, m, File))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", archive, err)
	}
	for _, f := range Files {
		if f == File && len(programs) == 0 {
			continue
		}
		switch body, ok := got[f]; {
		case !ok:
			problems = append(problems, f+" is missing")
		case !bytes.Equal(body, want[f]):
			problems = append(problems, f+" is not the repository's")
		}
	}
	return problems, nil
}

// uncredited lists the modules of a program that credits does not name in
// the version it has.
func uncredited(deps []*debug.Module, credits []byte) []string {
	var missing []string
	for _, m := range deps {
		if m.Replace != nil {
			m = m.Replace
		}
		line := Component{Ecosystem: "go", Name: m.Path, Version: m.Version}.line()
		if !bytes.Contains(credits, []byte("\n"+line+"\n")) {
			missing = append(missing, line)
		}
	}
	return missing
}

// walk calls visit for every regular file of an archive.
func walk(archive string, visit func(name string, open func() ([]byte, error)) error) error {
	if strings.HasSuffix(archive, ".zip") {
		return walkZip(archive, visit)
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	var in io.Reader = f
	if strings.HasSuffix(archive, ".gz") {
		if in, err = gzip.NewReader(f); err != nil {
			return err
		}
	}
	for tr := tar.NewReader(in); ; {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if err := visit(path.Clean(h.Name), func() ([]byte, error) { return io.ReadAll(tr) }); err != nil {
			return err
		}
	}
}

func walkZip(archive string, visit func(name string, open func() ([]byte, error)) error) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		err := visit(path.Clean(f.Name), func() ([]byte, error) {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			return io.ReadAll(r)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
