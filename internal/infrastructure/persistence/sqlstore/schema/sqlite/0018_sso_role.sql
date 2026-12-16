-- Whether an account's admin role came from the company SSO provider's admin
-- group: a non-SSO sign-in drops it, since only the provider can confirm it
-- again. Keep in step with schema/postgres/0018_sso_role.sql.
ALTER TABLE accounts ADD COLUMN role_from_sso BOOLEAN NOT NULL DEFAULT FALSE;
