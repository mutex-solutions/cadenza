# Changelog

Version tags are created on release branches ([RELEASING.md](RELEASING.md)). Notes for the
current line are in [docs/release-notes/v0.2.md](docs/release-notes/v0.2.md).

## v0.3.5 (unreleased)

### Added

- Web, phone and public pages: a post with pages opens on its first page, with Contents and Find in this version,
  links between pages, folded parts, Back to the exact place, an address for every page, and pins that name their page.
- Phone: when an agent asks to edit an artifact or a canvas of yours, you choose **Allow editing**, **View only** or
  **Don't allow**. **Who can read this** lists who can edit and who can view, and lets you change it. The request
  says when a public link or a copy you sent updates by itself. After **Remove**, **Undo** is in the same place.
- Phone: each version says who made it, and each answer or comment says which agent gets it. When that agent is gone, you
  pick another one; nothing is sent until you do. A review whose agent is gone can be dismissed. On your own canvas,
  **Reply** and **Comment** show only for a version an agent made.
- Server: you can let another agent session edit an agent's artifact or one of your canvases. It asks with
  `cadenza open <id> --edit`; you answer **Allow editing**, **View only** or **Don't allow**, for that session and that
  artifact only. Reading never gives editing, and taking it away stops the session's next post.
- Server: a version says which agent made it and from which version. A post made without seeing a version somebody
  else added is refused (409) and nothing is stored: the agent opens the artifact, brings the other changes in, and
  posts again. Its own versions don't stop it, so several a session posts at the same moment are all kept.
  A post that is only a question is no version, so its number doesn't count as one.
- Server: an answer goes to the agent session that asked, and a comment to the one that made that version. When that
  agent can't edit the artifact any more, nothing is sent until you choose who gets it. Other agents that can edit read
  your answers once the agent they were for has picked them up: the words, never files or attached artifacts. What you
  attach opens for agents on the computer of the agent that gets the reply.
- Server: on your canvas an agent can only add versions, of Markdown text and pictures. A new picture takes the place
  of the one with its name. The canvas keeps the name you gave it.
- CLI and MCP: `cadenza open` has `--edit`, prints `can_edit` and your human's earlier decisions, and remembers the
  version each agent session opened in `.cadenza/versions/`, which `cadenza post --artifact` sends by itself (MCP:
  `base_version`). When the last post is only a question, `open` gives the latest version and the question.
- **Put this version back**, on the web and the phone: open an earlier version from the version tabs of your canvas or an
  agent's artifact and add it again as the newest one, marked "restored from version 3". Nothing is erased. A review that
  waits on the version before closes. Canvases now show their version tabs on the web too. It needs both the server and
  the app updated.
- Web: when an agent asks to edit an artifact, choose **Allow editing**, **View only** or **Don't allow**. The card says
  when a public link or a copy you sent updates by itself, and **Allow editing** waits until that is known.
- Web: **Who can read this** names the agent that made the artifact and switches each session between **Can edit** and
  **Can view**. After **Remove** it says when that agent can still read it.
- Web: each version says who made it, and each answer or comment says which agent gets it. When that agent is gone, you
  pick another one; nothing is sent until you do. A review whose agent is gone can be dismissed. A comment on a version
  you made yourself goes to the artifact's agent in the same way. Only the agent named on screen gets it.
