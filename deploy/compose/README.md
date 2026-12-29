# Cadenza with Docker Compose

Four stacks, one per mix of database and file storage. Each runs the server image
`ghcr.io/mutex-solutions/cadenza` and keeps everything in named volumes.

| Stack | Database | Files | Pick it when |
|---|---|---|---|
| `sqlite.yml` | SQLite in the `cadenza-data` volume | on disk, same volume | one person or a small team; the simplest to run and back up |
| `postgres.yml` | Postgres 18 | on disk, `cadenza-data` volume | a team, or you already run Postgres tooling, but files can stay on this machine |
| `sqlite-rustfs.yml` | SQLite | RustFS (S3-compatible) | many or large files you want in object storage, with one small database file |
| `postgres-rustfs.yml` | Postgres 18 | RustFS (S3-compatible) | a team server; the setup closest to a cloud deployment |

Not sure? Start with `sqlite`. To move later, start the new stack in another folder (it gets its own `.env`,
project name and volumes, so the two share nothing), then move each account:
in the web app, **Settings → Data → Export everything** on the old server downloads a `.zip`, and **Import an
export** adds it to an empty account on the new one. This works across SQLite and Postgres and across disk and
RustFS. Some things are not in an export (contacts, blocks, your handle, share hosts and invites, notification
settings), and machines and devices pair again. `cadenza-server backup` and `restore` are for the same stack
only: restore refuses a backup made with another database, and files in RustFS are not in it, so back the bucket
up on its own.

## Start one

Without cloning the repository, one line downloads these stacks from the latest release into `~/cadenza` and starts
one:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh                          # sqlite
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh -s -- postgres-rustfs    # or postgres, sqlite-rustfs
```

`CADENZA_COMPOSE_DIR` chooses another folder and `CADENZA_VERSION=v0.3.0` a release. If the script stops because the
drive shows every file as open to all accounts (`/mnt/c` in WSL, some network shares) and you know that nobody else can
change the folder, put `CADENZA_TRUST_FOLDER=1` in front of `sh`. Each release also carries the stacks as
`cadenza-compose.tar.gz`, if you would rather download and unpack them yourself. In that folder, or in
this one in a clone:

```sh
./up.sh                    # sqlite
./up.sh postgres-rustfs    # or postgres, sqlite-rustfs
```

On its first run `up.sh` writes `.env` in this folder (mode 600) and runs `docker compose up -d --wait`:

- `COMPOSE_PROJECT_NAME`: `cadenza-<stack>-<six random characters>`, this folder's own name for its containers
  and volumes;
- `CADENZA_PORT`: a free host port between 20000 and 32767 (and `CADENZA_S3_PORT` for RustFS);
- `CADENZA_PUBLIC_URL`: `http://<this machine's LAN address>:<port>`, so phones on your network can open it;
- `CADENZA_VERSION`: the latest release's image tag (`install-docker.sh` sets it to the release it downloaded);
- `POSTGRES_PASSWORD`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`: random values.

Later runs keep `.env` and start the same stack, so the name, ports and secrets never change under your data.
`.env` also sets `COMPOSE_FILE` (the stack and `compose.override.yml`), so plain `docker compose logs -f cadenza`, `docker compose ps` and
`docker compose down` work from this folder.

## Your own settings

The first run also writes `compose.override.yml`. Put every setting of your own there, not in the stack file:
Compose lays it over the stack, and updates never touch it. For a server only this computer can reach, in Public
mode and with email:

```yaml
services:
  cadenza:
    ports: !override ["127.0.0.1:${CADENZA_PORT}:8080"]
    environment:
      CADENZA_MODE: public
      CADENZA_SMTP_URL: smtps://user:password@smtp.example.com:465
      CADENZA_SMTP_FROM: Cadenza <cadenza@example.com>
