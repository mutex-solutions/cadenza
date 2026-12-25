// The report of stored files nothing uses: what a cleanup would delete, and
// why. It only reads. A file is left out when anything stored names it, or
// when any trace of it is younger than LeftoverAge; what can't be read ends
// the report instead of shortening it.

package files

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// LeftoverAge is how long a file must have been without any new trace before
// the report lists it.
const LeftoverAge = 7 * 24 * time.Hour

// Why a file is listed.
const (
	// LeftoverRecord: an account has the file on record and nothing stored
	// names it, such as a picture of a discarded draft.
	LeftoverRecord = "record"
	// LeftoverUpload: an upload was handed out and its bytes arrived, but the
	// file was never used.
	LeftoverUpload = "upload"
	// LeftoverBytes: bytes in storage that no account has on record.
	LeftoverBytes = "bytes"
	// LeftoverStaged: a spare copy of an upload that was never finished.
	LeftoverStaged = "staged"
)

// UploadIDPrefix starts the id of every upload.
const UploadIDPrefix = "u"

// StoredObject is one object in file storage: a file's bytes under its hash,
// or the spare copy of an upload under the upload's id.
type StoredObject struct {
	SHA256   string
	UploadID string
	Size     int64
	// Modified is when the bytes were last written; zero when the storage
	// doesn't say.
	Modified time.Time
}

// Lister is file storage that can name everything it holds.
type Lister interface {
	ListStored(ctx context.Context, fn func(StoredObject) error) error
}

// RecordTrace is one account's record of a file, made at At.
type RecordTrace struct {
	Owner  kernel.OwnerID
	SHA256 string
	Size   int64
	At     time.Time
}

// GrantTrace is an upload handed to an account.
type GrantTrace struct {
	Owner    kernel.OwnerID
	SHA256   string
	UploadID string
	At       time.Time
}

// Traces is what the database knows about stored files at one moment.
type Traces struct {
	Records []RecordTrace
	Grants  []GrantTrace
	// Posted is when an agent last posted each file, on record or not.
	Posted map[string]time.Time
	// Pending are the files whose bytes the server is about to delete.
	Pending []string
	// Named has every file, of those on record, granted, pending or asked
	// for, that anything stored names.
	Named map[string]bool
}

// ReadTraces reads the database at one moment. also are more files to look
// for in what is stored: those found in storage.
type ReadTraces func(ctx context.Context, also []string) (Traces, error)

