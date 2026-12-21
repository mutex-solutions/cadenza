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
// requests sent at once can't all pass the check; guessed gives it back.
func (s *Service) takeGuess(owner kernel.OwnerID) error {
	if !s.guesses.take(guessKey(owner), wrongCodesPerAccount) {
		return kernel.RateLimited(s.guesses.left(guessKey(owner)))
	}
	return nil
}

// guessed settles a code counted by takeGuess and returns err: a code that
// matched no live request (unknown or expired) stays counted, any other
// outcome is given back.
func (s *Service) guessed(owner kernel.OwnerID, err error) error {
	if !kernel.Is(err, kernel.KindNotFound) && !kernel.Is(err, kernel.KindConflict) {
		s.guesses.refund(guessKey(owner))
	}
	return err
}
