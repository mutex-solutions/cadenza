# Cadenza privacy policy

Last updated: 2026-12-28

Cadenza is software you can host yourself. The Cadenza apps (the Android and iOS apps and the web app) send your work
only to the Cadenza servers that **you** add, which you or your organization run. If you use Cadenza Hosted at
[cadenza.mutex.solutions](https://cadenza.mutex.solutions), Mutex Solutions operates that server for you using the same
open-source code. The Cadenza project itself collects no work, names or accounts from self-hosted servers. From v0.3.8 a
server asks the project once a day for the newest version, and the project counts servers by that request. The first
one leaves after the server's first whole day of running, so the person who runs it can turn it off before anything is
sent ([The daily update check of a server](#the-daily-update-check-of-a-server)).

Mutex Solutions runs these network services, described below: Cadenza Hosted, the default push relay for configured
official phone app builds, the update service for the official phone apps, and the update check of servers. All but the
update service are optional: a self-hoster can leave Cadenza Hosted out, turn the relay off or run their own, and turn the
update check off. The official phone apps check the update service each time they start.

## What the apps handle

- **Your server address, password and session token.** The password is sent only to your server when you sign in.
  The session token is stored on the device (Android and iOS: encrypted secure storage; web app: its sign-in
  cookie).
- **Work your agents show you and your answers to it** (text, images, videos, documents, pages). This is loaded
  from and sent to your server. The phone apps keep a copy on the device only as needed to show the current work
  and your local settings.
- **What you wrote and didn't send yet.** Answers and comments that aren't sent, and note text that isn't saved, stay on
  the device until they are: in the browser's storage for the web app, in encrypted secure storage on the phone. They
  are deleted when you sign out or when someone else signs in to that server there. If a sign-in only runs out, they
  stay for when you sign in again.
- **Your email address**, on a server with accounts. You enter it to sign in, and your server uses it for sign-in
  codes, invites and shares.
- **Your device and IP address when you sign in.** The app sends the phone's model name; a browser says which browser and
  system it is. Your server keeps this with the IP address, for each signed-in device and in your account's sign-in log,
  also when a sign-in fails or somebody asks for a code for your address. The entries stay until the account is deleted. An
  email with a sign-in code names the device and IP address it was asked from, and so does the email about a device that
  was signed in with a code, so your mail provider and the server's mail service see them too.
- **Photos, videos and files.** The camera, the photo library and your files are used only when you choose to add
  something to your library or to an answer, or share something to Cadenza from another app. What you add is sent to
  your server. Photos are resized on the device first, which removes their location; videos, GIFs and other files are
  sent as they are, with any details stored in them. Nothing else is read.
- **Sound in videos.** On iOS the microphone is used only while you record a video in the app. The Android app does
  not use the microphone. A video you choose or share can contain sound.
- **Settings sync, only if you turn it on.** The settings you choose are kept on the server you choose. They can
  include the names and addresses of your other servers, never sign-ins or keys.
- **Servers you add in the web app.** Their addresses, and the addresses where they keep their files, are also kept in
  a cookie that your browser sends to the server the web app comes from. That server uses them only to tell the
  browser where the page may load pictures and video from. The cookie holds no names, sign-ins or keys, and it goes
  when you remove the servers or that server turns this feature off.
- **Reports.** A report about content keeps your name or handle, your reason, and the title, text and version of what
  was reported for the server's admins. They stay with the report when the page is gone. While a report about a copy
  sent to you is open, the admin handling it also sees the copy's title and text as they are now. The public report form
  also asks for an email address; about a copy sent to one person it keeps the version, not the title or text. The
  person who reported the content gets a link by email to the counter-notice, with the name, email address and postal
  address in it. The server deletes no reports by itself, and a restored backup can bring back an older state of them.
- **Notifications.** If your server has phone notifications turned on, the app registers a push token (or, for
  configured official apps, a sealed handle from the Cadenza push relay) with your server. How notifications travel
  depends on the route your server offers:
  - **Configured official iOS and Android apps** use the Cadenza push relay at
    [push.mutex.solutions](https://push.mutex.solutions) by default. To get a handle, the app sends the relay its
    native push token (APNs or FCM), the platform (`apns` or `fcm`) and this server's relay id; the relay returns
    an opaque sealed handle, which the app registers with your server instead of the native token. When a
    notification is sent, your server sends the relay a signed message with that handle, the notification kind,
    an artifact id and a badge count; the relay unlocks the handle and forwards the wake-up through Apple or
    Google. The server also sends what you let a notification show, by default "Who and where" (below); the relay
    passes that to Apple or Google and does not keep it. If you choose "No names", the relay receives no titles, text
    or names and shows fixed wording for the kind. Only with "Everything" does it receive words of your work: the
    question or the title. The phone fetches the rest from your server. A self-hoster can turn this off with `CADENZA_PUSH_RELAY=off` or
    point it at their own relay with their own app build.
  - **Browsers and installed web apps** use the browser vendor's Web Push service (for example Mozilla, Google or
    Apple). The notification content (what you let it show) is delivered through that
    service.
  - **An Android app built with your own Expo or Firebase project** sends notification content through Expo
    push and Firebase Cloud Messaging using your server operator's credentials **only when the server sets
    `CADENZA_PUSH_RELAY=off`**. The app prefers the relay whenever the server offers it, even when it also has its
    own Firebase/Expo configuration; with the relay on, notifications use the relay route above.

  You choose what a notification shows, under **Settings → Notifications**. By default it shows "Who and where", as in
  "Claude Code asks a question", "On laptop.": an agent by its name if Cadenza knows that agent, otherwise "An agent";
  a person by their @name; and the name your computer has in Cadenza. It never holds a title, a question or text of your
  work, nor a name an agent or a person wrote for themselves, other than the @name. "No names" leaves all names out:
  "An agent asks a question". "Everything" adds the names agents and people gave themselves, and the question or the
  artifact's title, cut to a lock screen's length. What you let it show goes through the push route above, and appears
  on the lock screen. A question's own words are not kept in the server's delivery log.

  Before v0.3.17 a notification sent through the relay held no names unless you had turned "Private titles" off. From v0.3.17
  on, "Who and where" also holds for everybody who had left "Private titles" on: servers stored it the same whether
  somebody had chosen it or not. To go back, choose "No names".

- **App updates.** Each time they start, the official Android and iOS apps ask
  [updates.mutex.solutions](https://updates.mutex.solutions) for a newer version of the app's code. The request
  carries the app's version, your phone's system, a random id made for this installation and, after a crash, the
  text of the error. Like any web request it also shows your IP address, and it passes through Cloudflare. Apart
  from what an error message may contain, it does not carry your work, your account or your server's address. The
  update service does not store or log the id or the error text.

## The daily update check of a server

**What a server does.** Releases of the server from v0.3.8 on that are built with a key ask `updates.mutex.solutions` for
the newest version once a day, the first time after the server's first whole day of running with such a release. Until
then **Admin → Server → Updates** says when it begins. The request carries a random id that was made for this and is
kept in the server's database, the server's version, how it was installed (Docker Compose, Homebrew, the plain program or
unknown) and its mode (local or public), with a time, a random number and a signature. It holds no address or domain of
the server, no name, no email address, no content and no numbers about them. Like any web request it comes from the
server's IP address, or that of its proxy. The code that sends it is public, so anybody can check this.

Whoever runs the server turns it off under **Admin → Server → Updates**, with `CADENZA_UPDATE_CHECK=off` or with
`DO_NOT_TRACK=1`. Done within that first day, or before the first start, nothing is ever sent. After a restore from a
backup, a server waits a whole day again.

**What we promise to do with it.** The code that receives the request is not public, so this part is our promise. Mutex
Solutions counts servers by the request. For 90 days we keep a hash of the id with the times, the versions, the
install method and the mode; the first and last time and version stay until 90 days after the last request. A deleted
row can be in our backup, at Cloudflare, for about 8 days more. Totals without any id are kept for good: how many
servers were active and how many were new on each day, and the days and versions with a sudden jump of new ones. Once a
server was seen on a second day, a copy of its daily rows goes under that hash to PostHog, an analytics service, in the
US, which keeps it as long as our plan there does (one year on the free plan). Cloudflare, which carries our traffic,
sees the IP address a request comes from; the update service does not read, store or log it.

Every field, what is kept and how to see the request yourself: [The update
check](https://github.com/mutex-solutions/cadenza/blob/main/docs/update-check.md).

## What the apps do not do

- No analytics, advertising or tracking, and no crash reports other than the error text described under App updates.
  This is about the apps. The server has the daily update check, by which we count servers, unless it is turned off
  ([above](#the-daily-update-check-of-a-server)).
- **Cloudflare Turnstile, only when a server turns it on.** A Public mode server whose operator sets
  `CADENZA_TURNSTILE_SITE_KEY` and `CADENZA_TURNSTILE_SECRET` (the hosted service may) shows Cloudflare's Turnstile
  check on a few web forms used without signing in: asking for a sign-in code, first-run setup, reporting content,
  sending a counter-notice and accepting an account invite. On those forms your browser loads Cloudflare's script from
  `challenges.cloudflare.com`, which may collect browser signals to tell people from scripts, and the server sends
  Cloudflare the check's token and your IP address to verify it. The check sends Cloudflare nothing else, and never
  your work. Without those settings, in Local mode, in the phone apps and anywhere you are signed in, Turnstile is
  never loaded. See [Cloudflare's Turnstile privacy addendum](https://www.cloudflare.com/turnstile-privacy-policy/).
- No access to your location or contacts, and none to the microphone except to record a video (above).
- No data is sold. Apart from people you share with, data goes to your server, the share hosts you publish or send to (see
  Publishing and sharing), the update service (see App updates), and for notifications only the push services
  described above (which may include the Cadenza push relay if your server uses it). The daily update check of a
  server goes to the update service, and a copy of it to PostHog
  ([what it holds](#the-daily-update-check-of-a-server)).
- Apart from the daily update check (above), a self-hosted server contacts other services only when configured or
  used: the default push relay (for configured official phone apps), the SMTP server its operator sets, the
  S3-compatible storage bucket it is configured with, the browser push services for Web Push, Cloudflare's Turnstile
  check when its operator turns it on (above), and any share host you add or publish/send to (below).
  It does not connect to the hosted service unless you add it as a share host.
- **LAN discovery** is on by default in Local mode (off in Public mode unless `CADENZA_DISCOVERY=on`): the
  server answers probes on the local network and announces only its host name, mode (local or public), private
  (RFC 1918) LAN address, a random stable server id and version. It never announces content, secrets, email
  addresses, user names, public addresses or pairing codes; the apps send only a random probe nonce. Set
  `CADENZA_DISCOVERY=off` to turn discovery off.

## Publishing and sharing

**Share** lets other accounts on the same server read every version of one artifact, including files, comments,
questions and answers. Everyone on it sees who else is there and what they may do. People with **Can edit** can
answer your agents and approve plans. Agents see who answered. The owner's **Trace**
records actions, who took them and when, not the words they wrote. Leaving or being removed ends access but
doesn't erase contributions or take back what someone has already read or saved.

**Unpublish** hides an artifact from agents and switches off its public pages and share links, links to copies too. People
who are in and copies sent to people stay, and so does an invitation nobody has answered yet: remove those under **Share**.

When you connect a source to your account on a share host, that source can publish pages and send copies
to people under your name. The connection does not let it read your library.

When you publish a page or send a copy to a person, your server sends that frozen copy to the share host you
chose: the artifact's title, text/content, files and metadata (version, sender name, and your server's address).
The host can be a server you run, your company's, or a third-party server (including cadenza.mutex.solutions if you
add it). The host stores the copy to serve its `/p/` or `/s/` link until you remove it or take it back; if **Keep up
to date** is on, your server sends each new version to that host automatically. When you remove a copy, its link stops
working at once. A host on v0.3.4 or later deletes the copy's text, and its files that nothing else there uses, after
7 days; copies removed before the host was upgraded can take longer. It keeps them longer while a report about the copy
is open or an admin can still undo its takedown. The host keeps a record that the copy existed, without its text, and
what a report recorded. Notifications about the copy that show titles (see Notifications) can still hold its title;
the host keeps them until the account they were sent to is deleted. A file that only an earlier version of the copy
had can stay in the host's storage. A copy already seen cannot be taken back. The host also
gets a page's end and whether it is switched off, because it decides who gets in. The name you give a page stays on
your server. `.cadenza` files leave your server only when you send them yourself.

For remote person-to-person sharing, the recipient identifier you type — an email address or an `@handle` — is also
sent to that share host along with the copy, so the host can find the person or send them an invite; if you send
from your own server instead, the identifier stays on your server. The same goes for people you tell about a
public page. The server or host emails them the link through its configured mail service (SMTP or its own provider),
with an invite when they have no account. The email names you, never the title or the content.
The host stores the recipient identifier and the delivery/consent state (accepted, declined, blocked) to deliver
the copy and honour their choices.

## Your data

All data lives on the Cadenza server you or your operator run, under the control of whoever runs it. That includes
the database, and the uploaded files: in trial mode they are stored on the server's disk, and with S3-compatible
storage they are stored in the bucket the operator configured (apps and agents fetch them through short-lived
signed links directly from that storage). Whoever operates the server, its database or its bucket can read what is
stored there; on a Public-mode server, admin roles in the app never open other people's content, with one
exception: reported content (see Reports above). Roles do not change what the operator can access on the infrastructure.

Backups the operator made keep what was in them, also what you delete later. When an operator goes back to a backup, it can
be there again; from v0.3.8 on the server has a command that closes public links and accounts again before it starts.
That command does not undo restored access to shared artifacts. See
[Go back to an earlier version](docs/reference/server-commands.md#go-back-to-an-earlier-version).

Your account export includes a read-only file, `sharing.jsonl`, with your handle, contacts, blocks and references
to copies you sent or received. It does not include other people's email addresses or the contents of copies.
Cadenza does not import this file. Handles, people and copies belong to the original server.

To delete your data, delete it in the app or on the server, or ask the server's operator. Deleting an artifact in
Cadenza removes it from view at once; its stored content is purged after 7 days (archived artifacts can be set to be
deleted after 30 or 90 days). Uninstalling the app removes what it stored on the device. On iOS, sign-ins,
unsent text and recently opened items stay in the keychain until the app is installed and opened again, which deletes them; sign out
and clear Recently viewed first to remove them at once.

## Cadenza Hosted

On Cadenza Hosted, Mutex Solutions is the operator described above. Its traffic passes through Cloudflare, uploaded
files are stored in Cloudflare R2, and the database runs on servers we run. If a server publishes its own terms or
privacy policy, the web app links to them, and they apply to that server together with this policy.

## Contact

Questions about privacy, or a request about your data on Cadenza Hosted: write to **support@mutex.solutions**. Other
questions: open an issue at <https://github.com/mutex-solutions/cadenza/issues>. Security problems: see
[SECURITY.md](SECURITY.md). For any other server, ask whoever runs it.
