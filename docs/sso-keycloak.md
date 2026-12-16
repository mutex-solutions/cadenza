# Company sign-in with Keycloak (OpenID Connect)

On a server in **Public mode**, people can sign in with your company's identity provider. Cadenza speaks OpenID
Connect, so the same steps work for Authentik, Okta, Entra ID and Google Workspace; this page uses Keycloak.
Local mode has no accounts and no sign-in, so SSO does not apply there.

## What Cadenza does

- The **server** runs the sign-in, never the apps: authorization code flow with PKCE (S256), `state` and `nonce`.
  The ID token is checked: issuer, audience, expiry, and its signature against the provider's published keys.
- **Accounts are matched by issuer and subject**, never by email alone, so changing or reusing an email address
  cannot take over an account.
- **Roles and membership are read again at every SSO sign-in.** Someone removed from the admin group, or disabled
  or removed at the provider, loses that access at their next SSO sign-in. Renewing a session's token does not ask
  the provider; an SSO sign-in lasts at most 7 days and ends after 12 hours without use, at which point the
  provider is asked again.
- Browser sessions end after 30 days, or after 12 hours without use when signed in with SSO; SSO sign-ins have the
  7-day maximum above.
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

Press **Save** first. **Test sign-in** uses the saved settings and is disabled until SSO is on, so a change that
has only been typed in is not tested. The redirect URI Cadenza expects is shown at the top of the same sheet; it
must match Keycloak exactly (scheme, host, port, path).

Test in **separate, signed-out browser profiles** — one as an ordinary member and one as someone in the admin
group. The browser you administer from is already signed in as the owner, and Test sign-in signs the current browser
through the provider; a clean profile shows what members will see and checks their role without linking your owner
account. SSO only turns off passkeys without SSO, email links and passwords for everyone except the server's
owner, who keeps a way in if the provider is down. Turn it on only after Test sign-in works for an ordinary
member and an admin.

For trials with a provider on this computer, `CADENZA_SSO_ALLOW_HTTP=1` and `CADENZA_SSO_ALLOW_LOOPBACK=1` relax
the HTTPS and public-address rules; never set them in production. SSO providers are otherwise reached only on
public addresses, and OIDC calls go through the same public-address guard as other outbound HTTP.

## 3. Check it

- Sign in as a member in a signed-out profile: the account is created on first sign-in (if their email domain is
  allowed and they are in the required group, when one is set) with the member role.
- Sign in as someone in `cadenza-admins`: they get the admin role. Admins manage accounts, invites, sign-in
  settings, quotas and reports; they never open other people's content (except the snapshot a report carries).
- Remove someone from `cadenza-admins` in Keycloak: at their **next SSO sign-in** they are a member again. An
  existing session keeps the role it was signed in with until it ends (12 hours idle, 7 days at most); renewing a
  token does not refresh roles.
- A person removed or disabled at the provider can still use an existing session until it ends; they cannot sign
  in again through SSO, and their SSO sign-in expires after at most 7 days.
- **Settings → Sign-in**, **Settings → Signed-in devices → Security log** lists every sign-in, failure and
  setting change, with the groups each SSO sign-in carried.

## Troubleshooting

| Symptom | Cause |
|---|---|
| "Invalid redirect URI" on the Keycloak page | The redirect URI in Keycloak doesn't match the server's `CADENZA_PUBLIC_URL` exactly (scheme, host, port, path) |
| Sign-in returns but Cadenza refuses it | The issuer URL differs from the token's `iss` (a trailing slash, or `http` behind a proxy); or the server clock is off |
| Nobody becomes admin | The `groups` claim is missing from the ID token, or **Full group path** is on (then the claim is `/cadenza-admins`) |
| A person is refused | Their email domain is not in Who may join, or they are not in the required group when one is set |
| Test sign-in is disabled | Press **Save** first; Test sign-in only tests saved SSO settings |
| Test sign-in behaves differently from a member | Test in a signed-out browser profile; your admin browser is already signed in |

The Keycloak flow is tested in CI against a real Keycloak container: sign-in, wrong nonce, wrong audience, expired
token, rotated keys and group roles.
