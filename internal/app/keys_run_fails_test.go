package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// A server whose storage refuses to settle what was open does not serve,
// whether the switch is off or on.
func TestAgentKeysTheStorageCannotSettleStopTheStart(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		a := r.at(r.allowed(r.device(), "Studio", 110), "sent")
		r.stop()
		db := p.sql()
		p.exec(db, fmt.Sprintf(`UPDATE key_requests SET deadline_at = %d WHERE id = '%s'`, time.Now().Add(-time.Second).UnixMilli(), a.id))
		if p.postgres {
			p.exec(db, `CREATE FUNCTION refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused by the test'; END $$`)
			p.exec(db, `CREATE TRIGGER refuse BEFORE UPDATE ON key_requests FOR EACH ROW EXECUTE FUNCTION refuse()`)
		} else {
			p.exec(db, `CREATE TRIGGER refuse BEFORE UPDATE ON key_requests BEGIN SELECT RAISE(ABORT, 'refused by the test'); END`)
		}
		for _, set := range []string{"off", "on"} {
			r := p.run(set)
			select {
			case <-r.ran:
				if r.err == nil || !strings.Contains(r.err.Error(), "refused by the test") {
					t.Errorf("%s: the server ended with %v", set, r.err)
				}
				r.err = nil // expected, so stop does not report it
			case <-time.After(5 * time.Second): // only a server that serves waits this long
				t.Errorf("%s: the server serves although a request stays open with its sealed key", set)
			}
			r.stop()
		}
	})
}
