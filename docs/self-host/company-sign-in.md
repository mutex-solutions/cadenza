---
title: Company sign-in
description: Let people sign in to a Public mode server with your company's identity provider over OpenID Connect, using Keycloak as the example.
---

Connect your company's identity provider so people sign in with their work account, and admins come from a group.

**For:** owners and admins of a Public mode server.

## Why

Company sign-in creates accounts for allowed people the first time they sign in. It also removes access when someone leaves. Cadenza uses OpenID Connect, so the same steps work for Keycloak, Authentik, Okta, Entra ID and Google Workspace. Local mode has no accounts, so company sign-in doesn't apply there.

## Before you start

- A server in Public mode on HTTPS. See [Deploy for a team](deploy-for-a-team.md).
- An identity provider that the server reaches **on a public address**. The server reaches outside services only on public addresses, so a provider that answers only inside your private network can't be used.
- Two browser profiles that are signed out of Cadenza: one for an ordinary member and one for someone in the admin group.

## Steps

1. In Keycloak, in your realm (for example `acme`), open **Clients → Create client**:

   | Setting | Value |
   |---|---|
   | Client ID | `cadenza` |
   | Client authentication | On |
   | Standard flow | On; every other flow off |
   | Valid redirect URIs | `https://cadenza.example.com/auth/sso/callback` |
   | Web origins | `https://cadenza.example.com` |
   | Advanced → PKCE method | `S256` |

   Copy the secret from **Credentials**.

2. To give a group the admin role, add the group to the ID token. Go to **Client scopes → `cadenza-dedicated` → Add mapper → By configuration → Group Membership**. Set the token claim name to `groups`, turn **Full group path** off and **Add to ID token** on. Then create `cadenza-admins` and add your admins to it.

3. In Cadenza, open **Settings → Sign-in → Company SSO** and fill in the sheet:

   | Field | Example |
   |---|---|
   | Name on the button | `Acme SSO` |
   | Issuer URL | `https://id.acme.dev/realms/acme` |
   | Client ID | `cadenza` |
   | Client secret | the secret from step 1 |
   | Who may join (email domains) | `acme.dev` |
   | Admin group | `cadenza-admins` |
   | SSO only | off for now |

   The sheet shows the redirect URI that Cadenza expects. It must match Keycloak exactly: scheme, host, port and path.

   ![The Company SSO sheet shows the redirect URI, the name, issuer, client and domain fields, the SSO only switch, and Test sign-in and Save](../images/company-sign-in-sso-sheet.webp)

4. Press **Save** first. **Test sign-in** uses only saved settings and stays disabled until you save.

5. Test in each of the two signed-out browser profiles, one as a member and one as an admin. Don't test in the browser you administer from: it is already signed in as the owner.

6. Turn on **SSO only** once both tests work. It switches off passkeys without SSO, email links and passwords for everyone except the owner, who keeps a way in if the provider goes down.

## Check it worked

**Settings → Accounts** lists the member with the member role and the admin with the admin role. **Settings → Signed-in devices → Security log** shows each sign-in and the groups it carried.

## How sessions and roles behave

- Cadenza matches accounts by issuer and subject, never by email alone. A changed or reused address can't take over an account.
- Cadenza reads roles and membership again **at every SSO sign-in**, not when a session renews its token. If you remove someone from `cadenza-admins`, they become a member at their next SSO sign-in.
- An SSO sign-in ends after **12 hours unused** and after **7 days** at most. Someone disabled at the provider keeps their current session until it ends, but can't sign in again.

## Trying a provider on one computer

For a trial with Keycloak on the same computer as the server, [`CADENZA_SSO_ALLOW_HTTP`](../reference/configuration.md)`=1` accepts an `http://` issuer and `CADENZA_SSO_ALLOW_LOOPBACK=1` lets the server reach the computer's own addresses. Never set either in production.

## Next

- [Deploy for a team](deploy-for-a-team.md)
- [Security model](../concepts/security-model.md)
- [Configuration](../reference/configuration.md)
