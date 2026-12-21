package updates

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"strings"
)

// exportMetadata is the metadata.json `npx expo export` writes.
type exportMetadata struct {
	FileMetadata map[string]struct {
		Bundle string `json:"bundle"`
		Assets []struct {
			Path string `json:"path"`
			Ext  string `json:"ext"`
		} `json:"assets"`
	} `json:"fileMetadata"`
}

// file is one file of an export, read and hashed.
type file struct {
	asset Asset
	body  []byte
}

// exportFiles reads one platform's launch bundle and assets from an export
// folder. Paths come from metadata.json and are opened through os.Root, so
// they cannot leave the folder.
func exportFiles(dist, platform, publicURL string) (launch file, assets []file, err error) {
	root, err := os.OpenRoot(dist)
	if err != nil {
		return file{}, nil, err
	}
	defer root.Close()
	raw, err := root.ReadFile("metadata.json")
	if err != nil {
		return file{}, nil, fmt.Errorf("%s is not an `npx expo export` folder: %w", dist, err)
	}
	var meta exportMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		return file{}, nil, fmt.Errorf("metadata.json: %w", err)
	}
	pm, ok := meta.FileMetadata[platform]
	if !ok || pm.Bundle == "" {
		return file{}, nil, fmt.Errorf("the export has no %s bundle; export with --platform %s or all", platform, platform)
	}
	launch, err = readFile(root, pm.Bundle, "", publicURL)
	if err != nil {
		return file{}, nil, err
	}
	seen := map[string]bool{launch.asset.Key: true}
	for _, a := range pm.Assets {
		f, err := readFile(root, a.Path, a.Ext, publicURL)
		if err != nil {
			return file{}, nil, err
		}
		if !seen[f.asset.Key] { // the same bytes twice are one asset
			seen[f.asset.Key] = true
			assets = append(assets, f)
		}
	}
	return launch, assets, nil
}

// readFile hashes one file. An empty ext marks the launch bundle, which the
// protocol types as JavaScript (Hermes bytecode included) with no extension.
func readFile(root *os.Root, path, ext, publicURL string) (file, error) {
	body, err := root.ReadFile(path)
	if err != nil {
		return file{}, err
	}
	sum := sha256.Sum256(body)
	key := hex.EncodeToString(sum[:])
	a := Asset{
		Hash:        base64.RawURLEncoding.EncodeToString(sum[:]),
		Key:         key,
		ContentType: "application/javascript",
		URL:         strings.TrimRight(publicURL, "/") + "/assets/" + key,
	}
	if ext != "" {
		ext = strings.TrimPrefix(ext, ".")
		a.ContentType = contentType(ext)
		a.FileExtension = "." + ext
	}
	return file{asset: a, body: body}, nil
}

// contentTypes covers what an app export holds; Go's own table depends on
// the system's mime files, which the server image lacks.
var contentTypes = map[string]string{
	"png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif",
	"webp": "image/webp", "svg": "image/svg+xml", "ttf": "font/ttf", "otf": "font/otf",
	"woff": "font/woff", "woff2": "font/woff2", "json": "application/json",
	"js": "application/javascript", "mp3": "audio/mpeg", "wav": "audio/wav", "mp4": "video/mp4",
}

func contentType(ext string) string {
	if ct, ok := contentTypes[strings.ToLower(ext)]; ok {
		return ct
	}
	if ct := mime.TypeByExtension("." + ext); ct != "" {
		return ct
	}
	return "application/octet-stream"
}