```

Apply it with `docker compose up -d --wait`. Without `!override` (Compose 2.24.4 or newer) Compose would add the
port to the stack's own instead of replacing it.

If you edited a stack file such as `sqlite.yml` instead, `install-docker.sh` keeps yours in use, so the server comes
back with the same ports and settings, and puts the new release's beside it as `sqlite.yml.new`. To take the new
one, move your changes to `compose.override.yml`, then run `mv sqlite.yml.new sqlite.yml && ./up.sh`.

## Folders and project names

Each folder is its own server. Docker Compose keeps containers and volumes by project name, and two folders with
the same name are one stack: starting the second replaces the first, and `docker compose down -v` in either
deletes the data of both. `up.sh` gives every folder a different name, so a second copy in another folder runs
next to the first. Don't copy `.env` to another folder, and keep `COMPOSE_PROJECT_NAME` as it is once the stack
has data: Compose looks for the volumes under that name.

Without `up.sh`: `docker compose -f sqlite.yml up -d` works as is (port 24680). The other stacks stop with a
message until you set their secrets in `.env`; make that file readable by you only first: `(umask 077; touch .env)`, or
`chmod 600 .env` for one you already have. Compose then names the project after the folder, so two folders
both called `cadenza` are one stack: set `COMPOSE_PROJECT_NAME` in each folder's `.env` to tell them apart.

## Variables

| Variable | Default | Used by |
|---|---|---|
| `COMPOSE_PROJECT_NAME` | the folder's name | Docker Compose: names the containers and volumes; `up.sh` sets one of this folder's own |
| `CADENZA_VERSION` | `latest` | all; pin a release such as `v0.3.0` |
| `CADENZA_IMAGE` | `ghcr.io/mutex-solutions/cadenza` | all; a locally built image for testing |
| `CADENZA_PORT` | `24680` | all: the host port for the web app and API |
| `CADENZA_PUBLIC_URL` | `http://localhost:$CADENZA_PORT` | all: the address phones, browsers and agents use |
| `POSTGRES_PASSWORD` | none, required | `postgres*` |
| `S3_ACCESS_KEY`, `S3_SECRET_KEY` | none, required | `*-rustfs`: set for both RustFS and Cadenza |
| `CADENZA_S3_PORT` | `24681` | `*-rustfs`: the host port of RustFS's S3 API |
| `CADENZA_S3_PUBLIC_ENDPOINT` | `http://localhost:$CADENZA_S3_PORT` | `*-rustfs`: how phones and browsers reach RustFS |
| `CADENZA_S3_BUCKET` | `cadenza` | `*-rustfs`; Cadenza creates it on first start |
| `CADENZA_UPDATE_CHECK` | `on` | all: the daily [update check](https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md); `off` turns it off |
| `DO_NOT_TRACK` | empty | all: `1` also turns the update check off |

