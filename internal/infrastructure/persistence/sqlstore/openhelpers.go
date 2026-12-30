package sqlstore

import (
	"context"
	"database/sql"
)

// OpenHelper identifies a pairing in the database being compared.
type OpenHelper struct {
	Owner, Machine, Verify, State string
	Changed                       int64
}

// RemovedHelper is a public identity that cannot pair again, even if a
// different identity now occupies the computer's row.
type RemovedHelper struct {
	Owner  string `json:"owner"`
	Verify string `json:"public"`
	At     int64  `json:"at"`
}

func readHelpers(ctx context.Context, q Querier, d Dialect, out *OpenThings) error {
	cols, err := Columns(ctx, q, d, "key_removed_helpers")
	if err != nil || len(cols) == 0 {
		return err
	} // before the list of removed identities
	out.RemovedHelpers = []RemovedHelper{}
	err = eachRow(ctx, q, `SELECT owner_id,verify_key,removed_at FROM key_removed_helpers ORDER BY owner_id,verify_key`, nil, func(rows *sql.Rows) error {
		var r RemovedHelper
		if err := rows.Scan(&r.Owner, &r.Verify, &r.At); err != nil {
			return err
		}
		out.RemovedHelpers = append(out.RemovedHelpers, r)
		return nil
	})
	if err != nil {
		return err
	}
	return eachRow(ctx, q, `SELECT owner_id,machine_id,verify_key,state,changed_at FROM key_helpers WHERE state<>'removed'`, nil, func(rows *sql.Rows) error {
		var h OpenHelper
		if err := rows.Scan(&h.Owner, &h.Machine, &h.Verify, &h.State, &h.Changed); err != nil {
			return err
		}
		out.Helpers = append(out.Helpers, h)
		return nil
	})
}

func closeHelpers(picked OpenThings, now int64, run func(string, ...any) error) error {
	for _, r := range picked.RemovedHelpers {
		if err := run(`INSERT INTO key_removed_helpers(owner_id,verify_key,removed_at) VALUES ($1,$2,$3) ON CONFLICT(owner_id,verify_key) DO NOTHING`, r.Owner, r.Verify, r.At); err != nil {
			return err
		}
	}
	for _, h := range picked.Helpers {
		if err := run(`UPDATE key_helpers SET state=$1,changed_at=$2,round=round+1,approved_by='[]' WHERE owner_id=$3 AND machine_id=$4 AND verify_key=$5 AND changed_at=$6`, h.State, now, h.Owner, h.Machine, h.Verify, h.Changed); err != nil {
			return err
		}
	}
	return nil
}
