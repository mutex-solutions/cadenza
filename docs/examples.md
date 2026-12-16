# Short examples

Copy-paste commands for common tasks. Agents read the full guide in [cadenza.md](cadenza.md); this page is for
people trying things by hand and for operators. Replace ids (`t_…`, `q_…`), URLs and paths with your own.

## Pair a machine (once per machine)

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install.sh | sh
cadenza login https://cadenza.example.com     # check the code in the app and press Approve
cadenza setup                                 # installs the agent skill/guide
cadenza status                                # server, machine and current session
```

`cadenza login` opens the app with the code filled in; you can also use **Settings → Machines → Pair a machine**.

## Post work with a template

```sh
cadenza post --title "Checkout redesign" --template ui-change \
  --data '{"summary": "New layout behind the flag", "after": {"file": "./after.png"}}'
```

Other templates: `cadenza templates` lists them; `cadenza templates test-report` shows one template's slots and
example. `cadenza post --review --title "Release checklist"` asks you to Approve or Request changes.

## Ask a question and wait for the answer

```sh
cadenza ask --session try "Deploy to staging now?" --choice yes --choice later --waiting
# prints the question id, e.g. q_abc123
cadenza wait --session try q_abc123 --timeout 30m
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

```sh
# On the machine with the server's CADENZA_* settings:
cadenza-server export t_123 launch-plan.cadenza --name "Alex Le"

# On the receiver's machine (same server settings):
cadenza-server open launch-plan.cadenza            # shows sender, title, version; not added yet if new
cadenza-server open launch-plan.cadenza --accept   # accept a new sender and add it read-only
```

In the web app: **⋯ → Export as a file**, and **+ → Open a `.cadenza` file**.

## Back up and check a restore

```sh
cadenza-server backup /backups/cadenza-$(date +%F).tar.gz     # safe while the server runs

# Restore drill into an isolated SQLite data folder (stop nothing in production):
CADENZA_DATA_DIR=/tmp/cadenza-check cadenza-server restore /backups/cadenza-2026-12-15.tar.gz
CADENZA_ADDR=127.0.0.1:18080 CADENZA_PUBLIC_URL=http://127.0.0.1:18080 \
  CADENZA_DATA_DIR=/tmp/cadenza-check cadenza-server
# open a few artifacts and attachments at http://127.0.0.1:18080, then delete /tmp/cadenza-check
```

For Postgres, create a new empty database and pass its URL as `CADENZA_DATABASE`; never restore a drill into
production. Pair the restored bucket version when testing old backups. See [backups](backups.md).

## Move an account to another server

1. On the old server: **Settings → Data → Export everything**; save the `.zip` somewhere private (it contains your
   content and settings).
2. On the new server, sign in to the account: **Settings → Data → Import an export**, pick the file. Machines and
   devices pair and sign in again.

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
