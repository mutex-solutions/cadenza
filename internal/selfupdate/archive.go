package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
)

// AssetName is program's release archive for an OS and architecture, as
// .goreleaser.yml names it: cadenza_linux_amd64.tar.gz,
// cadenza_windows_arm64.zip, cadenza-server_linux_arm64.tar.gz, and one
// universal macOS archive for both architectures:
// cadenza_darwin_universal.tar.gz.
func AssetName(program, goos, goarch string) string {
	switch goos {
	case "windows":
		return program + "_windows_" + goarch + ".zip"
	case "darwin":
		return program + "_darwin_universal.tar.gz"
	}
	return program + "_" + goos + "_" + goarch + ".tar.gz"
}

// BinaryName is the program's file name inside the archive.
func BinaryName(program, goos string) string {
	if goos == "windows" {
		return program + ".exe"
	}
	return program
}

// ErrChecksum means the download does not match checksums.txt.
var ErrChecksum = errors.New("checksum mismatch")

// Verify checks archive against its line in checksums.txt.
func Verify(archive []byte, name string, sums map[string]string) error {
	want, ok := sums[name]
	if !ok {
		return fmt.Errorf("checksums.txt has no line for %s: %w", name, ErrChecksum)
	}
	got := sha256.Sum256(archive)
	if hex.EncodeToString(got[:]) != want {
		return fmt.Errorf("%s: %w", name, ErrChecksum)
	}
	return nil
}

// Extract returns program from a release archive.
func Extract(archive []byte, program, goos string) ([]byte, error) {
	return extract(archive, program, goos, maxDownload)
}

// extract is Extract with a cap on the program's size.
func extract(archive []byte, program, goos string, limit int64) ([]byte, error) {
	want := BinaryName(program, goos)
	if goos == "windows" {
		return fromZip(archive, want, limit)
	}
	return fromTarGz(archive, want, limit)
}

// readCapped reads all of r, failing when it holds more than limit bytes
// instead of returning a cut-off program.
func readCapped(r io.Reader, name string, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read %s from the archive: %w", name, err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s in the archive is larger than %d bytes", name, limit)
	}
	return b, nil
}

func fromTarGz(archive []byte, want string, limit int64) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("read the archive: %w", err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("the archive has no %s", want)
		}
		if err != nil {
			return nil, fmt.Errorf("read the archive: %w", err)
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == want {
			return readCapped(tr, want, limit)
		}
	}
}

func fromZip(archive []byte, want string, limit int64) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("read the archive: %w", err)
	}
	for _, f := range zr.File {
		if path.Base(f.Name) != want || f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("read the archive: %w", err)
		}
		defer rc.Close()
		return readCapped(rc, want, limit)
	}
	return nil, fmt.Errorf("the archive has no %s", want)
}
