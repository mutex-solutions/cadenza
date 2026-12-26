package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Rows that no call writes yet: a link, and what an invited person sent. They
// are written by hand, so that what ends, exports and purges them is tested
// before the calls that make them exist.
func TestALinkAndAMembersSendWithoutTheirCalls(t *testing.T) {
	ctx := context.Background()
	s := openMemory(t)
	at := time.UnixMilli(1_800_000_000_000)
	const ana = kernel.OwnerID("o_ana")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := s.p.Write.ExecContext(ctx, q, args...)
		must(err)
	}
	must(s.Account().CreateAccount(ctx, &account.Account{ID: ana, Email: "ana@example.com", Role: account.RoleMember, CreatedAt: at}))
	th := library.NewThread(library.Actor{Owner: ana, SessionID: "s_1", MachineID: "m_1"}, "Plan", at)
	must(s.Library().CreateThread(ctx, th))
	for id, artifact := range map[string]string{"sl_1": th.ID, "sl_2": "t_other"} {
		exec(`INSERT INTO share_links (id, owner_id, artifact_id, role, token_hash, address_sealed, created_at) VALUES (?, ?, ?, 'view', ?, 'sealed', 1)`, id, string(ana), artifact, id)
	}
	for author, send := range map[string]string{"": "send-0001", "o_eve": "send-0002"} {
		exec(`INSERT INTO answer_receipts (owner_id, send_id, thread_id, fingerprint, result, created_at, author_id) VALUES (?, ?, ?, 'f', '[]', 1, ?)`, string(ana), send, th.ID, author)
	}
	ended := func(when string, want bool) {
		t.Helper()
		for id, off := range map[string]bool{"sl_1": want, "sl_2": false} {
			var deleted int64
			must(s.p.Write.QueryRowContext(ctx, `SELECT deleted_at FROM share_links WHERE id = ?`, id).Scan(&deleted))
			if (deleted != 0) != off {
				t.Errorf("%s: %s has deleted_at %d, want ended %v", when, id, deleted, off)
			}
		}
	}
	var sends []any
	must(s.Archive().Export(ctx, ana, func(table string, r account.Row) error {
		if table == "answer_receipts" {
			sends = append(sends, r["send_id"])
		}
		return nil
	}, func(account.Row) error { return nil }))
	if len(sends) != 1 || sends[0] != "send-0001" {
		t.Errorf("the export has the sends %v, want only Ana's own", sends)
	}
	if _, err := s.Library().GetAnswerReceipt(ctx, ana, "", "send-0002"); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("Ana reads the receipt of an invited person's send: %v", err)
	}
	ended("before", false)
	lib := library.NewService(library.Deps{Store: s.Library(), Publisher: eventlog.NewBus(0), Clock: kernel.NewFakeClock(at)})
	must(lib.Delete(ctx, ana, th.ID))
	ended("deleted", true)
	must(lib.Restore(ctx, ana, th.ID))
	ended("deleted and brought back", true)
}
