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

// AssetName is the release archive for an OS and architecture, as
// .goreleaser.yml names it: cadenza_linux_amd64.tar.gz, cadenza_windows_arm64.zip.
func AssetName(goos, goarch string) string {
	if goos == "windows" {
		return "cadenza_windows_" + goarch + ".zip"
	}
	return "cadenza_" + goos + "_" + goarch + ".tar.gz"
}

// BinaryName is the program's file name inside the archive.
func BinaryName(goos string) string {
	if goos == "windows" {
		return "cadenza.exe"
	}
	return "cadenza"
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

// Extract returns the cadenza program from a release archive.
func Extract(archive []byte, goos string) ([]byte, error) {
	want := BinaryName(goos)
	if goos == "windows" {
		return fromZip(archive, want)
	}
	return fromTarGz(archive, want)
}

func fromTarGz(archive []byte, want string) ([]byte, error) {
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
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

func fromZip(archive []byte, want string) ([]byte, error) {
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
		return io.ReadAll(io.LimitReader(rc, maxDownload))
	}
	return nil, fmt.Errorf("the archive has no %s", want)
}
