package storetest

import (
	"database/sql"
	"slices"
	"strconv"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
)

// KeyQueries writes and reads back every column about keys for agents
// through the statements the server will use, in the engine's SQL.
func KeyQueries(t *testing.T, conn db.DBTX) {
	q := db.New(conn)
	t.Run("computers", func(t *testing.T) { keyHelperQueries(t, q) })
	// One test: closing all goes on with the requests the first part leaves.
	t.Run("requests", func(t *testing.T) {
		keyRequestQueries(t, keyRequests{t, q})
		keyClosingQueries(t, keyRequests{t, q})
		keySessionQueries(t, keyRequests{t, q})
	})
}

func keyHelperQueries(t *testing.T, q *db.Queries) {
	c := t.Context()
	helper := db.KeyHelper{OwnerID: "o_1", MachineID: "m_1", HelperID: "h_1", VerifyKey: "k_1", Statement: "s_1", Signature: "g_1", State: "pending",
		Round: 1, ApprovedBy: "[]", CreatedAt: 10, ChangedAt: 10}
	save := func(h db.KeyHelper) {
		t.Helper()
		must(t, q.SaveKeyHelper(c, db.SaveKeyHelperParams(h)))
	}
	save(helper)
	changed := db.KeyHelper{OwnerID: "o_1", MachineID: "m_1", HelperID: "h_2", VerifyKey: "k_2", Statement: "s_2", Signature: "g_2", State: "blocked",
		Round: 2, ApprovedBy: `["d_1"]`, CreatedAt: 30, ChangedAt: 30}
	save(changed)
	changed.CreatedAt = 10 // a computer's row is made once
	if got, err := q.ListKeyHelpers(c, "o_1"); err != nil || !slices.Equal(got, []db.KeyHelper{changed}) {
		t.Errorf("the computer: %+v, %v, want %+v", got, err, changed)
	}
}

// keyRequests are the calls about requests the tests make over and over.
type keyRequests struct {
	*testing.T
	q *db.Queries
}

func (k keyRequests) add(id, owner, machine string, asked int64) db.KeyRequest {
	k.Helper()
	must(k.T, k.q.AddKeyRequest(k.Context(), db.AddKeyRequestParams{ID: id, OwnerID: owner, MachineID: machine, SessionID: "s_1", HelperID: "h_1", VerifyKey: "k_1",
		Request: "r", Signature: "g", AskedAt: asked, DeadlineAt: asked + 600, State: "waiting", Name: id, Method: "env", Site: "x", Fields: `[]`, Submit: "y", PolledAt: asked}))
	got, err := k.q.GetKeyRequestOfHelper(k.Context(), id)
	must(k.T, err)
	if want := (db.KeyRequest{ID: id, OwnerID: owner, MachineID: machine, SessionID: "s_1", HelperID: "h_1", VerifyKey: "k_1", Request: "r", Signature: "g",
		AskedAt: asked, DeadlineAt: asked + 600, State: "waiting", Name: id, Method: "env", Site: "x", Fields: `[]`, Submit: "y", PolledAt: asked}); got != want {
		k.Errorf("a new request: %+v, want %+v", got, want)
	}
	return got
}

// open checks the open requests of o_1's m_1.
func (k keyRequests) open(want ...db.KeyRequest) {
	k.Helper()
	got, err := k.q.ListOpenKeyRequests(k.Context(), db.ListOpenKeyRequestsParams{OwnerID: "o_1", MachineID: "m_1"})
	if err != nil || !slices.Equal(got, want) {
		k.Errorf("open: %+v, %v, want %+v", got, err, want)
	}
}

// save stores r as owner, which changes want requests.
func (k keyRequests) save(r db.KeyRequest, owner string, want int64) {
	k.Helper()
	n, err := k.q.SaveKeyRequest(k.Context(), db.SaveKeyRequestParams{OwnerID: owner, ID: r.ID, State: r.State, Result: r.Result,
		Duration: r.Duration, ExpiresAt: r.ExpiresAt, GivenAt: r.GivenAt, PickedAt: r.PickedAt, PolledAt: r.PolledAt,
		AnsweredBy: r.AnsweredBy, Sealed: r.Sealed, ClosedAt: r.ClosedAt})
	if err != nil || n != want {
		k.Errorf("saving %s as %s for %s changed %d requests, %v, want %d", r.ID, r.State, owner, n, err, want)
	}
}

