package spec

// MentionSettings controls invitations an agent can make to people who
// accepted something from the owner before. Level is off, view (default) or edit.
type MentionSettings struct {
	Level string `json:"level"`
}

// MentionQuestion names one person and where the owner was asked to invite them.
type MentionQuestion struct {
	Person  Person `json:"person"`
	ByKind  string `json:"by_kind"`
	ByID    string `json:"by_id"`
	Place   string `json:"place"`
	Excerpt string `json:"excerpt"`
}

// MentionQuestions is for the owner alone.
type MentionQuestions struct {
	Items []MentionQuestion `json:"items"`
}

// MentionDecision allows one invitation to view, or refuses it.
type MentionDecision struct {
	Allow bool `json:"allow"`
}

func init() {
	Endpoints = append(Endpoints,
		Endpoint{Name: "settings-mentions", Method: "GET", Path: "/api/v1/settings/mentions", Auth: AuthOwner, Guard: GuardOwnerOnly,
			Summary: "Read what your agents may share by mentioning somebody you know.", Output: MentionSettings{}},
		Endpoint{Name: "settings-mentions-set", Method: "POST", Path: "/api/v1/settings/mentions", Auth: AuthOwner, Guard: GuardOwnerOnly,
			Summary: "Set what your agents may share by mention: off, view or edit.", Input: MentionSettings{}},
		Endpoint{Name: "mention-questions", Method: "GET", Path: "/api/v1/artifacts/{id}/mentions", Auth: AuthOwner, Guard: GuardOwnerOnly,
			Summary: "List mentions waiting for your decision on this artifact.", Output: MentionQuestions{}},
		Endpoint{Name: "mention-decide", Method: "POST", Path: "/api/v1/artifacts/{id}/mentions/{person}/decide", Auth: AuthOwner, Guard: GuardOwnerOnly,
			Summary: "Allow or refuse one invitation to view this artifact by mention.", Input: MentionDecision{}},
	)
}
