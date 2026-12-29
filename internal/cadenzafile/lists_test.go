package cadenzafile

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// signed is a file whose manifest is written by hand, with a right signature.
func signed(t *testing.T, senderKey, artifact string) []byte {
	t.Helper()
	sum := sha256.Sum256(nil)
	manifest := fmt.Appendf(nil, `{"format":2,"sender":{"name":"Alex","key":%q},"content":%q,"artifact":%s}`,
		senderKey, hex.EncodeToString(sum[:]), artifact)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range map[string][]byte{nameManifest: manifest, nameContent: nil,
		nameSignature: []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key(), manifest)))} {
		if err := put(z, name, bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func ownKey() string { return PublicKey(key().Public().(ed25519.PublicKey)) }

// A list too long for a file is refused while it is counted: it never takes
// more memory than its text.
func TestOpenCountsAListBeforeItIsMade(t *testing.T) {
	long := "[" + strings.Repeat("{},", 400_000) + "{}]"
	numbers := "[" + strings.Repeat("0,", 1_000_000) + "0]"
	for name, artifact := range map[string]string{
		"files":                      `{"files":` + long + `}`,
		"blocks":                     `{"blocks":` + long + `}`,
		"files of blocks":            `{"block_files":` + long + `}`,
		"pictures of a file":         `{"files":[{"block":{"pictures":` + long + `}}]}`,
		"pictures of a block's view": `{"blocks":[{"view":{"block":{"pictures":` + long + `}}}]}`,
		"pictures of a drawing":      `{"files":[{"drawing":{"inside":` + long + `}}]}`,
		"box of a drawing":           `{"files":[{"drawing":{"box":` + numbers + `}}]}`,
		"box in a block's view":      `{"blocks":[{"view":{"drawing":{"box":` + numbers + `}}}]}`,
		"a list named twice":         `{"files":` + long + `,"files":[]}`,
		"a list named in capitals":   `{"FILES":` + long + `}`,
		"a list beside a wrong type": `{"blocks":[{"index":"one"}],"files":` + long + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			b := signed(t, ownKey(), artifact)
			var err error
			used := allocated(func() { _, err = Bytes(b, DefaultLimits) })
			if !kernel.Is(err, kernel.KindInvalid) || used > 16<<20 {
				t.Errorf("a file of %d bytes took %d MB: %v", len(b), used>>20, err)
			}
		})
	}
}
