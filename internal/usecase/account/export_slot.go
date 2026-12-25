package account

import "github.com/mutex-solutions/cadenza/internal/kernel"

// StartExport reserves the account's export for the download with this id: one
// runs at a time per account. Call release once the download ends.
func (s *Service) StartExport(owner kernel.OwnerID, id string) (release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if running, ok := s.exporting[owner]; ok {
		if id != "" && id != running {
			s.remember(owner, id, ExportBusy) // its page asks later, maybe once the other has ended
		}
		return nil, kernel.Conflict("an export of this account is already running").
			WithFix("wait for that download to finish or cancel it, then export again")
	}
	s.exporting[owner] = id
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.exporting, owner)
	}, nil
}
