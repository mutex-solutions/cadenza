# Legal drafts for the hosted service

> **DRAFT FOR LEGAL REVIEW. Not in force.** Written by engineers as a starting point for a lawyer; every
> [BRACKETED] item needs a decision.

These are drafts for cadenza.mutex.solutions, the service we run (ADR-0011, ADR-0014). They cover the service
only. Self-hosters write their own; the code is Apache 2.0 and carries no terms of use.

| File | What it is |
|---|---|
| [terms.md](terms.md) | Terms of service, accepted at sign-up |
| [privacy.md](privacy.md) | Privacy policy of the hosted service (the repo-root `PRIVACY.md` is about the apps) |
| [dpa.md](dpa.md) | Data processing agreement for organisations |
| [takedown.md](takedown.md) | Takedown and counter-notice policy (DMCA-style) and abuse reports |
| [../../../TRADEMARK.md](../../../TRADEMARK.md) | Trademark policy for the name and logo |

## How they are wired into the service

The server reads these environment variables and shows the links in the apps and on the report form:

| Variable | Meaning |
|---|---|
| `CADENZA_TERMS_URL` | Where the published terms live. |
| `CADENZA_TERMS_VERSION` | The version the owner accepts at first-run setup and, with `CADENZA_SIGNUP=open`, every new account accepts at its first sign-in. Set together with `CADENZA_TERMS_URL`. The server records each acceptance and when; accounts made by invite or company sign-in aren't asked to accept. |
| `CADENZA_PRIVACY_URL` | The published privacy policy. |
| `CADENZA_SUPPORT_URL` | Where people ask for help. |
| `CADENZA_STATUS_URL` | The status page. |

**Bump `CADENZA_TERMS_VERSION`** (for example `2027-01-15`) when the terms change: accounts made from then on
accept the new version, and the record shows who accepted which. Bumping it does **not** ask existing accounts to
accept again; if a change needs that, tell people by email (there is no re-acceptance at sign-in yet). Typo fixes
don't need a bump. The takedown form is at `<web URL>/report` and the counter-notice form
at `<web URL>/report/counter`, both on every server.

## Decisions for the owner and the lawyer

- [ ] Legal entity name, registered address and country.
- [ ] Governing law and courts.
- [ ] Data location: [EU region, e.g. Hetzner Falkenstein, or other — decide].
- [ ] API host provider, object storage (Cloudflare R2?), email provider: the subprocessor list.
- [ ] Designated copyright agent; register with the US Copyright Office if we rely on DMCA safe harbour.
- [ ] Contact addresses: support, privacy, legal/takedown, abuse, trademarks.
- [ ] Backup retention period.
- [ ] Minimum age (13 or 16).
- [ ] Liability cap amount.
- [ ] Breach notification timing in the DPA.
- [ ] Whether storage is encrypted at rest on every provider (confirm before claiming it).
- [ ] International transfer mechanism (SCCs) for subprocessors outside the EU.
- [ ] Repeat-infringer threshold.
- [ ] Publish the final texts and set the variables above before cadenza.mutex.solutions opens.
