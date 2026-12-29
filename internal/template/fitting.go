package template

import (
	"crypto/sha256"
	"sync"
)

// fitting is shared: whether data fits a block depends on nothing but the two.
var fitting fitMemo

// fitMemo remembers which data fits which saved block. A template's example is
// checked each time the template is read, and filling its blocks to see that
// they fit can make megabytes.
type fitMemo struct {
	mu   sync.Mutex
	kept map[[sha256.Size]byte]error
}

const (
	maxFits       = 8192
	maxFitProblem = 1 << 10 // a longer one is found again each time
)

// check is the error that filling b with data gives.
func (f *fitMemo) check(b CustomBlock, data []byte) error {
	saved := b.digest != [sha256.Size]byte{}
	key := sha256.Sum256(append(b.digest[:], data...))
	if saved {
		f.mu.Lock()
		err, known := f.kept[key]
		f.mu.Unlock()
		if known {
			return err
		}
	}
	_, _, err := FillPictures(b, data)
	if saved && (err == nil || len(err.Error()) <= maxFitProblem) {
		f.keep(key, err)
	}
	return err
}

func (f *fitMemo) keep(key [sha256.Size]byte, problem error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.kept == nil {
		f.kept = map[[sha256.Size]byte]error{}
	}
	for old := range f.kept {
		if len(f.kept) < maxFits {
			break
		}
		delete(f.kept, old)
	}
	f.kept[key] = problem
}
