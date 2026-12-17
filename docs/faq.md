# FAQ and troubleshooting

The Cadenza docs moved to https://mutex.solutions/docs/cadenza/. Older links point to the sections below, each to its new page.

## Getting started

### Why does first-run setup ask for a setup token?

See [Deploy for yourself](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/#steps).

### Local or Public mode — which do I need?

See [Choose your setup](https://mutex.solutions/docs/cadenza/start/choose-your-setup/).

### Can I use Cadenza without running a server?

See [Choose your setup](https://mutex.solutions/docs/cadenza/start/choose-your-setup/#hosted).

### Why does Docker fail with `exec format error` or a platform warning?

The image is linux/amd64 only; see [Deploy for yourself](https://mutex.solutions/docs/cadenza/self-host/deploy-for-yourself/).

### How do I reach the server from my phone?

See [Connect your phone](https://mutex.solutions/docs/cadenza/devices/connect-your-phone/).

## Agents and pairing

### `cadenza login` shows a code — what do I do?

See [Pair a machine](https://mutex.solutions/docs/cadenza/devices/pair-a-machine/).

### Where does `cadenza setup` put the guide?

See [How agents use Cadenza](https://mutex.solutions/docs/cadenza/agents/).

### An agent cannot see something it should read

See [Control what agents can read](https://mutex.solutions/docs/cadenza/use/control-what-agents-can-read/).

### `cadenza` says my CLI is too old

See [Troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/#agents-and-the-cli).

### `cadenza` exits 5 (unreachable)

See [Errors and exit codes](https://mutex.solutions/docs/cadenza/reference/errors/).

## Storage, backups and moving

### Where are my files stored?

See [Deploy for a team](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/) and [Backups and restore](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/).

### What happens when I delete an artifact?

See [Your own work](https://mutex.solutions/docs/cadenza/use/your-own-work/#change-your-work).

### Are files in S3 safe without a bucket backup?

No; see [What a backup holds](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/#what-a-backup-holds).

### How do I move from SQLite to Postgres, or to another server?

See [SQLite or Postgres](https://mutex.solutions/docs/cadenza/self-host/capacity-and-limits/#sqlite-or-postgres).

### How do I send one artifact to someone outside Cadenza?

See [Share an artifact](https://mutex.solutions/docs/cadenza/use/share-an-artifact/) and [`export`](https://mutex.solutions/docs/cadenza/reference/server-commands/#export).

## Notifications

### Why don't I get notifications?

See [Notifications](https://mutex.solutions/docs/cadenza/devices/notifications/) and [Troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/#push-notifications-and-the-phone).

### Is there a push relay, and does it see my work?

See [What the relay carries](https://mutex.solutions/docs/cadenza/devices/notifications/#what-the-relay-carries).

## Public mode

### Email features say email is not set up

See [Deploy for a team](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/).

### How do people get accounts?

See [Deploy for a team](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/#steps).

### How do I set or change an account's email or quota?

See [Capacity and limits](https://mutex.solutions/docs/cadenza/self-host/capacity-and-limits/#limits-you-set).

### Can an admin read other people's content?

No; see [Modes](https://mutex.solutions/docs/cadenza/concepts/modes/#public-mode).

## Troubleshooting

### "another Cadenza server is using this database; only one may run at a time"

See [One server per database](https://mutex.solutions/docs/cadenza/self-host/upgrading/#one-server-per-database).

### Restore is refused

See [Restore](https://mutex.solutions/docs/cadenza/self-host/backups-and-restore/#restore).

### `GET /healthz` answers 503

See [Monitoring](https://mutex.solutions/docs/cadenza/self-host/monitoring/).

### Hosted split deployment: signed-in changes return 403

See [Web app and API on separate domains](https://mutex.solutions/docs/cadenza/self-host/deploy-for-a-team/#web-app-and-api-on-separate-domains).

### SSO redirect or sign-in problems

See [Company sign-in](https://mutex.solutions/docs/cadenza/self-host/company-sign-in/) and [Troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/#sign-in-and-setup).

### Where are the logs and metrics?

See [Monitoring](https://mutex.solutions/docs/cadenza/self-host/monitoring/).

### Still stuck?

See [Troubleshooting](https://mutex.solutions/docs/cadenza/troubleshooting/#still-stuck).
