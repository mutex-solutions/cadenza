package access

import (
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// wrongCodesPerAccount is how many pairing or device codes that match
// nothing an account may type per attempt window. A person mistypes a few;
// guessing a pending code at this pace takes years (M1).
const wrongCodesPerAccount = 10

// guessKey counts one account's wrong codes.
func guessKey(owner kernel.OwnerID) string { return "code:" + string(owner) }

// checkGuesses refuses an account that typed too many wrong codes lately.
func (s *Service) checkGuesses(owner kernel.OwnerID) error {
	if s.guesses.over(guessKey(owner), wrongCodesPerAccount) {
		return kernel.Forbidden("too many wrong codes").WithFix("wait 10 minutes, then type the code exactly as the machine shows it")
	}
	return nil
}

// wrongCode counts a code that matched nothing and returns err.
func (s *Service) wrongCode(owner kernel.OwnerID, err error) error {
	if kernel.Is(err, kernel.KindNotFound) {
		s.guesses.add(guessKey(owner))
	}
	return err
}
