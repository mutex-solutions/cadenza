package specmap

import (
	"encoding/hex"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// MCPPost gives both transports the same key in the unique index. Keep
// earlier keys for replay, including a CLI session name the server shortened.
func MCPPost(in spec.ShowInput, session, prior string) library.ShowInput {
	post := ShowInputFromSpec(in)
	if !automaticID(prior, "auto-") || in.RetryID != "" && !automaticID(in.RetryID, "cli-") {
		return post
	}
	post.RetryID = spec.PostRetryID(session, in)
	post.PriorRetryIDs = []string{prior}
	if in.RetryID != "" && in.RetryID != post.RetryID {
		post.PriorRetryIDs = append(post.PriorRetryIDs, in.RetryID)
	}
	return post
}

func automaticID(id, prefix string) bool {
	suffix, ok := strings.CutPrefix(id, prefix)
	if !ok || len(suffix) != 24 {
		return false
	}
	_, err := hex.DecodeString(suffix)
	return err == nil
}
