package spec

// What an owner sets on a public page, and telling people about it.

// CopySetInput sets a public page; unset fields stay as they are. With none
// set, the answer is what the host has: ask so after an answer was lost.
type CopySetInput struct {
	On *bool `json:"on,omitempty"`
	// EndsAt is in Unix milliseconds, at most ten years ahead; 0 is never.
	EndsAt *int64 `json:"ends_at,omitempty"`
	// EndsInDays goes before EndsAt: days from now by the server's clock, 0
	// for never.
	EndsInDays *int `json:"ends_in_days,omitempty"`
	// Name is at most 80 characters.
	Name *string `json:"name,omitempty"`
}

// CopyRenewInput names the link to replace. When the page has another by now,
// the answer is the page as it is, so the call can be repeated. Without a link
// the link resets every time.
type CopyRenewInput struct {
	Link string `json:"link,omitempty"`
}

// PageTellInput is who to tell about a public page: @handle or email.
type PageTellInput struct {
	To string `json:"to"`
	// As is SendInput.As: the handle the app showed you beside the button.
	As string `json:"as,omitempty"`
}

// PageTold is what became of telling one person. State is CopySent for a
// @handle and CopyInvited for an email, whether or not it has an account; it
// never says how somebody answered. NoMail is true when
// this server sends no email: they see it in Cadenza only.
type PageTold struct {
	To     string `json:"to"`
	State  string `json:"state"`
	NoMail bool   `json:"no_mail,omitempty"`
}

// IncomingCopySet sets a public copy the key made; unset fields stay.
type IncomingCopySet struct {
	On     *bool  `json:"on,omitempty"`
	EndsAt *int64 `json:"ends_at,omitempty"`
	// EndsInDays goes before EndsAt, by the clock of the server the copy is on.
	EndsInDays *int `json:"ends_in_days,omitempty"`
	// Renew is the link to reset. The old link stops working. Repeating the
	// call with the old link returns the current one without resetting it.
	Renew string `json:"renew,omitempty"`
}
