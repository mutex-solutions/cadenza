package files

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (m *memRepo) KeepSharp(_ context.Context, owner kernel.OwnerID) (bool, error) {
	return m.sharp[owner], nil
}

func (m *memRepo) SetKeepSharp(_ context.Context, owner kernel.OwnerID, sharp bool, _ time.Time) error {
	if m.sharp == nil {
		m.sharp = map[kernel.OwnerID]bool{}
	}
	m.sharp[owner] = sharp
	return nil
}

func TestKeepSharpIsTheOwnersOwn(t *testing.T) {
	s, _, _ := newSvc()
	ctx := context.Background()
	if err := s.SetKeepSharp(ctx, "o_1", true); err != nil {
		t.Fatal(err)
	}
	mine, err := s.KeepSharp(ctx, "o_1")
	other, err2 := s.KeepSharp(ctx, "o_2")
	if err != nil || err2 != nil || !mine || other {
		t.Fatalf("o_1 %v %v, o_2 %v %v", mine, err, other, err2)
	}
}