After its first whole day of running the server asks the project once a day for the newest version, and the project counts
servers by it. **Admin → Server** turns that off, and so does `CADENZA_UPDATE_CHECK=off ./up.sh`, which keeps it in
`.env`. `up.sh` asks Compose what the server will get, and pulls and starts nothing when your settings say off and the
server would not see it. A folder from before v0.3.8 passes neither variable to the server until it has the new stack files
([Upgrade](#upgrade-stop-remove)).

The RustFS stacks also set `CADENZA_S3_CORS=1`: at every start Cadenza sets the bucket's CORS rule so browsers on
`CADENZA_PUBLIC_URL` can upload and download, with no step on the bucket by hand. A changed `CADENZA_PUBLIC_URL`
takes effect at the next start.

Any other server setting (`docs/reference/configuration.md`) goes in `compose.override.yml`, in the
`environment:` of the `cadenza` service ([Your own settings](#your-own-settings)).

## What is exposed

Only the Cadenza port and, with RustFS, its S3 port are published. Phones and browsers upload and download files
straight from RustFS through signed links, so `CADENZA_S3_PUBLIC_ENDPOINT` must be reachable from them. Postgres and
the RustFS console are not published (the console is turned off). RustFS is pinned to `1.0.7`; change the tag
deliberately.

For access from outside your network, put a TLS reverse proxy (Caddy, nginx, Traefik) in front of both ports and set
`CADENZA_PUBLIC_URL` and `CADENZA_S3_PUBLIC_ENDPOINT` to the `https://` addresses. Tell Cadenza about the proxy too, or
it counts everybody as one visitor and one stranger can use up the sign-in tries of all. For a proxy on the same
machine, in `compose.override.yml`:

```yaml
services:
  cadenza:
    ports: !override ["127.0.0.1:${CADENZA_PORT}:8080"]
    environment:
      CADENZA_TRUSTED_PROXIES: 172.16.0.0/12
```

The container sees such a proxy at the gateway of its Docker network. `172.16.0.0/12` covers most of them; check
yours with `docker network inspect`. Keep the port on `127.0.0.1`, since anyone who reaches it directly could then
claim any address. The proxy must set `X-Forwarded-For`.

## Phones and discovery

A container has addresses of its own (`172.17.…` on Docker's bridge network) that nothing outside Docker can open,
so the server never shows them: the start-up log, the QR code and **Approve device** show
`CADENZA_PUBLIC_URL`, which `up.sh` sets to this machine's LAN address. LAN discovery is off in a container, so
phones won't find the server by themselves. Connect them with the QR code instead: open the web app, Settings →
Devices → Approve device, and scan it with the Cadenza app (or type `CADENZA_PUBLIC_URL`).

With plain `docker run`, give the container this computer's address and the port you publish:

```sh
docker run -d --name cadenza --restart unless-stopped -p 24680:8080 -v cadenza:/data \
  -e CADENZA_PUBLIC_URL=http://<this computer's address>:24680 ghcr.io/mutex-solutions/cadenza:latest
```

Without `CADENZA_PUBLIC_URL` the server still works at `http://localhost:24680`, but the log can't show the
address for phones or a QR code. Open the web app at this computer's address instead of `localhost` and
**Approve device** shows the QR code for it.

On Linux, `network_mode: host` with `CADENZA_DISCOVERY=on` makes discovery work: the container then shares this
machine's addresses. The first start prints a setup token in the logs (`docker compose logs cadenza`); the page
that sets your password asks for it, because a browser reaches a container through Docker, not from the
server's own computer.

## Sign in with the owner password at home

In Local mode other browsers and phones normally need approval by code. Docker can make even a browser on
this computer look like another device. To allow the owner password as well, open **Settings → Server → Security**
(**Settings → Security** on a phone) and confirm with your password. This does not change first-run setup.

**Only turn this on if the internet cannot reach the server, even through a tunnel or proxy.** Without HTTPS,
others on the network could read your password. Docker or a relay can hide the original address. Keep the
published port private. Use a private IP, `localhost` or a `.local` name for `CADENZA_PUBLIC_URL` and `CADENZA_WEB_URL`.
Direct private addresses (including Docker's bridge) work. A trusted proxy must supply one private client in
`X-Forwarded-For`, without other forwarding headers. Otherwise use approval by code.

To lock the switch on, put this in `compose.override.yml` and run `docker compose up -d`. Use `off` to lock it
off. Remove the variable to use the saved choice again (off by default).

```yaml
services:
  cadenza:
    environment:
      CADENZA_HOME_PASSWORD: "on"
```

## The server key

The server can wrap the secrets it stores with a key of its own
([Keep the server key](../../docs/reference/server-commands.md#keep-the-server-key)).

- **New SQLite stacks** make `/data/secret.key` on the first start, beside the database in the `cadenza-data` volume.
  Copy it to a private place apart from your backups: `docker compose cp cadenza:/data/secret.key .`
  To put it back before a restore, copy it in again, then on the host give it to the image's user, which runs as
  65532, still mode 0600. On a new project create the container first (`docker compose create cadenza`):

  ```sh
  docker compose cp ./secret.key cadenza:/data/secret.key
  project=$(docker compose ps -a -q cadenza | xargs docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}')
  vol=$(docker volume inspect "${project}_cadenza-data" --format '{{.Mountpoint}}')
  sudo chown 65532:65532 "$vol/secret.key" && sudo chmod 600 "$vol/secret.key"
  ```
- **Postgres stacks, and SQLite stacks from before v0.3.12,** make no key. Make one with `openssl rand -hex 32`, keep a copy in a private place apart from
  your backups, put it in `compose.override.yml` and run `docker compose up -d`:

```yaml
services:
  cadenza:
    environment:
      CADENZA_SECRET_KEY: "the 64 hexadecimal digits"
```

Without a key the server runs as before, and Admin reminds you to set one. A backup names the key it needs, and a
restore does not work without that key.

## Upgrade, stop, remove

Back up before you upgrade: a new version may update the database when it starts, and an older one will not start on it
afterwards ([backups and restore](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/)).

`.env` pins the release in `CADENZA_VERSION`, so `docker compose pull` on its own keeps the version you have.
`./up.sh update` moves the pin to the latest release, pulls it and recreates the containers; the data stays in the
volumes. To pick a release yourself, set `CADENZA_VERSION` in `.env` and run `docker compose up -d --wait`.

```sh
./up.sh update               # upgrade to the latest release
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh   # the same, and it brings the release's stack files; keeps .env, compose.override.yml and the data
docker compose down          # stop; data stays in the volumes
docker compose down -v       # stop and delete every volume: all data is gone
```

From a version before v0.3.8, `./up.sh update` keeps the old stack file, which does not pass `CADENZA_UPDATE_CHECK` or
`DO_NOT_TRACK` to the server: the new version starts with the [update
check](https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md#a-compose-folder-from-before-v038) on,
whatever `.env` says. It sends nothing in its first day, and **Admin → Server** turns it off. To upgrade with it off, bring the
new stack files:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | CADENZA_UPDATE_CHECK=off sh   # CADENZA_COMPOSE_DIR=<folder> too, if it is not ~/cadenza
```

Postgres 18 keeps its data under `/var/lib/postgresql` and will not start on a volume Postgres 17 wrote; move with a
backup and restore.

## The one-file example

`deploy/docker-compose.yml` is another way in: one file with the server, Postgres and SeaweedFS (S3-compatible),
for a server behind your own HTTPS proxy. It publishes both its ports on `127.0.0.1`, for a proxy on the same machine; a proxy
elsewhere needs this machine's private address there. Copy that file alone, change every value marked `CHANGE`, put
`S3_SECRET_KEY` in `.env` (it does not start without one) and, before the first start, `POSTGRES_PASSWORD`, with the commands at
its top, which keep `.env` readable by you only, and run `docker compose up -d`. The S3 access and secret keys are set once, at the top of the file; Cadenza and SeaweedFS both read them from there, so there is no second file and no second place to change. It is not in
`cadenza-compose.tar.gz`: take it from the repository.
