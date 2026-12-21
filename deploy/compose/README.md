# Cadenza with Docker Compose

Four stacks, one per mix of database and file storage. Each runs the server image
`ghcr.io/mutex-solutions/cadenza` and keeps everything in named volumes.

| Stack | Database | Files | Pick it when |
|---|---|---|---|
| `sqlite.yml` | SQLite in the `cadenza-data` volume | on disk, same volume | one person or a small team; the simplest to run and back up |
| `postgres.yml` | Postgres 18 | on disk, `cadenza-data` volume | a team, or you already run Postgres tooling, but files can stay on this machine |
| `sqlite-rustfs.yml` | SQLite | RustFS (S3-compatible) | many or large files you want in object storage, with one small database file |
| `postgres-rustfs.yml` | Postgres 18 | RustFS (S3-compatible) | a team server; the setup closest to a cloud deployment |

Not sure? Start with `sqlite`. Moving later is a backup and restore (`cadenza-server backup`/`restore`); files in
object storage are not in that backup, so back the bucket up on its own.

## Start one

Without cloning the repository, one line downloads these stacks from the latest release into `~/cadenza` and starts
one:

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh                          # sqlite
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh -s -- postgres-rustfs    # or postgres, sqlite-rustfs
```

`CADENZA_COMPOSE_DIR` chooses another folder and `CADENZA_VERSION=v0.3.0` a release. Each release also carries the
stacks as `cadenza-compose.tar.gz`, if you would rather download and unpack them yourself. In that folder, or in
this one in a clone:

```sh
./up.sh                    # sqlite
./up.sh postgres-rustfs    # or postgres, sqlite-rustfs
```

On its first run `up.sh` writes `.env` in this folder (mode 600) and runs `docker compose up -d --wait`:

- `CADENZA_PORT`: a free host port between 20000 and 32767 (and `CADENZA_S3_PORT` for RustFS);
- `CADENZA_PUBLIC_URL`: `http://<this machine's LAN address>:<port>`, so phones on your network can open it;
- `CADENZA_VERSION`: the latest release's image tag (`install-docker.sh` sets it to the release it downloaded);
- `POSTGRES_PASSWORD`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`: random values.

Later runs keep `.env` and start the same stack, so ports and secrets never change under your data. `.env` also
sets `COMPOSE_FILE`, so plain `docker compose logs -f cadenza`, `docker compose ps` and `docker compose down` work
from this folder.

Without `up.sh`: `docker compose -f sqlite.yml up -d` works as is (port 24680). The other stacks stop with a
message until you set their secrets in `.env`.

## Variables

| Variable | Default | Used by |
|---|---|---|
| `CADENZA_VERSION` | `latest` | all; pin a release such as `v0.3.0` |
| `CADENZA_IMAGE` | `ghcr.io/mutex-solutions/cadenza` | all; a locally built image for testing |
| `CADENZA_PORT` | `24680` | all: the host port for the web app and API |
| `CADENZA_PUBLIC_URL` | `http://localhost:$CADENZA_PORT` | all: the address phones, browsers and agents use |
| `POSTGRES_PASSWORD` | none, required | `postgres*` |
| `S3_ACCESS_KEY`, `S3_SECRET_KEY` | none, required | `*-rustfs`: set for both RustFS and Cadenza |
| `CADENZA_S3_PORT` | `24681` | `*-rustfs`: the host port of RustFS's S3 API |
| `CADENZA_S3_PUBLIC_ENDPOINT` | `http://localhost:$CADENZA_S3_PORT` | `*-rustfs`: how phones and browsers reach RustFS |
| `CADENZA_S3_BUCKET` | `cadenza` | `*-rustfs`; Cadenza creates it on first start |

Any other server setting (`docs/reference/configuration.md`) goes in the `environment:` of the `cadenza` service.

## What is exposed

Only the Cadenza port and, with RustFS, its S3 port are published. Phones and browsers upload and download files
straight from RustFS through signed links, so `CADENZA_S3_PUBLIC_ENDPOINT` must be reachable from them. Postgres and
the RustFS console are not published (the console is turned off). RustFS is pinned to `1.0.7`; change the tag
deliberately.

For access from outside your network, put a TLS reverse proxy (Caddy, nginx, Traefik) in front of both ports and set
`CADENZA_PUBLIC_URL` and `CADENZA_S3_PUBLIC_ENDPOINT` to the `https://` addresses.

## Phones and discovery

In a container on Docker's bridge network, LAN discovery (UDP and mDNS) doesn't reach your Wi-Fi, so phones won't
find the server by themselves. Connect them with the QR code instead: open the web app, Settings → Clients →
Connect a phone or browser, and scan it with the Cadenza app (or type `CADENZA_PUBLIC_URL`). On Linux,
`network_mode: host` makes discovery work. The first start prints a setup token and the address in the logs:
`docker compose logs cadenza`.

## Upgrade, stop, remove

```sh
curl -fsSL https://raw.githubusercontent.com/mutex-solutions/cadenza/main/install-docker.sh | sh   # upgrade a folder install-docker.sh made: keeps .env and the data
sed -i 's/^CADENZA_VERSION=.*/CADENZA_VERSION=v0.3.1/' .env && docker compose up -d --wait        # upgrade by hand
docker compose down          # stop; data stays in the volumes
docker compose down -v       # stop and delete every volume: all data is gone
```

Postgres 18 keeps its data under `/var/lib/postgresql` and will not start on a volume Postgres 17 wrote; move with a
backup and restore. `deploy/docker-compose.yml` is the older SeaweedFS example, kept for existing installs.
