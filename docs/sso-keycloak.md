# Company sign-in with Keycloak (OpenID Connect)

> **Lands with v0.2.x** (planned for v0.2.2, sign-in part 2). Written from the v0.2 plan; company SSO is not on
> `main` yet. Check every Cadenza-side step below against the released server before relying on it. The Keycloak
> steps are standard and do not depend on Cadenza.

On a server in **Public mode**, people can sign in with your company's identity provider. Cadenza speaks OpenID
Connect, so the same steps work for Authentik, Okta, Entra ID and Google Workspace; this page uses Keycloak.
Local mode has no accounts and no sign-in, so SSO does not apply there.

## What Cadenza does

- The **server** runs the sign-in, never the apps: authorization code flow with PKCE (S256), `state` and `nonce`.
  The ID token is checked: issuer, audience, expiry, and its signature against the provider's published keys.
- **Accounts are matched by issuer and subject**, never by email alone, so changing or reusing an email address
  cannot take over an account.
- **Roles and membership are read again at every sign-in and renewal.** Someone you remove from the admin group, or
  disable in Keycloak, loses that access at their next renewal.
- Browser sessions end after 30 days, or after 12 hours without use when SSO is on.
- Phones and other servers get their sign-in through the browser: a one-time code they exchange with their own
  PKCE verifier, then a short access token and a refresh token that changes on every use (reusing an old one signs
  that device out everywhere).

## 1. Create the client in Keycloak

In your realm (for example `acme`), **Clients → Create client**:

| Setting | Value |
|---|---|
| Client type | OpenID Connect |
| Client ID | `cadenza` |
| Client authentication | On (a confidential client with a secret) |
| Standard flow | On. Everything else (implicit, direct access grants, device grant) off |
| Valid redirect URIs | `https://cadenza.example.com/auth/sso/callback` (your server's address) |
| Web origins | `https://cadenza.example.com` |
| Advanced → Proof Key for Code Exchange Code Challenge Method | `S256` |

Copy the secret from **Credentials**.

### Groups for roles

To make members of a group admins in Cadenza, add the group to the ID token:

1. **Clients → `cadenza` → Client scopes → `cadenza-dedicated` → Add mapper → By configuration → Group
   Membership**.
2. Token claim name `groups`, **Full group path** off, **Add to ID token** on.
3. Create the group (for example `cadenza-admins`) and add your admins.

## 2. Turn it on in Cadenza

As the server's owner or an admin: **Settings → Sign-in → Company SSO**.

| Field | Example |
|---|---|
| Issuer URL | `https://id.acme.dev/realms/acme` (must be `https`) |
| Client ID | `cadenza` |
| Client secret | the secret from step 1 |
| Who may join (email domains) | `acme.dev` |
| Admin group | `cadenza-admins` |
| SSO only | off at first |

Press **Test sign-in** before **Save**: it signs you in through Keycloak once and shows the email and groups Cadenza
received. The redirect URI Cadenza expects is shown in the same sheet.

**SSO only** turns off passkeys without SSO, email links and passwords for everyone except the server's owner, who
keeps a way in if the provider is down. Turn it on once Test sign-in works for an ordinary member and an admin.

## 3. Check it

- Sign in as a member: the account is created on first sign-in (if their email domain is allowed) with the member
  role.
- Sign in as someone in `cadenza-admins`: they get the admin role. Admins manage accounts, invites, sign-in
  settings, quotas and reports; they never open other people's content (except the snapshot a report carries).
- Remove someone from `cadenza-admins` in Keycloak: at their next sign-in or renewal they are a member again.
- **Settings → Security log** lists every sign-in, failure and setting change, with the groups each SSO sign-in
  carried.

## Troubleshooting

| Symptom | Cause |
|---|---|
| "Invalid redirect URI" on the Keycloak page | The redirect URI in Keycloak doesn't match the server's `CADENZA_PUBLIC_URL` exactly (scheme, host, port, path) |
| Sign-in returns but Cadenza refuses it | The issuer URL differs from the token's `iss` (a trailing slash, or `http` behind a proxy); or the server clock is off |
| Nobody becomes admin | The `groups` claim is missing from the ID token, or **Full group path** is on (then the claim is `/cadenza-admins`) |
| A person is refused | Their email domain is not in Who may join |

The Keycloak flow is tested in CI against a real Keycloak container: sign-in, wrong nonce, wrong audience, expired
token, rotated keys and group roles.
