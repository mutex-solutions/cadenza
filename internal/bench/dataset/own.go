// What the owner adds themselves, for a library that is shown and not only counted.

package dataset

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// OwnWork adds n notes, pictures and web pages of the owner to a library Build
// made, spread evenly from its first moment over span. It returns the bytes of
// their files by SHA-256: storing them is the caller's. Never for the cached
// seed, only for a run's private database.
func OwnWork(ctx context.Context, st Store, n int, span time.Duration) (map[string][]byte, error) {
	s := wire(st)
	grant, _, err := s.signin.PasswordLogin(ctx, access.Client{}, Password)
	if err != nil {
		return nil, err
	}
	p, err := s.access.Authenticate(ctx, grant.Token)
	if err != nil {
		return nil, err
	}
	stored := map[string][]byte{}
	for i := range n {
		s.clock.Advance(span / time.Duration(n))
		title := fmt.Sprintf("%s %s, my side (#%d)", verbs[i%len(verbs)], objects[i%len(objects)], i)
		// Of ten: six notes, three pictures and one web page.
		if i%10 < 6 {
			err = s.ownNote(ctx, p.Owner, title, i)
		} else {
			var ref media.FileRef
			var data []byte
			if ref, data, err = ownFile(i); err == nil {
				stored[ref.SHA256] = data
				err = s.ownUpload(ctx, p.Owner, title, ref)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("own artifact %d: %w", i, err)
		}
	}
	return stored, nil
}

func (s *services) ownNote(ctx context.Context, owner kernel.OwnerID, title string, i int) error {
	body := fmt.Sprintf("# %s\n\n", title) + strings.Repeat(fmt.Sprintf("What is left of the %s, and who looks at it next.\n\n", objects[i%len(objects)]), 1+i%12)
	d, err := s.library.SaveDraft(ctx, owner, library.DraftInput{Title: title, Body: body})
	if err != nil {
		return err
	}
	_, err = s.library.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision})
	return err
}

func (s *services) ownUpload(ctx context.Context, owner kernel.OwnerID, title string, ref media.FileRef) error {
	now, id := s.clock.Now(), kernel.NewID("u")
	if err := s.files.GrantUpload(ctx, owner, ref.SHA256, files.Grant{Size: ref.Size, UploadID: id}, now, now.Add(-files.UploadGrantTTL)); err != nil {
		return err
	}
	s.blobs.add(ref)
	s.blobs.prove(ref.SHA256, id)
	_, err := s.library.Upload(ctx, owner, library.UploadArtifactInput{Title: title, Files: []media.FileRef{ref}})
	return err
}

func ownFile(i int) (media.FileRef, []byte, error) {
	name, typ, data := fmt.Sprintf("page-%d.html", i), media.TypeHTML, fmt.Appendf(nil, "<!doctype html><title>Page %d</title><h1>Page %d</h1><p>A made-up page.</p>", i, i)
	if i%10 != 9 {
		var err error
		name, typ = fmt.Sprintf("picture-%d.png", i), media.TypePNG
		if data, err = Picture(i); err != nil {
			return media.FileRef{}, nil, err
		}
	}
	sum := sha256.Sum256(data)
	return media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: typ, Name: name}, data, nil
}

// Picture is a made-up PNG of 480 by 320, different for each i.
func Picture(i int) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 480, 320))
	for y := range 320 {
		for x := range 480 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x/8*7 + i*31), G: uint8(y/8*5 + i*17), B: uint8((x/40+y/40)*20 + i), A: 255}) //nolint:gosec // colours wrap on purpose
		}
	}
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes(), err
}