func keyRequestQueries(t *testing.T, k keyRequests) {
	first, second := k.add("kr_1", "o_1", "m_1", 1), k.add("kr_2", "o_1", "m_1", 2)
	k.open(first, second)
	c := t.Context()
	must(t, k.q.AddKeyRun(c, db.AddKeyRunParams{OwnerID: first.OwnerID, RequestID: first.ID, Attempt: 1, Kind: "auto", AuthorizedAt: 2}))
	sent := first
	sent.Duration, sent.ExpiresAt, sent.GivenAt, sent.PolledAt = 900, 903, 3, 2
	sent.State, sent.AnsweredBy, sent.Sealed = "sent", "d_1", sql.NullString{String: "sealed", Valid: true}
	k.save(sent, "o_2", 0)
	k.save(sent, "o_1", 1)
	k.open(sent, second)
	over := sent
	over.PickedAt = 4
	over.State, over.Result = "closed", "over"
	over.Sealed, over.ClosedAt = sql.NullString{}, sql.NullInt64{Int64: 50, Valid: true}
	k.save(over, "o_1", 1)
	k.save(sent, "o_1", 0) // closed stays closed
	changed := over
	changed.Result = "stopped"
	k.save(changed, "o_1", 0) // but for a key that is used once
	used := k.add("kr_used", "o_3", "m_2", 1)
	used.State, used.Result, used.ClosedAt = "closed", "consumed", sql.NullInt64{Int64: 50, Valid: true}
	k.save(used, "o_3", 1)
	used.Result = "over"
	k.save(used, "o_3", 0)
	used.Result = "stopped"
	k.save(used, "o_3", 1)
	k.save(used, "o_3", 0)
	n, err := k.q.SaveKeyReport(c, db.SaveKeyReportParams{OwnerID: first.OwnerID, RequestID: first.ID, Attempt: 1, Launched: true, Result: "failed", Code: 42, ReportedAt: 58})
	if err != nil || n != 1 {
		t.Fatal("late report", err)
	}
	got, err := k.q.GetKeyRun(c, db.GetKeyRunParams{OwnerID: first.OwnerID, RequestID: first.ID, Attempt: 1})
	if err != nil || !got.Launched || got.Code != 42 {
		t.Fatal("late result", err)
	}
	if got, err := k.q.GetKeyRequest(t.Context(), db.GetKeyRequestParams{OwnerID: "o_1", ID: "kr_1"}); err != nil || got != over {
		t.Errorf("a closed request: %+v, %v, want %+v", got, err, over)
	}
	k.open(second)
}

// keyClosingQueries goes on with what keyRequestQueries left: kr_1 over at
// 50 and kr_2 open.
func keyClosingQueries(t *testing.T, k keyRequests) {
	c, at := t.Context(), sql.NullInt64{Int64: 60, Valid: true}
	k.add("kr_3", "o_2", "m_1", 3)
	places, err := k.q.ListComputersWithOpenKeyRequests(c)
	if want := []db.ListComputersWithOpenKeyRequestsRow{{OwnerID: "o_1", MachineID: "m_1"}, {OwnerID: "o_2", MachineID: "m_1"}}; err != nil || !slices.Equal(places, want) {
		t.Errorf("computers with open requests: %+v, %v", places, err)
	}
	if n, err := k.q.CloseOpenKeyRequests(c, db.CloseOpenKeyRequestsParams{Result: "off", ClosedAt: at}); err != nil || n != 2 {
		t.Errorf("closed %d, %v, want the 2 open ones", n, err)
	}
	k.open()
	history := func(want ...string) {
		t.Helper()
		var got []string
		rows, err := k.q.ListKeyRequests(c, db.ListKeyRequestsParams{OwnerID: "o_1", Newest: 9})
		for _, r := range rows {
			got = append(got, r.ID+" "+r.State+" "+r.Result)
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("history: %v, %v, want %v", got, err, want)
		}
	}
	history("kr_2 closed off", "kr_1 closed over")
	must(t, k.q.DeleteClosedKeyRequests(c, at)) // closed before that moment
	history("kr_2 closed off")
}

// keySessionQueries: a session hears of its open request however many others
// it asked for since, and of the newest of those.
func keySessionQueries(t *testing.T, k keyRequests) {
	k.add("kr_open", "o_3", "m_3", 1)
	for i := range 201 {
		r := k.add("kr_over"+strconv.Itoa(i), "o_3", "m_3", int64(i+2))
		r.State, r.Result, r.ClosedAt = "closed", "refused", sql.NullInt64{Int64: 500, Valid: true}
		k.save(r, "o_3", 1)
	}
	got, err := k.q.ListSessionKeyRequests(t.Context(), db.ListSessionKeyRequestsParams{OwnerID: "o_3", SessionID: "s_1"})
	if err != nil || len(got) != 201 || got[0].ID != "kr_over200" || got[199].ID != "kr_over1" || got[200].ID != "kr_open" {
		t.Errorf("a session's requests: %d, %v", len(got), err)
	}
}
