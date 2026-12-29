package prepare

import (
	"bytes"
	"errors"
	"testing"
)

func TestMovieIndexMayEndInEmptyPadding(t *testing.T) {
	if _, err := parseMoov(mkbox("free")); err != nil {
		t.Fatal(err)
	}
}

// Boxes nested far deeper than any video nests them end the reading.
func TestDeeplyNestedBoxesAreNotRead(t *testing.T) {
	payload := []byte{}
	for range 1000 {
		payload = mkbox("trak", payload)
	}
	if _, err := parseMoov(payload); !errors.Is(err, errBadMP4) {
		t.Fatalf("1000 levels: %v", err)
	}
}

// So do more boxes than any video has, inside the index and beside it.
func TestTooManyBoxesAreNotRead(t *testing.T) {
	empty := mkbox("free")
	if _, err := parseMoov(bytes.Repeat(empty, 200_000)); !errors.Is(err, errBadMP4) {
		t.Errorf("200,000 boxes in moov: %v", err)
	}
	file := bytes.Repeat(empty, 1_100_000)
	if _, err := readBoxes(bytes.NewReader(file), int64(len(file))); !errors.Is(err, errBadMP4) {
		t.Errorf("1,100,000 boxes in the file: %v", err)
	}
	// A recording in fragments has two boxes for each of them.
	file = bytes.Repeat(empty, 400_000)
	if boxes, err := readBoxes(bytes.NewReader(file), int64(len(file))); err != nil || len(boxes) != 400_000 {
		t.Errorf("a long recording in fragments: %d boxes, %v", len(boxes), err)
	}
}