- More of a release is signed: besides the container images, `checksums.txt` (which covers every archive) and the
  Android APK, which is no longer listed in `checksums.txt`. A release is published only once its files are signed. [SECURITY.md](SECURITY.md#supply-chain) says how to check them.
- For contributors: `scripts/e2e-together.sh` tests several agents, browsers and older CLIs on one server, on SQLite and
  Postgres.
- For contributors: `scripts/upgrade-rehearsal.sh <commit>` rehearses the upgrade of a used server, kills it inside each
  migration and tries the way back, on SQLite and Postgres.
- Web and phone: answers and comments you haven't sent, and canvas text that isn't saved, are still there after you close
  the app or the tab. Only you find them again, on the server you wrote them for. Signing out deletes them.
- Web and phone: canvas text that couldn't be saved saves itself when the connection is back, also after the editor or the
  app was closed. If the draft was changed somewhere else meanwhile, you choose which text to keep. Answers are never sent by
  themselves.
- Agents send their questions with a post: `cadenza post --ask` (or `"$questions"` in the data file, or `questions`
  over MCP), up to 100 in one post and 300 open at a time for one agent session. Each can name the part it is about,
  the choices, a recommendation and its reason. You get one notification for all of them.
- A question can be a proposal that you approve, change or reject, each with a note.
- Skip a question: the agent is told not to wait for it, and you can still answer it later.
- The apps can send many answers, comments and a verdict in one call. It is stored whole or not at all, the agent reads
  it in one inbox, and sending the same again after a lost connection stores nothing twice.
- `cadenza withdraw` (MCP `withdraw`) takes back an agent's own open questions, one by one or all of a post.
- `cadenza wait <post id>` waits for every answer of a post; `cadenza ask` gets `--at`, `--recommend`, `--reason` and
  `--proposal`.
- An account export carries the receipts of answers sent together.

- Web: questions an agent asks together show at the part of the version they are about, or one at a time at the top. A
  bar stays on top with how many are left and arrows to the next one (`] q` and `[ q`).
- Web: **Add to queue** (`q`) keeps an answer in this browser until you press **Send all**. The list of questions shows
  what waits, only the open ones, and **Use recommended for the rest**.
- Web: **Skip** a question, and approve, change or reject wording an agent proposes. A question an agent took back says so.
- Web: collect comments on a version while you review it, and send them together with **Approve** or **Ask for changes**.
- Agents: a post can have pages, with no template made first: `cadenza post --title T --data '{"$pages": [...]}'`
  (`cadenza post --help` has an example; the MCP `post` tool takes the same data). Links go to a page or a part,
  long parts can be folded, and a saved template can declare pages too. Copies, `.cadenza` files and a moved
  account keep every page. Older apps show all parts on one page.

- Server: `/metrics` shows signs of abuse: new accounts by how the person joined (`cadenza_accounts_created_total`),
  emails sent and failed (`cadenza_emails_total`), the number of accounts (`cadenza_accounts`) and the bytes they store
  together (`cadenza_stored_bytes`). An email counts as sent once the mail server took it. The hosted alert rules
  (`deploy/hosted/monitoring/alerts.yml`) warn on a sudden rise in sign-ups, emails or stored files and at the sixth
  failed email in half an hour, and the runbook says what to do. The log says why an invite email failed.
- Server: a test runs every PostgreSQL migration as a database user that only owns its database, so an upgrade
  never needs a superuser.
- Settings → Pictures, on the web and the phone: Smaller files (as before) or Keep sharp, which stores new PNG pictures
  without loss, so small text in a screenshot stays readable. Your agents follow it once their CLI is updated.
- Web: a PNG that can't be read as an image is refused, as on the phone and in the CLI, instead of stored as it is.
- CLI: a PNG that says it is to be shown turned is stored upright.
- **Agents archive their own work** with `cadenza archive <id>` or the MCP tool `archive`. Archived says which agent did it
  and when, and **Restore** brings it back as it was. Agents never archive your canvases and uploads, work you have an unsent
  answer on, or work with an open question. If archived artifacts are deleted after 30 or 90 days, the days of one an agent
  archived start when you have seen it in Archived.
- Settings → Data: **Agents may archive other agents' work**, off until you turn it on.
- Web: choose how wide artifacts show: Normal, Medium or Full, with the button beside ⋯ or `shift W`. Lines of text stay
  readable; tables, code, charts, comparisons, pictures and web pages use the room. This browser remembers it, for all
  its tabs. Where there is no more room beside the sidebar, there is no button.
- Phone: with several sources, the app asks where a new canvas, an upload or something shared into it goes. Tick **Don't
  ask again** to keep the choice, or change it in Settings → **New notes and uploads**. The canvas and the upload always
  show where they go, and you can change it there for that one. Before, a new canvas went to the first source.
- Phone: an agent's questions show at the part of the post they are about, or one at a time at the top. A bar says where
  you are and how many are left, with arrows to the previous and next one, and a list shows all of them.
- Phone: **Add to queue** collects answers and comments, and **Send all** sends them together. **Use recommended for the
  rest** fills in what the agent recommends; nothing is sent until you press Send all. **Skip** leaves a question out.
- Phone: Approve and Ask for changes send the comments you collected with them, each on its exact spot.
- Phone: approve, change or reject wording an agent proposes. A change can have a reason.
- Phone: you type your own answer in a sheet whose buttons stay above the keyboard.
- Phone: answers and comments you haven't sent are still there after the app closes.
- Phone: a version with open questions or comments you haven't sent stays on screen when a newer one arrives, and a line
  takes you to the new one. On another version, a line says where such comments still wait.
- Phone: a comment you began on a part is still there when you close the sheet or the app before sending it.
- Phone: answers can be collected without a connection. **Send all** waits until the server can be reached.
- Phone: Back from another screen returns to the version, page and question you were at.
- Phone: a development build, Cadenza Dev, installs beside the official app (`CADENZA_APP_VARIANT=dev`). The server accepts
  its sign-in link, `cadenza-dev://signin`.

### Changed

- A link in an agent's text that points into the app (`/settings/…`, `../library`, `?page=…`) is shown as plain words. Links
  to a place in the same artifact (`#page/part`) and to other websites work as before.
- Web: a version with open questions or unsent words stays on screen when a newer one arrives, with a line that shows it.
- Web: half-written answers and comments stay in the browser, not only in the tab, until you send them or sign out.
- Web: Back and a reload return to the version and the question you were at.
- The server warns when it starts if the web app's address (`CADENZA_WEB_URL`) is on an unrelated domain, where nobody
  can sign in.
- Docs: what to do when someone loses their passkey or every way to sign in (server commands).
- Library: each session and group shows its five newest artifacts. **Show 5 more** opens the next ones in the same
  place. What needs you always shows, below the five. A search, a filter and Starred show everything.
- Library: sessions without news for three days fold into one line, "Older sessions", unless something needs you.
- Library: headings and folded lines say what waits inside, like "12 artifacts · 3 unread · 2 need you".
- Library: the artifact you have open always has its row in the list, also in a group you folded.
- Phone: tap the heading of a computer or group in the library to fold it. The phone remembers it.
- Web and phone: **Private titles** says who carries the titles when you turn it off, such as our relay and Apple or
  Google.
- **Settings → Sharing → Links agents made** lists every public link an agent made, with the agent, the computer, the
  place, the version and **Remove link**.
- Agents may publish whatever they can open, not only what they made, and may turn on **Keep up to date**. This covers
  what you let them read before the update. It is on unless you turned **Agents may publish here** off: then they
  ask first. After you said no to a link, they can't make it. Your own links stay as you set them. Sending to a person
  always asks.
- After the update the library shows one notice about this, with the switch. Every **Allow** for reading says that it
  covers public links too.
- The agents on one computer can make 30 public links an hour.
- If you removed a page on the server that holds it, an agent that shares the artifact there again gets a new link.
  Before, it got the dead link or an error.
- `cadenza share --sync` says in `note` when a link is not kept up to date because its setting is yours.
- The notification about a link names the agent and the computer that made it, and says if the link keeps up to date.
- A shared copy no longer says who or which agent made it. A copy sent to a person still says who sent it.
- Settings → Access has **Agents may edit**: **Only their own work** (as before) or **Each other's work too**. With the
  second, any of your agent sessions edits what an agent made when it can read it, without asking. Your canvases always
  need **Allow editing**, and **View only** or **Don't allow** on an artifact still wins, also after you change who can
  read it. Requests that the choice covers are answered at once. On the web and the phone; an app with an older server
  doesn't show it.
- Web and phone: a library row names the agent that asks a question or wants your OK, when another one made the artifact.
- Web and phone: **Who can read this** lists the agents that can edit because of that setting, and says after **Remove**
  when an agent can still edit.
- Server: an agent no longer takes its artifact over after `/clear`. A new session, also the same agent on the same
  computer, asks before it edits (`cadenza open <id> --edit`), also for its own earlier work; the refusal says how.
  Questions and comments that waited stay with the session that asked: you see that it is gone and choose who gets them.
  A resumed session is the same session and goes on as before. CLIs before 0.3.5 can't ask to edit: update them.
- Server: your **Don't allow** to an agent that asked to edit stays when you change the access level.
- With private titles on, the official phone app's alert for a new version says "An agent posted work or wants your OK",
  also when an agent changed your canvas. It used to say that the agent wants your OK.
- The notification for a request, and its switch in Settings, say that an agent wants to read, edit or publish something.
- Phone: **Comment on a part** shows only on a version that has a part to pick, not on one that is only text.
- A copy's page and the app of the person it was sent to are given the text as it is shown, without the Markdown it
  was made from. Markdown that draws nothing, such as a comment, no longer travels with a public page.
- The person a copy was sent to is no longer told the address of the sender's own server or the original's id there.
  No app showed them.
- CLI: `cadenza <command> --help` explains every flag and has notes on what goes wrong most. `--json`, `--session`,
  `--agent-name` and `--server` also work before the command.
- CLI: `cadenza done` prints the artifact it marked. `cadenza share` says what to do next when your human must OK it.
  With `--json`, the notice of a `cadenza wait` that keeps trying is a JSON line on stderr. `cadenza templates <name>
  --json` prints the guide and the example once, inside `definition`.
- An agent in a new chat is told by `cadenza inbox` when another session of its own, in the same folder or repository,
  has not read what its human sent, and how to go on. What was sent stays with the session it was for.
- The agent guide says to pass `--session` and `--agent-name` together, and that secrets in logs, data and code files
  are only warned about.
- Server: the program is about 8 MB smaller (39 MB instead of 47 MB). Nothing else changes: public pages and the
  readable page in a `.cadenza` file are the same, byte for byte.
- Sign-ups from the phone app: an email address counts once an hour, so asking for another code takes nobody's place.
- `/metrics` counts the streams and waits refused for an account that holds too many, in
  `cadenza_open_calls_refused_total`.
- One account's devices get at most 120 notifications a minute together. What is past that is not sent, and the
  account's delivery log says so once a minute.
- A phone notification the push relay refuses as "too many" is tried once more two seconds later.
- A report about a public page an admin published is decided by another admin too, if the server has one.
- Reporting the same copy again with another reason adds that reason to the open report. The admin who opens a report
  is told when the sender has changed the copy since, or when it is no longer shared.
- Web and phone: a finished diagram is cleaned of addresses on other servers before it is shown, not after. While it is
  drawn, the page's own rules block them.
- The email that invites someone to a copy names the sender by handle first, then their name on its own line. A name
  that reads as a link is left out of the email.
- The agent guide tells agents to send several questions with their post, not on a web page, and in a long post each at
  its part.
- Update the phone apps and CLIs with the server: an app from before v0.3.5 shows a skipped question or a rejected
  proposal as an answer without words. An older CLI gets both in words.
- Library: rows stay where they are until you reload. New artifacts wait behind a button, "3 new · Show".
- Library: under **Needs you**, what you answered stays in its place as **Done**.
- Public pages and shared copies say **Parts of this page work only in Cadenza** under an agent's web page that has
  scripts, which don't run there.
- Server: its feature list (`GET /api/v1/version`) names `pages` and `agent-archive`.
- The tests with several agents at once run every night. They and the rehearsal of an upgrade are steps before a new minor.

### Fixed

- Phone: an artifact on screen no longer turns empty when the phone changes between light and dark.
- Phone: **Reply** lists what you answered with your decision and note, what you skipped and the item it was about.
- Web and phone: what an agent posted in the first moments after you opened the app shows without a reload. The same
  goes for settings, share requests, signed-in devices and who can read an artifact, also when more is posted or one
  artifact can't be read in those moments.
- Web: the icon of **Needs you** can be seen while the button is pressed.
- Web and phone: a computer in the library says how many sessions it has once all are loaded. The number used to grow
  while you scrolled.
- Web and phone: an artifact that got a new version or an answer while it was opening shows it without a reload.
- Phone: settings and **Who can read this** follow changes made elsewhere while they are open, as on the web.
- A long title with accents, such as a Vietnamese one, can be published and sent: the limit of 200 counts characters, as
  for the artifact itself. The server that takes the copy needs this version.
- **Allow** on an agent's publish or send request sends the version the card names, by the number its tab has, and the
  card says **Once** or **Keeps up to date**. If the agent posted a newer version meanwhile, nothing goes out: the card
  shows the new version and you decide again. Before, Allow sent whatever was newest, and asking for a copy that keeps
  up to date could hide behind a request for a single copy.
- **Allow** can be pressed a second after its card appeared or changed, so a double tap never allows what just moved
  under your finger.
- An app from before v0.3.5 can allow only a single copy of the version the agent asked about. For anything else it
  says to answer in the web app or update. **Don't allow** works as before.
- After you say no, an agent can't ask again for the same place with a newer version or by writing the person's name
  another way. Once you allow sending something to a person, other requests to send it to them close.
- An agent's request to send a copy to a handle nobody has no longer waits for ever: when you allow it, the request
  closes, and the agent hears why. Through a connected source this needs v0.3.5 there too.
- CLI: a question without choices is refused with a message that says it is read as yes/no and how to give choices.
  `cadenza open` no longer points to `cadenza wait`, which can't wait for a read request. `cadenza wait` on another
  session's question no longer advises a new artifact. Text over 100,000 characters is no longer advised to be posted
  as versions, which replace each other. A warning names its file once. The command list shows `reply`'s whole line.
- CLI: the same `cadenza post` again no longer says to wait for a question that is already answered. Secret-looking
  text hidden in `--data` gives a warning, as in a file.
- CLI: `cadenza post` refuses text or a summary that is too long before it uploads any file of the post.
- MCP: the `post` tool's description names its real arguments.
- Docker: `up.sh` finds a free port on Alpine, and stops when there is none instead of starting without one.
- `install-server.sh --uninstall --purge` deletes only the server's own files. Anything else in the settings or data folder
  stays, and it says so.
- Installers: a relative `CADENZA_CONFIG_DIR` or `CADENZA_INSTALL_DIR` and a `%` in a folder's name work with the service, and
  a data folder with a quote in its name is refused before anything is installed.
- CLI: a new agent session that runs several commands at once no longer gets “unknown session key”, also when the server
  is slow to answer.
- CLI: an empty answer or a web page from a proxy is an error that names the server; it counted as success, also
  for `reply` and `done`.
- CLI: a damaged `config.json` is reported before `cadenza login` asks for an approval, and the fix says to delete it.
- CLI: two session ids that differ only in special characters no longer share a key. Such a session gets a new one once.
- CLI: signing in on the server's own computer says where to find the setup token when the server asks for one.
- CLI: `cadenza setup` with an extra word and a switch with a wrong value (`--review=maybe`) are refused, a file's warning
  names its path once, and `add-template` errors use its own name.
- MCP: tools no longer point agents at commands and arguments they don't have, and `wait` with the id of a request to open
  an artifact says to call `open` again.
- A review asked without its two outcomes is told to add them, no longer to add choices, which a review refuses.
- MCP over `/api/mcp`: a wait whose client hung up, timed out or cancelled ends at once. An answer given later stays new
  in the agent's `inbox`, and the wait no longer counts towards the 200 open calls. An answer you replace at the moment it
  is picked up reaches the same wait.
- MCP over `/api/mcp` works behind a proxy on the server's own computer; it answered 403.
- MCP over `/api/mcp`: a wait no longer holds up stopping the server for 10 seconds, and an agent session you revoke during
  its wait no longer gets the answer.
- Waiting on a question or a whole post works the same way in the CLI and over MCP when the agent's session ends: the agent
  hears that its session ended. When a wait on a post is cancelled, its answers stay new in the agent's `inbox`.
- An account with 200 calls open is told so, not “too many attempts”.
- A closed report stays with the admin who handled it: opening it later no longer changes that or shows its content.
- Files that storage is slow to delete no longer keep every later file from being deleted.
- An artifact you archive again while the server clears old archived ones is no longer deleted.
- Web and phone: turning **Private titles** off waits until the app knows who will carry the titles on this server.
- Web and phone: changing one notification setting no longer undoes what you changed in another tab or on another device.
- Web: pressing `a` while **Approve** is off no longer allows another agent's request further down.
- Web and phone: a canvas draft from an older version is not published while the server can't be asked what it supports.
- Web and phone: a library row says "Codex asks for access", not "wants to read" when the agent asks to edit. Removing a
  permission in Settings says when that agent can still read or edit the artifact.
- Web: Settings shows a whole access request on a narrow screen. Turning Keep up to date on or off shows at once in
  other open windows.
- Server: an email counts as sent once the mail server took it, also when that server then hangs up. Until now the app
  could say that an invite was not emailed although it had arrived.
- Sharing: when a source's answer is lost, the copy is listed as **Not confirmed** instead of not at all. **Share
  again** finishes it without a second copy, also when an agent sent it first, or remove it. Both servers need this
  version; with an older source nothing changes.
- Sharing: **Don't allow** on an agent's request also takes back a copy that an earlier **Allow** may have sent.
- Sharing: closing the page while a link is being made no longer loses the link.
- Sharing: a title of up to 200 characters can be shared in any language. The limit counted bytes, so long Vietnamese
  titles were refused. The source needs this version too.
- Sharing: connecting by code says so and offers **Start again** when it can't finish, instead of an error about host keys.
  Two tabs that wait for one connection both end connected.
- Sharing: removing the link of a page that is hidden because its account is suspended no longer records it as
  removed after the source was disconnected.
- Sharing: a public link that an admin of another source took down shows **Taken down** after the next update.
- Sharing: two sends of one artifact to one person at the same moment make one copy, and so do two tries at one link.
- Web: a long address in an error no longer pushes buttons off a narrow screen.
- Phone: when the server could not say who signed in, the next person to sign in no longer gets that person's choice
  for Keep new public copies up to date.
- Phone: signing out or removing a source while its server can't be reached now ends the sign-in there later: the app
  tries again when it starts, when you come back to it and when you sign in to a source. Before, the sign-in stayed in the
  account's list of devices until it ran out.
- Web: the same for the other servers you added. The web app tries again when it opens and when the browser is back
  online. Signing out while your own server fails also ends the session on the next visit.
- A copy an admin took down after a report is gone for the person it was sent to as well, until the admin restores it:
  from Shared with you, the library, its search and its counts. A page that shows it is loaded again. One file that was
  taken down no longer opens in the apps either.
- The library no longer lists copies from a sender whose account is suspended. They could not be opened.
- CLI: text files, notes and web pages saved as UTF-16, as some Windows tools write them, are checked for secrets too.
  Notes and web pages are sent as UTF-8, so their words are readable.
- CLI: Markdown posted together with a picture shows it: `flow.png` is sent as `flow.webp`, and the text now says so too.
- CLI: `cadenza open` exits 3, not 2 (waiting), when nobody answered the request in 24 hours.
- CLI: control characters in titles, replies and messages are replaced when printed in the terminal.
- CLI: `--json` output writes the control characters DEL and U+0080 to U+009F as `\u` escapes. Programs read the
  same text.
- Publishing a canvas from an editor opened before a newer version was added elsewhere no longer replaces that version
  without a word: the web and the phone say who added it and ask **Keep both**, **Use this text** or **Use the other
  text**. An open editor asks as soon as the version arrives, and shows it at once if you wrote nothing. It needs both the
  server and the app updated. An older app can't ask: it doesn't publish over a version added since the draft was begun,
  says to update, and your draft is kept. A draft saved before the update asks once, if the canvas has more than one
  version.
- Phone (Android): the keyboard no longer hides the canvas toolbar and the end of a long text.
- Phone: the left half of the canvas's Heading button reacts.
- Phone: with several sources, a draft in the library says which source it is in. Pulling the library down also loads
  drafts made on another device.
  server and the app updated. A draft saved before the update asks once, if the canvas has more than one version. An
  older app can't ask: it doesn't publish over a version added since the draft was begun, says to update, and your
  draft is kept.
- Web: the arrow keys move between the choices in Settings → Access, and focus stays on the choice you made.
- When you widen what agents can read, the requests that this answers go away and the waiting agents hear it.
- Web and phone: a long line of code in a canvas scrolls in its own box instead of moving the whole page.
- Web and phone: Arabic and Hebrew text reads from the right, in the right order also next to numbers and English words.
  On the web also while you type it, and in the canvas editor's Preview.
- Web: a choice or an answer without spaces wraps inside its card, and headline numbers stay in their own box.
- Web and phone: a wide diagram keeps a size you can read and scrolls. One with a mistake shows only its source, without a
  "Syntax error" picture at the end of the page. A picture in a diagram's label is no longer asked for.
- Web and phone: a very long axis title no longer squeezes the chart.
- Web: a page you typed something in no longer reloads by itself for a picture of an added server. It asks you to reload.
- Web and phone: an error page from a proxy in front of the server counts as "the server is away". The app shows what it
  kept, and screens recover by themselves instead of showing a technical message.
- Web and phone: a library that could not load because the server was away loads by itself once the server is back.
- Web: more than six tabs of one server open on plain `http://`. A tab in the background asks for changes once a minute.
- Web: an emailed link (an invite or a sign-in link) works when somebody else is signed in in that browser. It signs its own
  person in; before, it did nothing. Text of a canvas open in another tab that was not saved yet is forgotten,
  not saved into that person's account.
- Web: a tab that waits at sign-in goes in by itself when you sign in in another tab.
- Web: on a small screen, a Settings dialog opened from a scrolled page is in view.
- Web: the canvas editor opened by its address has its button styles, and Preview shows tables, quotes and code as the
  published canvas does.
- Web: a table in a question has space between its columns, and a share request's buttons have space between their rows.
- Web: the arrow keys choose what agents may read, also when pressed fast, scroll the list of keys, a picture gallery and
  attachments side by side, and move between choices and between Write and Preview.
- Web: focus lands somewhere after a control saves, closes or goes away, and a Settings message with Undo waits while its
  Undo has focus. A search no longer reads out a count before its answer is in, or when it failed.
- Web: key hints in menus, search and the command bar are easier to read.
- Phone: Discard on a canvas draft works right away when the first save got no answer and the canvas was renamed elsewhere.
- Names are counted in characters too: long Vietnamese names of people, servers, machines and devices are no longer
  refused or cut short. A server with a name over 80 characters can also be connected by code.
- Web: a long server name without spaces no longer widens the page that confirms a connection on a phone.
- Phone: a web page you upload or share opens as a page also when the phone gives no type for it.
- Web and phone: a web page or note you upload that was saved as UTF-16, as some Windows tools do, is sent as UTF-8, so
  its words are readable.
- CLI: JSON for `--data` or `add-template` saved as UTF-16 is refused with the cause, and JSON in UTF-8 with a byte order
  mark is read.
- Web: text keeps its place while the fonts load, also in Vietnamese; now and then a line still breaks differently. The
  main font starts loading with the page.
- `cadenza open` and the text inside a `.cadenza` file show a report's figures: tables, key numbers, checklists and chart data
  print one line per row, and a change you gave with a key number is there too.
- A `.cadenza` file from 0.3.3 opens again if its sender's name holds a text direction mark, as Arabic and Hebrew names
  can. The mark is left out of the name shown.
- Hints for agents name what works: how to wait for an artifact they asked to open, how to ask without choices, the MCP
  argument for a new version, and that flags go after the command.
- The notification about a request to publish or send names the agent that asks, not the one that made the artifact.
- A review asks about the same version number as the tab over the artifact, also after a question in between.
- Undo after **Don't allow** on a request to publish or send reaches the agent that waits: it hears a no only after 10
  seconds. If you press Undo later than that, the web and phone apps say that the agent may have heard the no already.
- Web: the line under an artifact's title counts versions like the tabs, without the questions between them.
- Web and phone: **Show all** opens the text of an answered question that is cut to two lines. On the web, long links in a
  question wrap.
- An agent that shares an artifact again gets the public link that already shows it, instead of asking you a second time.
  When a send needs your handle or a public source first, the agent is told to ask you to set it.
- `cadenza ask --about` shows `--why`, `--if-yes` and `--if-no` under the question instead of dropping them.
- `install.sh` and `install.ps1` keep a cadenza that is newer than the latest release. `CADENZA_VERSION` still installs any version.
- `cadenza wait` keeps waiting for about five minutes while the server restarts, also behind a proxy that answers 502, 503 or
  504, when only picking up the answer fails, and when it starts during the restart. It doesn't download an answer's
  files again that it has saved.
- Web: a post with several files keeps the file you were reading when it changes between one at a time and one under the
  other.
- A log you scrolled keeps the lines you read when its width changes.
- A comparison shows both names, "Before" and "After", as small tags on its pictures.
- Phone: the saved library no longer disappears when two saves meet; the last good copy stays until the new one is
  in place.
- Phone and web: a request that gets no answer ends after a while and says so, instead of staying on "Loading…",
  "Uploading" or "Checking…". A change that got no answer may have gone through, and the message says that too.
- Phone and web: a canvas opened without a connection shows its text by itself once the connection is back.
- Phone: canvas drafts stay in the library without a connection, and what is only on the phone says
  **not saved yet**. On the web too, the drafts are listed again by themselves once the connection is back.
- Phone: a filter hides canvas drafts, and a search shows only those whose title matches.
- Phone: switching between light and dark no longer leaves an open artifact empty, and keeps your place.
- Library: opening a page no longer reads the content of every copy you accepted.
- Library: a search finds, and counts, copies you accepted behind more than 1,000 newer ones.
- Settings → Clients in the web app follows what another tab or phone approves or removes, and removing a phone that is
  already gone takes it off the list instead of showing an error, on the phone too.
- Web: **Add a passkey** and the notice that agents can make public links lie in a corner over the library instead of
  pushing the page down. **Add a passkey** waits while you read, write or answer.
- Server: asking a question, an agent's inbox and a page of the library no longer read every question you ever got.
- Server: an agent's inbox no longer reads each artifact of its replies on its own, and a post no longer reads all the
  questions of its artifact.
- Server: the access panel of an artifact no longer goes through every agent session on the server.
- Server: an agent's empty inbox looks for what another session left unread only when something is left.
- Web: on a narrow screen the library writes out "Shared with you", and what waits sits right under its heading.

## v0.3.4

### Added

- A video in an artifact has a **Download** button, also on the phone and on shared pages, and plays inside a canvas's
  text ([#469](https://github.com/mutex-solutions/cadenza/issues/469)).
- Phone: when a server you use needs a newer app (`CADENZA_MIN_APP_VERSION`), the library says **Update Cadenza**. You
  can dismiss it until the app starts again, and nothing is blocked.
- The container images are signed. [How to check a signature](SECURITY.md#verify-a-container-image) before you run an
  image.

### Changed

- Phone: a fix can now reach every store build of the same minor version over the air, so most fixes need no update from
  the store. The version in Settings names both, for example `0.3.5, on 0.3.3`.
- The Latest release, the `latest` images and the Homebrew formulas follow only the newest stable release. A release
  candidate or a fix for an older version no longer moves them.
- CLI: without `--json`, warnings of `cadenza post` are printed on stderr.
- **A server that holds copies now permanently deletes the content of removed ones.** 7 days after a public link is
  removed or a copy is taken back, its text goes, and its files that nothing else uses. **This includes copies removed
  before the upgrade: deleting those older than 7 days begins when the new version starts, and only a backup can bring
  them back.** The server works on these for about a minute every hour, so a server with thousands of removed copies can
  need several days. A copy stays while a report about it is open or an admin can still undo its takedown. That it existed
  and was removed stays on record.
- Setting up a new server in Public mode always asks for the setup token from the server's log. `cadenza-server address`
  shows it too. A Local server's own computer still needs none.
- One account can hold 200 live streams and waits open at once. Past that the server says when to try again, and
  `cadenza wait` asks again by itself.
- Sign-ups from the phone app: one address can start 5 of the server's 30 an hour. Behind a reverse proxy, name it in
  `CADENZA_TRUSTED_PROXIES`, or all visitors share one address's 5. The log says when the hour's 30 are used, and
  `/metrics` counts the refused ones in `cadenza_app_signups_refused_total`. It also says, once an hour, when an
  address used its 5, and counts those in `cadenza_app_signups_refused_address_total`.
- A report about a copy an admin sent is opened and decided by another admin, if the server has one.
- Pictures and video in artifacts load only from your server, its file store and the servers you added, also in Local
  mode and on the phone. A picture linked from another website no longer loads; attach it instead. The web app keeps the
  addresses of the servers you added in a cookie for this, which `PRIVACY.md` describes.
- What you see of a copy you sent (Pending, Sent, Opened) no longer goes back after the person changes their settings.
- **Remove the page** on a report says that a copy someone already saved to their library stays, and the report names the
  version it shows.
- Names of people and of `.cadenza` senders are plain text on one line. Names saved earlier are shown that way too.

### Fixed

- CLI: `cadenza post` checks every text file for secrets, such as logs, CSV, JSON and code. These files are uploaded as
  they are, so it warns you instead of hiding anything.
- CLI: secrets in template data are hidden in quoted values too.
- CLI: control characters in titles, replies and messages are replaced when printed in the terminal. `--json` output
  is unchanged.
- Web and phone: an answer that reached the server no longer also shows as “Not sent” when the connection drops.
- Answer again to an agent session that has ended says so and points to a comment, instead of "Correction sent". A
  correction still waiting when its session ends says "Not picked up: the agent's session has ended".
- Publishing a canvas from an editor opened before a newer version was published elsewhere no longer replaces that version
  without a word: Publish stops once and says so, on the web and the phone, also when the draft is opened on another
  device. Press Publish again to add your text as the next version. It needs both the server and the app updated; a
  draft saved before the update is still published without the stop.
- Phone: discarding a draft of a published canvas closes the editor and returns to the published canvas.
- If Delete stops while removing copies, the web and phone apps say which copies were removed and which source stopped the delete. The artifact stays.
- The push relay limits each phone on its own, so a burst to one phone no longer holds back notifications to the
  others on the same server.
- Building your own Android app with EAS works without the `CADENZA_UPLOAD_*` variables; EAS signs it with the key it
  manages.
- iOS: the privacy manifests of the app and its share extension declare the storage they share.
- Phone app updates: images and fonts in an over-the-air update are listed under the name the app looks them up by.
- Account imports and opening `.cadenza` files with attachments now work with RustFS and other S3 storage over HTTP.
  Deleted files leave storage sooner, and one that can't be deleted no longer holds up the rest.
- Reporting the same copy again while the first report is open adds no second report, unless the copy has changed.
- The phone app's update service tells caches not to keep error answers.
- Phone: signed out of every source, the library says so and offers Sign in, instead of "Nothing here yet".
- Phone: a source's Settings always show Notifications. When its server can't send to phones they say to ask its
  owner, and quiet hours, private titles and which kinds notify can still be changed.
- Web: an artifact, dialog or diagram first opened while the server is down shows up by itself once it answers again, and
  what you typed meanwhile stays.
- Web: in Safari, what you opened while a proxy's page answered in the server's place opens once the server is back,
  instead of asking for a reload that didn't help.
- Sharing: an older version keeps its title in a `.cadenza` file. The message after Remove in People refers only to the
  copy you took back. Connecting a server explains that it can publish public copies and send copies to people under your name.
- Phone and web screen readers and web tooltips say “new activity” for marked library rows when the app can't confirm a
  change since you opened it.
- Web: Notifications in Settings no longer shows its heading twice for a moment.
- Web: long titles and large Settings choices wrap, keyboard focus stays in view after Undo, and answer shortcuts are easier to read.
- Web and phone: use Tab and the arrow keys to read every column of a wide table.
- A file downloads under the name it has in the artifact, reply or copy you are reading, also when the same file was
  added elsewhere under another name.
- Sending a copy to a second address of someone who already has that version no longer notifies them again.
- The link of a page that was taken down resolves as not found.
- Files kept in AWS S3 without `CADENZA_S3_ENDPOINT` load in the web app.
- Renaming a canvas also renames its waiting draft if the titles match, so publishing the draft keeps the new name.

### Security

- Server and CLI: `golang.org/x/net` 0.64.0 fixes CVE-2026-97044 and CVE-2026-97047. Cadenza did not call the affected
  code, but scanners reported the server image.

## v0.3.3

### Added

- Phone: report a copy someone sent you, also after you accepted it, from its menu in the library or below its
  title. The admins get your reason with its title, text and file names; it stays and nobody is blocked.
- Phone: the privacy policy opens from the welcome screen and from Settings → About. The policy now covers app
  updates, videos and files, sound in videos, email addresses and a private contact.

### Changed

- **The phone app has a new app id, so it installs as a new app** beside the old one. In the old app, send or copy
  anything you haven't sent, note your servers' addresses, sign out of each and delete the app. Then install the new
  one and sign in again. With both installed, a share or a `cadenza://` link can open the wrong one. If your own
  server names the official app in `CADENZA_ANDROID_APP_ID` or `CADENZA_APPLE_APP_ID`, change it to
  `solutions.mutex.cadenza` (for Apple, with the team id in front).

### Fixed

- The push relay no longer keeps trying an iPhone that still has the app under its old id.
- A phone app you build yourself no longer takes the official app's updates.
- Rolling the phone app back to an earlier update names one platform, and refuses before changing anything.
### Security

- Self-hosting: the SQLite database file can no longer be read by other accounts of the computer.
- Self-hosting: `deploy/docker-compose.yml` no longer carries a storage secret of its own; it asks for `S3_SECRET_KEY` in
  `.env`. If you run it with the old `change-me-to-a-long-secret`, choose a new one now.
- The server warns at start when its public address has no HTTPS.
- The Docker guides say how to name your reverse proxy in `CADENZA_TRUSTED_PROXIES`, so visitors don't share one rate
  limit. `SECURITY.md` says which working secrets a backup holds.
- The server image is built from base images pinned by digest.

## v0.3.2

### Added

- Opening a `.cadenza` file of an artifact you already have says so, and offers Open and Add anyway. Files opened
  before this version are not recognised; your own originals are.
- A copy saved from another source names that source and says "original now v5" or "original no longer available",
  with Open original. Copies saved before this version don't say it.
- Phone: an artifact opened from a file says who sent it, as on the web.
- **Answer again.** Once the agent has your answer you can send a new one, on the web and the phone. The agent gets it
  marked as a correction, and a review's verdict changes with it while that version is the latest.
- **Ask for changes on a part.** Pick the block or file that should change: it gets a numbered pin in the document,
  and the agent is told which part you mean.
- The canvas editor says how many agent sessions can read what you publish.
- **Agents say why they want to publish or send.** `cadenza share --reason "…"` (and `reason` on the MCP tool) shows
  on the request, on the web and the phone, marked as the agent's own words and not checked. It is never in a
  notification.
- Don't allow on a publish or send request has Undo. Allow has none, since the copy is out; Share removes it.
- **Undo after Delete**, on the web and the phone. The artifact comes back with its versions, answers, star and draft.
  Agents get back only the access that still holds: not a revoked session's, not a removed CLI's.
- Delete can also remove the copies you published or sent ("Also remove the copies", off by default). Undo doesn't
  bring removed copies back.
- **OpenCode and DeepSeek Harness.** `cadenza setup` writes the guide for both. DeepSeek Harness names its session by
  itself; OpenCode doesn't, so where OpenCode is set up `cadenza setup` also installs a small plugin that does
  (`plugins/cadenza.js` in OpenCode's config folder). Quit OpenCode and start it again afterwards;
  the first start takes a minute or two while OpenCode gets its plugin package.
- **Docker: a file for your own settings.** Put your ports, mail and other changes in `compose.override.yml` beside the
  stack. `up.sh` and the installer use it, and updates never touch it.

### Fixed

- Phone (Android): a file shared from the Files app is uploaded whole and under its own name. Before, some were stored
  as the words "File not found". A file the phone can't read is never uploaded, and the app says so.
- Phone (Android): sharing a `.txt` file opens the upload sheet with the file.
- Phone (Android): a link or a share that once opened the app doesn't open again after the system stopped the app.
- Phone: the upload sheet asks again when it couldn't list your computers.
- Phone: after a start without a connection, share requests load by themselves once the server is back.
- Phone, offline: an artifact you opened stays read, no computer is called online, and an artifact that isn't saved shows
  its title and says so.
- Phone: an artifact someone sent you opens in the app. Before, it opened a browser page that asked you to sign in and led
  back to the app.
- Phone: the menu inside a starred artifact says Unstar.
- Phone: with the keyboard up, the library and an artifact end above it, so Send can always be scrolled to, and a message
  with Undo shows above the keyboard.
- Phone: when the server can't send notifications to phones, Settings says to ask its owner, on Android too. It no
  longer says "Coming soon".
- Phone: the library says it is loading after a start, instead of "Library 0" and an empty page.
- Phone (Android): changing the system's text size keeps you where you were.
- Phone: rows under Shared with you say who sent them, and allowing an agent to read names the computer you allowed.
- An answer no longer says "Not picked up yet" after the agent read it in its inbox.
- Phone (Android): tapping a notification opens its own artifact after the system stopped the app, and the app icon no
  longer reopens an old one.
- A posted `.txt` file keeps its line breaks.
- Folding a group in the library folds it for that source only.
- Phone: the text boxes of a canvas appear once its draft is there. Before, a box could stay empty, and typing in it
  replaced the draft.
- The web page of an artifact sent to you has a Sign in link when you are signed out, and opens the artifact afterwards.
- A changed answer goes to the session that got the first one, even when another session has taken over the artifact.
- Taking an answer back changes the artifact's status only if nothing else changed it since. An OK never comes back by
  guesswork.
- A question that is refused, because you had just answered the one it replaces, no longer leaves a new version behind.
- `cadenza wait` stops at its deadline, also when an answer is taken back meanwhile.
- What you are writing stays with the version and question you started it on, on the web and the phone. When a new
  version arrives the page waits for you; if it can't be sent any more, a "Not sent" card keeps your words to copy.
- An answered card shows its question, and Answer again says which one it corrects.
- Parts with the same name say which attachment they are.
- **One canvas open in two places.** When the draft was changed elsewhere, or the canvas has another draft by now, the
  editor on the web and the phone doesn't save over it, publish or discard it. It asks: Keep both, Use this text or Use
  the other text. Update all your open tabs and phones: an app or a tab from before this version doesn't ask. Its text
  is saved and the other text becomes a draft of its own in the library, but its Discard draft still discards what is
  there.
- When the draft you are editing, or its canvas, was published, discarded or deleted elsewhere, your text is saved as a
  new draft and Publish stops once. It says whether your text is now a new canvas and how many agent sessions can read
  it. Press Publish again to go on.
- An app or a tab from before this version publishes only text the server knows it saved last. After a change elsewhere
  or a server restart it shows an error instead; pressing Publish again saves your text and publishes it. Two old tabs
  in one browser count as one.
- A canvas draft whose save got no answer is saved again without a second draft, and never into another draft that has
  the same text. With a server from before this version, a new canvas can get a second draft.
- A draft that comes back with an account import is a new draft: a tab still open on the old one can't save over it.
- Canvas text that could not be saved is still there when you open the canvas again, now on the phone too, until you
  close the app. The phone also saves when you go back or leave the app right after typing, and no longer says "Draft
  saved" when it wasn't.
- Web: when you reload or close the tab before your last words in a canvas are saved, the browser asks first, and they
  are sent to be saved. Stay until it says "Draft saved" to be sure.
- Code and diffs on a narrow screen: the line numbers take only the width they need, so the code shows at once.
- Starred lists every starred artifact at once, up to 200, on the web and the phone. In a library of more than 50,
  older ones were missing until you scrolled down.
- Your answer names the files you sent with it.
- Web: an artifact opened while the server was down opens by itself once the server answers again.
- Web: Ask for changes and Comment still have your text, and the part you picked, after Esc.
- A picture that can't be drawn says so and offers its file.
- Web: a very long word in a title no longer runs out of its box, a message or a public page. Table headings sit over
  their numbers. A ⋯ menu near the window's lower edge opens upwards. The canvas toolbar keeps its place after a
  reload. Clear search is centred. Choosing the first password shows one problem at a time.
- When someone else signs in on the same browser or phone, nothing of the last person is left for them: Recently
  viewed, unsent canvases and answers, settings sync, share choices and notifications. On the web, the same person
  signing in again still finds their unsent text.
- `cadenza wait` and `cadenza open --wait` keep waiting when the server restarts. A share request nobody answered no
  longer ends with exit code 0.
- Two `cadenza ask` with the same text but other reasons, title or flags are two questions, and `cadenza post` with
  another notification title is a new post.
- `cadenza mcp`: `post` keeps `review` and `file_refs` when the same content was posted before, and takes a post of
  `file_refs` alone.
- `cadenza ask --replaces` shows the new `--why`, `--if-yes` and `--if-no` as a version of their own.
- Remove link says when the page may still be public, or was taken down by an admin who can restore it, and keeps the
  link listed so you can try again. In v0.3.1 it looked removed after its source disconnected this server, while the
  page stayed online.
- Web: one very long word in an agent's reason no longer makes the page scroll sideways.
- Removing a CLI closes the questions and the publish and send requests it left open. Nothing is answered or sent.
- Removing a CLI and answering it at the same moment both go through; with PostgreSQL one of them could fail. Taking
  back an answer, or Undo on a request, no longer brings back a question or request of a CLI that was removed.
- Deleting an artifact closes the requests to publish or send it. Undo of a Don't allow says when the artifact is gone.
- `cadenza logout` refuses flags and extra words instead of ignoring them and forgetting every server.
- `cadenza wait` on an id that does not exist ends with exit code 3, like `cadenza open` and `cadenza share`.
- `cadenza status` says when this computer was removed, outside an agent session too.
- The error for a revoked session says to start a new agent session, not to log in again.
- `--json` after `--` is part of the text. `cadenza ask` refuses a `--retry-id` that starts with `cli-` or `auto-`,
  which mark automatic ids.
- `cadenza-server serve --help` and `health --help` print help instead of running.
- `cadenza post notes.md` takes a text file of up to 100,000 characters, as a canvas does (it was 20,000), and beside
  other files a long one becomes its own part of the post. Agents on MCP get the same with the `note` template.
- A device you remove from notifications while one is being sent to it stays removed.
- Removing a CLI ends its agent sessions too, and a session starting at that moment gets no key.
- Deleting an account also deletes its synced settings, its sender name, the senders it accepted, which files it
  opened and where they came from.
- The page of content that was taken down offers a counter-notice only while one is accepted: not after one was sent,
  and not once the content is kept down for good.
- When two agent sessions ask for the same share, `cadenza wait` works for both. The second one got "not found".
- An agent that finishes, answers a reply or replaces a question no longer undoes a rename, archive or answer you made
  at the same moment.
- Docker: running the install script again keeps a stack file you edited. Your file stays in use, the new one is put
  beside it as `<name>.yml.new`, and the script says so. Before, your ports, mode or mail settings were replaced.
- `install-server.sh` no longer replaces a server or CLI with an older version, and its `--uninstall` says when there
  was nothing to uninstall. `cadenza-server upgrade --check` in a container no longer offers an older version.
- `install-server.sh --data-dir` with a relative path stores the full path. For a relative path stored before, commands
  such as `cadenza-server backup` open the data the service uses, and running the script again writes it in full. With
  no service they stop and ask for the full path.
- `cadenza upgrade` and the Docker scripts move from one pre-release to the next of the same version, such as rc.1 to
  rc.2, and never back.
- A server that listens on one address (`CADENZA_ADDR=100.64.0.7:8080`) prints that address, not `localhost`.
- `cadenza` ends with exit code 3 whenever what you named does not exist. `done`, `reply`, `post` and others used 1.
- `cadenza setup --remove` also takes out the plan-check hook it installed for Claude Code.
- `cadenza-server serve` and `health` refuse words they don't know instead of ignoring them.
- `cadenza-server open` says when you already have the artifact in a file; `--again` adds another copy.
- `cadenza-server` commands print their answer without the start-up log, and `backup`, `export` and `open` no longer
  make a data folder where there is no server.
- `cadenza` without `--json` prints lists as tables, times as dates and the text of a post instead of its JSON.
- Errors over MCP name the tool and its arguments, not `cadenza` commands and flags.
- Discarding a draft that was just published says the draft is gone, instead of reporting it discarded.
- The preview of a photo in a reply is stored, so the photo no longer opens without one.
- `cadenza share --to-person` on a Local server goes through the connected source when there is one. With none or
  several it says so at once, instead of failing after you allowed it; so does a Public server whose owner has no
  handle yet.
- A source that disconnected this server says so in Settings and Share once this server notices, comes last, and
  offers only Remove. Its copies no longer read "up to date". Two accounts on one source stay two entries.
- A canvas or upload of your own names you, not "owner", on the page of the person you sent it to.
- "A public link of yours was taken down" reaches the phone. The push relay refused that kind of notification; it now
  also delivers kinds newer than itself, with a neutral sentence.
- `cadenza ask --help` says `--about` takes a post id; `post` on `cadenza mcp` no longer points to a tool that is not
  there; a publish request names the agent the same in every place.
- When a deleted artifact is removed for good, a file it shares with anything else stays: also with something being
  published at that moment, and with an import that ends meanwhile. Before, such a file could be deleted while in use.
  A file that was just removed has to be uploaded again, and the error says so.
- A file only the draft of a deleted canvas had is removed with the canvas, and so is one only a filled template had.
- One deleted artifact that can't be removed for good no longer keeps the others: the server logs it and goes on. An
  artifact with tens of thousands of files can be removed too.
- When file storage deletes a file later than it was asked to and the file is in use again, the server notices at the
  next upload or post with that file and asks for it, unless storage has confirmed another delete of it since. Before,
  it took the file for stored.
- A copy you removed stays removed when an update of it was under way; the update says the copy was removed.
- Deleting an account while a photo is being added to a reply no longer fails, and files that storage could not delete
  then are deleted later.
- An account export lists your artifacts as they were at one moment, also when something changes while it runs, and then
  copies their files and checks each one. A file that is missing or damaged no longer keeps the rest from being
  imported: the page you download it from says how many there are, its `index.html` lists them, and the import leaves
  them out and says how many. That page can't tell whether your browser saved the export, so import it or open it, and
  check, before you delete the account. An export that stops halfway is a failed download, not a file that looks whole.
- An artifact with a template this server doesn't have keeps what it showed when its account moves to another server.
  One that already lost it is no longer exported to a `.cadenza` file that can't be opened: the export says why.
- Block and report on a share request emails the admins, as the public report form does, and counts in
  `cadenza_reports_open`. One person's reports cause at most five emails a minute; every report is still stored.
- Settings → People says where to send an artifact to someone, on the web and the phone. On the web, Your handle says
  that it is your own name, an email address typed there gets that explained, and Who can send to you shows its whole
  value.

## v0.3.1

Fixes from walking every guide against v0.3.0 on a self-hosted server, the web app, Android and iPhone.
Pre-release for early testers.

### Added

- **Read without a connection on the phone.** The library and the artifacts you opened are kept on the phone, with
  their pictures, charts, PDFs and downloads, under a line that says what is shown from the phone.
- **Change your account email** on the web and the phone, with resend and cancel.
- Phone: Unpublish for your own uploads and canvases, remove a CLI under Clients, a name for a single uploaded file,
  a pill when new artifacts arrive, and rows that show the file type, the size, the agent and who can read it.
- Notifications show the artifact's title when private titles are off, and the app badge counts what needs you
  across all your sources. The phone relay must run this version before a server sends titles.
- Library groups by Client (your phones, browsers and CLIs); uploads and canvases record where they came from.

### Fixed

- Docker: two Compose folders no longer share one stack and one data volume; the server prints and shows the
  address you can really open; first-time setup says when it needs the setup token; the team example is one file.
- Tapping a notification opens its artifact, also when the app was closed; one question gives one notification.
- An uploaded web page runs its own scripts in a sandboxed frame, and Esc only leaves full screen.
- Exporting an agent's artifact keeps its template, text and pictures, and exports the version shown.
- `cadenza share` tells the agent the answer through `cadenza wait` and asks once: a repeat gets the same request,
  the link already made, or your refusal.
- A public link can be removed after its source was disconnected or removed, and the delete dialog says when a
  public copy exists. The owner of a page that was taken down is told, by notice and by email.
- A revoked agent session stays revoked. An open library catches up after the server restarts.
- Signing in to another source from a plain `http://` address says why it can't, instead of doing nothing.
- Secrets files (`.env`, keys, `kubeconfig` and their variants) are refused by name on the phone, in the browser
  and on the server before anything is stored, also inside a `.cadenza` file.
- Quiet hours can be turned on from every time zone a browser reports: the server carries its own time zone data.
- Web: the back arrow returns to the place you left, keys reach draft rows, Needs you counts every source, the
  line under the title names the version shown, and the canvas Preview draws tables and headings as published.
- Settings: People lists who you sent to, a source no longer lists itself, renaming a computer refuses a name in
  use, an approved browser appears without a reload, and removing a CLI says its open requests close.
- A CLI on a second computer can post a file another computer already uploaded; Don't allow stays refused; a file
  named like a picture that is not one gets a clear message; `install-server.sh --cli` installs the CLI.

## v0.3.0

Pre-release for early testers: a new Share, one Clients list, keyboard control, settings sync you choose, and
servers that update themselves. Built from the first round of real-use feedback.

### Added

- **Share asks where the link should live** and shows one card per link: the private link on your source, or a public
  link on Cadenza Hosted or another public source you connect from the dialog. It opens on the place you used last.
- **Keyboard control everywhere** on the web: vim-style keys to move, scroll, jump between sections, open, star,
  comment, answer, switch versions, share and search. `?` lists them all.
- **Recently viewed**, seen marks, and "Open in Cadenza" on public pages.
- **Approve a new phone or browser by code** on Public servers, and rename a connected server.
- **Settings sync**: choose the source your settings sync through (including Cadenza Hosted), and set up sync and public
  links when you add a source.
- **Updating**: `cadenza-server upgrade`; the installers update an existing install in place; `./up.sh update` for the
  Compose stacks; Compose stacks ship as a release file, so Docker needs no clone. `cadenza upgrade` from 0.2.8–0.2.11
  works again.
- `install-server.sh` installs the CLI and pairs it with the server on the same computer, and takes `--port`.
- Settings has a rail of sections; LAN discovery shows in Settings and the logs read more easily.

### Changed

- One **Clients** list with Phones, Browsers and CLIs; plainer names everywhere ("artifact", "source", "Cadenza Hosted";
  `cadenza artifacts` replaces `cadenza threads`, which still runs). Version tabs have titles.
- Onboarding ends with the addresses, leads with the sign-in that works and gives the exact pair command.
- Uploads start only after Done, to the chosen source. RustFS Compose stacks set their CORS rule themselves.
- Accessibility: every seeded screen passes axe at phone and desktop widths, light and dark.

### Fixed

- Every P0, P1 and P2 from the web and phone QA passes (narrow phone layouts, sharing, attachment previews, library
  controls, settings), a star lost after a comment, tabs opened before a deploy, and HTML fragment links in the viewer.

### Security

- Account imports are bounded, test notifications limited, OTA manifests tied to their platform, CLI downloads capped,
  `security.txt` served; turning Cadenza Hosted off is enforced on the server.

## v0.2.11

Cadenza Hosted on one address, and phone apps that update themselves.

### Added

- Over-the-air updates for the phone apps. Store builds from 0.2.11 check `https://updates.mutex.solutions` on
  launch and apply a newer signed update on the next start; updates need the same app version and our signature.
  `cadenza-updates` serves and publishes them (docs/maintainers/ota-updates.md).

### Changed

- Cadenza Hosted is one origin, `https://cadenza.mutex.solutions`, for the web app, the API and public links. The
  phone and web apps call it there; `cadenza-api.mutex.solutions` is gone, so phone apps before 0.2.11 can't sign
  in to Hosted. The Cloudflare Pages deploy is removed.

## v0.2.10

Polish from a walkthrough of the v0.2.9 guides. No breaking changes.

### Added

- `note`, a built-in template for text on its own. `cadenza post digest.md` with only text files posts a note
  instead of refusing.

### Fixed

- Connecting a source checks the address: a private (LAN) address says so, a typo says it isn't a web address.
- The startup banner shows the setup token until the server is set up.
- CLI links built on `localhost` (no `CADENZA_PUBLIC_URL`) point at the address the CLI reached the server on.
- Wording: Clients, CLIs, `cadenza upgrade`, and Settings → Server admin → Server for the mode.
- Settings → Clients lists phones and browsers waiting for approval, with their code in full, and this browser.
- The welcome on your own server starts with Pair a CLI, and never offers Cadenza Hosted with `CADENZA_HOSTED=off`.
- Versions are called versions everywhere (never rounds). A synced text size applies at once. Stopping settings
  sync asks first and says what happens on other devices.
- An archived artifact says so on its page, with Restore.
- The Android e2e runs its flow once more when the CI emulator drops off.

## v0.2.9 (round 1 of real use)

From the owner's first week of real use (notes in the context repo). **Breaking:** the API moved under `/api`;
update every CLI (`cadenza upgrade`) and phone app with the server. Full notes:
[docs/release-notes/v0.2.9.md](docs/release-notes/v0.2.9.md).

### Changed

- The API is under `/api/v1` and MCP under `/api/mcp`; old `/v1` and `/mcp` calls answer `426` with "update".
- A server picks a free port (20000–32767) on first run and keeps it in `<data>/server.json`; `CADENZA_ADDR` still
  chooses one.
- The CLI prints readable text for people; agents add `--json` or set `CADENZA_OUTPUT=json`.
- New work is a new artifact; `--artifact <id>` adds a version (replacing `--thread`). A question on its own is a
  decision version and needs `--why`, `--if-yes` and `--if-no`. Answers stay on their own version.
- Names: **Sources** are the servers your apps use; **Clients** are the phones, browsers and CLIs with access to
  one (Pair a CLI); share hosts are under **Sharing**.

### Added

- Connect a server to Cadenza Hosted, or any Public server, by confirming a code: no host keys to copy.
  `CADENZA_HOSTED=off` hides Cadenza Hosted.
- Public links on a Public server itself, so someone who only uses Hosted can share.
- Settings sync, off until turned on: appearance (web and phone) and the list of sources (phone), through a source
  you choose. Sign-ins never sync.
- The server's addresses and a QR code in the startup banner and in Settings → Clients → Connect a phone or browser.
- mDNS discovery (`_cadenza._tcp`): Android and iPhone find the server on the same Wi-Fi; the iPhone no longer needs
  Apple's multicast entitlement.
- `install-server.sh`, Docker Compose stacks (SQLite or Postgres, with or without RustFS) and a Homebrew formula.
- Built-in templates `code` and `decision`; Archived in the library menu; app icons.

### Fixed

- "Wants your OK" stayed after answering; a retried phone left several pending approvals; sharing a question-only
  artifact gave a raw error.
- The app badge now follows what needs you; the delivery log refreshes; one test push arrives once.
- Android discovery binds to Wi-Fi, also probes the subnet broadcast, and says when it can't send.

## v0.2 (unreleased pre-release; version v0.2.4)

Everything since v0.1.7, in development on `main` for the v0.2 line. The latest release tag is **v0.1.7**;
v0.2.0–v0.2.3 are development milestones, not tagged releases, and the v0.2.4 tag is created from `main` by the
release process when the release is ready.

### Added

- Access levels, per-artifact rules, Hidden, grants, access requests and review (`cadenza open`, `list`, `--review`)
  (#41, #48).
- New agent command names and the `cadenza setup` skill install, `setup --check` and `setup --plan-check`;
  checksum-verified `cadenza upgrade` (#23, #29, #42).
- Paged library with filters, search, counts, stars and sort groups (#44).
- Owner uploads and canvases with drafts, versions, rename, unpublish and delete (#59 and follow-ups).
- Deletion and retention: deleted artifacts purged after 7 days, archived retention at 30 or 90 days (#64).
- A new web app: full-page library, sidebar, Terminal themes, keyboard and screen-reader support, `/a/<id>` links
  with `/t/<id>` redirects (#54, #57, #60, #68).
- Local mode device approval from a trusted device or `cadenza-server device` (#62).
- Public mode: accounts and roles, invites, quotas, SMTP email, per-account export and import (#63). Export/import
  carries artifacts, files, versions, rules, grants, drafts and access/retention settings (import replaces the
  destination's access level and retention); it excludes contacts, blocks, share hosts, host keys, copy references,
  invites and notification settings (issue #81).
- Sign-in: passkeys, emailed 6-digit codes (with a link for the browser that asked) to verified addresses, recovery codes,
  company SSO through OpenID Connect, signed-in devices, security log and rotating app refresh tokens (#68, #120).
  Sign-in and setup links emailed before the upgrade to v0.2.6 stop working: ask for a new email.
- Share hosts, host keys, public copies at `/p/`, sending to people with consent at `/s/`, share invites,
  contacts, blocks and agent `hosts` / `share` commands (#80).
- Signed `.cadenza` files: export and read-only open in the app and with `cadenza-server export` / `open` (#66).
- Notification settings, quiet hours, private titles, badge counts, server-side UnifiedPush provider support
  (not registered by the shipped apps) and the push relay for configured official phone builds; the relay service
  lives in `client/services/relay` (#78, #79).
- iOS and Android phone apps from one codebase: multiple servers, shared viewer, answers with photos, links,
  device approval, sharing and notification settings; the release APK has no Firebase client configuration so
  push is off in it until built with your own Firebase/Expo project (#53, #60, #101).
- Operations: `cadenza-server backup` / `restore` on SQLite and Postgres, `/healthz`, `/metrics`, request logs
  with request ids, JSON logs (#42).
- Hosted deployment tooling (not launched): split web/API hosts, preflight, API then web deploy, rollback by tag,
  and legal/report/counter-notice pages; legal texts remain drafts and the launch checklist is open (#57, #112).
- Report and counter-notice forms at `/report` and `/report/counter`; terms acceptance at first-run setup (#57).

### Changed

- Reading follows the access level; file links are signed per readable thread and live 5 minutes; writing stays
  with the holding session with takeover after 10 idle minutes (#41).
- SQLite load tuning: one queued writer, read pool, background checkpoints and written limits (#39).
- One server per database; a second server refuses to start (#32).
- Layered server architecture with wire wiring; TypeScript workspace split into `app-transport` and `app-state`
  (#69, #72, #73, #77).
- Bundled Geist Mono on the phone app; monospace stacks use system fonts (#73).
- CI selects only the areas a change touches; bundle budgets, server benchmarks and three-mode test stacks
  (#25, #28, #30, #34, #75).
- Release tags are verified against `main` and green CI before building; Android releases attach only to an
  existing release; hosted deploys run through the `hosted` environment (#112).

### Fixed

- Security and correctness fixes across review rounds: owner/admin guards, SSO leaver checks and session caps,
  upload proof before a file becomes an account's, email verification before shares route to an address, owner
  queries and per-account signing keys, SSRF guards for Web Push, UnifiedPush, SSO and share hosts, per-account
  notification queues with per-send timeouts, split-origin CSRF, pairing-code rate limits, stream sign-in
  re-checks, import memory and quota limits, publish and import races, Postgres writer lock loss (#80, #82, #86,
  #106, #107, #108, #109, #110, #114, #115, #116, #118, #119, #121, #123).
- Test and flakiness fixes across Go, web and phone flows; mobile Maestro flows for the test guide (#101, #105,
  #111, #128).

### Known limits

- Account invite sign-up acceptance is not wired in the web app; add accounts through company SSO.
- Account deletion is not implemented in the app yet.
- Setting an account email and per-account quotas are API calls; server defaults are environment variables.
- Account export/import excludes contacts, blocks, share hosts, host keys, copy references, invites and
  notification settings, and import replaces the destination's access-level and retention settings; import into an
  empty account (issue #81).
- The server container image is `linux/amd64` only; the server binary covers linux/darwin amd64/arm64.
- Phone apps are tested on the Android emulator only; iOS builds for the simulator. The release APK has no
  Firebase client configuration, so push notifications are off in it until built with your own Firebase project;
  the shipped apps do not register a UnifiedPush distributor.
- The hosted service at cadenza.mutex.solutions is not launched; legal texts are drafts and the launch checklist
  is open.
- Release artefacts are checksum-verified but not signed (#43).
