package sharing

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
)

// Everybody on a Public server has a handle. It is made the first time it is
// needed and kept: held for its owner, seen by nobody else. It goes live when
// the owner says so, or with the first thing they send or accept.

// keep is owner's profile with a handle, live or kept. company is what the
// company's sign-in calls them, if it said.
func (s *Service) keep(ctx context.Context, owner kernel.OwnerID, company string) (sharingdomain.Profile, error) {
	p, err := s.d.Store.GetProfile(ctx, owner)
	if err != nil || p.Handle != "" || s.stillKept(&p) || !s.publicMode() {
		return p, err
	}
	a, err := s.d.Accounts.Get(ctx, owner)
	if err != nil {
		return p, err
	}
	err = s.changeProfile(ctx, owner, func(r Repo, now *sharingdomain.Profile) error {
		if now.Handle == "" && !s.stillKept(now) {
			if err := s.suggest(ctx, r, now, sharingdomain.Seeds(company, a.Email, now.Name, a.Name)); err != nil {
				return err
			}
		}
		p = *now
		return nil
	})
	return p, err
}

// stillKept reports whether p has a kept handle that the operator didn't
// reserve since.
func (s *Service) stillKept(p *sharingdomain.Profile) bool {
	return p.Kept != "" && !s.reserved.Has(p.Kept)
}

// KeepCompanyName keeps a handle made of what a company sign-in calls a new
// account. If that fails, the sign-in goes on and one is made later from
// their address.
func (s *Service) KeepCompanyName(ctx context.Context, owner kernel.OwnerID, company string) {
	if _, err := s.keep(ctx, owner, company); err != nil {
		s.log.WarnContext(ctx, "keeping a new account's handle failed", "error", err)
	}
}

// KeepImported offers owner the handle they had on the server an export came
// from, or one like it. A live handle stays. The file can say any handle, so
// one that isn't free counts like a typed one, and past the limit none is
// offered.
func (s *Service) KeepImported(ctx context.Context, owner kernel.OwnerID, typed string) error {
	handle, err := sharingdomain.HandleOf(typed)
	if err != nil || !s.publicMode() {
		return nil //nolint:nilerr // a name nobody can have here is no reason to fail the import
	}
	return s.changeProfile(ctx, owner, func(r Repo, p *sharingdomain.Profile) error {
		if p.Handle != "" || handle == p.Kept {
			return nil
		}
		if err := s.notFree.take(owner); err != nil {
			return err
		}
		if taken, err := wasTaken(ctx, r, owner, handle); err != nil || taken || s.reserved.Has(handle) {
			return err
		}
		free, err := s.free(ctx, r, owner, handle)
		if err != nil {
			return err
		}
		offer := handle
		if free {
			s.notFree.giveBack(owner)
		} else if offer, err = s.withDigits(ctx, r, owner, handle); err != nil {
			return err
		}
		p.Kept, p.KeptFrom = offer, sharingdomain.KeptFromExport
		return nil
	})
}

// changeProfile changes owner's profile as it is under the lock of all
// handles, so of two changes at once neither is lost.
func (s *Service) changeProfile(ctx context.Context, owner kernel.OwnerID, change func(r Repo, p *sharingdomain.Profile) error) error {
	return s.tx(ctx, func(r Repo, _ *recorder) error {
		p, err := lockedProfile(ctx, r, owner)
		if err != nil {
			return err
		}
		if err := change(r, &p); err != nil {
			return err
		}
		return r.SaveProfile(ctx, p)
	})
}

// lockedProfile is owner's profile under the lock of all handles. An account
// deleted meanwhile has none: saving one would hold a handle for nobody.
func lockedProfile(ctx context.Context, r Repo, owner kernel.OwnerID) (sharingdomain.Profile, error) {
	if err := r.LockHandles(ctx); err != nil {
		return sharingdomain.Profile{}, err
	}
	there, err := r.HasAccount(ctx, owner)
	if err != nil {
		return sharingdomain.Profile{}, err
	}
	if !there {
		return sharingdomain.Profile{}, kernel.NotFound("this account was deleted")
	}
	return r.GetProfile(ctx, owner)
}

