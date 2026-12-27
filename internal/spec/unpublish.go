package spec

// UnpublishInput is optional.
type UnpublishInput struct {
	// KeepPages leaves public pages and share links as they are: the Undo of artifact-publish.
	KeepPages bool `json:"keep_pages,omitempty"`
}

// UnpublishOutput answers artifact-unpublish: what it closed, and who keeps the
// artifact. A server before v0.3.14 answers nothing and leaves public pages open.
type UnpublishOutput struct {
	// Closed are the public pages it switched off. An Undo sends their ids back
	// in PublishAgainInput.Open.
	Closed []ClosedPage `json:"closed"`
	// ClosedLinks are the IDs of share links switched off, including links to copies.
	ClosedLinks []string `json:"closed_links,omitempty"`
	// People are those you share the artifact with, Copies the copies sent to
	// people, and Links the share links that still let people in: all stay.
	People int `json:"people,omitempty"`
	Copies int `json:"copies,omitempty"`
	Links  int `json:"links,omitempty"`
}

// ClosedPage is a public page artifact-unpublish switched off, on the server Host.
type ClosedPage struct {
	ID   string `json:"id"`
	Host string `json:"host,omitempty"`
}

// PublishAgainInput is optional.
type PublishAgainInput struct {
	// Open are the public pages and share links of the artifact to switch on again, by id.
	Open []string `json:"open,omitempty"`
}

// PublishAgainOutput answers artifact-publish.
type PublishAgainOutput struct {
	// PagesOff is how many public pages of the artifact are switched off.
	PagesOff int `json:"pages_off,omitempty"`
	// LinksOff counts share links that remain switched off.
	LinksOff int `json:"links_off,omitempty"`
}
