package account

import "github.com/mutex-solutions/cadenza/internal/kernel"

// StartExport reserves the account's export for the download with this id: one
// runs at a time per account, and none while the account deletes itself. Call
// release once the download ends.
func (s *Service) StartExport(owner kernel.OwnerID, id string) (release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleting[owner] {
		if id != "" {
			s.remember(owner, id, ExportFailed) // its page asks later
		}
		return nil, kernel.Conflict("this account is being deleted").
			WithFix("if the deletion fails, export again")
	}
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

// startDeleteSelf reserves the account for its own deletion, which would take
// away files an export hasn't read yet: neither runs during the other. Call
// release once the deletion ends.
func (s *Service) startDeleteSelf(owner kernel.OwnerID) (release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.exporting[owner]; ok {
		return nil, kernel.Conflict("an export of this account is still running").
			WithFix("wait for that download to finish or cancel it, then delete the account")
	}
	if s.deleting[owner] {
		return nil, kernel.Conflict("this account is already being deleted")
	}
	s.deleting[owner] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.deleting, owner)
	}, nil
}