// goLive makes sure owner is seen by handle when something of theirs reaches
// a person: as is what their app showed them, or "" from an app that shows
// nothing, for which the kept one goes live. Nothing reaches anybody under
// another handle than the one shown: whoever names the owner takes the profile
// returned, as a handle read again may be another. It takes the lock of all
// handles, so it comes after every other change of its transaction.
func (s *Service) goLive(ctx context.Context, r Repo, owner kernel.OwnerID, as string) (p sharingdomain.Profile, err error) {
	if !s.publicMode() {
		return r.GetProfile(ctx, owner)
	}
	handle := ""
	if as != "" {
		if handle, err = sharingdomain.HandleOf(as); err != nil {
			return p, err
		}
	}
	if p, err = r.GetProfile(ctx, owner); err != nil {
		return p, err
	}
	if p.Handle == "" { // once more, under the lock
		if p, err = lockedProfile(ctx, r, owner); err != nil {
			return p, err
		}
	}
	switch {
	case p.Handle != "":
		return p, stillLive(&p, handle)
	case handle == "":
		err = s.keptGoesLive(ctx, r, &p)
	case handle == p.Taken:
		err = errHandleChanged(handle, p.Kept)
	default:
		err = s.claimHandle(ctx, r, &p, handle)
	}
	if err != nil {
		return p, err
	}
	return p, r.SaveProfile(ctx, p)
}

// keptGoesLive makes the kept handle live, or another when there is none or
// the operator reserved it since.
func (s *Service) keptGoesLive(ctx context.Context, r Repo, p *sharingdomain.Profile) (err error) {
	free := false
	if p.Kept != "" {
		if free, err = s.free(ctx, r, p.Owner, p.Kept); err != nil {
			return err
		}
	}
	if !free {
		if err := s.suggest(ctx, r, p, []sharingdomain.Seed{{Text: p.Kept, From: p.KeptFrom}, {Text: p.Name, From: sharingdomain.KeptFromName}}); err != nil {
			return err
		}
	}
	p.GoLive(p.Kept, s.d.Clock.Now())
	return nil
}

// stillLive refuses when the app showed another handle than the live one.
func stillLive(p *sharingdomain.Profile, shown string) error {
	if shown == "" || shown == p.Handle {
		return nil
	}
	return errHandleChanged(shown, p.Handle)
}

// errHandleChanged says that the owner isn't shown any more, but now.
func errHandleChanged(shown, now string) error {
	out := kernel.Conflict("you are not @%s here any more", shown).WithFix("look at your @name and try again").WithReason(kernel.ReasonHandleChanged)
	if now != "" {
		out.Free = []string{now}
	}
	return out
}

// claimHandle makes a handle the owner chose live, if it is free. The caller
// holds the lock of all handles.
func (s *Service) claimHandle(ctx context.Context, r Repo, p *sharingdomain.Profile, handle string) error {
	if handle == p.Handle {
		return nil
	}
	now := s.d.Clock.Now()
	if at := p.ChangeHandleAt(now); !at.IsZero() {
		return kernel.Conflict("you changed your @name less than %d days ago", int(sharingdomain.HandleChangeEvery/(24*time.Hour))).
			WithFix("you can change it again on %s", at.UTC().Format("2 January 2006 UTC")).WithReason(kernel.ReasonHandleTooSoon)
	}
	tried := handle != p.Kept // the kept one is theirs already, so asking for it guesses nothing
	if tried {
		if err := s.notFree.take(p.Owner); err != nil {
			return err
		}
	}
	free, err := s.free(ctx, r, p.Owner, handle)
	if err != nil {
		return err
	}
	if !free {
		return s.errNotFree(ctx, r, p, handle)
	}
	if tried {
		s.notFree.giveBack(p.Owner)
	}
	if err := r.DropOldHandle(ctx, p.Owner, handle); err != nil {
		return err
	}
	if p.Handle != "" {
		if err := r.AddOldHandle(ctx, sharingdomain.NewOldHandle(p.Owner, p.Handle, sharingdomain.HandleChanged, now)); err != nil {
			return err
		}
	}
	p.GoLive(handle, now)
	return nil
}

