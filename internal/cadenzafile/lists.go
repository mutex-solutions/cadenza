package cadenzafile

import (
	"encoding/json"
	"errors"

	"github.com/mutex-solutions/cadenza/internal/pkg/jsonlist"
)

// maxListedPictures is how many pictures one listed file can name: as many as
// a filled block has (media.FileRef.Validate).
const maxListedPictures = 10

// maxBox is how many numbers the box of a drawing has: its place and its size.
const maxBox = 4

// checkLists counts the lists of a manifest before it is decoded, so none
// takes more memory than its text. No list may be longer than the ZIP can have
// files: listing one again and again makes work for whoever reads it.
func checkLists(manifest []byte, lim Limits) error {
	files := jsonlist.Bounded{Max: lim.MaxEntries, Each: checkPictures}
	var m struct {
		Artifact struct {
			Files      jsonlist.Bounded `json:"files"`
			Blocks     jsonlist.Bounded `json:"blocks"`
			BlockFiles jsonlist.Bounded `json:"block_files"`
		} `json:"artifact"`
	}
	m.Artifact.Files, m.Artifact.BlockFiles = files, files
	m.Artifact.Blocks = jsonlist.Bounded{Max: lim.MaxEntries, Each: checkView}
	err := json.Unmarshal(manifest, &m)
	if errors.Is(err, jsonlist.ErrTooLong) {
		return refused("it lists more than %d files, or more than %d pictures of one", lim.MaxEntries, maxListedPictures)
	}
	if err != nil {
		return refused("its manifest is not valid JSON")
	}
	return nil
}

// listedPictures are the lists inside one listed file.
type listedPictures struct {
	Block struct {
		Pictures jsonlist.Bounded `json:"pictures"`
	} `json:"block"`
	Drawing struct {
		Inside jsonlist.Bounded `json:"inside"`
		Box    jsonlist.Bounded `json:"box"`
	} `json:"drawing"`
}

func newListedPictures() (p listedPictures) {
	p.Block.Pictures.Max, p.Drawing.Inside.Max = maxListedPictures, maxListedPictures
	p.Drawing.Box.Max = maxBox
	return p
}

func checkPictures(file []byte) error {
	p := newListedPictures()
	return json.Unmarshal(file, &p)
}

func checkView(block []byte) error {
	b := struct {
		View listedPictures `json:"view"`
	}{newListedPictures()}
	return json.Unmarshal(block, &b)
}
