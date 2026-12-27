package adminfacts

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	patience  = 3 * time.Second // for root's job to answer
	lookEvery = 20 * time.Millisecond
	maxFact   = 256 // bytes of an answer
	maxUID    = 1<<32 - 2
)

// fact is root's answer to the question with this name.
type fact struct {
	Name  string        `json:"name"`
	Admin keywire.Admin `json:"admin"`
}

// asker is the helper's side. root is who must own the answers: 0, but for
// tests.
type asker struct {
	places keyhelper.Places
	root   uint32
}

// Check asks root's job about the user uid, afresh each time. Without a clear
// answer about exactly this user within three seconds it is AdminUnknown.
func Check(ctx context.Context, uid uint32) keywire.Admin {
	places, ok := keyhelper.PlacesOn(runtime.GOOS)
	if !ok {
		return keywire.AdminUnknown
	}
	return asker{places: places}.check(ctx, uid)
}

func (a asker) check(ctx context.Context, uid uint32) keywire.Admin {
	if uid == 0 {
		return keywire.AdminYes
	}
	// The job looks at the user in root's file. It must be this one before and
	// after, or the answer is about somebody else.
	if !a.isAllowed(uid) {
		return keywire.AdminUnknown
	}
	ctx, stop := context.WithTimeout(ctx, patience)
	defer stop()
	name := rand.Text()
	question := path.Join(a.places.Asked, name)
	f, err := os.OpenFile(question, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return keywire.AdminUnknown
	}
	defer os.Remove(question) // when nobody took it
	if f.Close() != nil {
		return keywire.AdminUnknown
	}
	answer := a.await(ctx, name)
	if !a.isAllowed(uid) {
		return keywire.AdminUnknown
	}
	return answer
}

func (a asker) isAllowed(uid uint32) bool {
	allowed, err := readAllowed(a.places.Allowed, a.root)
	return err == nil && allowed == uid
}

func (a asker) await(ctx context.Context, name string) keywire.Admin {
	look := time.NewTicker(lookEvery)
	defer look.Stop()
	for {
		answer, err := readFact(path.Join(a.places.Answered, name), name, a.root)
		if !errors.Is(err, fs.ErrNotExist) {
			return answer
		}
		select {
		case <-ctx.Done():
			return keywire.AdminUnknown
		case <-look.C:
		}
	}
}

// readFact reads the answer called name. With any error it is AdminUnknown.
func readFact(file, name string, root uint32) (keywire.Admin, error) {
	body, err := readRoots(file, maxFact, root)
	if err != nil {
		return keywire.AdminUnknown, err
	}
	return parseFact(body, name)
}

var errFact = errors.New("not an answer")

func parseFact(body []byte, name string) (keywire.Admin, error) {
	var f fact
	if json.Unmarshal(body, &f) != nil || f.Name != name {
		return keywire.AdminUnknown, errFact
	}
	switch f.Admin {
	case keywire.AdminNo, keywire.AdminUnknown, keywire.AdminYes:
		return f.Admin, nil
	}
	return keywire.AdminUnknown, errFact
}

var errNotRoots = errors.New("not a plain file only root can write")

// readRoots reads a small file that only root can have written.
func readRoots(file string, limit int64, root uint32) ([]byte, error) {
	about, err := os.Lstat(file)
	if err != nil {
		return nil, err
	}
	uid, _, known := owner(about)
	if !known || uid != root || !about.Mode().IsRegular() || about.Mode()&0o022 != 0 || about.Size() > limit {
		return nil, errNotRoots
	}
	return os.ReadFile(file)
}

// readAllowed reads whose programs may ask: a number and a line break.
func readAllowed(file string, root uint32) (uint32, error) {
	body, err := readRoots(file, 16, root)
	if err != nil {
		return 0, err
	}
	return parseAllowed(string(body))
}

func parseAllowed(body string) (uint32, error) {
	uid, err := strconv.ParseUint(strings.TrimSuffix(body, "\n"), 10, 32)
	if err != nil || uid > maxUID || strconv.FormatUint(uid, 10)+"\n" != body {
		return 0, errors.New("the file with the allowed user is damaged")
	}
	return uint32(uid), nil
}
