package infrastructure

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase"
)

// serverIDSetting keeps the server's id, under the name it got when only
// servers that announce themselves on the local network had one.
const serverIDSetting = "discovery_server_id"

// ServerID is the server's own id: random, no secret, and the same for as long
// as its database lives, also in a backup of it and after its keys are renewed.
// The first one comes from the key that signs files, which every database has
// had from its start: a backup from before the server had an id gets the same.
func ServerID(ctx context.Context, st sqlstore.Settings) (usecase.ServerID, error) {
	id, err := storedSetting(ctx, st, serverIDSetting)
	if err != nil || id != "" {
		return usecase.ServerID(id), err
	}
	seed, err := storedSecret(ctx, st, fileSigningKey)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, []byte(seed))
	mac.Write([]byte("Cadenza server id"))
	id = hex.EncodeToString(mac.Sum(nil))
	return usecase.ServerID(id), st.SetSetting(ctx, serverIDSetting, id)
}
