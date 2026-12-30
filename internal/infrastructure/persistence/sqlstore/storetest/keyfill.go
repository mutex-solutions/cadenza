// Both stores keep the plan and receipt, never an unsealed answer.

package storetest

import (
	"bytes"
	"crypto/hpke"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func keyFill(w *keyWorld) {
	w.allowed()
	repo := w.store.Keys()
	var fields []keywire.Field
	k, err := hpke.MLKEM768X25519().NewPrivateKey(make([]byte, 32))
	must(w.T, err)
	id, body, sig := w.aRequest(func(r *keywire.Request) {
		aPage(r)
		fields = r.Fields
		r.Key = k.PublicKey().Bytes()
	})
	_, err = w.svc.Ask(w.ctx, w.agent, body, sig)
	must(w.T, err)
	original, err := repo.KeyRequest(w.ctx, owner, id)
	must(w.T, err)
	original.ID = "kr_other"
	if repo.AddKeyRequest(w.ctx, original) == nil {
		w.Fatal("two open requests in one name slot")
	}
	markers := [][]byte{[]byte("made+up@example.test"), []byte("test/secret?never=stored")}
	sealed, err := keywire.Seal([]byte(body), markers, keywire.Once, 0)
	must(w.T, err)
	w.sealed = keywire.Base64(sealed)
	_, err = w.answer(id, 0)
	must(w.T, err)
	q, err := repo.KeyRequestOfHelper(w.ctx, id)
	must(w.T, err)
	if q.Body != body || q.Name != "TOKEN" || q.Site != "https://studio.test" || q.Method != keywire.Fill || q.Submit != "send" || !slices.Equal(q.Fields, fields) || q.Sealed != w.sealed {
		w.Fatal("stored plan changed")
	}
	got, err := w.check(id)
	must(w.T, err)
	if got.Sealed != w.sealed {
		w.Fatal("lost ciphertext")
	}
	picked, err := repo.KeyRequest(w.ctx, owner, id)
	must(w.T, err)
	if picked.Sealed != "" {
		w.Fatal("kept ciphertext after pickup")
	}
	w.started(id, keywire.Statement{Op: keywire.OpStart, Kind: keywire.Automatic, Method: keywire.Fill, Attempt: 1})
	must(w.T, w.reported(id, keywire.Statement{Attempt: 1, Method: keywire.Fill, Result: keywire.DidNotRun, Reason: keywire.WrongSite, Page: "https://studlo.test"}))
	runs, err := repo.KeyRuns(w.ctx, owner, []string{id}, true)
	must(w.T, err)
	if got := runs[id]; len(got) != 1 || got[0].Result != keywire.DidNotRun || got[0].Reason != keywire.WrongSite {
		w.Fatal("changed fill report")
	}
	checkStoredMarkers(w, append(markers, []byte("studlo")), q, picked, runs)
}

func checkStoredMarkers(w *keyWorld, markers [][]byte, rows ...any) {
	w.Helper()
	stored, err := json.Marshal(rows)
	must(w.T, err)
	for _, marker := range markers {
		for _, form := range []string{string(marker), hex.EncodeToString(marker), base64.StdEncoding.EncodeToString(marker), keywire.Base64(marker), url.QueryEscape(string(marker))} {
			if bytes.Contains(stored, []byte(form)) {
				w.Fatal("answer in stored metadata")
			}
		}
	}
}

// That the button was pressed is kept with the fill that says so, and taken
// only where somebody asked for it.
func keySubmitted(w *keyWorld) {
	w.allowed()
	for _, submit := range []string{"send", ""} {
		id := w.ask(func(r *keywire.Request) {
			aPage(r)
			r.Name, r.Submit = "PAGE"+submit, submit
		})
		_, err := w.answer(id, keywire.QuarterHour)
		must(w.T, err)
		_, err = w.check(id)
		must(w.T, err)
		w.started(id, keywire.Statement{Op: keywire.OpStart, Kind: keywire.Automatic, Method: keywire.Fill, Attempt: 1})
		filled := keywire.Statement{Attempt: 1, Method: keywire.Fill, Result: keywire.Worked, Submitted: true}
		if submit == "" {
			w.refused("a button nobody asked for", w.reported(id, filled), kernel.KindInvalid, "")
			filled.Submitted = false
		}
		must(w.T, w.reported(id, filled))
		if got := w.stands(id, "live", ""); len(got.Runs) != 1 || got.Runs[0].Submitted != (submit != "") {
			w.Errorf("submit %q: %+v", submit, got.Runs)
		}
	}
}

func aPasskey(r *keywire.Request) {
	aPage(r)
	r.Duration, r.Submit, r.Fields = keywire.Once, "", []keywire.Field{{Kind: keywire.Passkey, Label: "Passkey"}}
}

// For a passkey nothing is given: the owner says that they signed in, and the
// computer hears it. The session may ask again at once.
func keyPasskey(w *keyWorld) {
	w.allowed()
	id := w.ask(aPasskey)
	_, err := w.answer(id, keywire.Once)
	w.refused("an answer for a passkey", err, kernel.KindInvalid, "")
	w.stands(id, "waiting", "")
	if _, err := w.svc.Done(w.ctx, "o_2", id); !kernel.Is(err, kernel.KindNotFound) {
		w.Errorf("another account says that it signed in: %v", err)
	}
	if got, err := w.svc.Done(w.ctx, owner, id); err != nil || got.State != "closed" {
		w.Fatalf("signed in: %+v, %v", got, err)
	}
	if got := w.stands(id, "closed", "done"); !got.Given.IsZero() || got.Closed.IsZero() || len(got.Runs) != 0 {
		w.Errorf("after signing in: %+v", got)
	}
	if got, err := w.check(id); err != nil || got.State != keywire.Closed || got.Result != keywire.Done || got.Sealed != "" {
		w.Errorf("the computer hears %+v, %v", got, err)
	}
	_, err = w.svc.Done(w.ctx, owner, id)
	w.refused("saying it twice", err, kernel.KindConflict, kernel.ReasonClosed)
	id = w.ask(aPasskey)
	w.pass(31 * time.Second) // its computer went away
	_, err = w.svc.Done(w.ctx, owner, id)
	w.refused("saying it too late", err, kernel.KindConflict, kernel.ReasonClosed)
	id = w.ask(once)
	_, err = w.svc.Done(w.ctx, owner, id)
	w.refused("saying it of a key", err, kernel.KindInvalid, "")
}
