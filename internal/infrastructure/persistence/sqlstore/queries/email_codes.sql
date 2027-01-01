-- name: CreateEmailCode :exec
INSERT INTO email_codes (attempt_hash, link_hash, purpose, email, owner_id, code_hash, binding_hash, data, created_at, expires_at)
VALUES (sqlc.arg(attempt_hash), sqlc.arg(link_hash), sqlc.arg(purpose), sqlc.arg(email), sqlc.arg(owner_id), sqlc.arg(code_hash),
        sqlc.arg(binding_hash), sqlc.arg(data), sqlc.arg(created_at), sqlc.arg(expires_at));

-- Ends the live attempt of one client for this address and purpose; other
-- clients' attempts are left alone, and so is one for the same data from
-- after since, which CountEmailCodesAsked finds.
-- name: RetireEmailCodes :exec
UPDATE email_codes SET used_at = sqlc.arg(used_at)
WHERE email = sqlc.arg(email) AND purpose = sqlc.arg(purpose) AND binding_hash = sqlc.arg(binding_hash) AND used_at IS NULL
  AND (data <> sqlc.arg(data) OR created_at <= sqlc.arg(since));

-- Whether one client asked for the same thing after a time, and that attempt is live.
-- name: CountEmailCodesAsked :one
SELECT COUNT(*) FROM email_codes
WHERE email = sqlc.arg(email) AND purpose = sqlc.arg(purpose) AND binding_hash = sqlc.arg(binding_hash) AND used_at IS NULL
  AND data = sqlc.arg(data) AND created_at > sqlc.arg(since);

-- name: CountLiveEmailCodes :one
SELECT COUNT(*) FROM email_codes WHERE attempt_hash = sqlc.arg(attempt_hash) AND used_at IS NULL;

-- Counts one more code checked against a live attempt, before it is
-- checked: the cap holds however many guesses arrive at once.
-- name: TryEmailCode :one
UPDATE email_codes SET tries = tries + 1
WHERE attempt_hash = sqlc.arg(attempt_hash) AND purpose = sqlc.arg(purpose) AND used_at IS NULL
  AND expires_at > sqlc.arg(now) AND tries < sqlc.arg(max_tries)
RETURNING *;

-- name: UseEmailCode :execrows
UPDATE email_codes SET used_at = sqlc.arg(used_at) WHERE attempt_hash = sqlc.arg(attempt_hash) AND used_at IS NULL;

-- The link works only in the browser that asked: a wrong browser leaves the
-- attempt, and its code, alone.
-- name: TakeEmailLink :one
UPDATE email_codes SET used_at = sqlc.arg(used_at)
WHERE link_hash = sqlc.arg(link_hash) AND purpose = sqlc.arg(purpose) AND binding_hash = sqlc.arg(binding_hash)
  AND used_at IS NULL AND expires_at > sqlc.arg(now) AND tries < sqlc.arg(max_tries)
RETURNING *;

-- Ends every live attempt of an account, for whichever client and purpose.
-- name: EndAccountEmailCodes :exec
UPDATE email_codes SET used_at = sqlc.arg(used_at) WHERE owner_id = sqlc.arg(owner_id) AND used_at IS NULL;

-- name: DeleteOldEmailCodes :execrows
DELETE FROM email_codes WHERE expires_at <= sqlc.arg(now) OR used_at IS NOT NULL;

-- name: EnsureEmailCodeGuard :exec
INSERT INTO email_code_guards (email, purpose, sent, sent_since, failures, failed_since, lockouts, locked_until)
VALUES (sqlc.arg(email), sqlc.arg(purpose), 0, 0, 0, 0, 0, 0)
ON CONFLICT (email, purpose) DO NOTHING;

-- Counts one email to the address in the window that started after
-- window_start (a new window when the last began earlier), and returns the
-- count and when the window began. One statement, so requests at once each
-- get their own count.
-- name: CountEmailSent :one
UPDATE email_code_guards SET
  sent = CASE WHEN sent_since <= sqlc.arg(window_start) THEN 1 ELSE sent + 1 END,
  sent_since = CASE WHEN sent_since <= sqlc.arg(window_start) THEN sqlc.arg(now) ELSE sent_since END
WHERE email = sqlc.arg(email) AND purpose = sqlc.arg(purpose)
RETURNING sent, sent_since;

-- name: EmailCodeLockedUntil :one
SELECT locked_until FROM email_code_guards WHERE email = sqlc.arg(email) AND purpose = sqlc.arg(purpose);

-- Counts one wrong code for the address (failures before failures_start
-- are forgotten, and earlier lockouts after a quiet spell since
-- quiet_start), and returns the count and how often it was locked before.
-- name: CountEmailCodeFailure :one
UPDATE email_code_guards SET
  failures = CASE WHEN failed_since <= sqlc.arg(failures_start) THEN 1 ELSE failures + 1 END,
  lockouts = CASE WHEN failed_since <= sqlc.arg(quiet_start) AND locked_until <= sqlc.arg(quiet_start) THEN 0 ELSE lockouts END,
  failed_since = CASE WHEN failed_since <= sqlc.arg(failures_start) THEN sqlc.arg(now) ELSE failed_since END
WHERE email = sqlc.arg(email) AND purpose = sqlc.arg(purpose)
RETURNING failures, lockouts;

-- name: LockEmailCodes :exec
UPDATE email_code_guards SET failures = 0, lockouts = lockouts + 1, locked_until = sqlc.arg(locked_until)
WHERE email = sqlc.arg(email) AND purpose = sqlc.arg(purpose);

-- name: ClearEmailCodeFailures :exec
UPDATE email_code_guards SET failures = 0, lockouts = 0, locked_until = 0
WHERE email = sqlc.arg(email) AND purpose = sqlc.arg(purpose);

-- Guards with nothing left to remember: no email in the window, and either
-- no lockout and no recent wrong code, or a lockout long over and quiet since.
-- name: DeleteQuietEmailCodeGuards :execrows
DELETE FROM email_code_guards
WHERE sent_since <= sqlc.arg(window_start)
  AND ((lockouts = 0 AND failed_since <= sqlc.arg(failures_start) AND locked_until <= sqlc.arg(now))
    OR (failed_since <= sqlc.arg(quiet_start) AND locked_until <= sqlc.arg(quiet_start)));

-- Security log lines written for addresses with no account, so asking for
-- or guessing a code costs the same work either way; nobody reads them.
-- name: DeleteUnownedSecurityLog :execrows
DELETE FROM security_log WHERE owner_id = '';
