package sharing

// Names is what Settings → People, the screen after sign-up and the line
// before a send need of the owner's handle. All of it is empty in Local mode.
type Names struct {
	// PeopleField is whom FindPeople offers.
	PeopleField string `json:"people_field,omitempty"`
	// Suggested is the handle kept for the owner while they have no live one.
	Suggested     string `json:"suggested,omitempty"`
	SuggestedFrom string `json:"suggested_from,omitempty"`
	// AskHandle says the owner never saw the screen that asks for a handle.
	AskHandle bool `json:"ask_handle,omitempty"`
	// HandleChangeAt is when the owner may change it again, 0 for now.
	HandleChangeAt int64       `json:"handle_change_at,omitempty"`
	OldHandles     []OldHandle `json:"old_handles,omitempty"`
	// HandleTaken is a handle an admin took away.
	HandleTaken string `json:"handle_taken,omitempty"`
}

// OldHandle is a handle the owner had, kept from others until Until.
type OldHandle struct {
	Handle string `json:"handle"`
	Until  int64  `json:"until"`
}

// PeopleFound is who the people field offers.
type PeopleFound struct {
	People []FoundPerson `json:"people"`
}

// FoundPerson is one of them; Known says the owner knows them.
type FoundPerson struct {
	ID       string `json:"id"`
	Handle   string `json:"handle"`
	Name     string `json:"name"`
	Known    bool   `json:"known,omitempty"`
	Was      string `json:"was,omitempty"`
	WasUntil int64  `json:"was_until,omitempty"`
}

// SourceHandle is how the owner appears on a source.
type SourceHandle struct {
	Handle        string `json:"handle,omitempty"`
	Suggested     string `json:"suggested,omitempty"`
	SuggestedFrom string `json:"suggested_from,omitempty"`
	Server        string `json:"server"`
}
