# Short examples

These examples use **v0.2**, which is unreleased on `main`. Until v0.2.4 is tagged, the install script and the
Docker `:latest` image give **v0.1.7** (older command names, no setup-token flow, and `setup` writes a guide block
instead of a skill); see that release's README for v0.1.7 commands. Build v0.2 from source first:

```sh
make web build
export PATH="$PWD/bin:$PATH"   # bin/cadenza and bin/cadenza-server
```

Copy-paste commands for common tasks. Agents read the full guide in [cadenza.md](cadenza.md); this page is for
people trying things by hand and for operators. Replace ids (`t_…`, `q_…`), URLs and paths with your own.

## Pair a machine (once per machine)

Build `cadenza` from source on that machine too (until v0.2.4 is tagged), then:

```sh
cadenza login https://cadenza.example.com     # opens the app; check the code and press Approve
cadenza setup                                 # installs the v0.2 agent skill
cadenza status                                # server, machine and current session
```

`cadenza login` opens the app with the code filled in; you can also use **Settings → Machines → Pair a machine**.

## Manual agent commands need a session

The CLI refuses to guess an agent session: it reads `--session`, then `CADENZA_SESSION`, then the agent's own
variable (Claude Code, Codex and Gemini set theirs). For the manual commands below, set one first:

```sh
export CADENZA_SESSION=try CADENZA_AGENT=other
```

## Post work with a template

```sh
cadenza post --title "Checkout redesign" --template ui-change \
  --data '{"summary": "New layout behind the flag", "after": {"file": "./after.png"}}'
```

Other templates: `cadenza templates` lists them; `cadenza templates test-report` shows one template's slots and
example. To ask for your approval, add `--review` and real content, for example the `plan` template:

```sh
cadenza post --review --title "GitHub sign-in" --template plan \
  --data '{"goal": "Users can sign in with GitHub as well as email.", "steps": [{"text": "Add OAuth app settings", "done": true}, {"text": "Callback handler and account linking", "done": false}]}'
```

You then Approve or Request changes in the app.

## Ask a question and wait for the answer

```sh
cadenza ask "Deploy to staging now?" --choice yes --choice later --waiting
# prints the question id, e.g. q_abc123
cadenza wait q_abc123 --timeout 30m
# {"status":"answered","answer":{"choice":"yes", …}}
```

Exit codes for `wait`: 0 answered, 2 still open at your timeout (wait again), 3 dismissed, 4 replaced, 5 unreachable.

## List and open work

```sh
cadenza list                                  # names and read/ask, never content
cadenza open t_123                            # readable: prints the latest version
cadenza open t_123 --reason "need the checkout copy rules"   # asks you for access (exit 2)
cadenza open t_123 --wait --timeout 30m       # wait for your OK
```

An agent's inbox (`cadenza inbox`) shows its open threads and questions. `cadenza open` saves downloaded files
under `.cadenza/artifacts/<id>/`.

## Share a copy

```sh
cadenza hosts                                  # share hosts configured on this server
cadenza share t_123 --to my-host.example.com   # public copy: https://my-host.example.com/p/<slug>
cadenza share t_123 --to my-host.example.com --sync   # keep the copy in sync
cadenza share t_123 --to-person @bao            # send to a person (asks for the owner's OK)
```

In the app: **⋯ → Share** offers the link on this server, **Public link**, **Send to a person**, and the copies you
sent. See [share hosts](share-hosts.md).

## Export and open a `.cadenza` file

These commands start the server against its configured database and take the single-server database lock: **stop
the running server first**, or use the web app (**⋯ → Export as a file**, **+ → Open a `.cadenza` file**) while
it runs.

```sh
# With the server's CADENZA_* settings, server stopped:
cadenza-server export t_123 launch-plan.cadenza --name "Alex Le"

# On the receiver's server (same settings, server stopped):
cadenza-server open launch-plan.cadenza            # shows sender, title, version; not added yet if new
cadenza-server open launch-plan.cadenza --accept   # accept a new sender and add it read-only
```

