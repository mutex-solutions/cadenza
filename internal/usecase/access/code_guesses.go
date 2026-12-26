package access

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// wrongCodesPerAccount is how many pairing or device codes that match
// nothing an account may type per attempt window. A person mistypes a few;
// guessing a pending code at this pace takes years.
const wrongCodesPerAccount = 10

// guessKey counts one account's wrong codes.
func guessKey(owner kernel.OwnerID) string { return "code:" + string(owner) }

// takeGuess counts a code against owner before it is looked up, refusing an
// account that typed too many wrong codes lately. Counting first means
// requests sent at once can't all pass the check. guessed settles it with what
// the code led to, and returns that error: a code that matched no live request
// (unknown or expired) stays counted, any other outcome is given back.
func (s *Service) takeGuess(owner kernel.OwnerID) (guessed func(error) error, err error) {
	refund, ok := s.guesses.take(guessKey(owner), wrongCodesPerAccount)
	if !ok {
		return nil, kernel.RateLimited(s.guesses.left(guessKey(owner)))
	}
	return func(err error) error {
		if !kernel.Is(err, kernel.KindNotFound) && !kernel.Is(err, kernel.KindConflict) {
			refund()
		}
		return err
	}, nil
}