// free reports whether owner can have handle: it isn't reserved, nobody else
// has it or one that looks like it, live or kept, and it isn't held since
// somebody else had it or an admin took it away.
func (s *Service) free(ctx context.Context, r Repo, owner kernel.OwnerID, handle string) (bool, error) {
	// Every look is taken whatever the ones before found, so the time it takes
	// doesn't tell why a handle isn't free. Live ones first: a deletion turns a
	// live handle into a held one, and must not fall between the two looks.
	used, err := r.HandleInUse(ctx, handle, owner)
	if err != nil {
		return false, err
	}
	old, err := r.OldHandlesLike(ctx, handle)
	if err != nil {
		return false, err
	}
	now := s.d.Clock.Now()
	held := slices.ContainsFunc(old, func(o sharingdomain.OldHandle) bool {
		return o.Held(now) && (o.Owner != owner || o.Why != sharingdomain.HandleChanged)
	})
	return !used && !held && !s.reserved.Has(handle), nil
}

// errNotFree says the same whether a handle is somebody's, held, reserved or
// looks like one of those, and names up to two free ones. They are not made
// of a word nobody can have, or one an admin took from this person.
func (s *Service) errNotFree(ctx context.Context, r Repo, p *sharingdomain.Profile, handle string) error {
	taken, err := wasTaken(ctx, r, p.Owner, handle)
	if err != nil {
		return err
	}
	base := handle
	if taken || s.reserved.Has(handle) {
		base = cmp.Or(p.Kept, "reader") // somebody with a live one has none kept
	}
	var free []string
	for tries := 0; tries < 10 && len(free) < 2; tries++ { // there may be only one
		h, err := s.withDigits(ctx, r, p.Owner, base)
		if err != nil {
			return err
		}
		if len(free) == 0 || h != free[0] {
			free = append(free, h)
		}
	}
	out := kernel.Conflict("@%s is not free here", handle).WithFix("pick another one").WithReason(kernel.ReasonHandleNotFree)
	out.Free = free
	return out
}

// wasTaken reports whether handle has one in it that an admin took from owner.
func wasTaken(ctx context.Context, r Repo, owner kernel.OwnerID, handle string) (bool, error) {
	old, err := r.OldHandles(ctx, owner)
	return slices.ContainsFunc(old, func(o sharingdomain.OldHandle) bool {
		return o.Why == sharingdomain.HandleTaken && strings.Contains(sharingdomain.Skeleton(handle), sharingdomain.Skeleton(o.Handle))
	}), err
}

// suggest keeps the first handle seeds make for p, with digits when it isn't
// free, or a made-up one.
func (s *Service) suggest(ctx context.Context, r Repo, p *sharingdomain.Profile, seeds []sharingdomain.Seed) error {
	for _, seed := range seeds {
		h := sharingdomain.ShapeHandle(searchtext.Plain(seed.Text))
		if h == "" || s.reserved.Has(h) {
			continue
		}
		if taken, err := wasTaken(ctx, r, p.Owner, h); err != nil {
			return err
		} else if taken {
			continue
		}
		free, err := s.free(ctx, r, p.Owner, h)
		if err == nil && !free {
			h, err = s.withDigits(ctx, r, p.Owner, h)
		}
		p.Kept, p.KeptFrom = h, seed.From
		return err
	}
	h, err := s.numbered(ctx, r, p.Owner, "reader", 4, 8)
	p.Kept, p.KeptFrom = h, sharingdomain.KeptFromNothing
	return err
}

// withDigits is a free handle like base: two digits drawn at random, as a
// count would tell how many people have the name, and more when those are
// gone. They take the place of digits base got the same way.
func (s *Service) withDigits(ctx context.Context, r Repo, owner kernel.OwnerID, base string) (string, error) {
	return s.numbered(ctx, r, owner, sharingdomain.BeforeDigits(sharingdomain.WithoutDigits(base)), 2, 3, 6)
}

// numbered is base with a dot and that many digits, the first length that
// has a free one.
func (s *Service) numbered(ctx context.Context, r Repo, owner kernel.OwnerID, base string, lengths ...int) (string, error) {
	for _, digits := range lengths {
		low := int64(math.Pow10(digits - 1))
		for range 30 {
			n, err := rand.Int(rand.Reader, big.NewInt(9*low))
			if err != nil {
				return "", kernel.Internal(err, "draw digits for a handle")
			}
			h := fmt.Sprintf("%s.%d", base, low+n.Int64())
			if sharingdomain.CheckHandle(h) != nil {
				break // too long
			}
			if free, err := s.free(ctx, r, owner, h); err != nil || free {
				return h, err
			}
		}
	}
	return "", kernel.Unavailable("no free @name like @%s was found", base).WithFix("choose one yourself")
}
