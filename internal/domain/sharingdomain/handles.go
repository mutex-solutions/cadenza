package sharingdomain

import (
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	// HandleHeldFor is how long a handle somebody gave up stays theirs alone.
	HandleHeldFor = 90 * 24 * time.Hour
	// HandleChangeEvery is how often a live handle can be changed.
	HandleChangeEvery = 30 * 24 * time.Hour
	// UsedBeforeFor is how long, once somebody else can have a handle, people
	// who knew its last owner are told that this is another person.
	UsedBeforeFor = 365 * 24 * time.Hour
	// HandlesOffered is the most people the people field lists.
	HandlesOffered = 20
	// NotFreePerHour is how many handles that are not free an account can try.
	NotFreePerHour = 10
	// NobodyPerHour is how many handles that nobody has it can send to.
	NobodyPerHour = 10
	// AgentNobodyPerHour is how many handles that nobody has are looked up for
	// the texts of its own agents, all of them together.
	AgentNobodyPerHour = 200
)

// Where a kept handle came from.
const (
	KeptFromEmail   = "email"
	KeptFromCompany = "company"
	KeptFromName    = "name"
	KeptFromExport  = "export"
	KeptFromNothing = "nothing"
)

// Why a handle is held for nobody new (OldHandle.Why).
const (
	HandleChanged = "changed" // its owner has another now, and can take it back
	HandleTaken   = "taken"   // an admin took it away: nobody can have it again
)

// suggestedMax leaves room for a dot and digits after a suggestion.
const suggestedMax = 28

// OldHandle is a handle somebody had. Name is how they appear today.
type OldHandle struct {
	Owner   kernel.OwnerID
	Handle  string
	Why     string
	EndedAt time.Time
	// Until is when others can have it; zero for never.
	Until time.Time
	Name  string
}

// NewOldHandle is the handle owner had until now.
func NewOldHandle(owner kernel.OwnerID, handle, why string, now time.Time) OldHandle {
	o := OldHandle{Owner: owner, Handle: handle, Why: why, EndedAt: now}
	if why == HandleChanged {
		o.Until = now.Add(HandleHeldFor)
	}
	return o
}

// Held reports whether others still can't have it.
func (o *OldHandle) Held(now time.Time) bool { return o.Until.IsZero() || now.Before(o.Until) }

// Blocker is somebody who blocked a person, with what that person knew of them
// at that moment. It is all they see of them until the block ends.
type Blocker struct {
	Handle, Name string
	At           time.Time
	// Moved says that their handle is another one now.
	Moved bool
}

// Known is their profile p as the person they blocked sees it.
func (b Blocker) Known(p Profile) Profile {
	p.Handle, p.Name = b.Handle, b.Name
	return p
}

// Label is how they are called, "" where the person they blocked knew neither.
func (b Blocker) Label() string {
	if b.Handle == "" && b.Name == "" {
		return ""
	}
	return b.Known(Profile{}).Label()
}

// Hides reports whether they gave o up after the block.
func (b Blocker) Hides(o *OldHandle) bool { return !o.EndedAt.Before(b.At) }

// HandleOf is a typed handle without its @, or an error when no handle can
// be written that way.
func HandleOf(typed string) (string, error) {
	h := strings.TrimPrefix(strings.TrimSpace(typed), "@")
	return h, CheckHandle(h)
}

// ChangeHandleAt is when the owner may change their live handle; zero for now.
func (p *Profile) ChangeHandleAt(now time.Time) time.Time {
	if at := p.ChangedAt.Add(HandleChangeEvery); p.Handle != "" && !p.ChangedAt.IsZero() && now.Before(at) {
		return at
	}
	return time.Time{}
}

// GoLive makes handle the one others see. Only one that replaces a live
// handle counts as a change.
func (p *Profile) GoLive(handle string, now time.Time) {
	p.ChangedAt = time.Time{}
	if p.Handle != "" {
		p.ChangedAt = now
	}
	p.Handle, p.Kept, p.KeptFrom, p.Taken, p.Asked = handle, "", "", "", true
}

// Lose is an admin taking the live handle away.
func (p *Profile) Lose() {
	p.Taken, p.Handle, p.Kept, p.KeptFrom, p.ChangedAt = p.Handle, "", "", "", time.Time{}
}

