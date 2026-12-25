package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// The handles of a deleted account are held as hashes: no row of any table
// has their letters.
func TestADeletedAccountsHandlesAreNowhere(t *testing.T) {
	ctx, s, at := context.Background(), openMemory(t), time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	const id = kernel.OwnerID("o_mai")
	for _, err := range []error{
		s.Account().CreateAccount(ctx, &account.Account{ID: id, Email: "mai@example.com", Role: account.RoleMember, CreatedAt: at}),
		s.Sharing().SaveProfile(ctx, sharingdomain.Profile{Owner: id, Handle: "zebra.live", WhoCanSend: sharingdomain.SendersApprove}),
		s.Sharing().AddOldHandle(ctx, sharingdomain.NewOldHandle(id, "zebra.old", sharingdomain.HandleChanged, at)),
		s.Sharing().AddOldHandle(ctx, sharingdomain.NewOldHandle(id, "zebra.taken", sharingdomain.HandleTaken, at)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(tablesWith(t, s, "zebra")) == 0 {
		t.Fatal("the look through the tables finds nothing")
	}
	del := account.Deletion{Owner: id, Email: "mai@example.com", Role: account.RoleMember, Actor: id}
	del.Log.At = at
	if _, err := s.Archive().DeleteAccount(ctx, del); err != nil {
		t.Fatal(err)
	}
	if found := tablesWith(t, s, "zebra"); len(found) != 0 {
		t.Fatalf("a deleted account's handle is in %v", found)
	}
	if old, err := s.Sharing().OldHandlesLike(ctx, "zebra.live"); err != nil || len(old) != 1 {
		t.Fatalf("held: %+v, %v", old, err)
	}
}

// tablesWith are the tables with text in one of their rows.
func tablesWith(t *testing.T, s *Store, text string) (out []string) {
	t.Helper()
	for _, table := range texts(t, s, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'threads_search%'`) {
		if strings.Contains(strings.Join(texts(t, s, `SELECT * FROM "`+table+`"`), "\n"), text) {
			out = append(out, table)
		}
	}
	return out
}

// texts are the rows of q, each as one text.
func texts(t *testing.T, s *Store, q string) (out []string) {
	t.Helper()
	rows, err := s.p.QueryContext(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	for rows.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		words := make([]string, len(vals))
		for i, v := range vals {
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			words[i] = fmt.Sprint(v)
		}
		out = append(out, strings.Join(words, " "))
	}
	return out
}
