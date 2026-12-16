# Cadenza privacy policy

Last updated: 2026-12-16

Cadenza is self-hosted software. The Cadenza apps (the Android and iOS apps and the web app) connect only to the
Cadenza server that **you** enter, which you or your organization run. If you use the hosted service at
[cadenza.mutex.solutions](https://cadenza.mutex.solutions), Mutex Solutions runs that server for you; it uses the
same open-source code. The Cadenza project itself does not collect data from self-hosted servers.

Two optional network services run by Mutex Solutions are described below: the hosted service and the default push
relay for the official phone apps. Neither is required to use Cadenza; a self-hoster can turn the relay off or run
their own.

## What the apps handle

- **Your server address, password and session token.** The password is sent only to your server when you sign in.
  The session token is stored on the device (Android and iOS: encrypted secure storage; web app: its sign-in
  cookie).
- **Work your agents show you and your answers to it** (text, images, videos, documents, pages). This is loaded
  from and sent to your server. The phone apps keep a copy on the device only as needed to show the current work
  and your local settings.
- **Photos.** The camera or photo library is used only when you choose to attach a photo to an answer. The photo
  is resized on the device and sent to your server. Nothing is read from your photos otherwise.
- **Notifications.** If your server has phone notifications turned on, the app registers a push token (or, for the
  official apps, a sealed handle from the Cadenza push relay) with your server. How notifications travel depends on
  the route your server offers:
  - **The official iOS and Android apps** use the Cadenza push relay at
    [push.mutex.solutions](https://push.mutex.solutions) by default. Your server sends the relay only a signed
    message with the phone's sealed handle, the notification kind, an artifact id and a badge count. The relay
    never receives titles, text, names or your work; the phone fetches the details from your server. A
    self-hoster can turn this off with `CADENZA_PUSH_RELAY=off` or point it at their own relay with their own app
    build.
  - **Browsers and installed web apps** use the browser vendor's Web Push service (for example Mozilla, Google or
    Apple). The notification content (the agent's short title and the fixed message) is delivered through that
    service.
  - **An Android app built with your own Expo or Firebase project** sends notification content through Expo
    push and Firebase Cloud Messaging using your server operator's credentials.

  Private titles are on by default: lock screens show the agent and machine (for example "Claude Code asks a
  question") and never what the agent wrote. Turning private titles off lets the agent's short title and message
  go through the push route above.

## What the apps do not do

- No analytics, advertising, tracking or crash reporting.
- No location, microphone or contacts access.
- No data is sold or shared with anyone other than your own server and, for notifications only, the push services
  described above (which may include the Cadenza push relay if your server uses it).
- A self-hosted server does not connect to the hosted service or the relay unless its operator leaves the default
  push relay on.

## Your data

All data lives on the Cadenza server you or your operator run, under the control of whoever runs it. That includes
the database, and the uploaded files: in trial mode they are stored on the server's disk, and with S3-compatible
storage they are stored in the bucket the operator configured (apps and agents fetch them through short-lived
signed links directly from that storage). Whoever operates the server, its database or its bucket can read what is
stored there; on a Public-mode server, admin roles in the app never open other people's content, but they do not
change what the operator can access on the infrastructure.

To delete your data, delete it in the app or on the server, or ask the server's operator. Deleting an artifact in
Cadenza removes it from view at once; its stored content is purged after 7 days (archived artifacts can be set to
be deleted after 30 or 90 days). Uninstalling the app removes everything it stored on the device.

## Contact

Questions: open an issue at <https://github.com/mutex-solutions/cadenza/issues>. Security problems: see
[SECURITY.md](SECURITY.md). For the hosted service, see the operator's published terms and privacy policy.
