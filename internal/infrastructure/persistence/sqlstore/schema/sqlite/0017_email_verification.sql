-- Verified and pending account emails. Keep in step with
-- schema/postgres/0017_email_verification.sql.

-- An account email identifies the account only once verified: it routes
-- shares, matches sign-in links and conflicts with SSO and invites. The
-- email column holds the verified address; pending_email holds one waiting
-- for its emailed link and is never an identity. Earlier accounts start
-- unverified (v0.2 accounts were unreleased), so their addresses move to
-- pending_email instead of staying routable.
ALTER TABLE accounts ADD COLUMN pending_email TEXT NOT NULL DEFAULT '';
UPDATE accounts SET pending_email = email, email = '' WHERE email <> '';
