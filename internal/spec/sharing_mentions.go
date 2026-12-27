package spec

// MentionSettings shows the owner's level and explicit permissions.
type MentionSettings struct {
	Level   string              `json:"level"`
	Allowed []MentionPermission `json:"allowed,omitempty"`
}

// MentionPermission follows an account, not a spelling of its name.
type MentionPermission struct {
	ID     string `json:"id"`
	Handle string `json:"handle"`
	Name   string `json:"name,omitempty"`
}

// MentionSettingsInput changes the level or asks again for one person.
type MentionSettingsInput struct {
	Level  string `json:"level,omitempty"`
	Forget string `json:"forget,omitempty"`
}

// MentionQuestion names one person and where the owner was asked to invite them.
type MentionQuestion struct {
	Person   Person `json:"person"`
	ByKind   string `json:"by_kind"` // agent, person (an editor), or owner (confirm an invitation here only)
	ByID     string `json:"by_id"`
	Place    string `json:"place"`
	Excerpt  string `json:"excerpt"`            // one line of plain words, with … where the text goes on
	Remember bool   `json:"remember,omitempty"` // Allow can also remember the person: say so, and answer with remember
	Level    string `json:"level,omitempty"`    // with remember: view or edit, what later mentions give
}

// MentionQuestions is for the owner alone.
type MentionQuestions struct {
	Items []MentionQuestion `json:"items"`
}

// MentionDecision allows one invitation to view, or refuses it. Remember, for a
// question that has it too, also lets the owner's agents invite the person on
// later mentions; without it an Allow counts for this artifact alone.
type MentionDecision struct {
	Allow    bool `json:"allow"`
	Remember bool `json:"remember,omitempty"`
}

func init() {
	Endpoints = append(Endpoints,
		Endpoint{Name: "settings-mentions", Method: "GET", Path: "/api/v1/settings/mentions", Auth: AuthOwner, Guard: GuardOwnerOnly,
			Summary: "Read what your agents may share by mentioning somebody you know.", Output: MentionSettings{}},
		Endpoint{Name: "settings-mentions-set", Method: "POST", Path: "/api/v1/settings/mentions", Auth: AuthOwner, Guard: GuardOwnerOnly,
			Summary: "Set mentions to off, view or edit, or ask again for a person.", Input: MentionSettingsInput{}},
		Endpoint{Name: "mention-questions", Method: "GET", Path: "/api/v1/artifacts/{id}/mentions", Auth: AuthOwner, Guard: GuardOwnerOnly,
			Summary: "List mentions waiting for your decision on this artifact.", Output: MentionQuestions{}},
		Endpoint{Name: "mention-decide", Method: "POST", Path: "/api/v1/artifacts/{id}/mentions/{person}/decide", Auth: AuthOwner, Guard: GuardOwnerOnly,
			Summary: "Allow an invitation to view here, with remember also later agent mentions of the person, or refuse here.", Input: MentionDecision{}},
	)
}
