---
title: Deploy for a team
description: Run Cadenza in Public mode with HTTPS, Postgres, S3 storage, email, sign-in methods, roles and quotas.
---

Put a Cadenza server on the internet for you and the people you work with.

**For:** whoever runs the server for a team or a company.

## Why

Public mode gives each person an account with its own workspace. People sign in with a passkey, an email link or your company's sign-in, and the server serves public links itself. Because it takes requests from anyone, it needs HTTPS, a database you can back up, and file storage.

## Before you start

- Two HTTPS hostnames that point at the server: `cadenza.example.com` for the app and `files.cadenza.example.com` for storage.
- Docker Compose. [`deploy/docker-compose.yml`](https://github.com/mutex-solutions/cadenza/blob/main/deploy/docker-compose.yml) runs the server, Postgres and SeaweedFS. Any S3 store works instead: AWS S3, Cloudflare R2, Garage, or SeaweedFS 4.48 or later.
- An SMTP account for your sending domain. Set SPF, DKIM and DMARC for that domain so sign-in links don't land in spam.

## Steps

1. Copy `deploy/docker-compose.yml` and `deploy/seaweedfs-s3.json`, and change every value marked `CHANGE`. Then add these lines under the `cadenza` service's `environment`:

   ```yaml
         CADENZA_MODE: public
         CADENZA_SMTP_URL: smtps://cadenza:secret@smtp.example.com:465
         CADENZA_SMTP_FROM: Cadenza <cadenza@example.com>
         CADENZA_TRUSTED_PROXIES: 172.16.0.0/12
   ```

   - [`CADENZA_MODE`](../reference/configuration.md) set to `public` locks the mode, so nobody can switch it in Settings.
   - `smtps://` uses TLS from the start (port 465). Use `smtp://` with port 587 for STARTTLS. Without SMTP, email links, address checks and invite emails don't work.
   - `CADENZA_TRUSTED_PROXIES` lists the addresses your proxy connects from. The server reads `X-Forwarded-For` only from those addresses, so its rate limits and security log see real clients. Leave it empty when nothing sits in front of the server.

2. Put a TLS proxy in front. Live updates and waiting agents hold requests open, so turn off buffering and the read timeout. With Caddy:

   ```
   cadenza.example.com {
   	reverse_proxy localhost:8080 {
   		flush_interval -1
   		transport http {
   			read_timeout 0
   		}
   	}
   }
   files.cadenza.example.com {
   	reverse_proxy localhost:8333
   }
   ```

3. Create the bucket and allow browser uploads:

   ```sh
   aws --endpoint-url https://files.cadenza.example.com s3api create-bucket --bucket cadenza
   aws --endpoint-url https://files.cadenza.example.com s3api put-bucket-cors --bucket cadenza --cors-configuration '{
     "CORSRules": [{"AllowedOrigins": ["https://cadenza.example.com"], "AllowedMethods": ["GET", "PUT", "HEAD"],
                    "AllowedHeaders": ["content-type", "x-amz-checksum-sha256", "x-amz-meta-upload-id"],
                    "ExposeHeaders": ["ETag"], "MaxAgeSeconds": 3600}]}'
   ```

   Every upload carries a SHA-256 checksum, and the store rejects bytes that don't match it. Backblaze B2 refuses checksum headers, so with B2 set [`CADENZA_S3_CHECKSUM`](../reference/configuration.md) to `none`.

4. Start the stack and read the setup token:

   ```sh
   docker compose up -d
   docker compose logs cadenza 2>&1 | grep -o 'cz_setup_[A-Za-z0-9_-]*'
   ```

   Open `https://cadenza.example.com`, choose the owner password and paste the token. Then go to **Settings → Your passkeys**, add a passkey and keep the recovery codes somewhere safe.

5. Under **Settings → Sign-in**, choose how people sign in. A new server starts with passkeys and email links on, and with password and company sign-in off. An email link only works for an account whose address has been verified.

6. Bring people in. Send an invite from **Settings → Invites**: the person opens the emailed link, presses **Email me a sign-in link** and signs in from that email. This needs SMTP and email links on. With [company sign-in](company-sign-in.md), allowed people get an account the first time they sign in. Manage people under **Settings → Accounts**.

7. Set limits. [`CADENZA_QUOTA_ARTIFACTS`](../reference/configuration.md) and `CADENZA_QUOTA_MB` set the default for every account, and `0` means no limit. `CADENZA_INVITES_PER_DAY` caps invites per admin. `CADENZA_INVITE_DOMAINS` limits where people can send share invites. See [Capacity and limits](capacity-and-limits.md).

## Roles

- **Owner:** the account created at setup, with everything an admin has. Only the owner can change an admin's quota.
- **Admin:** manages accounts, invites, sign-in, quotas and reports. An admin never opens other people's content, apart from the snapshot attached to a report.
- **Member:** has their own workspace.

## Check it worked

```sh
curl -fsS https://cadenza.example.com/healthz
```

```json
{"database":"ok","status":"ok","storage":"ok"}
```

**Settings → Server mode** shows Public, locked. To check storage and its CORS rule, upload a photo in the web app and open it.

## Web app and API on separate domains

You can serve the web app from a static host and keep the API on its own name. Set `CADENZA_PUBLIC_URL=https://cadenza-api.example.com` and [`CADENZA_WEB_URL`](../reference/configuration.md)`=https://cadenza.example.com`. Use two names under one parent domain so that the sign-in cookie keeps its protection. Allow the web origin in the bucket's CORS rule as well. [`deploy/hosted`](https://github.com/mutex-solutions/cadenza/tree/main/deploy/hosted) shows this setup, and `CADENZA_CORS_ORIGINS` adds preview origins.

## Next

- [Company sign-in](company-sign-in.md)
- [Run a share host](share-host.md) (reports and takedowns)
- [Backups and restore](backups-and-restore.md)