// Leftover is a file the report lists.
type Leftover struct {
	Reason string `json:"reason"`
	// Account has the record, or was handed the upload; empty when several
	// were, or none.
	Account  string `json:"account,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	UploadID string `json:"upload_id,omitempty"`
	// Size is that of the bytes in storage, or of the record when storage has
	// none.
	Size int64 `json:"size"`
	// Stored is whether storage has the bytes.
	Stored bool `json:"stored"`
	// Since is the newest trace of the file.
	Since time.Time `json:"since"`
	// Pending is set when the server already tries to delete the bytes.
	Pending bool `json:"pending,omitempty"`
}

// LeftoverReport is the answer of Leftovers.
type LeftoverReport struct {
	At    time.Time  `json:"at"`
	Files []Leftover `json:"files"`
	// Bytes is what storage would get back, each file counted once.
	Bytes int64 `json:"bytes"`
	// KeptNamed and KeptNew count the files left out: something stored names
	// them, or a trace of them is younger than LeftoverAge.
	KeptNamed int `json:"kept_named"`
	KeptNew   int `json:"kept_new"`
	// AtRisk are files marked for deletion although something stored names
	// them. The last check before the delete keeps them.
	AtRisk []string `json:"at_risk"`
}

// Leftovers lists the stored files nothing uses. Storage is listed first and
// the database read after it, at one moment: a file that got its use while
// storage was listed is then seen in use, and bytes that arrived later are
// not on the list at all.
func Leftovers(ctx context.Context, storage Lister, read ReadTraces, now time.Time) (LeftoverReport, error) {
	stored := map[string]StoredObject{}
	var staged []StoredObject
	var also []string
	err := storage.ListStored(ctx, func(o StoredObject) error {
		if o.UploadID != "" {
			staged = append(staged, o)
			return nil
		}
		stored[o.SHA256] = o
		also = append(also, o.SHA256)
		return nil
	})
	if err != nil {
		return LeftoverReport{}, err
	}
	t, err := read(ctx, also)
	if err != nil {
		return LeftoverReport{}, err
	}
	return decide(now, stored, staged, t), nil
}

// fileTraces is everything known about one file.
type fileTraces struct {
	records []RecordTrace
	grants  []GrantTrace
	posted  time.Time // zero when never
	pending bool
}

func decide(now time.Time, stored map[string]StoredObject, staged []StoredObject, t Traces) LeftoverReport {
	rep := LeftoverReport{At: now, Files: []Leftover{}, AtRisk: []string{}}
	old := func(at time.Time) bool { return !at.IsZero() && now.Sub(at) >= LeftoverAge }
	byFile, uploads := groupTraces(stored, t)
	for _, sha := range slices.Sorted(maps.Keys(byFile)) {
		f, obj := byFile[sha], stored[sha]
		_, isStored := stored[sha]
		if t.Named[sha] {
			rep.KeptNamed++
			if f.pending && len(f.records) == 0 && isStored {
				rep.AtRisk = append(rep.AtRisk, sha)
			}
			continue
		}
		since, fresh := f.newest(obj, isStored, old)
		if fresh {
			rep.KeptNew++
			continue
		}
		lines := f.leftovers(Leftover{SHA256: sha, Size: obj.Size, Stored: isStored, Since: since, Pending: f.pending})
		if len(lines) > 0 {
			rep.Files, rep.Bytes = append(rep.Files, lines...), rep.Bytes+obj.Size
		}
	}
	slices.SortFunc(staged, func(a, b StoredObject) int { return cmp.Compare(a.UploadID, b.UploadID) })
	for _, o := range staged {
		// A grant of any age may still be finished from this spare copy.
		if uploads[o.UploadID] || !old(o.Modified) {
			rep.KeptNew++
			continue
		}
		rep.Files = append(rep.Files, Leftover{Reason: LeftoverStaged, UploadID: o.UploadID, Size: o.Size, Stored: true, Since: o.Modified})
		rep.Bytes += o.Size
	}
	slices.SortStableFunc(rep.Files, func(a, b Leftover) int {
		return cmp.Or(cmp.Compare(a.Reason, b.Reason), cmp.Compare(a.SHA256, b.SHA256), cmp.Compare(a.Account, b.Account))
	})
	return rep
}

// groupTraces puts what is known by file, the files only storage has
// included, and returns the ids of all uploads handed out.
func groupTraces(stored map[string]StoredObject, t Traces) (map[string]*fileTraces, map[string]bool) {
	byFile, uploads := map[string]*fileTraces{}, map[string]bool{}
	of := func(sha string) *fileTraces {
		if byFile[sha] == nil {
			byFile[sha] = &fileTraces{}
		}
		return byFile[sha]
	}
	for _, r := range t.Records {
		of(r.SHA256).records = append(of(r.SHA256).records, r)
	}
	for _, g := range t.Grants {
		of(g.SHA256).grants = append(of(g.SHA256).grants, g)
		uploads[g.UploadID] = true
	}
	for _, sha := range t.Pending {
		of(sha).pending = true
	}
	for sha := range stored {
		of(sha)
	}
	// A post alone is no file: it only says how new one is.
	for sha, f := range byFile {
		f.posted = t.Posted[sha]
	}
	return byFile, uploads
}

// newest is the newest trace of the file, and whether any trace is not old
// yet. Bytes whose storage gives no time count as new.
func (f *fileTraces) newest(obj StoredObject, isStored bool, old func(time.Time) bool) (since time.Time, fresh bool) {
	since, fresh = latest(obj.Modified, f.posted), isStored && !old(obj.Modified) || !f.posted.IsZero() && !old(f.posted)
	for _, r := range f.records {
		since, fresh = latest(since, r.At), fresh || !old(r.At)
	}
	for _, g := range f.grants {
		since, fresh = latest(since, g.At), fresh || !old(g.At)
	}
	return since, fresh
}

// leftovers are the report's lines for an unused file, made from l: one for
// each record, else one for its bytes. A grant or a mark without bytes gives
// none: there is nothing to delete.
func (f *fileTraces) leftovers(l Leftover) []Leftover {
	var out []Leftover
	for _, r := range f.records {
		l.Reason, l.Account = LeftoverRecord, string(r.Owner)
		if !l.Stored {
			l.Size = r.Size
		}
		out = append(out, l)
	}
	if len(out) > 0 || !l.Stored {
		return out
	}
	l.Reason = LeftoverBytes
	if len(f.grants) > 0 {
		l.Reason = LeftoverUpload
	}
	if len(f.grants) == 1 {
		l.Account = string(f.grants[0].Owner)
	}
	return []Leftover{l}
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
