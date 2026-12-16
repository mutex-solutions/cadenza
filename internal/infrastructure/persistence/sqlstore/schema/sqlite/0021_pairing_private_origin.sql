-- Whether the pairing was started from a private or loopback address on this
-- computer or local network. The one-click "Waiting on this network" list
-- shows only these; pairings from public sources still pair when their code
-- is typed in. Keep in step with schema/postgres/0021_pairing_private_origin.sql.
ALTER TABLE pairings ADD COLUMN private_origin BOOLEAN NOT NULL DEFAULT FALSE;
