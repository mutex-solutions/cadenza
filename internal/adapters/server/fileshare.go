package server

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// fileSigningKey names the stored seed of the key that signs .cadenza files.
const fileSigningKey = "file_signing_seed"

// newFileShare wires .cadenza files (ADR-0021) with the server's signing
// key, made on first start. The blob store must also read and write bytes.
func (s *Server) newFileShare(ctx context.Context, lib *library.Service, fs *files.Service, blobs files.BlobStore,
	clock kernel.Clock) (*fileshare.Service, error) {
	rw, ok := blobs.(fileshare.Blobs)
	if !ok {
		return nil, fmt.Errorf("file storage %T cannot read and write files", blobs)
	}
	seedHex, err := s.secret(ctx, fileSigningKey)
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(seedHex)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("the stored file signing key is malformed")
	}
	return fileshare.NewService(fileshare.Deps{Library: lib, Files: fs, Blobs: rw, Settings: s.store.Settings(), Clock: clock,
		Key: ed25519.NewKeyFromSeed(seed)}), nil
}

// FileShare exports and opens .cadenza files, for the console commands.
func (s *Server) FileShare() *fileshare.Service { return s.fileShare }

// OwnerID is the server's owner, for console commands acting as them. It is
// NotFound before first-run setup.
func (s *Server) OwnerID(ctx context.Context) (kernel.OwnerID, error) {
	o, err := s.store.Access().GetOwner(ctx)
	if err != nil {
		return "", err
	}
	return o.ID, nil
}
