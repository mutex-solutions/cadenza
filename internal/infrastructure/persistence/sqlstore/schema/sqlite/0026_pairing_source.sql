-- The network source of a pairing that may appear in the one-click waiting
-- list: a hash of its IPv4 address, or of its IPv6 /64, never the address
-- itself. It lets the server count each source's live rows exactly (at most
-- three) and list sources with fewer rows first, so one host can't push a
-- real machine off the list. Empty for older rows and for pairings from a
-- public address. Keep in step with schema/postgres/0026_pairing_source.sql.
ALTER TABLE pairings ADD COLUMN source TEXT NOT NULL DEFAULT '';
