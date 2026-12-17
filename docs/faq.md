# FAQ and troubleshooting

This page moved. Fixes for error messages are in [Troubleshooting](troubleshooting.md); older links point to the sections below.

## Getting started

### Why does first-run setup ask for a setup token?

See [Deploy for yourself](self-host/deploy-for-yourself.md#steps).

### Local or Public mode — which do I need?

See [Choose your setup](start/choose-your-setup.md).

### Can I use Cadenza without running a server?

See [Choose your setup](start/choose-your-setup.md#hosted).

### Why does Docker fail with `exec format error` or a platform warning?

The image is linux/amd64 only; see [Deploy for yourself](self-host/deploy-for-yourself.md).

### How do I reach the server from my phone?

See [Connect your phone](devices/connect-your-phone.md).

## Agents and pairing

### `cadenza login` shows a code — what do I do?

See [Pair a machine](devices/pair-a-machine.md).

### Where does `cadenza setup` put the guide?

See [How agents use Cadenza](agents/index.md).

### An agent cannot see something it should read

See [Control what agents can read](use/control-what-agents-can-read.md).

### `cadenza` says my CLI is too old

See [Troubleshooting](troubleshooting.md#agents-and-the-cli).

### `cadenza` exits 5 (unreachable)

See [Errors and exit codes](reference/errors.md).

## Storage, backups and moving

### Where are my files stored?

See [Deploy for a team](self-host/deploy-for-a-team.md) and [Backups and restore](self-host/backups-and-restore.md).

### What happens when I delete an artifact?

See [Your own work](use/your-own-work.md#change-your-work).

### Are files in S3 safe without a bucket backup?

No; see [What a backup holds](self-host/backups-and-restore.md#what-a-backup-holds).

### How do I move from SQLite to Postgres, or to another server?

See [SQLite or Postgres](self-host/capacity-and-limits.md#sqlite-or-postgres).

### How do I send one artifact to someone outside Cadenza?

See [Share an artifact](use/share-an-artifact.md) and [`export`](reference/server-commands.md#export).

## Notifications

### Why don't I get notifications?

See [Notifications](devices/notifications.md) and [Troubleshooting](troubleshooting.md#push-notifications-and-the-phone).

### Is there a push relay, and does it see my work?

See [What the relay carries](devices/notifications.md#what-the-relay-carries).

## Public mode

### Email features say email is not set up

See [Deploy for a team](self-host/deploy-for-a-team.md).

### How do people get accounts?

See [Deploy for a team](self-host/deploy-for-a-team.md#steps).

### How do I set or change an account's email or quota?

See [Capacity and limits](self-host/capacity-and-limits.md#limits-you-set).

### Can an admin read other people's content?

No; see [Modes](concepts/modes.md#public-mode).

## Troubleshooting

### "another Cadenza server is using this database; only one may run at a time"

See [One server per database](self-host/upgrading.md#one-server-per-database).

### Restore is refused

See [Restore](self-host/backups-and-restore.md#restore).

### `GET /healthz` answers 503

See [Monitoring](self-host/monitoring.md).

### Hosted split deployment: signed-in changes return 403

See [Web app and API on separate domains](self-host/deploy-for-a-team.md#web-app-and-api-on-separate-domains).

### SSO redirect or sign-in problems

See [Company sign-in](self-host/company-sign-in.md) and [Troubleshooting](troubleshooting.md#sign-in-and-setup).

### Where are the logs and metrics?

See [Monitoring](self-host/monitoring.md).

### Still stuck?

See [Troubleshooting](troubleshooting.md#still-stuck).