// Seed is something a handle can be made from.
type Seed struct{ Text, From string }

// Seeds are what a handle can be made from, the best first: the company's own
// name for the person, their address, the name on their profile, and last the
// company their address is at, for one like info@.
func Seeds(company, email string, names ...string) []Seed {
	user, _, _ := strings.Cut(company[strings.LastIndexByte(company, '\\')+1:], "@")
	local, domain, _ := strings.Cut(strings.ToLower(email), "@")
	local, _, _ = strings.Cut(local, "+")
	out := []Seed{{user, KeptFromCompany}, {local, KeptFromEmail}}
	for _, n := range names {
		out = append(out, Seed{n, KeptFromName})
	}
	return append(out, Seed{companyPart(domain), KeptFromEmail})
}

// mailProviders are where people have addresses that name no company.
var mailProviders = []string{"gmail", "googlemail", "yahoo", "ymail", "outlook", "hotmail", "live", "msn", "icloud", "me", "mac", "aol", "gmx",
	"proton", "protonmail", "pm", "fastmail", "zoho", "yandex", "mail", "qq", "163", "126", "naver", "daum", "web", "hey", "tutanota", "duck"}

// companyPart is "lumen" of lumen.vn and of mail.lumen.com.vn; nothing for a
// mail provider.
func companyPart(domain string) string {
	parts := strings.Split(domain, ".")
	if len(parts) < 2 {
		return ""
	}
	at := len(parts) - 2
	if at > 0 && slices.Contains([]string{"com", "co", "org", "net", "edu", "gov", "ac", "or", "ne"}, parts[at]) {
		at--
	}
	if slices.Contains(mailProviders, parts[at]) {
		return ""
	}
	return parts[at]
}

// ShapeHandle makes a handle of text already in plain lowercase letters:
// everything else becomes a dot. It is empty when what is left names nobody:
// one character, or only digits, which could be a phone number.
func ShapeHandle(plain string) string {
	h := BeforeDigits(strings.Join(strings.FieldsFunc(plain, func(r rune) bool { return !isLetter(r) && !isDigit(r) }), "."))
	if len(h) < handleMin || !strings.ContainsFunc(h, isLetter) {
		return ""
	}
	return h
}

// BeforeDigits cuts a handle so that a dot and digits still fit after it.
func BeforeDigits(h string) string {
	return strings.TrimRight(h[:min(len(h), suggestedMax)], ".-_")
}

// WithoutDigits is h without a dot and digits at its end.
func WithoutDigits(h string) string {
	at := strings.LastIndexByte(h, '.')
	if at < 1 || strings.Trim(h[at+1:], "0123456789") != "" {
		return h
	}
	return h[:at]
}

func isLetter(r rune) bool { return r >= 'a' && r <= 'z' }
func isDigit(r rune) bool  { return r >= '0' && r <= '9' }

// ourWords are handles nobody can choose: they sound like the people who run
// a server, or like everybody.
var ourWords = []string{"admin", "administrator", "owner", "root", "system", "staff", "team", "support", "help", "security", "abuse",
	"moderator", "official", "billing", "info", "noreply", "postmaster", "everyone", "all", "here", "me", "you", "someone", "anyone",
	"nobody", "null"}

// ourStarts are how no handle can start.
var ourStarts = []string{"cadenza", "mutex"}

// Reserved are the handles nobody can choose on a server.
type Reserved struct {
	like map[string]bool // by their look-alike form
	ali  bool            // the operator reserved commonName
}

// commonName is a given name that only looks like "all".
const commonName = "ali"

// NewReserved is our words with the operator's.
func NewReserved(words []string) Reserved {
	r := Reserved{like: map[string]bool{}}
	for _, w := range slices.Concat(ourWords, words) {
		w = strings.TrimPrefix(strings.TrimSpace(w), "@")
		if k := Skeleton(w); k != "" {
			r.like[k] = true
		}
		r.ali = r.ali || strings.EqualFold(w, commonName)
	}
	return r
}

// Has reports whether handle is one of them or looks like one.
func (r Reserved) Has(handle string) bool {
	k := Skeleton(handle)
	for _, s := range ourStarts {
		if strings.HasPrefix(k, Skeleton(s)) {
			return true
		}
	}
	return r.like[k] && (handle != commonName || r.ali)
}