## Back up and check a restore

`cadenza-server backup <file>` is safe while the server runs. For a restore drill, first make sure the scratch
process cannot inherit production settings:

- `CADENZA_DATA_DIR` does **not** override an explicit `CADENZA_DATABASE`, `CADENZA_S3_*` or SMTP setting from
  your shell. Clear the environment with `env -i` (or unset every `CADENZA_*` variable) and pass only scratch
  values; never reuse production credentials or endpoints.
- Use a freshly created temp dir (`mktemp -d`, mode 700) and an explicit scratch SQLite path — or, for a
  Postgres/S3 backup, a new empty scratch Postgres database and a separate scratch bucket restored from the
  matching snapshot (never production storage: a scratch server's sweep can delete objects).
- Isolate outbound integrations: leave SMTP unset, set `CADENZA_PUSH_RELAY=off`, pass no Expo/FCM credentials,
  and block outbound network (separate network namespace or firewall) so the restored share hosts cannot be
  contacted and nothing can email or push.

```sh
cadenza-server backup /backups/cadenza-$(date +%F).tar.gz     # safe while the server runs

SCRATCH=$(mktemp -d "${TMPDIR:-/tmp}/cadenza-check.XXXXXX")
chmod 700 "$SCRATCH"
env -i PATH="$PATH" HOME="$HOME" \
  CADENZA_DATA_DIR="$SCRATCH" \
  CADENZA_DATABASE="sqlite:$SCRATCH/cadenza.db" \
  CADENZA_PUSH_RELAY=off \
  cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
env -i PATH="$PATH" HOME="$HOME" \
  CADENZA_DATA_DIR="$SCRATCH" \
  CADENZA_DATABASE="sqlite:$SCRATCH/cadenza.db" \
  CADENZA_ADDR=127.0.0.1:18080 \
  CADENZA_PUBLIC_URL=http://127.0.0.1:18080 \
  CADENZA_PUSH_RELAY=off \
  cadenza-server
# open artifacts and attachments at http://127.0.0.1:18080, then:
rm -rf "$SCRATCH"
```

For Postgres/S3, use the same clean environment with only scratch targets: a new empty scratch Postgres database,
fresh `CADENZA_DATA_DIR`, and a separate scratch bucket restored from the matching snapshot. See
[backups](backups.md#test-it).

## Move an account to another server

1. On the old server: **Settings → Data → Export everything**; save the `.zip` somewhere private (it contains your
   content and settings).
2. On the new server, sign in to a **new/empty account**: **Settings → Data → Import an export**, pick the file.
   Importing replaces the destination account's access-level and retention settings with the export's values, so
   don't import into an account already in use.
3. Recreate what the export does not carry: people settings (handle, contacts, blocks) under **Settings → People**;
   share hosts with new host keys; machine pairing and device sign-ins. Sent/held copies stay where they went
   (known limit, issue #81).

This works between SQLite and Postgres. See [backups](backups.md#moving-between-servers-or-modes).

## Public mode first run (operator)

```sh
# Start in Public mode with HTTPS and Postgres (see docs/self-hosting.md for the full compose example)
CADENZA_MODE=public \
CADENZA_PUBLIC_URL=https://cadenza.example.com \
CADENZA_DATABASE='postgres://cadenza:secret@db:5432/cadenza?sslmode=require' \
CADENZA_SMTP_URL='smtps://user:password@smtp.example.com:465' \
CADENZA_SMTP_FROM='Cadenza <cadenza@example.com>' \
CADENZA_QUOTA_ARTIFACTS=10000 \
CADENZA_QUOTA_MB=2048 \
cadenza-server

# In another terminal, read the setup token from the server log (or `docker logs cadenza ...` under Docker)
# and paste it in the setup page:
```

Then follow [Public mode walkthrough](self-hosting.md#public-mode-walkthrough) for passkeys, SSO, invites and
quotas.
