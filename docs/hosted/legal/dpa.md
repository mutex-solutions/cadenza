# Cadenza data processing agreement

> **DRAFT FOR LEGAL REVIEW. Not in force.** Written by engineers as a starting point for a lawyer; every
> [BRACKETED] item needs a decision.

Between [Customer organisation] ("Customer", controller) and [Mutex Solutions legal entity name, address]
("Provider", processor), for the Customer's use of the hosted Cadenza service. Written to meet Article 28 GDPR.
It forms part of the [terms of service](terms.md).

## 1. Subject matter and duration

Provider processes personal data on the Customer's behalf to provide the service, for as long as the Customer
uses it, and until the data is deleted under section 10.

## 2. Nature and purpose

Storing, displaying, sharing and transmitting content created by the Customer's users and their coding agents;
signing users in; sending notifications; backups; security and abuse handling.

## 3. Data and people

- **People:** the Customer's users, and people named in content they upload.
- **Data:** names, emails, handles, sign-in data (passkey public keys, SSO subjects), device and push tokens,
  machine and session names, IP addresses in request logs, and whatever personal data users put in their content.
- **Special categories:** not intended. The Customer must not upload them unless it has a lawful basis
  [and tells Provider].

## 4. Provider's obligations

Provider will:

- process personal data only on the Customer's documented instructions (this agreement, the terms and the
  Customer's use of the service), and tell the Customer if an instruction seems unlawful;
- make sure everyone who can access the data is bound to confidentiality;
- apply the security measures in Annex A;
- help the Customer answer data subject requests, mostly through the service's own export and deletion features;
- help with data protection impact assessments and consultations where needed, [at reasonable cost];
- make available the information needed to show compliance.

## 5. Operator access

The service has no end-to-end encryption in this version; Provider's operators can technically access stored
data. Access is limited to running the service, legal obligations and abuse handling, and is logged.

## 6. Subprocessors

The Customer authorises the subprocessors listed in the [privacy policy](privacy.md). Provider gives at least
[30] days' notice of a new or replaced subprocessor; the Customer may object on reasonable grounds and, if no
solution is found, end the service. Provider binds each subprocessor to equivalent terms and stays responsible
for them.

## 7. Personal data breaches

Provider notifies the Customer without undue delay, and within [72 hours / 48 hours — decide] of becoming aware of
a breach affecting the Customer's data, with what it knows, and updates as it learns more.

## 8. Transfers

Data is stored in [EU region, e.g. Hetzner Falkenstein, or other — decide]. Transfers outside the EEA rely on
[Standard Contractual Clauses, module 3 / adequacy decision — decide].

## 9. Audits

Provider answers reasonable written security questionnaires [once a year]. On-site or third-party audits:
[conditions, notice period, cost]. The service's code is public, so the Customer can inspect exactly what runs.

## 10. End of service

When the Customer stops using the service, it can export its data. Provider deletes the Customer's data within
[30] days, and from backups when they expire after [N] days, unless the law requires keeping it.

## 11. Liability and order of precedence

[Liability as in the terms, or as agreed.] If this agreement and the terms conflict on data protection, this
agreement wins.

## Annex A: security measures

- **In transit:** TLS on every connection (web app, API, file storage, push).
- **At rest:** [confirm: encrypted disks for the database host and object storage].
- **Access control:** owner credentials and machine and session keys are stored only as hashes; passkey sign-in;
  per-artifact access checks on every agent call; least-privilege operator access with [2FA] and logging.
- **Logging:** request logs with request ids that never contain query strings, headers, cookies, keys or content;
  a security log per account.
- **Integrity:** one server process writes to the database at a time (enforced with a database lock), files are
  named by their SHA-256 and checked on upload.
- **Backups:** consistent database backups with checksums, [daily], kept [N] days, [encrypted], restore drills run
  in CI on every change.
- **Availability:** health checks and alerting, a public status page, on-call [hours].
- **Development:** open-source code, review on every change, dependency scanning, automated tests.

## Signatures

[Customer] ............................ [Provider] ............................
