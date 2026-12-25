package permission

import "github.com/mutex-solutions/cadenza/internal/kernel"

// NotFound is the error for an artifact an agent may not see. It is worded
// exactly like the error for an id that doesn't exist, so a hidden artifact
// can't be told from a missing one.
func NotFound(id string) error {
	return kernel.NotFound("artifact %s not found", id).
		WithFix("run `cadenza list` to see what exists, or `cadenza artifacts` for the ones you can continue")
}

// NotReadable is the error for a listed artifact the agent may not read yet:
// it may ask the owner.
func NotReadable(id string) error {
	return kernel.Forbidden("artifact %s is not readable at your access level", id).
		WithFix("run `cadenza open %s --reason \"…\"` to ask the owner, or post without --artifact to start a new one", id)
}

// notEditable is the error for asking to edit what nobody but the owner
// changes: an upload, or a copy somebody sent.
func notEditable(id string) error {
	return kernel.Invalid("artifact %s is a file your human added, which agents can't edit", id).
		WithFix("post without --artifact, which starts a new artifact, and say what you changed")
}

func muted() error {
	return kernel.Forbidden("the owner muted access requests from this agent").
		WithFix("carry on without it; don't ask again (the owner can unmute you in the app)")
}

// SessionEnded is the error for a request from a session revoked, or whose
// machine was removed, meanwhile.
func SessionEnded() error {
	return kernel.Unauthorized("this agent session was revoked or its machine removed").
		WithFix("start a new session; if the machine was removed, pair it again with `cadenza login <server-url>`")
}

// ownerNotFound names what the owner asked for when storage didn't find it;
// any other error passes through.
func ownerNotFound(err error, what, id string) error {
	if kernel.Is(err, kernel.KindNotFound) {
		return kernel.NotFound("%s %s not found", what, id)
	}
	return err
}
