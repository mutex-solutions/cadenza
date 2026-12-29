package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What a restore of a backup from moment 1000 can't undo on other servers.
func TestHostCopiesSinceABackup(t *testing.T) {
	eachEngine(t, "cadenza_host_copies_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		exec(t, d, engine, `INSERT INTO accounts (id, email, name, role, created_at) VALUES ('ana', 'ana@example.com', 'Ana', 'member', 1)`)
		for id, url := range map[string]string{"h_team": "https://team.test", "h_here": "https://here.test/"} {
			exec(t, d, engine, `INSERT INTO share_hosts (id, owner_id, name, url, host_key, agents_may_publish, publishes, created_at)
				VALUES ('`+id+`', 'ana', '`+"Te\u200bam"+`', '`+url+`', 'secret-key', 1, 1, 1)`)
		}
		sent := func(id, host string, made, changed int, removed string, off, ends int) {
			t.Helper()
			exec(t, d, engine, fmt.Sprintf(`INSERT INTO sent_copies (id, owner_id, artifact_id, title, audience, host_id, remote_id, copy_id, link,
				to_person, recipient_id, version, sync, sent_by, created_at, updated_at, removed_at, off_at, ends_at)
				VALUES ('%s', 'ana', 't_1', 'Secret title', 'public', '%s', 'c_%s', '', 'https://team.test/p/%s', '', '', 1, 'off', '', %d, %d, %s, %d, %d)`,
				id, host, id, id, made, changed, removed, off, ends))
		}
		sent("before", "h_team", 500, 900, "NULL", 0, 0)
		sent("removed-before", "h_team", 500, 900, "900", 0, 0)
		sent("made", "h_team", 1500, 1500, "NULL", 0, 5000)
		sent("off", "h_team", 500, 1600, "NULL", 1600, 0)
		sent("removed", "h_team", 500, 1700, "1700", 0, 0)
		sent("made-and-removed", "h_team", 1500, 1800, "1800", 0, 0)
		sent("on-this-server", "h_here", 1500, 1500, "NULL", 0, 0)
		sent("disconnected", "h_gone", 1500, 1500, "NULL", 0, 0)
		sent("to-somebody-here", "", 1500, 1500, "NULL", 0, 0)

		dialect := SQLite
		if engine == "postgres" {
			dialect = Postgres
		}
		got, err := ReadHostCopies(ctx, d, dialect, engine, "https://here.test", kernel.FromMillis(1000))
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, c := range got {
			lines = append(lines, fmt.Sprintf("%s %s %s off=%v ends=%s", c.Host, c.RemoteID, c.Change, c.Off, c.EndsAt))
			if c.Email != "ana@example.com" || c.ArtifactID != "t_1" || c.Link == "" || c.Host != "" && c.Name != "Team" || c.At != "1970-01-01T00:00:01Z" {
				t.Errorf("a line: %+v", c)
			}
		}
		if want := []string{" c_disconnected made off=false ends=", "https://team.test c_made made off=false ends=1970-01-01T00:00:05Z",
			"https://team.test c_off changed off=true ends=", "https://team.test c_removed removed off=false ends="}; !slices.Equal(lines, want) {
			t.Errorf("listed\n%q, want\n%q", lines, want)
		}
	})
}
