# Cadenza takedown and counter-notice policy

> **DRAFT FOR LEGAL REVIEW. Not in force.** Written by engineers as a starting point for a lawyer; every
> [BRACKETED] item needs a decision.

How the hosted service at cadenza.mutex.solutions handles copyright notices, counter-notices and other abuse
reports. It follows the US DMCA (17 U.S.C. 512) and [the EU Digital Services Act notice-and-action rules — lawyer
to confirm what applies].

## Where to send a report

- **The form:** `<web URL>/report` (on the hosted service, https://cadenza.mutex.solutions/report).
- **The API:** `POST /api/v1/reports`, with the same fields as the form.
- **Email or post to our designated agent:** [name, address, email such as copyright@mutex.solutions, phone].
  [Registered with the US Copyright Office under number ...]

## Copyright notices

A notice must contain:

1. The copyrighted work you say is infringed (or a list, if several).
2. The address on the service of the material you want removed, for example `https://cadenza.mutex.solutions/p/…`.
3. Your name, address, phone number and email.
4. A statement that you believe in good faith that the use is not authorised by the owner, its agent or the law.
5. A statement that the information in the notice is accurate and, **under penalty of perjury**, that you are the
   owner or authorised to act for the owner.
6. Your physical or electronic signature (typing your full name in the form counts).

Incomplete notices are answered with what is missing.

## What we do with a valid notice

1. We **disable access** to the material. Its address then answers `451 Unavailable For Legal Reasons`, naming the
   report.
2. We **tell the account owner**: what was disabled, a copy of the notice (with the reporter's contact details
   [redacted where the law allows]), and how to send a counter-notice.
3. We keep a record of the notice and what we did.

## Counter-notices

If you believe the material was removed by mistake or misidentified, send a counter-notice at
`<web URL>/report/counter` or `POST /api/v1/reports/{id}/counter`, with the report id from the 451 page or our
message. It must contain:

1. The material that was disabled and where it was on the service before.
2. A statement **under penalty of perjury** that you believe in good faith the material was removed or disabled
   by mistake or misidentification.
3. Your name, address and phone number.
4. A statement that you consent to the jurisdiction of [the federal district court for your address, or, if you
   are outside the US, any judicial district in which the service provider may be found], and that you will
   accept service of process from the person who sent the notice or their agent.
5. Your physical or electronic signature.

We forward a valid counter-notice to the person who sent the original notice. **We restore the material after 10
to 14 business days** unless, before then, they tell us they have filed a court action to stop the infringement.

## Repeat infringers

We close accounts that receive [3] valid copyright notices within [12 months] that were not successfully
countered. [Lawyer to confirm threshold.]

## Other abuse reports

The same form takes reports of:

- malware, or links to it;
- phishing or impersonation;
- illegal content (child sexual abuse material is removed at once and reported to [NCMEC / the relevant
  authority]);
- harassment, threats or doxxing;
- spam and other breaches of the [terms](terms.md).

We review reports within [N business days], or sooner for malware, phishing and illegal content. We may disable
material while we look, tell the account owner, and suspend the account under the terms. The account owner can
reply to our message to dispute the decision; [DSA statement of reasons and internal appeal — lawyer to confirm].

## False notices

A notice or counter-notice that knowingly misrepresents facts can make the sender liable for damages
(17 U.S.C. 512(f)). Don't use this process to silence content you merely dislike.

## Transparency

[Whether we publish a yearly count of notices, counter-notices and actions taken.]
