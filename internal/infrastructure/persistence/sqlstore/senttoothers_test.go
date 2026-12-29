package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// rowCount counts the rows each read of a filled template or a file gives.
type rowCount struct {
	*sql.DB
	views, files int
}

func (c *rowCount) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	var n int
	if err := c.QueryRowContext(ctx, "SELECT COUNT(*) FROM ("+query+") q", args...).Scan(&n); err != nil {
		return nil, err
	}
	if strings.Contains(query, "a.view") {
		c.views += n
	} else if strings.Contains(query, "attachments") {
		c.files += n
	}
	return c.DB.QueryContext(ctx, query, args...)
}

// An artifact can have many versions with long filled templates. Whether one
// of them shows a file is asked of the attached files first, and the templates
// are read only when none of those is it.
func TestTemplatesAreReadOnlyForAFileNoVersionHasAttached(t *testing.T) {
	eachEngine(t, "cadenza_sent_to_others_test", func(t *testing.T, d *sql.DB, engine string) {
		ctx := context.Background()
		if err := Migrate(ctx, d, engine); err != nil {
			t.Fatal(err)
		}
		file := func(n int) string {
			return fmt.Sprintf(`{"sha256":"%s","size":1,"type":"image/png","name":"a.png"}`, hexID(n))
		}
		view := `{"template":"x","slots":[{"name":"shot","block":"image","value":{"file":` + file(2) + `}}]}`
		for i := range 51 {
			exec(t, d, engine, fmt.Sprintf(`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
				VALUES ('p_%d', 'o', 't', %d, '', '', '', 's', 'r_%d', 1)`, i, i, i))
			exec(t, d, engine, fmt.Sprintf(`INSERT INTO attachments (post_id, idx, template, version, data, view, file) VALUES ('p_%d', 0, 'x', 1, '', '%s', '')`, i, view))
		}
		exec(t, d, engine, `INSERT INTO attachments (post_id, idx, template, version, data, view, file) VALUES ('p_0', 1, '', 0, '', '', '`+file(1)+`')`)
		dialect := SQLite
		if engine == "postgres" {
			dialect = Postgres
		}
		for _, c := range []struct {
			name         string
			file         int
			others       bool
			files, views int
		}{
			{"an attached file", 1, false, 1, 0},
			{"a file of a template", 2, false, 1, 51},
			{"a file no version shows", 3, true, 1, 51},
		} {
			q := &rowCount{DB: d}
			got, err := SentToOthers(ctx, q, dialect, "o", library.FileFor{ThreadID: "t", SessionID: "s", SHA256: hexID(c.file)})
			if err != nil || got != c.others {
				t.Errorf("%s: %v, %v; want %v", c.name, got, err, c.others)
			}
			if q.files != c.files || q.views != c.views {
				t.Errorf("%s: %d files and %d templates read, want %d and %d", c.name, q.files, q.views, c.files, c.views)
			}
		}
	})
}
