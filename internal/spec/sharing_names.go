package spec

// Whom the people field offers (PeopleSettings.PeopleField).
const (
	PeopleFieldEverybody = "everybody" // everybody here with a live handle
	PeopleFieldKnown     = "known"     // only people you know
)

// What a suggested handle was made from (PeopleSettings.SuggestedFrom).
const (
	SuggestedFromEmail   = "email"   // your email address
	SuggestedFromCompany = "company" // your company account
	SuggestedFromName    = "name"    // the name on your profile
	SuggestedFromExport  = "export"  // the account you imported
	SuggestedFromNothing = "nothing" // nothing of yours: it is made up
)

// OldHandle is a handle you had, kept from others until Until (Unix milliseconds).
type OldHandle struct {
	Handle string `json:"handle"`
	Until  int64  `json:"until"`
}

// PeopleFindQuery is what a person typed in a people field; empty for the
// people to offer before that.
type PeopleFindQuery struct {
	Q string `json:"q,omitempty"`
}

// PeopleFound is who the people field offers, at most 20, those you know
// first. It never says an email address.
type PeopleFound struct {
	People []FoundPerson `json:"people"`
}

// FoundPerson is one row of the people field. Known says you know them.
type FoundPerson struct {
	ID       string `json:"id"`
	Handle   string `json:"handle"`
	Name     string `json:"name"`
	Known    bool   `json:"known,omitempty"`
	Was      string `json:"was,omitempty"`
	WasUntil int64  `json:"was_until,omitempty"`
}

// SourceHandle is how you appear on a source: Handle when it is live there,
// else Suggested, which goes live with your first send (SendInput.As). Both
// are empty when the source is older and can't say.
type SourceHandle struct {
	Handle        string `json:"handle,omitempty"`
	Suggested     string `json:"suggested,omitempty"`
	SuggestedFrom string `json:"suggested_from,omitempty"`
	Server        string `json:"server"`
}

// AccountHandleInput names the handle an admin takes away, so that one the
// person chose since is not taken by mistake.
type AccountHandleInput struct {
	Handle string `json:"handle"`
}
