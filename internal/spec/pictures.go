package spec

// Pictures is how an account's new pictures are kept. Whoever uploads one
// prepares it: the CLI, a browser or the phone. A server without this call
// is one whose pictures are made smaller.
type Pictures struct {
	// KeepSharp: PNG pictures are stored without loss, at their own size.
	// Photos (JPEG, HEIC) are made smaller either way.
	KeepSharp bool `json:"keep_sharp"`
}
