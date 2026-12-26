package spec

// CopyLinkEndpoints are copies by link: whoever signs in on the copy's server
// and accepts it at its link keeps it. They are part of Endpoints.
var CopyLinkEndpoints = []Endpoint{
	{Name: "copy-link-create", Method: "POST", Path: "/api/v1/artifacts/{id}/copy-links", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Freeze a version on a share host and get a link: whoever signs in there and accepts it keeps the copy until you take it back. A host too old for it is refused first.",
		Input:   CopyLinkInput{}, Output: SentCopy{}},
	{Name: "copy-link-accept", Method: "POST", Path: "/api/v1/copy-links/accept", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Accept a copy by its link: it is in Shared with you from then on. Accepted again, the answer is the same.",
		Input:   CopyLinkAcceptInput{}, Output: SharedItem{}},
	{Name: "copy-readers", Method: "GET", Path: "/api/v1/copies/{id}/readers", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Who accepted a copy by link, and when, as its host says now.", Query: CopyReadersQuery{}, Output: CopyReaders{}},
	{Name: "copy-reader-remove", Method: "DELETE", Path: "/api/v1/copies/{id}/readers/{person}", Auth: AuthOwner, Guard: GuardOwnerOnly,
		Summary: "Take a copy by link from one person who accepted it. The others keep it, and no link brings this person back to this copy."},
	{Name: "copy-status", Method: "GET", Path: "/api/v1/incoming/copies/{id}/status", Auth: AuthHostKey, Guard: GuardHostKey,
		Summary: "Who accepted a copy by link this key made: handles and names, never an email.", Query: CopyReadersQuery{}, Output: CopyReaders{}},
	{Name: "copy-recipient-remove", Method: "POST", Path: "/api/v1/incoming/copies/{id}/recipients/{person}/remove", Auth: AuthHostKey, Guard: GuardHostKey,
		Summary: "Take a copy by link this key made from one person who accepted it."},
}

func init() { Endpoints = append(Endpoints, CopyLinkEndpoints...) }
