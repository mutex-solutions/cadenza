package postgres

import (
	"context"
	"fmt"
)

// placeQuery names the database and its settings table inside the cluster.
// A dump loaded into another database, or into this one again, gets others.
const placeQuery = `SELECT current_database() || '#' || (SELECT oid FROM pg_database WHERE datname = current_database())
  || '/' || 'settings'::regclass::oid, has_function_privilege('pg_control_system()', 'EXECUTE')
  AND has_function_privilege('pg_control_checkpoint()', 'EXECUTE')`

// clusterQuery names the cluster and its timeline, which a recovery to an
// earlier moment changes.
const clusterQuery = `SELECT s.system_identifier || '.' || c.timeline_id FROM pg_control_system() s, pg_control_checkpoint() c`

// Place names the open database: where it is, without the user or password,
// and its numbers there. A copy of it differs in at least one of them, unless
// the whole cluster was copied and runs at the same address.
func (s *Store) Place(ctx context.Context) (string, error) {
	var in string
	var mayAsk bool
	if err := s.p.Write.QueryRowContext(ctx, placeQuery).Scan(&in, &mayAsk); err != nil {
		return "", fmt.Errorf("name the database: %w", err)
	}
	var cluster string
	if mayAsk { // some hosted databases keep these functions for themselves
		if err := s.p.Write.QueryRowContext(ctx, clusterQuery).Scan(&cluster); err != nil {
			return "", fmt.Errorf("name the database: %w", err)
		}
	}
	return s.p.Address + "/" + in + "@" + cluster, nil
}
