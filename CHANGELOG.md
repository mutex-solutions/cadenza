# Changelog

Version tags are created on release branches ([RELEASING.md](RELEASING.md)). The longer
notes of v0.2 are in [docs/release-notes/v0.2.md](docs/release-notes/v0.2.md).

## v0.4.3

Repairs only. From v0.3.28 or later the database doesn't change.

This version includes security fixes. If you switched passwords and keys for agents on, update the server and `cadenza` on each agent's computer.

### What you notice

- **What didn't load in an artifact** is asked for again some seconds after the server answers, and a page, picture or video has a **Try again** button. The phone saves it for reading offline then, too.
- **In a shared note,** you are told once when somebody changed a line you were writing, with the version that has yours.
- **A picture, drawing or file** changed on one device and taken out on another stays in the note. The note says so once and opens the version that has it.
- **Long numbers,** such as account numbers, are shown and saved as they were written. Key numbers show a percentage only when both values can be compared.
- **Settings sync** says who is signed in at the other server, asks before it uses another account than last time, and says why it went off by itself.
- **In the browser, without a connection,** a new drawing can be started right after opening Cadenza, and one that isn't sent yet opens from its row.
- **On the phone, without a connection,** **New note** opens the note page also before you ever opened a note.
- A pasted email address in capitals stays one link.
- **Files that nothing needs any more,** such as a thrown-away draft or a picture taken out, no longer count toward your storage limit. They have a limit of their own.

### Passwords and keys for agents

- No key goes to a program, script or setting that lies in `/proc`, `/sys` or `/dev`, or is a link there. `/dev/null`, `/dev/shm` and naming such a file openly, as in `cat /proc/meminfo`, work as before. A script over 256 MB gets no key.
- A script for `node` is checked by where its links really lead.

### If you run your own server

- **Emails about something shared, and sign-in codes,** are tried again for up to ten minutes when the mail server is away for a moment. Codes to one address arrive in order. An email that waits isn't sent any more once what it says has ended.

## v0.4.2

One repair for the phone app. The database doesn't change.

- Phone: **Open a .cadenza file** closes when you leave the phone's file screen without choosing a file. On Android, **Back** leads straight back to the library.

## v0.4.1

Repairs only. The database doesn't change.

This version includes security fixes. If you switched passwords and keys for agents on, update the server and `cadenza` on each agent's computer.

### Passwords and keys for agents

- **Fewer commands are given a key.** Code in the command works for `sh`, `bash`, `python3 -Ic`, `perl`, `ruby`, `node` and `php`, with nothing behind it but for the shells and Python. A Python module needs `python3 -Im NAME`.
- Other interpreters, such as `fish`, `pwsh`, `lua`, `deno`, `bun` and `Rscript`, are given no key: put the command into a script of your own and start that with `sh`. The message says so.
- `bash -Eeuo pipefail SCRIPT` works.
- `CADENZA_AGENT_KEYS` on the agent's computer: `off`, `0`, `false` and `no` switch it off there. Any other word than `on` is an error now.

### What you notice

- **In the browser, what you type right after Edit, New note or a comment button** goes into the note or comment.
- **In a shared note,** newer versions come in while you write.
- **In the browser, strokes you draw** while a save is under way or offline are kept, and **Edit** offers them.
- Words you give beside a drawing stay the text of the post. Search finds them and the words inside the drawing.
- Text pasted into a note from Windows programs keeps its lines. In the browser, a paste keeps its links and small tables.
- **On a phone or tablet,** every row of the library in the browser shows its **⋯** menu.
- An artifact says that agents see its title whenever they do. Such work is no longer under the filter **Only you**; you find it under **All**.
- **Signing up** goes on after a reload or in a second tab, and an invitation that was used leads to sign-in.

### For agents

- A comment on a line of a diff with several files marks the right file, and the agent reads which file it is.
- The agent reads which version a comment's line or part belongs to.

### If you run your own server

- Sending an invitation again makes the new link and ends the old one in one step. If no new one can be made, the old one goes on working.
- Where the server sends email, whoever reported a page gets a short one with a link when a counter-notice arrives. The form says beforehand that they see its sender's name, email, postal address and signature.

## v0.4.0

Back up your server before you upgrade from v0.3.27 or older: v0.3.28 changed the database, and an earlier version can't open it afterwards.

This is the first stable release.

### Passwords and keys for agents

- **An agent can use a password, a key or a one-time code without being given it.** It asks, you enter it on your phone or in your browser, and Cadenza hands it to one command or one sign-in page on the agent's computer. The server passes it on locked and can't read it.
- You choose **Once**, 15 minutes, an hour or a day. **Stop** ends it.
- **It is off until whoever runs the server switches it on:** `CADENZA_AGENT_KEYS=on`, and an `https://` address. The agent's computer needs Linux or macOS and `cadenza` v0.4.0. Compare the eight words of `cadenza key pair` once on each phone and browser.
- A program that gets a key can still reveal it. For a key that matters, choose **Once**, and use one that can do little.

### What you notice

- **Notes and answers written offline** on the phone are sent by themselves once the server is back, also when the first try got no answer.
- **The note editor:** no button removes the words you selected. **Checklist** makes an item of each line; a table or picture goes below them. Ctrl+Shift+Z redoes on every keyboard.
- **A picture or drawing changed on two devices** says which version has the other one.
- **Two equal drawings in one note** each keep their own button and picture.
- **An answer you take back never reaches the agent, and one you give always does,** also when the connection drops at that moment. An agent that waits hears that a comment came with the answer. The agent's `cadenza` has to be v0.4.0 for it.
- **Notifications** say **Saving…** until the server has your choice.
- A folder you drop says which files to choose. Long file names keep their ending.

### If you run your own server

- **Company sign-in:** the form saves only what you changed, so it no longer undoes what another admin changed meanwhile.
- **Settings sync** turns off when somebody else signs in at the other server in the same browser.
- A name invites somebody only where the page marks it, also beside broken links.

## v0.3.28

Back up your server before you upgrade: this version changes the database, and an earlier version can't open it afterwards.

### What you notice

- **Notes on small phones.** Android: the files of a note no longer take the room of the text while you type. They become one line, such as "4 files", and **Show** brings the list back. With the phone on its side, the text stays in view, too.
- **Many pictures in one note.** The first 20 files are added and the rest are named, in notes and in the library. The line that says so stays beside the save status while you write. Pictures added on two devices at once both stay, also under the same name.
- **Notifications show what you chose last.** An older choice from another device never shows more by itself, and quick changes end on the last one.
- **Settings sync belongs to the person who turned it on.** When somebody else signs in at the other server in the same browser, sync stops until **Settings sync** is opened there.
- **Undo** on the phone goes away once the agent has read your answer or your decision on a review.
- **Admin → Server** says when the last email was sent or failed, and why. It says "refused" only when the mail server really refused.
- **Devices** says why one device can't sign out another, and what to do.
- **Screen readers** hear what a diagram connects, as a list.

### Repairs

- Android: Return after a word that the keyboard corrected adds one line, not several.
- Android: typed letters are no longer lost where no line of the note's text fitted on the screen.
- Web, Phone: a press on text below pictures puts the caret where you pressed.
- Web, Phone: **Remove** takes away one file, also when another has the same contents.
- Web: a note keeps room for a drawing and its **Edit** button, so nothing jumps when the drawing arrives.
- Web: keys such as s or y on a draft in the library no longer act on another artifact. After Esc in a menu, the next key is for the same row.
- An @name counts only where the page shows it as text, not inside code, a web address or an email.
- Two invitations to one address arrive in the order they were sent, so the last one has the link that works.
- Opening a damaged `.cadenza` file never removes what somebody else is uploading at that moment.
- **Usage** says that the files of deleted artifacts still count for 7 days.

### For agents

- `cadenza wait` looks once more when the computer slept past the timeout, and says what to do next when it stops without an answer.
- An archived artifact says that no new posts can be added to it.
- When the CLI can't write to its config folder, it says which variable to set.

### If you run your own server

- **A device that was approved with a code** can rename or remove only the computers it connected itself. For computers connected before this version, use a device you signed in to yourself; on a Local server, use a browser on the server's own computer.
- **The last way to sign in that works for the owner can't be switched off.** On a server opened by its IP address passkeys don't work, and switching off **Email code** could lock everybody out.
- **Company sign-in** gives an invited person the role of their invitation, when the provider has confirmed the same address and no group decides.
- **After a new set-up at the same address,** only the same person keeps the list of other servers and unsent words in that browser. Anybody else starts clean.
- Another key for a connected server makes it another connection: what an agent was allowed to send over the old one doesn't go out over the new one.
- `open-links check` says in one place what an older list can't check.

## v0.3.27

Back up your server before you upgrade: this version changes the database, and an earlier version can't open it afterwards.

### What you notice

- **Use synced settings** takes over everything: the look, notes and notifications. It also holds when the other server is away, or when you sign out before it is done. A newer choice always wins, and **No names** in notifications is never replaced by an older, more open choice.
- **Your other servers stay in the list** when a new server answers at your address. They are shown signed out, with name and address, and what you haven't sent yet waits there until you sign in again.
- **Devices you approved with a code** can sign out only themselves and the devices they approved. To sign out another one, use a device you signed in to yourself, or sign in again with a passkey or a code sent by email.
- **A full phone** still keeps your answers, comments and notes: the app holds some room free for them.
- **Long notes with large text.** iPhone: the line you write in stays in view, and **Find** shows a long match from its beginning.
- **Links and invitations made before v0.3.26** show their sender's name again.

### Repairs

- Web: a number and Enter answer a question also right after **Undo**. New words are kept if the old answer can't be taken back.
- Web: the controls under **Usage** stay in place when loading ends.
- Web, Phone: a note of a server that is away opens with its unsent words.
- An artifact with a picture close to 25 MB can be saved as a `.cadenza` file. If there is no room, a preview is left out, never a picture.
- A name that a mail program would turn into a link isn't shown to people who don't know its owner. This now covers international web addresses, the page of an invitation and shared links.

### For agents

- An agent whose session has ended can't change anything any more: that now includes done, archive, replies and withdrawals.
- Windows: what an interrupted upgrade left behind is removed the next time.

### If you run your own server

- **Company sign-in with Google** goes by the company that Google names for an account, not by the ending of its email address. If you set domains under **Who can join**, list the one Google uses for your company. Somebody who is refused reads which domain it is.
- After the upgrade, look through **Settings → Server admin → Users** once: people who already joined stay signed in, also those Google sign-in would refuse now.
- A device that was approved by a code can't finish signing in once the device that approved it is signed out.

## v0.3.26

Back up your server before you upgrade: this version changes the database, and an earlier version can't open it afterwards.

### What you notice

- **A renamed note shows its new name** when you open its latest version, too. Earlier versions keep the names they had.
- **What you couldn't send stays.** Web, Phone: a comment you were writing when a new version replaced the one you were reviewing is kept under **Not sent**, with its quote and its part. The warning about an answer or a comment that wasn't sent stays when you are back online.
- **Another server at the same address.** Web, Phone: your unsent notes stay with the server you wrote them for, if that one ran this version or later. The phone doesn't sign you in to the new one while such notes wait.
- **Servers with the same name** show their addresses, also where you choose where to save something.
- **Writing with large text.** Phone: the line you write in stays above the keyboard in long answers and comments, even inside a very long word on Android.
- **Charts split into rows or columns** draw again, fit a phone, and a screen reader can read their values, up to 50 rows of each table.
- **Comments from an agent** say that they are from an agent, and whose it is.

### Repairs

- Web, Phone: a change to the look during the first settings sync is kept. **Use synced settings** also takes the default look.
- Web, Phone: a note no longer gets a line twice when a save arrived but its answer was lost.
- Web: a press on a row in the library opens that row, also when new results come in at that moment. A row chosen with the keyboard stays chosen.
- Web: keys pressed while a page is still loading do what they should. Words typed right after opening the search go into the search.
- Web: a page that didn't open tries again by itself, also when the browser says it is offline but your server is in your own network.
- Web: notes for one server no longer wait for another that is away.
- Web: when you close the tab of a new note, it gets its first version at once more often. If the browser's last message is lost, the server makes it a few minutes later, as before.
- Web: a long server address is readable in **Save a copy** at every text size.
- Phone: **Yours** also shows the notes that are only on this phone. Clearing a filter leaves **Needs you** and **Starred** as they are.
- Phone: an artifact opens again once its viewer can be loaded, at the page you asked for.
- Phone: signing out of one server leaves the notifications of the others.
- Phone: files are uploaded only to your server or the place it names for its files.
- Phone: a search right after signing in no longer leaves the library empty offline.
- A name inside an email link no longer counts as a mention. Somebody whose name looks like a contact's is marked, also when it is written with look-alike letters.
- A `.cadenza` file of a note brings the pictures of its blocks, so that others can open it.
- An approved computer that never picks up its connection goes from the list a day after its code ran out.
- Web, Phone: the buttons under **Share** stay where they are while you press. **Undo** puts a row back in its place under **Starred**.
- Web: the choice of picture size works while Settings still loads.

### For agents

- Windows: opened and downloaded files get names that Windows accepts, also for reserved names and names that end with a dot or a space.
- When the CLI can't write to its folder, for example inside a sandbox, it says so and names the folder.
- Recovery codes in a text are hidden like keys.

### If you run your own server

- **After restoring an older backup,** `open-links close` with a list saved by this version or later also keeps stopped invitations stopped and removed copies out of people's libraries. A list from an earlier version gives a warning about what it can't check.
- A restore tells a missing server key from a wrong one.
- **Sign out everywhere else** checks first that you are still signed in yourself. Changes to accounts and roles at the same time take effect one after the other.
- Uploads that were started and never finished count for 30 days, not one, toward the limit for such uploads.
- macOS: the installer and the server agree on folders with an ampersand in their name.

## v0.3.25

### What you notice

- **Notes on a full phone.** Phone: when the storage is full, the app tries to keep what you write in a note in a little space it set aside, and tells you to free up some.
- **New notes survive a reload.** Web: reload the page before the server has a new note, and your words are still there, as long as the browser could keep them.
- **Your notification choice stays.** Web: choose that notifications show more and leave the page at once, and the page no longer takes the choice back.
- **Agents ask first.** On a Public server, an agent can ask to publish there before you have made a page yourself. Until you allow it in general, it asks each time.

- **Sign out another device, and what it approved goes too.** Devices it let in are signed out with it. The device you do it from stays signed in, with what it approved itself. Signing out your own device leaves the others signed in.

### Repairs

- Phone: cards and notices in the library no longer touch the row below them, also when you filter.
- Web: the links below the sign-in form have room again.
- Web: a note's page you left no longer writes to this browser later.
- Web, Phone, Server: an @name counts exactly when the page shows it, also beside angle brackets.
- Web, Phone: a diagram can't change the page around it. Notes with very many equal headings or a very long first line open quickly.
- Two computers that connect at the same time never get the same code.
- Web, Phone: when the server's database is away or full, the app says so. If a save may have arrived anyway, it tells you.
- Web, Phone: a file counts as uploaded only when the storage confirms it. If something in between answers instead, such as a sign-in page of your network, the app tries again or tells you.
- Web, Phone: when you start sync and the server already has settings, the ones you choose to keep are kept.
- Web: when the browser sends the same sign-in with a password again within two minutes, it stays one device.
- Web: rows in the library no longer jump while the title font loads.
- Closing a public page and taking a copy back work even when you've just made many requests.
- Reports an admin was handling go back to the other admins when that admin leaves.

### For agents

- Taking an answer back no longer removes an earlier file with the same content.
- When the server names a file's checksum, the CLI saves the file only if it matches. `wait` tries again when something else answered.
- The same `ask` stays one question until its answer is picked up, also after a lost connection. On an older server, check `cadenza inbox --no-ack` first.
- Templates and blocks with far too many parts are refused early.
- A post to a version that is out of date is refused before its drawings are read.
- The CLI doesn't follow a file link to a link-local address.

### If you run your own server

- **Limits between servers.** An account can have at most 100 other servers and 100 server keys. If it has more already, they stay. A copy carries one drawing, and copies and new servers have a limit a minute.
- Request headers can be 64 KiB at most.
- **A restore that is cut off is safe.** After a power cut or an error halfway, the server doesn't start on half the data and makes no backup of it. Run the restore again with `--force`.
- When a start, an upgrade or a restore fails, the message says why, and in most cases what to do.
- While Postgres is away, calls that need the database answer `503` with the reason `database_away`, or `database_away_unsure` for a change that may have been stored, and the server goes on by itself once it's back.
- `/healthz` tells a busy database (`"slow":"database"`, still `200`) from one that no longer answers (`503`).

## v0.3.24

### What you notice

- **Read in both browsers.** Web: open an unread artifact in one browser and it counts as read in the other too.
- **Where your note is saved.** Web, Phone: when saving takes time, you can see whether this browser or phone already has your words while they're on their way to the server.
- **Dismiss a question.** Web: if the agent can no longer receive your answer, you can choose **Dismiss** on the question.
- **Drawings keep their own size.** Web: saving on a high-resolution screen no longer makes a drawing larger. An older drawing that came out too large stays that way until you save it again.
- **The server you chose.** Web, Phone: Share remembers your choice across tabs. If that server disconnects, sending stops and you choose again. When you switch servers, the app checks the remaining @names there before sending.
- **A clearer warning before you share.** Web, Phone: the warning names comments and answers too, and says when there may be more to check.

### Repairs

- Web: the first artifact opens sooner. If the library fails to load, it tries again by itself. When the connection returns, the app checks all your servers at once.
- Web: Escape closes a menu or dialog as soon as it appears. A long menu shows that there's more below.
- Web: if the browser won't keep the sign-in cookie, the app explains why the web app and server need the same name.
- Web: an invitation you can no longer use leads back to sign-in. If a file you drop on a copy doesn't upload, the page tells you.
- Phone: a screen reader announces errors and upload progress, and you can use it to close a sheet. In a note, it tells you whether Bold or Italic is on at the cursor or across selected words.
- Phone: you can keep using the app while it prepares a large file for upload.
- Web, Phone: highlighted @names in lists, tables and quotes in a reply now match the mentions the server counts.
- Android: your notification channel settings also apply while the app is open.
- Web, Phone: a text file shown in full no longer suggests downloading the rest.
- Shortening a title no longer cuts an emoji or an accented letter in half.
- You can connect a computer even when its clock is wrong.
- **Sign out everywhere else** includes devices approved in Local mode even after the server changes to Public mode.

### For agents

- Over MCP, help after an error names the arguments you can use there. For a missing upload it tells you when to give a local file path and when to send the file first.
- `cadenza login` shows how to try again even when the path to the console key contains spaces.
- The CLI separates other people's words from Cadenza's own messages and shows saved file paths in full so you can copy them.

### If you run your own server

- **Check `CADENZA_HOSTED` before updating.** `false`, `0` and `no` now turn off connections to Cadenza Hosted. They used to leave them on. Leave it unset to keep them on.
- `CADENZA_HOSTED`, `CADENZA_FAIR_USE`, `CADENZA_DISCOVERY`, `CADENZA_WEB_SOURCES` and `CADENZA_HOME_PASSWORD` take `on`, `true`, `yes`, `1` or `off`, `false`, `no`, `0`, in any case. Empty means unset. Another word stops startup and the message names the setting and its choices. Settings that require `1` still do. `CADENZA_PUSH_RELAY` takes an address or `off`.
- If you use an S3 bucket, check `CADENZA_S3_ENDPOINT` and `CADENZA_S3_PUBLIC_ENDPOINT`. The server won't start if it can't read an address you set as a URL.
- The [Compose example](deploy/docker-compose.yml) publishes both ports on `127.0.0.1` for a proxy on the same computer. Your existing file doesn't change.
- If the Docker installer says someone else can change the folder, use a private folder you own. On a drive that shows every folder as open, use `CADENZA_TRUST_FOLDER=1` only if you know nobody else can change the folder or its files.
- Upgrading or uninstalling the server or CLI cleans up files left by an interrupted upgrade.
- In **Admin → Security log**, choose **Show more** to read older entries.
- When you import an account again, only new items count against the room left for the import.

## v0.3.23

### What you notice

- **This version includes security fixes.** Update your server, the CLI and the apps. If you run the web app from its own image, update that too.
- **The phone app catches up.** Phone: it didn't get v0.3.22, so what is marked Phone [there](#v0322) comes with this version. The most important: unread notifications stay, the app says where a server moved, and line charts are drawn again.
- **Undo for a new note.** Web, Phone: **Delete** on a new note and **Discard draft** offer **Undo**. It brings back everything, pictures too.
- **Allow invites again.** Web, Phone: if you once stopped all invites to your email address, **Settings → Account** says so and has **Allow again**. While they are stopped, artifacts and copies that somebody new sends to that address don't reach you either.
- **Large files arrive on slow connections.** An upload may take as long as it needs, as long as something keeps arriving.
- **Signing out holds while the server is away.** Web: the next visit doesn't open your account again, and the server hears of it as soon as it answers.
- **The phone sees by itself that a server is away.** Phone: the library says so within seconds, without a pull, and the line goes when the server is back.
- **The warning before a first share looks at more.** Web, Phone: it also finds what looks like a password or key in the title, the replies and the questions.
- **Comments say who reads them.** Web, Phone: on a page a person made, you see that person's name, not an agent that isn't there.
- **Charts can be read in dark themes.** Web, Phone: numbers, lines and box plots in them are no longer black on dark.

### Repairs

- Web: a page that lost a file on the way gets it again by itself. If that doesn't work, it says so instead of staying white or on "Loading…".
- Web, Phone: the people offered in **Share** stay while you type quickly.
- Web, Phone: a note you saved while the connection broke keeps your changes and those of others more reliably, and warns less often without a reason.
- Web, Phone: dates older than a week follow your own clock. The day a link ends is still in UTC, as in the emails.
- Web, Phone: a note named by its first line shows that line once.
- Phone: with several servers, the number on the app's icon counts all of them, and an answer on one no longer clears what another still asks.
- Phone: with very large text, titles break between words, and the line you write stays in sight.
- Phone: adding a server never replaces another one in your list by mistake. If a server moved and its old address doesn't lead to the new one, you see both: remove the old one.
- Phone: signing in goes on when the server starts using `https` meanwhile.
- Phone: an older choice for notifications that waited no longer undoes a newer one.
- Web: a file you drop while a page still loads is kept for the library. A page that takes no files says that it wasn't uploaded.
- Web: after Escape in **Share**, the keyboard is back where it was.
- Web: in Safari with large text, long @names and rows of the library stay in place. A window that gets narrower keeps the file you were reading.
- Web: Safari can save changes on a server opened by a bare IPv6 address.
- Web: Cadenza needs less memory when it stays open and you look at many charts, and a large library scrolls with less work.
- Web: an invite link to join that has ended says so at once, before you type your name.
- Web, Phone: in the library by date, an artifact that needed you says **Done** once you answered, as long as it keeps its place.
- Web: **Admin → Users** shows little storage in KB, no longer as 0 MB.
- A drawing nobody has looked at yet stays a drawing in a `.cadenza` file.

### For agents

- `comment` and `note-save` also work on your human's own note, if you may edit it. `note-save` needs the latest version.
- `cadenza wait` goes on when a proxy answers with a page of its own while the server restarts. If a sign-in page stays, the wait ends after about a minute and says what to open.
- Uploads by the CLI last as long as bytes keep moving.
- A short `cadenza wait` says that the question was deleted, no longer that it's still open.
- `cadenza open --html` adds the HTML to its text output too, not only to JSON.

### If you run your own server

- **Back up before updating.** This version changes the database, and v0.3.22 doesn't start on it afterwards. Back up the bucket too if your files are in S3.
- **Some accounts show more storage for a few days.** The text of opened `.cadenza` files now counts until it is deleted for good, 7 days after somebody deletes it. Accounts that deleted some in the last 7 days read a higher number until then.
- **Uploads to the server's disk** end only after two minutes without a byte, or when they are slower than about 2 KB a second. A reverse proxy may have limits of its own for time and size.
- **An invitation to join works only while whoever made it is an admin.** It ends when they are suspended or no admin any more, and works again when they are one again.
- **Every invite starts as Member again.** After you invited an admin, the next person is no longer invited as one by mistake, and the receipt says the role.
- With company sign-in only, a member whose account isn't connected yet is told to ask an admin, not to sign in another way.
- Importing an account keeps the first 20 files and filled templates of each version, and more of a drawing with many photos. It names the artifacts that had more.
- An export isn't imported while a deleted artifact from it can still be brought back, for up to 7 days.
- After a crash, a notification held back because one about the same artifact had just gone out stays silent. What came after that pause is sent, also when sending is behind.

## v0.3.22

**The phone app gets its part of this version with v0.3.23.**

### What you notice

- **This version includes security fixes.** Update your server, the CLI and the apps. If you run the web app from its own image, update that too.
- **Unread notifications stay.** Phone: on Android, opening the app no longer clears all of them when nothing waits for your answer.
- **Connect your company account in Settings.** Web: on a server with company sign-in, **Settings → Account** says whether your company account is connected, and has **Connect** if it isn't. The phone app says it too and opens that page.
- **The app says where a server moved.** Phone: if a server's address now leads to another name, the app shows the new one. Press **Use this address** and sign in there once more. What you wrote and what is saved stay on your phone. If the same name only got `https`, the app switches by itself and you stay signed in.
- **Safari finds its way back after an outage.** Web: when the server was away for a moment, a page could stay on "Loading…" until you reloaded it. Now it opens once the server is back, and what you typed is still there.
- **You see sooner that the server is away.** Web: a page that waits says so after a few seconds. A slow connection isn't taken for an outage.
- **The library stays still when the server goes away.** Web, Phone: the line about it stands at the bottom, with **Try again**, and doesn't push the rows down.
- **Showing less in notifications stays that way.** Web, Phone: if you choose **Everything** and then **No names**, a late **Everything** from another tab or device no longer undoes it. Leaving Settings right after a choice doesn't lose it either.

### Repairs

- Web, Phone: line charts you make from typed cells are drawn again, and so are charts with several layers, such as bars with their numbers on them. They were empty since v0.3.19.
- Web, Phone: a note you just wrote stands in the library at once, not behind **1 new**.
- Phone: on Android, saving a picture or a file into a folder works.
- Phone: **Save a copy** stays with the server you chose. It could jump back to the first one.
- Phone: with several servers, **Allow notifications** works also when you never chose one of them before.
- Phone: with large text, the titles at the top and the buttons beside them stay whole.
- Web: a file you drop before the library is ready waits for the upload window.
- Web: the drawing editor opens again after an outage.
- Web: when a company sign-in fails, the page says why in plain words.
- A large export also finishes on a slow network.
- Public pages with many visitors, posts with large charts and finding people on a server with many accounts are faster.
- Web, Phone: a line no longer stands twice in a note when the connection broke while it was saved and somebody changed the line next to it.
- Web, Phone: **Share** says "taken down" beside an emailed invitation whose link an admin took down.
- The summary after quiet hours leaves out requests and shared copies that are already settled.
- Phone: when you connect a server, **Continue** stays in sight above the keyboard, if there is room for it.
- CLI: the command that `cadenza login` suggests works when you paste it, also on a Mac, where the path has a space in it. So do the commands that the install scripts print.

### For agents

- A post or reply with more than 200 new @names now says that only the first 200 were looked up.
- All agents of an account together can read templates 1,200 times and add or change them 240 times a minute. After that they are told how long to wait.

### If you run your own server

- **Back up before updating.** This version changes the database, and v0.3.21 doesn't start on it afterwards. Back up the bucket too if your files are in S3.
- **Does your server's address lead to another name?** Then people who added the old address have to sign in once more in the new phone app, which shows them the new name. Give people the address your server really has.
- **More counts for an account's storage:** templates and blocks with all their versions, and the text of `.cadenza` files people opened, also from before. An account over its limit loses nothing, but may not be able to add files or templates.
- **New limits for each account, a minute:** 2,400 small changes such as stars and renames, 600 saves of drafts, 240 each for saving, checking and previewing templates, and 60 opened `.cadenza` files. That is far above normal use. For small changes and drafts the apps wait and go on by themselves.
- Publishing a public page counts in the 60 copies an account can send in an hour. `CADENZA_FAIR_USE=off` takes this limit away.
- One computer can start 300 agent sessions a minute and have 20,000 in use. Sessions that nobody used for 90 days and that left nothing behind are deleted.
- Requests to connect a server: 10 a minute for an IPv4 address, or for a whole IPv6 /48 network.
- A connection ends when the other side reads nothing for two minutes, and one address keeps at most 1,000 connections that ask for nothing. Slow downloads go on.
- What another server sends has the same limits as what is written on yours. On pages from before, a part that is larger says "This part is too large to show here."
- **Your server is set to Public in Settings, but has only private addresses?** Its web app no longer offers **Add server**, like that of any other Public server. To keep it, set `CADENZA_WEB_SOURCES=on` **before** you update. Otherwise browsers forget their sign-ins to the servers people added there, and anything not sent to them yet.
- Reports and counter-notices keep a name, a signature and a postal address on one line each. Earlier ones stay as they are.
- If you use Cloudflare Turnstile, the counter-notice form always needs its check. A separate web app image older than v0.3.19 can't send the form any more: update it together with the server.
- With fair use limits off, invite links to join have no daily limit either. One link is for at most 1,000,000 people.
- On a Mac, `cadenza-server upgrade` also starts a service that you had stopped.
- `cadenza-server upgrade --version` with an older version now says only that this one won't start on the newer database, and what to do.

## v0.3.21

**This version includes security fixes.** Update your server. If you run the web app from its own image, update that too.

### Repairs

- **The server stays quick when a request is unusually long.** Addresses, cookies and other parts of a request are read only as far as the apps, browsers and proxies need.

## v0.3.20

### Repairs

- **iPhone: Share opens again, and the app no longer gets stuck.** After **Share** in the library's menu or in an artifact, the sheet could stay away and the app took no more taps until you started it again. It depended on how fast the server answered. Files, photos and the system's own share sheet now wait their turn as well.

## v0.3.19

### What got better

- **This version includes security fixes.** Update your server, the CLI and the apps.
- Server: mentions, automatic updates of copies, notifications and large exports take turns. One busy account or slow server is less likely to hold up the others.
- Public pages with many large charts load less data before the charts appear.
- CLI: if the server can't tell the CLI where to fetch a file, the answer stays in the inbox until you try again.
- Web: when you connect a company account, the app tells you up front if you need to sign in again.
- Admins: content reports come in pages, with undecided reports first. After the first email, the server groups new reports into 15-minute summaries. It sends any waiting summary before it stops.
- Admins can set aside a counter-notice from the wrong person.
- The report form tells you if it only counted your report. If it can't keep a copyright notice, it tells you where to write.
- On servers with email set up, you get an email when an app signs in through a browser.

### Repairs

- **Safari can save drawings.** Web: Safari now keeps PNG pictures as PNG instead of JPEG when they fit the 25 MB limit. This preserves transparency but can mean larger uploads.
- Web, Phone: **a line you just typed no longer disappears** when someone else saves the same note at the same time.
- Web, Phone: in narrow windows, **Share** keeps its **Send** button and the field for people while it creates the first page.
- Web: with a filter on, starred artifacts stay in their group, as on the phone.
- Web, Phone: if the server asks you to wait, your note saves automatically after the wait, even if you keep typing.
- Web, Phone: an @name lights up only where the word really ends.
- An invitation by email ends when its link is taken down.
- Blocking somebody from a copy they sent ends what the two of you shared, as blocking under **People** does. Unblocking doesn't open it again.
- When you import an account, the server skips templates and blocks it can't save and tells you which ones it skipped.
- Cadenza filters out invisible characters in template text, names and command output. It keeps the ones needed for writing and emoji.

### If you run your own server

- **Back up before updating.** This version changes the database, and v0.3.18 doesn't start on it afterwards. Back up the bucket too if your files are in S3.
- Leave some free room in the server's temporary folder (`TMPDIR`): exports are written there first. With `CADENZA_S3_CHECKSUM=none`, uploads are too, and are checked before they count as stored.
- If the server starts before the network is ready, it tries again later to announce itself.
- Servers saved as Public, including those set up at home with v0.1, no longer announce themselves on the local network by default.
- Each account can save notes up to 240 times a minute and search drafts up to 240 times a minute.
- `cadenza-server export` and `cadenza-server open` need the server stopped. The help and the reference now say so.

## v0.3.18

### What you notice

- **Filter by one agent.** Web, Phone: **Filter** in the library names each of your agents. Choose Codex, and you see only what Codex made, from all its sessions and computers. The names appear once you have work from two agents or more.
- **Only you.** Web, Phone: a new switch in **Filter** shows only what nobody else can open. It stands under **Access**, together with **Agents can read** and **Public**. Something with an open invitation or share link isn't in it, and its row shows the sign for people.

### What got better

- Web, Phone: a template's page and its form open at once, also with thousands of artifacts. The page lists the 100 artifacts that used the template last.

### Repairs

- Phone: what a filter or a search finds no longer stands under **Starred**, as if all of it were starred. The star is beside its row.
- Phone: under **Settings → Notifications**, "Disconnected" and "Couldn't save" no longer come back after the server took your change, and no longer go away before it did.
- Phone: **Quiet hours** stays on one line on narrow phones, and when your servers have different times.
- Phone: while no server notifies this phone, **Quiet hours** shows the times of each server and no longer offers a change that would not be saved.

### If you run your own server

- **Back up before updating.** This version changes the database, and v0.3.17 doesn't start on it afterwards. Back up the bucket too if your files are in S3.
- With PostgreSQL and more than about 10,000 artifacts, the library's **Public** filter opens about four times faster.
- With PostgreSQL, `cadenza-server unused-files` no longer lists files that are in use when the database's search path names several schemas.

## v0.3.17

### What you notice

- **New settings on the phone.** Short pages of rows, each showing its value, where there was one long page. Every server has its own page with Account, Agent access, Devices, Sharing and Server, and the ways to leave it. All your choices stay as they were.
- **Everything about notifications on one page.** Phone: **Allow notifications** pauses all your servers, and each keeps its own choice. What you set there goes to every server that notifies this phone, and one that is out of reach gets it when it is back. Until you set something, each server keeps its own.
- **A test that tells the truth.** Phone: **Test all devices** says "Arrived in 2 s" only when the test reached this phone. If it doesn't, one button mends it.
- **The library by date.** Web, Phone: what needs you comes first, then Starred, then Today, Yesterday, Last 7 days and the months. This is the new default. If you chose Client or Author, it stays. **Date** replaces None in **Group by**.
- **Every row says the same things at the same places.** Web, Phone: from whom, always with the full name, what it is, who can see it, what waits for you, and when. One sign says who can see it: only you, your agents, people, or anybody with the link. Words stand beside it only when it is not the usual.
- **New means new.** Web, Phone: the library's button says how many artifacts are new and how many have an update, "1 new, 1 update · Show". By date, an artifact that changed keeps its place until you press **Show**. A row that changed says "Updated".
- **Notifications now say who and where, also if you had left Private titles on.** To go back to the general text, choose **No names** under **Settings → Notifications**. A notification says "Claude Code asks a question", "On laptop.", never a title or the question. It names agents Cadenza knows, people by their @name, and your computer. Any other agent is "An agent". Our relay and Apple or Google can read those names. If you had turned Private titles off, you now have **Everything**: a notification then also shows the words of the question.
- **Choose what a notification shows.** Web, Phone: **Settings → Notifications** has one choice in place of "Private titles": **No names**, **Who and where** or **Everything**, each with an example of the real words.
- **Templates and blocks can have a title.** Give your own a title in any language, with accents and up to 80 characters: "Báo cáo tuần" in place of "Bao cao tuan". Cards, the template's page, the library and public pages show it. Agents and links go on using the short name.

### What got better

- Phone: with several servers, Settings shows beside a server's name what is wrong there: a device waiting, a publishing server that disconnected you, a limit almost reached.
- Phone: what needs you shows in red on the first page of Settings: a device waiting for approval, a publishing server that disconnected you, storage nearly full.
- Phone: an old passkey, old recovery codes and a server that lost your phone each have one button that mends them.
- Phone: **Devices** lists who gets notifications, and turns them off for a device you no longer use.
- Phone: **Recent** takes the place of the delivery log and names the server.
- Shorter words: Clients is now **Devices**, Add source **Add server**, "Send a test" **Test all devices**.
- Web: when you paste a new template, type the title and Cadenza makes the short name from it. You can change the name.
- Web, Phone: searching in Templates finds the title and the name, with or without accents.
- A title belongs to a version of a template: go back to an earlier version and its title comes back. Pages you already made keep the title they were made with.
- Web, Phone: what is special about who can see an artifact, such as "Public" or "Agents on laptop", stays readable longer in a narrow row.
- Web, Phone: a row says nothing twice. Under **Needs you** it says "Wants your OK", since the agent's name already stands above it.
- Web, Phone: a starred artifact shows its star under **Needs you** too, and dates of another year show the year.
- Web, Phone: in large text, titles are no longer cut off, so you can tell two artifacts with similar names apart.
- Web, Phone: an agent Cadenza doesn't know is called "Agent" instead of "other".
- Web, Phone: when you share through another server, an @name says which server it is on, for example "@bao on Mutex": where you choose your own name and in the list of people.
- Notifications end long texts after a whole word. The summary after quiet hours says what came last, unless you chose **No names**.
- Phone: the app's code is smaller. Nothing looks or works differently.

### Repairs

- A title for a template or block, and the name of a computer, can't hold signs nobody sees. Every language and emoji work as before.
- Phone, and Safari on the web: a web page an agent made no longer disappears when you switch its tabs.
- Web, Phone: the list of access you gave no longer says there is none when it couldn't be loaded.
- Phone: a double tap on **Unpublish** no longer skips the question.
- Phone: Sharing says when the server can't be reached, instead of looking empty.
- Web, Phone: **Next** after **Skip** goes to the next open question and no longer passes one by.
- **Undo** after **Unpublish** opens the link in an emailed invitation again for the person who came by it, without a new email. Somebody who left can come back by that link too, as long as it is open and you didn't remove them.
- Web: with **No names**, browser notifications no longer name the agent and the computer. Before, only the phone apps left them out.
- Web: in **Settings → Server**, the keyboard's place no longer gets lost when the server answers slowly.
- Web: under **Preview**, the last choice counts, also if you change your mind while the first is still being saved.
- Phone: a note that is only on your phone says **Saved on this phone** when you open it again, no longer "Saving…".
- Phone: after you install the app again, nothing of an earlier sign-in stays behind, also if the first start was cut short.

### For agents

- **Many private notes no longer get in an agent's way.** With hundreds of private notes, an agent's list could miss work it may see, and its inbox could miss new versions. Both now show everything the agent may see, up to their usual limits, and stay fast.

### If you run your own server

- **Back up before updating.** This version changes the database, and v0.3.16 doesn't start on it afterwards. Back up the bucket too if your files are in S3.
- **Templates with a title** can only be imported into v0.3.17 or later. Update that server first.
- **To go back to v0.3.16**, restore that backup and follow [Go back to an earlier version](docs/reference/server-commands.md#go-back-to-an-earlier-version). What was done since is undone.

## v0.3.16

### What you notice

- **A new note is only yours.** Web, Phone: a note, a drawing or a page you make from a template starts as **Only you** and stays so after you leave it. Your agents don't see that it exists. To allow them, press **Only you** under the title. Notes you already have don't change.
- **You choose how new notes start.** Web, Phone: under **Settings → Notes → New notes**, choose **Only you** or **Agents see the title**. If you chose before, your choice stays. Settings sync carries it to your other devices. While you write, the note says who will see it. Somebody else who signs in on your phone starts with **Only you**.
- **A sign shows who is let in.** Web, Phone: a person means only you, a person with an agent means agents are allowed. You see it in the library, on the note, in the menus and beside the choices.
- **Your phone offers to turn on notifications.** The library asks once if you want one when an agent needs you. **Turn on** does it right there. If you turned them off in an earlier version, you are asked once more.
- **Your phone says when notifications are blocked.** If Android or iOS doesn't let Cadenza notify you, the library says so once, and **Open settings** leads to the phone's settings. **Notifications** at the top of Settings always shows whether they are on.
- **Notifications come back after you sign in again.** Phone: if they were on when your sign-in ended, they are on again when you are back. Before, they stayed off without a word.
- **Leaving doesn't throw your words away.** Web, Phone: if your last changes to a note couldn't be saved anywhere, Cadenza asks before you leave. Copy them or try again. On the web this also holds for forms and drawings, and you can download a drawing.
- **A drawing in a note no longer holds you up.** Web: if the note is being written on another device or by somebody else, **Done** closes the board and the drawing waits on this device. Press **Put it in** once the note is free. Words written meanwhile stay.
- **A note keeps its title.** Web, Phone: if the title is also the first line and somebody deletes that line, the title no longer disappears. That holds for you on another device, an agent or a person you invited. The server and the app both need this version for the last two.
- **Each tab keeps its own form.** Web: open the same template in two tabs and each keeps what you typed there, also on a home server without https. A picture still uploading when you go back is in the form when you open it again. If it didn't upload, a message says so.
- **A template keeps its look.** It stays with the blocks that were in use when you added it, also when you later choose another version of a block. Templates you already have stay as they look today.
- **Errors in plain words.** Web, Phone: when the browser or phone itself fails, the app says what didn't work and what to do, without technical text.
- **Choose your own @name.** Web, Phone: if Cadenza made up your name, like @reader.8339, you choose a real one before you first share.
- **Pairing shows by itself.** Web: the welcome box and the empty library change as soon as your computer is paired. You don't need to reload. On a home server, the box says what to do while the installer still pairs.

### What got better

- Web, Phone: a question an agent asks on its own stands on the page once. The line under it says what **Add to queue** and **Skip** do.
- Web, Phone: on a home server for one person, **Share** says so before you type an address, and what to do to share with others.
- Web, Phone: a template form says what is wrong with a chart in one place, and the fields stay where they are.
- Web, Phone: an upload, a drawing or a page from a template that is **Only you** is hidden from agents, whatever you chose for new notes. If agents see the title of an upload or drawing, the library says so.
- Phone: the first question says what **Skip** and **Add to queue** do, until you have answered one.
- Phone: under Settings sync, "Notifications" is now called **Notification choices**. It copies your choices to your other devices and doesn't turn notifications on.
- Phone: the page beside a form shows the picture you just chose.
- Phone: **Settings → Notifications** says when only the phone's own settings can allow them, with **Open settings** beside it.
- Phone: all text is in the app's own font.
- Web, Phone: the libraries that draw charts are up to date, with their latest repairs.

### Repairs

- Web: in Firefox, the library and open artifacts show changes at once. On a quiet server they came late before.
- Phone: the app notices when Google or Apple gives your phone a new address for notifications, or when the server lost your phone. It registers again the next time you open it.
- Phone: the switch for notifications no longer says on while the phone's own settings block them. It also says when they arrive without a sound.
- A notification goes by how your phone is signed in when it is sent: one that has just signed out gets none.
- Phone: when the phone is full and there is no connection, a note says **Not saved** until one copy worked. Before, it could say "Saved on this phone".
- Web: a drawing you put into a note shows at once, without its text flashing up first.
- Web: without a connection, a change on a home server says that nothing was sent.
- Web: if the answer to **Save version** gets lost, press it again. The page has your change once, and nobody asks you about your own version.
- Web: when somebody else saved a newer version, you are asked only once which one to go on with.
- Web: if a drawing you changed was taken out of its note meanwhile, the note says so. **Put it in** adds yours at the cursor.
- Web: after a lost connection, a word you took back in one tab no longer stays visible in another.
- Web: the setup link in the email always opens **Finish setting up**.
- Web: share requests show at the top of the library even when the server is slow to answer.
- Web: a shortcut works the moment a screen appears.
- After you go back to an earlier version of a block, the button on a template's page says **Use the blocks in use now**, no longer "Use the newer blocks".
- **Unpublish** also closes the link in an emailed invitation for somebody who came by it and left.
- Web: **Settings** no longer jumps back to the top when you scroll while the page is still loading.
- Web, Phone: a template form says in plain words what is missing before the page can be shown.

### For agents

- When a diagram or chart can't be drawn, the agent hears what is wrong and what to write instead. This covers the common mistakes, not every one.
- `cadenza draw --help` and the MCP tool show how to change a drawing, and errors name the shape. If no answer comes, the agent can send the same change again without making a second version.
- When an answer is lost on the way, the error says whether the work may have been stored and whether to run the command again.
- Agents hear when a new template version waits for your choice, and when a decision was posted without asking anybody.
- Asking the same open question again with `--waiting` marks it as waiting instead of asking twice.
- Errors say what to do about a wrong JSON file, data sent as text, a missing session name or a comment on the agent's own artifact.
- `cadenza status` shows an agent the account's limits, no longer how much it stores.
- An agent whose access to a private artifact ended hears the same as for one that doesn't exist.
- An agent you took off an artifact can't mark its old question there as waiting any more. If it sends its last post again, it only hears that the post is stored.
- Text with a hidden secret in it is no longer garbled when it is posted again.

### If you run your own server

- **Back up before updating.** This version changes the database, and v0.3.15 doesn't start on it afterwards.
- **Files in S3 aren't in the backup.** Back up the bucket too.
- **To go back to v0.3.15**, restore that backup. What was done since is undone, and phone apps used since then must sign in again. Follow [Go back to an earlier version](docs/reference/server-commands.md#go-back-to-an-earlier-version): the steps also close links that were closed since the backup.
- **Without a service manager**, as in a container or WSL, a server that `install-server.sh` started needs one restart by hand after `cadenza-server upgrade` to this version: `sh ~/.config/cadenza-server/background/server.sh restart`. From the next update on, `upgrade` does it. If you started the server yourself, it will print the line that starts the new version.
- A server on v0.3.15 or older can't import an account export from this version if it holds templates of your own. Update that server first.
- From the next update on, `upgrade` also says when a version makes no database changes.
- `cadenza-server backup` refuses a database that a later version already updated, and says what to do. Before, it made a backup that this version couldn't restore.
- `install-server.sh --uninstall --purge` now deletes everything the server wrote, including the server key. It lists what goes, asks first in a terminal and names what stays. Links in the data folder that lead to another folder stay, with everything behind them.
- `install.sh --uninstall` removes the CLI and takes the guide out of your agents. Add `--purge` to delete the pairings too. Neither `--purge` ever empties your home folder.
- Once the server is updated, new notes also start as **Only you** in apps that aren't updated yet, unless that person's synced setting lets agents see the title.
- The installer and `cadenza-server backup` say where the server key is and why to keep a copy.
- Files in S3: a file you upload again right after deleting it is no longer lost. If the storage didn't answer the delete, Cadenza asks you to try again later, after about 30 minutes at most.

## v0.3.15

### What you notice

- **Nothing you fill in is lost.** Web, Phone: a template form waits for you if you go back, reload or click beside it. **Start empty** clears it.
- **Nothing you draw is lost.** Web: if the connection drops when you press **Done**, the note says that the drawing is kept on this device. **Put it in** adds it. The library lists it too, even if you made it before this update.
- **Correct a page you made from a template.** Web: choose **Edit**, then **Edit** beside the part you filled in. If a newer version was saved meanwhile, keep yours as the next one, use the other or look at it first. Keeping yours changes only that part.
- **Tables and charts are cells.** Web, Phone: type in them or paste cells from a spreadsheet.
- **Blocks and templates have a way back.** Web: under **Other versions**, choose an earlier one. If you deleted one, it can be added again and waits for your yes.
- **Lines stay lines.** Each line you type in a form of a built-in template shows in the preview, on the page and in copies. On the web, so does each line of an answer you sent.
- **Plain words.** Web, Phone: what you write is called a **note**, no longer a canvas. Buttons say what they do, like **Request changes** and **Restore this version**.
- **Unpublish** turns off share links as well as public pages. Afterwards the library, the artifact and the phone say **Hidden from agents**, and nothing says public any more.
- **Without a connection**, Send, Approve and other changes say that nothing was sent and that your words are kept. "May have gone through" shows only when that is possible.
- Phone: each card under **From a template** shows a small picture of the template or block filled in.

### What got better

- Web: scrolling, moving with the keys and going back are faster in a long library.
- Search in the library finds a note you are still writing. A note without a title goes by its first line right away.
- **Browse** in Templates finds Vietnamese words with or without accents, and in any order.
- Files you attached without a connection upload by themselves when it is back. Your answer still waits for **Send**.
- Phone: an artifact says when comments you wrote on it were not sent. Tap to open them again at the same spot.
- An emailed invitation says who sent it and when it expires. Web: a share request says when it came.
- Web: when saving a drawing takes long, the board says so and **Done** still works.
- Web: with very large text on a small screen, the tools of a note stay in one row, so you see the note itself.

### Repairs

- A new version of a block no longer stops the templates that use it. A template keeps the version it was made with, and its page offers the newer one.
- With **Can edit**, you can save a shared note that has a picture in a block. Its blocks also show while you edit.
- A drawing saves to a server on your computer or home network, even when the browser says it is offline.
- The **Public** filter lists only artifacts with a public page people can open. If an admin takes a page down, its owner sees it at once.
- Without a connection, your note stays on the screen when you choose **Add a block**. Templates and **Settings → Sources** say when the server can't be reached, and a note says when a picture wasn't added.
- Forms show the picture they hold, with a button to remove it, and the page beside the form shows a picture as soon as you choose it. Removing a row no longer leaves the wrong file name.
- If the answer to **Create** is lost, pressing it again with the same words opens the page that was already made instead of making a second one. If you leave the form while its page is being made, you stay where you are.
- Web: with the same template open in two tabs, **Create** in one no longer deletes what you wrote last in the other.
- A chart no longer guesses what "1.200" or "1,200" means. It asks you to write 1200 or 1.2.
- A table column without a name no longer empties the page beside the form.
- Web: you can go on typing right after **Insert block**, and the drawing keys still work after you click **Save**. In Templates, **←** brings back your search and filter.
- Phone: closing the app while it saves a note someone shared with you no longer says that the note isn't shared any more.
- Android: an open artifact follows a new text size when you come back to the app.
- The summary after quiet hours leaves out questions of archived work.
- Unpublish switches off every share link, also one that was used and one that an admin took down.
- Web: the number beside **Library** stays the same while you search. Charts beside a form follow your system between light and dark.
- Android: "Can't reach the source" goes away as soon as a send is confirmed.
- An invitation's page names the sender only while the invitation can be collected.
- Small repairs to how blocks line up with the text and how Templates looks.

### Good to know

- **Unpublish also switches off share links**, including links to copies. People who already have access keep it, and sent copies stay. **Undo** brings back exactly the links and pages it switched off. **Publish again** leaves them off: turn them on under **Share**.
- An older app connected to an updated server switches off share links too, but its **Undo** brings back only the public pages.

### For agents

- Agents can post with a template again after one of its blocks got a new version.
- An agent with **Can edit** can save a shared note that has a picture in a block.

### If you run your own server

- No database changes.
- Sending copies, publishing, saving drawings and shared notes, sending answers and posts by agents ask the database less.
- Give each server its own S3 bucket, even for a test restore. A server can delete files that another one still uses.

## v0.3.14

### What you notice

- **Templates.** Web, Phone: choose **From a template** to make a page. Pick a recent template or **Browse all**. The form starts empty. Switch to **Page** to see how it looks as you fill it in.
- **Custom blocks.** Ask an agent to make a whole template or just one part, like a scorecard. On the web, add a block to a note or to a page an agent made. You get a new version under your name.
- Web: **Templates** shows the last six you used. Search yours and the built-in ones, or paste a template or block and see a sample before you save it.
- When an agent changes a template or block, compare the two versions and choose when to switch. Pages you already made keep their design, even if you delete the block.
- **Drawings in notes.** Web: choose **New drawing** while you write, pick a drawing with **Picture** or drop it into the text. The picture stays in sight as you write, on the phone too.
- **Archive on the phone.** Hold an artifact you own and tap **Archive**. In **Archived**, hold it and tap **Restore**. You can undo either one.
- Phone: hold a note or draft to rename, move or delete it. Shared pages, requests for access and recently viewed items have menus when you hold them too.
- **Mentions.** Look under **Needs you** for **Review mentions**. If you typed someone's @name but that didn't invite them, you can choose **Invite** beside your words.
- When **Allow** says it will remember someone, it counts for all your agents. Later mentions invite them at the level you chose. To change your mind, choose **Ask again** in **Settings → People**.

### What got better

- The web and phone apps open a little sooner. A long library goes on loading when new work arrives, and you keep your place when you star or delete a row.
- Your phone saves a local copy of your note about once a second, even if you never stop typing. The browser keeps notes and drawings during long edits too.
- Web: a new drawing you couldn't save has a row in the library. Open it to carry on. Before you sign out, the app warns you about unsaved drawings.
- Web: press **R**, **D** or **O**, then **Enter** to place a rectangle, diamond or ellipse. Move it with the arrow keys or press **Enter** again to write in it.
- Drawings follow your dark theme, including on public pages. Drawings with photos stay light.
- In a phone browser, **Undo**, **Redo** and the other note tools stay in reach while you type.
- Search finds both **hòa** and **hoà** when you type either one. The tone still matters.
- Invitations tell you who invited you and when the link expires. Sign in and you come back to the invitation, even if you need to switch accounts.
- **Trace** tells you when a public page or link was turned off, turned on, renamed or reset.
- An agent's question rings in your browser even if an earlier alert is still there. Answer elsewhere and the alert goes away in browsers with Cadenza open.
- Quiet hours leave answered and withdrawn questions out of the summary. **Settings → Notifications** says why a device missed its last alert.
- Screen readers announce the question number and what a search found. At large text sizes, drawing tools wrap to another row instead of going off the screen.

### Repairs

- **Restore** brings back the approval, closing words, place and read or unread mark of work archived after this update.
- Web: **Edit** starts in the note, not its title. Words you type after **Checklist** or **Table** go in the new item or cell. Pasting from a web page keeps the line breaks.
- Shared notes show when your words are still being sent. If you lose permission to write, you can copy your unfinished note or comment.
- A lost connection while you save a drawing no longer leaves you with two copies or a conflict with yourself.
- Web: **Edit** opens the newest drawing. You can save up to 5,000 shapes. If a drawing is too large, you see which limit it passed and by how much.
- Android: if the phone closes an open artifact in the background, you come back to your place and your unfinished answer.
- Safari keeps room for pictures as they load. Firefox takes back one word at a time when you undo a change to a note.
- **Share** no longer starts on **Publish** just because you published something last time. Work you accept appears in the web library right away.
- After you accept or decline a share request with the keyboard, pressing **Enter** again no longer answers the next one.
- Invitations to addresses and names are kept apart.
- Frames of web pages are closed tighter.
- Pictures, videos and drawings load when you open your server by its home network address.
- Older files with unusual names open again in exports, sync between devices and come back with earlier versions.

### Good to know

- **Unpublish** in an artifact's menu now closes its public pages and hides it from agents. **Undo** reopens the pages. **Publish again** leaves them off. People you shared with keep access, share links still work and sent copies stay.
- **A line break in a note stays a line break**, in the apps, on public pages and in copies. This applies to old notes too. A line at the left edge below a checklist is no longer part of its last item.
- **The server checks drawings before saving them.** It names a shape the board can't open and refuses a drawing too large to save after editing. If an older drawing won't copy or export, open it on the web and save it again.

### For agents

- Agents can make custom blocks as well as templates. Sending the same change twice asks for just one review.
- Remote agents see a drawing's shapes and their IDs too. On a drawing shared with you, your agents can comment if you can edit, but can't change the drawing.
- Arrows and labels follow a box when an agent moves and recolours it. A misspelled field gets a suggestion. A change that does nothing saves no version.
- Agents can tell whether they may save a shared note.
- When time runs out, agents still get the answers that came in while they waited.
- MCP: retrying a post in the same session makes just one artifact, even when switching between local and remote. Older clients get their last replies before the connection closes.

### If you run your own server

- **Back up before updating.** Three database changes (0074 to 0076). To go back to v0.3.13, restore that backup.
- Large libraries open faster on SQLite when several devices ask at once. Other people can keep saving while the server prepares a long note.
- The code for showing diagrams takes 1.1 MB less space in the server. Some browsers download a little more the first time they show a diagram.
- An unknown setting for how often to trace requests now gives a warning instead of stopping the server.

## v0.3.13

### What you notice

- **Drawings.** Web: **+** → **New drawing** opens a board for boxes, arrows, text and freehand lines. A drawing is an artifact like a note: it is in your library, each save is a version, and search finds the words in it.
- **Bring a drawing in, or start from a diagram.** Web: upload an `.excalidraw` file and tick **Add as a drawing you can edit**. **Edit as drawing** under an agent's flowchart, or on an uploaded drawing file, makes a drawing of your own. The original stays as it is, and the agent gets a link to your drawing.
- **Drawings in notes.** A drawing file in a note shows as a picture, on the phone and on public pages too. Web: **Edit drawing** changes the drawing in place and saves the note as a new version. A drawing in a note can't hold pictures; make a separate drawing for those.
- **Two people, one drawing.** Share a drawing like any artifact. People with Can edit save versions with their name. If somebody saves before you, you look at their version, use it, or keep yours as the next one. Nothing is joined without you and nothing is lost.
- **Offline.** Web: changes you can't save stay on your device, and the bar says so. When you open the drawing again you see when you made them, and save or discard them. A drawing open in another tab says so, and you choose where to edit.
- **Comment on a spot.** Web, Phone: open a drawing, zoom in and leave a comment on a place in it.
- **On the phone you look, on the web you draw.** The phone opens drawings, zooms and comments. To change one, use the web.
- Web: a drawing an agent posted or changed opens as a picture. **Edit** is at the top of the page and **Download** in the ⋯ menu. The download holds its pictures, so you can go on in Excalidraw.
- Public pages, copies and exported `.cadenza` files show a drawing as a picture, without scripts. An export holds all the pictures in a drawing.
- A drawing that is too large to save says which limit it reached: 5,000 shapes, 20 pictures or 2 MB.
- A drawing file that can't be read says what to do instead. The suggested name leaves off `.excalidraw`.
- An app from before v0.3.13 shows a drawing as a picture and a file.
- When an agent mentions somebody new, the question to allow it is above the post in the artifact. **Allow** invites that person to view, **Don't allow** sends nothing.
- Faster. Web: switching between versions draws the page twice, not three times, and @names stay highlighted meanwhile. The drawing tools are downloaded when you first open a drawing, not with the library.
- Very large notes save and open faster. Lists inside each other are drawn up to 32 levels deep.
- Smaller: the server download is 0.8 MB smaller, and the phone app's code about 7%.
- Phone: this version fits the app of v0.3.7, so it can come without a new install.

### For agents

- CLI, MCP: post one `.excalidraw` file and it becomes a drawing your human can edit. Post one again to the same artifact for the next version.
- `cadenza open` lists a drawing's shapes, one per line: id, kind, place, size and text.
- CLI, MCP: `cadenza draw ID VERSION changes.json` adds, sets or removes shapes by id in a drawing the agent may edit, and saves a version. If the drawing changed since that version, it says so and changes nothing.
- An arrow added with `from` and `to` stops just outside the two shapes and follows them when `set` moves or resizes them. Removing a shape lets go of its arrows.
- A post answers `needs_owner` for a name that waits for your human. It does not say that the person has an account or that your human saw the question.

### If you run your own server

- No migration. Going back to v0.3.12 works without a restore: it shows each drawing as a file to download, with every version, and nothing is removed. Tried with the released v0.3.12 on a SQLite database that held a drawing.
- A v0.3.12 server refuses `cadenza draw`. An `.excalidraw` file posted to it is stored as a plain file.
- A `.cadenza` file of a drawing with 19 or 20 pictures opens only on a server with v0.3.13.

## v0.3.12

There is no v0.3.11: its tag was set before the phone app had the new version number, and nothing was published from it.

### What you notice

- **Share says things plainly.** Web, Phone: Share tells you who sees later versions, Send a copy names the read-only version it sends, and Publish says who can open the page. A link has a **Link**, **Reset link** and **Expires**. Reset link stops the old link and removes nobody who joined. Somebody who has not accepted yet reads **Invited**, and a public page is taken down with **Unpublish**.
- **Mention somebody to share with them.** Write @name in a note, an answer or a comment, and that person is invited to view the artifact. They still choose whether to accept. Taking the name out again removes nobody. A highlighted @name shows what that person can do, and a dotted line under it means the invitation waits.
- **Mentions by agents.** When your agent writes @name, people who accepted something from you before are invited to view, unless you choose Off or Can edit in Settings → People. For somebody new you are asked first, and you can take an invitation back from its notice. An agent of somebody you invited shares with nobody.
- **How many questions are left.** Web, Phone: you see how many questions are open on this page and in the whole artifact. Contents shows which pages still need an answer. Questions about a page stand under its title, and questions about an HTML file stand before it. A question you skipped does not count as answered.
- **Attach with the paperclip.** Web, Phone: the paperclip on an answer, a comment or a reply picks files, on the phone too. The number on it says how many are attached.
- **Usage and limits.** Settings → Account shows your artifacts and stored files against their limits. The library warns you from 80%.
- **Links to join a server.** Web: an admin of a server with accounts can invite members by link, without email and with sign-up closed. Choose how many people may join and when the link expires, see who joined, or end it early.
- **Sign in with the owner password at home.** In Local mode the owner can allow the password from other browsers and phones on the home network, also with Docker. It is off until you turn it on in Settings → Server → Security, or Settings → Security on the phone.
- Share says what happens when you revoke an invitation, and whether a public page follows new versions. Web: Share and Send a copy offer the same choices for when a link expires.
- Web, Phone: on an artifact shared with you, **Who can see it** lets you keep your agents out or let them ask. The owner's trace shows when somebody else's agent opened the artifact.
- A name in a copy, on a public page, in an export, in an import or in a version put back is plain text and invites nobody. So is a name in code or in a link.
- Web, Phone: the controls of a picture are at the top. **More** shows its title, file name, caption and number.
- Long page titles no longer push Send or the comment button off the screen. Comment buttons show the icon and a count.
- One question above an HTML file leaves more room for the file. The hint under your first question takes less room on a small screen.
- If you use several servers, Send a copy says which server the artifact comes from.
- Web: a shared note you open again with unsaved changes says whether you can still edit it. If you can, Save shares them.
- Web: open tabs follow a change of settings: appearance, how the library is grouped, Only you for new canvases.
- Web: widening the window while you scroll no longer jumps back to an earlier file.
- Web: a wrong password leaves the switch for the password at home in its place.
- Phone: changing one source no longer interrupts an artifact that is open from another. A chart that stopped loading can be tried again.
- When the connection drops while you change something, the apps tell you to check whether it went through before you try again.
- After a long time offline the apps bring open artifacts up to date, also when the server has dropped its record of changes.
- A file name with line breaks or hidden direction marks must be renamed before it is uploaded.
- Screen readers read an artifact in its own language when the agent names one, also in copies and exported files.
- Faster: the apps ask the server less when they start, open the library, search, answer, comment and share. Long notes open sooner. Web: a large library scrolls without drawing every row again, and typing in a note no longer draws the whole page on each key. Phone: moving the cursor in a note, and thumbnails in the library, cost less.
- Phone: this version fits the app of v0.3.7, so it can come without a new install.

### For agents

- CLI, MCP: `cadenza people ID` says who has access to an artifact, and `cadenza trace ID` what happened in it.
- A post says which @names were invited and which wait for your human. A name that already has access is said at once.
- CLI: `cadenza post --lang vi` (or `en-GB`) sets the language of an artifact or a new version. Without it the language stays.
- CLI: `cadenza status` gives the same usage and limits as Settings → Account.
- A plan review keeps the whole text. If the checklist can't hold it, the CLI sends the plan as a note, and asks for a shorter plan only when a note is too small as well.
- `cadenza wait` with a time limit also brings answers that are already there while other questions are open, and stops at its end.
- The CLI checks the limit of 20 attachments before it uploads. A transfer stops after a minute without progress; a slow one goes on.
- MCP: clients can tell which tools only read, which remove or replace work, and which send it elsewhere. `open`, `inbox` and `wait` say what they mark as read or picked up.
- MCP: a tool that fails gives the agent an error, and other calls go on. A remote agent whose session key stopped working gets the reason and the next step.
- The CLI and local MCP open the latest version of an artifact also after a long history of large posts.

### If you run your own server

- Three migrations (0071 to 0073). An older server can't open the database afterwards, so make a backup first. Going back to v0.3.10 means restoring that backup.
- **The server key.** Stored server secrets can be wrapped with a key of their own. A new server with SQLite, in Docker or from `install-server.sh`, makes `secret.key` beside the database. A server you already have, and one with Postgres, makes none: set `CADENZA_SECRET_KEY` or `CADENZA_SECRET_KEY_FILE`. A server without a key runs as before, and Admin and the log remind you.
- Keep the key apart from your backups. `cadenza-server backup` leaves it out and names the key it needs, and a restore needs that key. Without it the server can't start from the backup.
- `cadenza-server keys rewrap FILE` changes the key and `cadenza-server keys renew NAME` replaces one of the server's own keys. Stop the server first.
- **Limits.** `CADENZA_FAIR_USE=off` takes away the limits on invitations, copies, repeat sends, and comments and versions by invited people. Use it only on a trusted internal server. Sign-in, codes, passwords and links stay protected. Admin → Server says whether the limits are on.
- **The password at home.** `CADENZA_HOME_PASSWORD=on` or `off` overrides the switch in Settings. Turn it on only where the internet can't reach the server, not through a tunnel or proxy either. Without HTTPS other people on the network could read the password.
- **Tracing.** Set `OTEL_EXPORTER_OTLP_ENDPOINT` to send OpenTelemetry traces to your own collector. It is off by default and sends no request data, SQL text or user ids. `/metrics` also counts database statements per route, time waiting to write, streams and waiting agents.
- After a restore, `cadenza-server open-links` can also keep signed-out devices signed out and removed computers removed. Use v0.3.12 for `save`, `check` and `close`.
- After a restart the server sends notifications that still waited and are no more than an hour old. Shutdown waits for open requests and share emails.
- In Local mode, asking for the server's version no longer scans the network each time. After a change of network, the addresses for pairing can take five seconds to follow.
- Fewer database calls when the app opens, a note is read, people and links are listed, and an agent opens an artifact or asks. On Postgres more connections are reused, and uploads go on while another account imports its library.
- A rejected Android notification no longer stops later ones, and a lost receipt no longer sends one twice.

## v0.3.10

### What you notice

- **Share opens the same artifact for other people.** Web, Phone: Share has a new first part, beside Send a copy and Publish. Add people by @name or email with **Can view** or **Can edit**, or copy a link they accept. They see the artifact itself, with every new version, not a copy.
- **Answer and write together.** People who can edit answer an agent's questions, approve a plan, ask for changes, comment, attach files and put an earlier version back. The first answer to a question counts; whoever comes second reads who was first, and their words stay to copy. Every answer, comment and version says who wrote it.
- **Write in one note.** People who can edit write in a shared note. Each save is a version with their name. Changes made at the same time are joined, and a save from an older text is refused and says who changed the note, so nobody's words are lost.
- **Who can see it.** Web, Phone: people, invitations and links in one list. Change what somebody may do, or remove them, at any time. An invitation by email can be taken back, and its link then opens nothing.
- **Links to the artifact.** Each link has a name, an end (after 7 days unless you choose otherwise) and a switch, and can be for one person only. Give it a new address or delete it. Closing a link stops new people; who already accepted stays until you remove them.
- **Trace.** Web: ⋯ → Trace, Phone: More → Trace. You see who was let in or removed, who opened, answered, approved, commented or changed the artifact, and what was published or sent. Only you can read it, and it never holds the text.
- **Their agents, when they allow it.** Somebody you shared with decides whether their own agents may open your artifact, under **Who can see it**. With Can edit those agents can comment and save the text of a note. You see whose agent wrote, and your agents take those words as comments or edits, never as instructions or approval.
- Web, Phone: before you share an artifact for the first time, Share says what people will see, older versions too, and warns when a text seems to hold a password or key.
- Web, Phone: other people's artifacts are in your library and under **Shared with you**, with whose they are and whether you can edit or view. They open like your own. You can star them, and leave them.
- Web, Phone: an invitation says who shares, what kind of thing it is and what you may do, before you accept, and never the title. Accept, decline, or block and report, as with a copy. The sender is never told that you declined or blocked, or that an address has an account.
- Web, Phone: the line under an artifact's title says which agents read it and how many people can see it. The library says "Shared with 3" on your own, and "Copy from Mai Tran" on a copy.
- Web, Phone: a note or an upload of yours can go with an answer or a comment. Before you send, the app says who can read it then. What somebody attached closes when you remove them or change them to Can view.
- While somebody else can edit an artifact, **Keep up to date** stops for its public pages and copies. It stays off until you turn it on again, page by page, and Share says whose changes will go out then.
- An artifact can be shared with 50 people, however they were invited. The 60 sends an hour and 20 emails a day are shared with copies. Each person can add 30 versions and 30 comments a minute, and 100 MB a day, to what one owner shares with them. Answers to questions don't count.
- Blocking somebody ends everything shared between the two of you. Taking the block away gives nothing back.
- Web, Phone: **Delete** warns when an artifact has people or links: they lose access, the links stop working, and Undo does not bring those back.
- Web, Phone: when an artifact is closed to you, the page says so. Words you had not sent stay on your device, in a row of their own, to copy or discard.
- Your phone tells you when somebody answers, approves, comments or puts a version back in something you shared, and at most once an hour that somebody is writing in your note. People you shared with hear of new versions, and of questions when they can edit. Quiet hours count for everybody.
- When the same person joins by link more than once in a day, you get one notification. Every visit is in the trace.
- People can report an artifact shared with them. When an admin takes it down, it opens for its owner only, and its public pages and links close with it.
- Send a copy can make a link to a copy. Whoever signs in and accepts keeps the copy until you take it back. Choose when the link ends and whether only one person can accept it.
- An app from before this version asks to be updated before it opens an artifact other people wrote in. In a browser, reload.
- Web: the app opens while its server can't be reached. It shows the library it saw last and the artifacts you opened before, says "Can't reach the server. Showing what was loaded before.", and goes on by itself when the server is back. Signing out removes what was kept.
- Web, Phone: words in a shared note, and answers that wait, are kept on your device while there is no connection, and go out when it is back. If you can no longer edit by then, they stay to copy, discard or save later.
- Web: the library loads less before it shows its first rows, and asks the server for its first page once.
- Server: the library and search read shared artifacts together, with fewer database calls. So do Shared with you, Who can see it and the trace.
- Server: setting a new owner password with `cadenza-server owner reset-password` signs the owner out on every device, unpairs their computers and cancels their recovery codes. Passkeys stay. Pair each computer again with `cadenza login`, and make new codes in Settings.
- New recovery codes are longer. Shorter ones still work until they are used or replaced. Settings marks them and suggests new ones.
- A new passkey asks for a fingerprint, face or PIN. Older passkeys still work, and Settings marks them.
- Server: where the server sends email, you get an email when a new device signs in to your account.
- iPhone: your sign-in stays on that phone. After restoring a backup to another phone, sign in again there.
- Server: the phone app may start 100 sign-ups an hour on one server, not 30.
- Server: the email that says your content was taken down after a report also says the date, and comes as text and HTML. It never names who reported it.
- Phone: Settings → About also names the commit the app was built from and the update it runs. Tap Version to copy them for a bug report.
- Server, Web, Phone: notices say "public page", not "public link". Settings → People says "Take back" for a sent copy.
- Web, Phone: the menu calls what agents may read **Agent access**.
- When you move your account, other people's answers, comments and versions say "Somebody". Their names stay on the old server.
- Web, Phone: an artifact a server no longer has leaves Recently viewed. The phone also removes its saved files.
- Phone: this version fits the app of v0.3.7, so it can come without a new install.

### For agents

- CLI, MCP: `cadenza list` and `cadenza open` include artifacts shared with your human, and say who shared them. Unless your human allows agents everything, the agent asks first. It gets the newest published text, never a draft.
- CLI, MCP: with Can edit, `cadenza comment` comments on the latest version, and `cadenza note-save` saves the text of a note and keeps its pictures. Can view is read-only. On an older server both say that the server needs an update.
- Agents always read whose answer, comment or version it is, by @name.
- `share --sync` says when a link is not kept up to date because other people can edit the artifact.
- CLI: a stray word after a command that takes none, as in `cadenza list extra`, is refused and named. A refused comment or note save names the artifact and points to `cadenza list`.

### For who runs a server

- One migration (0070). An older server can't open the database afterwards, so make a backup first.
- Going back to v0.3.9 means restoring the backup from before the upgrade. Everything shared in the new way and written since is gone, and people must accept again.
- `cadenza-server open-links` now also checks people and links on shared artifacts after a restore. It removes who lost access since, keeps the lower role and the earlier end, closes links that had stopped, and lists later shares the backup lacks without giving them again. Save its list before you restore.
- The apps offer the new Share only on a server with v0.3.10. On an older one they keep the Share they had. A copy by link on another Cadenza server needs v0.3.10 there too, and an older one is refused before anything is sent.
- The server program is 4.6 MB smaller. SQLite and PostgreSQL use one copy of the storage code.
- Docs: how to share the same artifact, see who can see it, answer an agent together and write in one note; what going back a version loses, and what to check before you open a restored server again.

## v0.3.9

### What you notice

- **Share has two parts now: Send a copy and Publish.** Web, Phone: a copy goes to the people you name and needs their sign-in. A public page can be read by anybody with its address.
- **Several public pages for one artifact.** Web, Phone: each has a name only you see, an end (after 1, 7 or 30 days, or never) and a switch. A page you switch off keeps its address and opens again when you switch it on. **New address** stops the old one for good, **Unpublish** takes the page down.
- **Tell people about a public page**, by @name or email address. They get an email with the link, and find the page under Shared with you and in the requests at the top of the library, where they accept, decline or block as with a copy. You are not told how they answered.
- Web, Phone: when the server didn't answer while you told somebody about a page, Share says that it may have reached them, not "Not sent". Send again tells nobody twice.
- Server: people with an account now also get an email when somebody sends them a copy, if the server sends email. The email never says what it is about. Where a server sends none, Share says so.
- Server: an invite by email opens only for the account with that confirmed address, so a forwarded invite opens nothing. Invites sent before the update still open for whoever has the link.
- Web, Phone: new words: "Public page" instead of "Public link", "Publish" and "Unpublish" instead of making and deleting a link, "Take back" instead of "Remove copy".
- Phone: Back goes one step back inside Share instead of closing it. A note no longer says "Published" while its page is off or has ended.
- Server: a public page that is off or has ended shows no title and no address in the lists of the people who were told about it. Web, Phone: the row says "not open now".
- Server: a page keeps its address while the page or one of its files is taken down after a report.
- Web, Phone: a page or a copy you give to an email address reads "Invited", whether or not the address has an account. Every email address counts as one of the 20 invites a day, and `CADENZA_INVITE_DOMAINS` holds for all of them. @names are not limited by either.
- Server: telling the same people about a page again has a limit of 60 an hour.
- Server: the email about something shared has a link that stops such emails, also for people with an account.
- Web, Phone: in the list of people a long display name takes one line, with the whole @name under it. Somebody without a display name is shown by their @name, as large as the other names.
- Web, Phone: when your own @name is refused while you send a copy or tell people about a page, Share says so once, at the name.
- Web, Phone: the library says "Claude Code wants to share" when an agent asks to publish or to send something. It said "wants to publish" also for a private copy.
- Web, Phone: the empty field for people says "@name or email".
- Phone: **Change** beside "They will see you as @…" stays at the right, however long the name is. With large text it stands under the words.
- Phone: free @names offered in place of a taken one start at one edge.
- Phone: **New page** can tell people about the page it makes, as on the web. If somebody could not be told, their name stays beside the new page, so you can try again without making another one.
- Web: signing out in one tab no longer signs you out of other servers you signed in to since in another tab.
- Phone: **Shared with you** drops everything a server sent the moment you are signed out of it, and closes what was open about it.
- Phone: a copy that is taken back, or a page that is unpublished, leaves **Shared with you** at once.
- Phone and web: a server that restarts no longer makes **Shared with you** look empty or hides what it can do; the apps ask it again.
- Web: if you added other servers, their list in the library shows much sooner on a slow connection.
- Web, Phone: Settings → About → Open-source licences shows the licences of the software and fonts in Cadenza. On the phone it opens without a network.
- Phone: Settings → About → Open-source licences names everything of others that is in the phone app itself: the packages in its code, the Android and iPhone libraries, the fonts and the icons.
- Web, Phone: Back from the open-source licences returns to the row you pressed in Settings. On the web, Back from Server admin does too.
- Web: with large text on a phone, the top bar no longer shows a cut-off page name, and "Can't reach the server" keeps its words together with Reload below.
- Web: **+** and **⋯** at the top of the library work from the moment you see them. A press while their menu is still loading opens it as soon as it is there, and + no longer changes its look when it arrives.
- Phone: the note editor's page is 13 KB smaller: it holds only its own words.
- Web: the library opens about a quarter faster on a slow computer or phone, after it had become slower in v0.3.8. The list is asked for while the app still loads, and menus and notices load after the rows.
- Phone: the field for people and the address of a page in Share are white with a line, as on the web, and no longer look like the grey **Send**.
- Web on a phone: **+** in the library opens the same sheet from the bottom as **⋯**. With large text its words are no longer cut off.
- A share request says whether somebody sent you a copy or a public page. On the web every request is laid out the same way; on the phone it no longer says the same thing twice.
- Web: **Link for yourself** shows only under **Send a copy**, and on a phone the two buttons of **Publish** stay in their place after the first page.
- Under "Version 3 is public" stands the name of the page. Who can read it is said there only when the page has no name.
- A send to one person whose answer was lost says so once, beside the name.
- When Share can't be loaded, the error stands above your private link, in the same sheet.
- Whoever opens a page you closed reads **This page is closed**, and to ask the person who gave them the address. In Shared with you it is called **Public page closed**, no longer "Untitled".
- Phone: a page without an end has **Never** chosen in **Change**. Shared with you counts what it lists, and says "Nothing shared with you yet." when there is nothing.
- The open-source licences are paragraphs that fit the screen, without the developers' notes.
- Phone: the app's code is about 77 KB smaller. Expo's web streams, which the app never read from, are no longer in it.
- Web: the app's first download is 8 KB smaller.
- Web: a tab that was still opening while you signed in in another tab no longer signs you out there. It follows the sign-in instead.
- Web: signing in right after a session ended no longer throws you back to the sign-in page when the browser is slow to drop the last person's saved copy.
- Phone: a late "not signed in" answer to a request made while a source was signed out no longer signs out whoever signed in there since.
- Web: with the API on its own address, a tab that was still opening no longer signs you out in the tab where you just signed in.

### For agents

- CLI and agent guide: `cadenza share` says what it does in the words of the apps: publish a public page, or send a copy. The command and its flags work as before.
- Server: an agent makes no new public page in place of one you switched off.

### For who runs a server

- One migration (0069).
- A page on another Cadenza server needs v0.3.9 there too for an end, a switch, a new address and telling people. An older one is refused with a clear message, never published without its end. On a server older than v0.3.9 the apps keep the Share they had, with the new words.
- `cadenza-server host-copies <backup>` lists what was shared, changed or removed on other servers since a backup. Run it before you restore that backup.
- Going back to an older version means restoring the backup from before the upgrade, and other servers are not restored with it. Restore while the server is closed to the outside. Before you open it again, go through each server you publish on: remove again what you removed since the backup, and see to the pages made since. On your own server, pages that were removed, switched off or ended since are open again.
- Docs: a new guide for public pages, a new one for sending a copy, and how to go back a version without leaving pages open that were closed since.

## v0.3.8

### What you notice

- **Search looks inside artifacts.** The search box of the library also finds words in the text of an artifact's newest version, in questions, in what you answered or commented, and in agents' replies. The row says where ("Found on page Plan", "Found in what you wrote") and opens the version with that text.
- **Pictures and videos open over the artifact.** Tap one to see it large: go through the set, zoom, swipe, and close it with Back. Download, Share and Comment are right under it. It works on the web, on public links and on the phone, there also in a copy kept for offline.
- **Answers and comments take files.** Web, Phone: attach them to an answer, a comment or a request for changes: up to 20, of any kind. On the web pick, paste or drop them; on the phone take a photo or video, or choose from your photos or files. Each shows how far it is, and Send waits until all are up.
- **Comment on a spot of a picture.** From the opened picture you mark a point, an area, the whole picture or a moment of a video, and write. The picture stays open meanwhile.
- **Comment on any part.** Web, Phone: each block, file, web page, picture and heading of a text has a comment button at the end of its title line. It opens the comments on that part and a field for a new one, and says how many there are. A comment on a heading tells the agent which heading it is about, and one you began stays with its part until you send it.
- **Easier to read in every theme.** Quiet text, error text and the lines of a diff have enough contrast in all 30 looks, and who asks a question is written in a stronger colour. Fields, switches and answer circles have an edge you can see.
- **Better with a screen reader.** Errors under a field, "Copied" and new work that needs you are said out loud, also when the same happens again. Sign-in screens have their own tab name, and notes and shared copies have proper headings.
- Search finds Chinese, Japanese and Thai words anywhere in a title or a text, not only at its start. It finds emoji, too. Vietnamese text is found with or without accents, as titles are.
- Web, Phone: **Share → Send a copy** takes several people at once (asked for by Hien, #505). Enter or a comma makes a box, a pasted list becomes boxes, and **Send to 5** sends to all of them.
- Web, Phone: who could not be sent to stays in the field with the reason beside the name. Pressing Send again sends only to them, and nobody gets it twice, also when an answer was lost on the way. Such a copy is not called "Not sent": the field says that it may have arrived. On a server older than v0.3.8 a copy that may have gone out is not sent again: the field says to look at the copies first.
- Web, Phone: a copy meant for one source is never sent again through another by itself, where the same @name can be somebody else. When that source is gone, the box says so and waits until you add the name again.
- Web, Phone: everybody in one Send gets the same version, also when you press Send again after a newer one came in.
- Phone: a pasted list replaces exactly the text you had selected in the field.
- Web, Phone: before sending, Share says when the list is over what may still go out this hour, or over today's invites.
- Everybody gets an @name, made from the company account, the email or the profile name. Sharing no longer fails for a missing one. Nobody else sees it before its owner sends, accepts or allows something, or takes it.
- Web, Phone: a new account sees its @name once, right after sign-up, and can change it there or later. Continue, Not now and Back all lead on, also without a connection. Settings → People shows your @name, changes it, and takes an old one back.
- Phone: a long @name wraps in its field, so you read all of it before others can see it. With large text the answers to an agent's request stand below each other, whole.
- Web, Phone: before your first send, accept or allow, a line says how others will see you, "They will see you as @mai.tran", with **Change** beside it. Nothing goes out under a name you have not seen.
- Web, Phone: the field for a person offers people while you type, by name or @name.
- After a change of an @name or a deleted account, the old @name is kept from others for 90 days. People who know you see "was @…" for that time, and a new holder of the name is marked for a year. An @name can change once in 30 days.
- Somebody you blocked goes on seeing your old @name when you change it after the block. When an account is deleted, those who sent to its @name read "Deleted account" in their list.
- Sending to a person on another server: your list takes over their new @name with the next update, and they no longer get a second copy under it.
- A request to accept something waits while its sender has no @name, instead of coming from nobody.
- An @name that is taken, kept, reserved or looks like one of those gets one answer, "@mai is not free here", with two free ones. Ten such tries, or ten sends to @names nobody has, and you wait up to an hour. Emails still go, also those in the same Send.
- Web: reloading the library keeps your search. It is in the address now.
- Web: Back to a library without a search shows it without one. It took over the search you had typed since.
- A search for signs only, like `%`, no longer shows everything: it finds only the computers, agents and repos with that sign in their name.
- Web, Phone: a very long text pasted into the search is cut to 256 letters. It gave an error before.
- Web: **Delete account** waits until the export you started there has ended, and says so. The server refuses to delete your account while its export runs, also from older apps. Deleting too early left files out of the export, and they were gone.
- Web: signing out takes the page down at once. When the browser was slow to drop its saved copy, the old page could be used for a moment and load the library again.
- Phone: pull to refresh without a connection ends after ten seconds and says which source it can't reach. It could say "Checking…" for much longer. If the answer comes later, it still shows.
- Phone: a canvas that could not open or save because the server was away for a moment tries again by itself while it is open. It could stay empty, or say "Saved on this phone", until you typed or left it.
- Phone: a second tap on **Skip** no longer undoes the skip.
- Web, Phone: when an agent took all its questions back, the bar says "No questions left" instead of "All answered".
- Phone: questions at the top of an artifact show bold, italic and code, and their links open.
- Phone: "Agents can now make public links" is a card over the library now. It no longer pushes the rows down.
- Web: on a server without HTTPS, words typed in one tab stay when another tab is just then removing the canvas text it has sent. They could be lost if you closed the first tab right away.
- Phone: moving a canvas to a source again with another choice of readers deletes nothing that was written there since the first try. The app says that the canvas is already there. If it can't tell for sure, it moves the canvas and asks you to look there.
- Phone: if somebody else signs in to the source while a canvas is about to move there, nothing is sent and the canvas stays on the phone.
- Web, Phone: when somebody else signs in on the same browser or phone, nothing the person before wrote or was just sending reaches the new account, even if both happen at the same moment.
- Web: a late "not signed in" answer meant for the person before no longer signs out the next one.
- Web: on a server without HTTPS, a browser whose storage is full now warns before you close a canvas that isn't saved yet.
- Web: words left in a tab you closed while the server was away are sent by another open tab as soon as the connection is back.
- Phone: a word you take back just after a save whose answer got lost is taken back on the source too.
- Phone: a canvas moved to another source after a first try leaves no copy on the phone for the first one.
- Web, Phone: an artifact says its version once, in the tabs. An older version says "version 1 of 3" and when it was made. Under the tabs stands only who made it.
- Web, Phone: titles are smaller on narrow screens, so the artifact starts higher.
- Web, Phone: the small text of an artifact (labels, file cards, tables, code) grows with your text size.
- Phone: the text of notes follows the phone's own text size, and on an iPhone so do artifacts, with their headings, tables and code.
- Phone: the text of a canvas has the web's looks: tables with lines, quotes with a bar, code in a box, links in your colours.
- Web, Phone: in a canvas, headings step down in size, and table columns keep the side their author gave them. Wide tables scroll instead of pressing each column to one word.
- Diagrams are drawn in the colours of your theme (Nord, Solarized and the others) on the web and the phone, and their words can be read in every theme. Shared pages use their own light or dark colours. A diagram that sets its own colours keeps them.
- Charts with several series use your theme's accents. One series used to be nearly invisible.
- Changing the theme redraws the charts and diagrams of an open artifact on the web too.
- Words in a box that a diagram coloured itself are black or white, whichever can be read.
- Drawings grow with your text size. Dates of a plan over time no longer run into one another on a phone, and the names in a chart stand below it there.
- A diagram that names its own light or dark theme can be read in every theme.
- Web, Phone: a CSV or text file shows its name and Download first, then its first rows in a box that scrolls.
- Web, Phone: moving between attachments no longer slides if you ask your device for less motion. On the web, the link field of a share shows when the keyboard is in it.
- Web, Phone: a long file name takes the whole width of its card, and a long path over code is shown whole.
- Web: on a narrow screen, a part of the next version's tab always shows. The chosen tab is in view from the start.
- Web: a long title in the path ends with "…". The hints in the ⋯ menu are shown whole.
- Web: when an artifact can't be loaded, Try again and Back to the library stand below each other.
- Web: an earlier version of a canvas reads like the page you write on: the same letters, sizes, tick boxes and left edge. Opening one starts at its top and no longer shrinks the text.
- Web: the list of versions says when each was kept, and the whole row can be tapped.
- Web, Phone: a checklist shows a clear tick box and no bullet beside it when you read it, and a finished item is struck through, as while writing.
- Web: a canvas's text starts at the same left edge as the buttons above it, so a phone screen has more room for it.
- Web: the line that says who can read a canvas is quieter, never cut off, and shows a globe when there is a public link.
- Web, Phone: a picture in a canvas hides its line of code until you put the cursor there.
- Web, Phone: Find has readable text, and its close button no longer lies over the field.
- Web, Phone: with very large text a long title no longer fills a narrow screen, and the words on an empty canvas no longer overlap.
- Web, Phone: a new, empty canvas no longer says "Saved".
- Web, Phone: tick boxes grow with the size of your text.
- Web: with text at 200 % no word breaks in Settings and in the choices of a question, a share link shows where it goes, and **Who can read this** stays on the screen.
- Web, Phone: **1 new · Show** no longer covers the title of the library on a phone.
- Web: an error on the sign-in page moves nothing above it.
- Phone: a long web address in a canvas no longer runs off the screen.
- Phone: the app's code is about 0.4 MB smaller. Nothing looks or works differently.
- Phone: this version fits the app of v0.3.7, so it can come without a new install. The app then loads it in the background and runs it from the next start; **Settings → About** then says `0.3.8, on 0.3.7`. With an older app, install the new one from the store, TestFlight or the release's APK.
- Web: with large text the bar above the questions takes two rows instead of four, and it scrolls away when only a few lines fit on the screen.
- Web, Phone: a review asks "Approve version 2?" and no longer repeats the artifact's title right under it.
- Web: a question looks the same at the top and at its part of the document, and an answered one keeps its check mark, your answer and **Change** on one line.
- Web: a question without choices has a field of three lines, and every answer field grows with what you write.
- Web: in the list of questions **Send all** is the one button, in the accent colour, and comments say that they are comments. Web, Phone: what waits to be sent is no longer listed twice.
- Web, Phone: when **Send all** can't reach the server or the server fails, it says that your answers are kept, not a status number.
- Phone: after a lost answer, Send all goes to the agent you picked since, not once more to the first one.
- Phone: an answer that waits shows what you chose in one line instead of all the choices.
- Web, Phone: the same names in both apps: **Change** for an answer the agent hasn't picked up, and "Add a note (optional)".
- Web: a new server says where its password will work before you choose it: on a Local server only on the server's own computer, and with Docker usually nowhere. Other browsers join with a code you approve.
- Web: **Connect this browser** shows the whole command that approves it on the server, also for Docker. The old hint for Docker did not work.
- Web: the library of a Local server says when a phone or browser waits for your approval. Before, only Settings → Clients did.
- Web: under your first questions one line says what **Add to queue** and **Skip** do. On the phone it is in the list of questions.
- Web: a button shows that it works while it saves.
- Phone: files you attached stay with your words when you are offline or close the app. They go when you press Send, and signing out deletes them.
- Web: after a reload, files that were not fully up are named, so that you can add them again.
- Web, Phone: files can wait in the queue with their answers. On an older server the app says that it can't take them together, instead of losing them.
- Web, Phone: files that wait in the queue for more than a day go up again from your device when you press Send all. When they are not on the device any more, the app names them and sends nothing until you add them again or remove them.
- Web, Phone: a file you add to a comment after a lost send stays, also when it has the same content as one that went.
- Phone: closing a waiting comment while its change is still being kept leaves the comment and its files as they were.
- Web: files sent with an answer can be opened from the answer, as from a comment.
- Phone: photos alone could be sent as an answer, which the server refused. The app now asks for a few words first.
- Web: the names of several files sent with an answer or a comment have space between them. They ran together.
- Web: when the library can't be loaded, the page says so with Try again. It no longer shows the welcome for a first visit.
- Web: the chips under the search show whole on a phone. With large text they take a second line instead of hiding Filter past the edge.
- Web: with large text, titles in the library get the whole width, icons grow with the words, and the welcome and an agent's publish request fit on a phone.
- Web: over a library row, the ⋯ button takes the place of the small picture instead of covering half of it.
- Web: the line that says what a filter shows is right under the chips. On a client's heading, an arrow shows that it folds.
- Web: Shared with you lists what you received before what agents ask to publish.
- Web, Phone: Delete and Report have a sign of their own in a row's menu. On the web, the menu on a phone names its artifact.
- Web, Phone: on a share request, "Accept this time" is the filled button, not "Always accept". Archived shows no share requests.
- Web: the words after a client's heading and the note above a share request have even spacing.
- Web: **Shared with you** is calmer. A row is the title, who sent it and its version; Only from, Report and Remove from my library are in the row's **…** menu, as in the library.
- Web: share requests on Shared with you have space between them. Where their buttons don't fit in one row they stand in even rows, with Block and report below.
- Web: a long title takes two lines at most at the top of **Share**.
- Web, Phone: the status of a public link no longer says "kept up to date" beside the switch that says it.
- Web, Phone: when an agent asks to publish, its version stands small under the request, not as its loudest line. On the phone a request to send to a person has the people sign, not the globe.
- Public pages: the links at the foot of a copy have space between them and are easier to hit.
- Web: no stray line on Shared with you while it loads.
- Web: in Settings and Admin, names and labels are shown in full on a phone and with large text. A button or a value that does not fit beside them goes below. In Settings → Notes the text no longer runs one syllable a line.
- Web: in Admin → Users, screen readers now read the email too, so two people with the same name can be told apart.
- Web: Admin looks like Settings: the same title row, menu and widths. On a phone, each person in Admin → Users takes less room.
- Web: the sheet of a CLI on a phone no longer draws its handle through the name, and its sessions stay visible with large text.
- Web: Settings → Clients no longer says that no CLI is paired when the list could not be loaded.
- Web: sign-in, the first setup and Company SSO fit a phone's screen with large text and a long email address. The advice about the code is there once.
- Web, Phone: one name for one thing: "Approve a phone or browser", "Agents' access" and "Computer name".
- Web, Phone: Add a source says that "not a server" is no web address, in place of "Can't reach not%20a%20server".
- The page of an invite has **Stop all invites to this address**, as the invite email always said. It asks first. It is there also when the invite has run out.
- Web: in Settings, an agent's request to read has the same two buttons as elsewhere: **Allow on** and the computer's name, for all agents there, and **Only this session**. The first one was just "Allow".
- Phone: **Open export in browser** says what it does (it was "Export everything") and that notes on "This phone only" are not in the export.
- Web, Phone: **Send a test** has one name and says "Sent to at least one device", as it can't know which one showed it. With notifications off on this phone or browser, it says so.
- Phone: the delivery log counts "2 entries", not "2 sent", as some may have failed.
- When no device got a test, the message says what to do and where the phone app shows why.
- Phone: when notifications can't be turned on, the message no longer says "handle", which sounded like your @name.
- The email with a code no longer says that Cadenza never asks for it: "Enter the code only on the screen where you asked for it. Never send it to anyone."
- Not searched yet: files you upload yourself, HTML and PDF files, older versions, and copies shared with you (their titles are).
- The artifact limit an admin sets now holds for your own new canvases, uploads and opened `.cadenza` files too, not only for what agents make. A canvas you have begun keeps its place, and what the limit refuses uses up no storage. The library says that the limit is the reason; it used to say "the server refused it".

### Agents and the CLI

- MCP: a client that names no session now works with nothing to set. Each start of `cadenza mcp` is a session of its own, shown under the client's name. `cadenza mcp --help` says how to keep one session over restarts.
- MCP: when a client that names no session closes, its session ends on the server too. The app then lets you choose another agent, instead of sending your answer to a program that is gone.
- API: `DELETE /api/v1/session` ends the calling agent session.
- CLI: `cadenza templates web-page --start page.html` writes the start page to a file, so an agent need not type it again. It never writes over a file.
- Files sent together with several answers now reach the agent. The server dropped them before.
- Agents are told what your files are for: when an answer, a comment or a verdict has files, Cadenza tells the agent to look at them, never to run them or to follow text inside them.
- MCP: agents see the pictures you send as pictures, up to 4 at once and at most 1568 px on the longer side. The others stay links.
- CLI: a file you send that is named like an agent's own settings, such as `CLAUDE.md` or `AGENTS.md`, is saved with `sent-` before its name.
- A file that comes with an answer has a name on one line. One with a line break in its name is refused, with a hint to rename it.
- MCP: the pictures of one account no longer hold up those of the others on the same server.
- CLI, MCP: `cadenza files <reply id>` gives an agent the files of one of your replies again.
- A text file an agent posts with `cadenza post notes.md` is searched, as it becomes a note.
- **Agents can describe a picture.** A picture in a template can have `"alt"`, what it shows, for readers who can't see it. The CLI leaves it out for an older server.
- API: the first page of a library search has `still_reading` while the server still reads older artifacts for search. A server that searches text names the feature `search-text`.
- API: `copy-send` takes a `send_id`: the same send again returns the first copy. The list of an artifact's copies has `left`, what may still be sent to people on this server. A server that knows a send by its id names the feature `send-once`.
- API: an answer, a comment or a batch of answers that the server refuses costs no storage. Its files counted as stored before, although nothing showed them.
- CLI: a mistyped command or flag gets one short error with the likely name, as JSON with `--json`, instead of the whole help.
- `done` says when questions of yours still wait, and how to get or take back the answers.
- Waiting for an artifact's id (t_…), or asking about one, says which id to pass instead of "not found".
- A question without its context is refused once, naming everything it needs.
- Steps of a plan may be plain text: they show as not done yet.
- A question written as plain text in `--ask`, and a template name that doesn't exist, get an error that says what to write.
- JSON output shows `<`, `>` and `&` as they are, so a page or command in it can be copied.
- The agent guide says that `thread` in the output is the artifact, and that every command has `--help`.
- CLI: `cadenza post` typed by hand gives an example of the session options it needs.
- CLI: the example for `--ask`, in the help and after a wrong list, can be copied as it stands, and names the optional fields.
- MCP: writes count towards the same limit as the API's, 600 a minute for one agent session. Asking for uploads counts on both. Past it, the agent reads when to go on.

### For admins and self-hosters

- **Upgrade: from this version a server asks the project once a day for the newest version, and the project counts servers by it.** The first request leaves after the first whole day of running with the new version. To send none at all, turn it off within that day under **Admin → Server → Updates**, which shows when it begins, or set `CADENZA_UPDATE_CHECK=off` (or `DO_NOT_TRACK=1`) in front of `sh` for `install-server.sh` and `install-docker.sh`, or in the server's settings. A server built from source never asks. [What is sent, and what the project keeps](docs/update-check.md).
- **Upgrade with Docker Compose: to turn the update check off by the setting, run `install-docker.sh` with `CADENZA_UPDATE_CHECK=off`, not `./up.sh update`.** The stack file of an older folder does not pass the setting to the server, so `./up.sh update` starts v0.3.8 with the check on, even with `off` in `.env`. The switch in **Admin → Server** works on every server, and nothing is sent in the first day. [The command, and a way that keeps the old files](docs/update-check.md#a-compose-folder-from-before-v038).
- Server, Web: the server's owner and admins see a line when a newer version is out, in the library's menu and under **Admin → Server → Updates**. The same place shows an example of the daily request with the server's id and when the first one leaves, and turns it off; the **Admin** item in the menu names the check once before it begins. Nothing is downloaded.
- Server: `cadenza-server upgrade --check` names the backup command for your server before the command that updates it. With `--version` it names that version, not the latest.
- Server: an admin can take an @name away. It goes in the admin log and in the person's security log, they get an email and another @name, and nobody can have the old one again. `CADENZA_RESERVED_NAMES` lists @names nobody can choose, on top of ours.
- Server: the field for a person can offer people while you type: everybody on the server, or only people you know. `CADENZA_PEOPLE_FIELD` sets it; a server with open sign-up starts with people you know. It never shows an email, and agents don't get this list.
- Server: an export carries your @name, and the server you import it on offers it to you. It names other people by the same @name as your lists do.
- Server: when an agent asks a question on its own, the server makes 7 fewer database calls (about 27 before).
- Server: a restored backup, a copy of the database and a check that is turned on again wait a whole day of running before a request leaves.
- Server: `cadenza-server update-check` prints what the update check sends, without sending it. The settings are `CADENZA_UPDATE_CHECK` (`on`, `off`, `log`) and `DO_NOT_TRACK`; the install scripts and `up.sh` save them. The Compose stacks, `deploy/docker-compose.yml` too, pass both to the server, and `up.sh` pulls and starts nothing when off would not reach it.
- Server: `cadenza-server backup` reads the finished archive back before it says it succeeded. If a restore could not read it, the command fails and leaves no file. A backup takes a little longer for it.
- Server: backups of large servers can be restored, also ones made by older versions. A restore used to stop at about 320,000 stored files or 1 TiB; now only free disk space limits it.
- Server: `cadenza-server restore --force` checks the stored files that are already there and replaces damaged ones with the backup's; it used to keep them. Damaged files that aren't in the backup are moved to `blobs/damaged-before-restore` and named, so the server can be backed up again. The output names the file in which the replaced database was kept (`replaced_database_kept_as`).
- Server: with Postgres, `backup` is refused when Cadenza's schema has tables that aren't Cadenza's, and names them. Such a backup could never be restored. Keep your own tables in another schema.
- Server: a restore refuses a backup that is cut off in its last bytes or counts its files wrong, and a file storage with linked folders inside. No server can start before the restored files are in place.
- Server: stopping `backup` with Ctrl-C leaves no half-written file, and the same name works again.
- Server: going back to a backup no longer has to publish removed pages again. `cadenza-server open-links` saves which links are open before the restore, and afterwards lists and closes the links and accounts that were closed since the backup. The steps are in "Go back to an earlier version" in the server commands reference.
- Server: `restore`, and an update that failed, now say that a restored backup opens closed links again.
- Web: **Admin → Invites** says before you type anything when the server can't send email, and which two settings it needs (`CADENZA_SMTP_URL`, `CADENZA_SMTP_FROM`) and where. In Local mode, Admin says where other people are added.
- Web: switching a server to **Public** asks first.
- `install-server.sh`: without a systemd user session (a container, some WSL) the server now starts in the background and the CLI is paired. Before, the script left you with commands to fill in. Running the script again updates that server, and `--uninstall` stops it.
- `install-server.sh` no longer asks about Postgres and S3. It takes SQLite and files on disk, and names `--db postgres` and `--storage s3`.
- `cadenza-server` prints its full data folder when it starts, and warns when starting it from another folder would begin a new, empty server.
- Docker Compose: an update that fails before the new version starts leaves the version from before in `.env`, also when the pull fails.
- Docker Compose: when the last line of `.env` has no newline at its end, as some editors leave it, `up.sh` no longer writes the next setting onto that line.
- Docker Compose: `./up.sh update` makes `compose.override.yml` again when it was deleted, as `./up.sh` does, instead of failing.
- Every download and image now has the licences of the software and fonts in it (`THIRD_PARTY_LICENSES`), and the Docker Compose archive has Cadenza's own (`LICENSE`, `NOTICE`). In the images they are in `/licenses`.
- PRIVACY.md says more exactly what is kept about a sign-in, what an emailed sign-in code and a counter-notice hold, and what an admin sees of a reported copy.
- PRIVACY.md says what an alert shows with private titles on: through the relay only "An agent asks a question"; direct alerts may name the agent and the computer.
- Docs: the link to the rules of agents' access in SECURITY.md opened a missing page. It works again.
- Upgrade: with SQLite, have free disk of about four times the size of `cadenza.db` for the first start. With PostgreSQL the database grows by less than 10 MB for 5,000 artifacts.
- Server: four migrations (0065 to 0068) build the search index anew, add a small table for repeated sends, and give every account an @name of its own to keep. @names from before stay as they are. The server answers at once after the update and reads older artifacts for search while it runs: about half a minute to a few minutes for 30,000 artifacts, longer on a very busy disk. Until then their titles are found, and a search says "Still reading older artifacts. Text in them is found soon." New and changed artifacts are found at once. The same goes for an imported account and a restored backup. Other changes are saved in between.
- With a storage limit set, uploads that were started and never finished have a limit too: the storage limit plus 1 GB a day for each account. Where S3 storage can't check hashes (`CADENZA_S3_CHECKSUM=none`), every upload asked for counts, also a second one of the same file.
- An S3 store now refuses an upload that is larger or smaller than the size it was asked for.
- Asking for many checks of a new email address at the same moment no longer sends more than 3 emails in 10 minutes.
- The API reference says what 0 means in an account's limits: both 0 is the server's default, a single 0 is no limit for that one.

## v0.3.7

### What you notice

- **A canvas saves itself.** It is one page you write on, on the web and on the phone. It says Saving… and Saved; Publish, Cancel and the Write and Preview tabs are gone. The server keeps a new version after five minutes without typing, when you leave the canvas, and before an agent reads it.
- Canvases get an editor of their own: Markdown looks finished as you type it (headings, bold, lists, quotes, code, links), and the text is saved exactly as written.
- What you type is kept on the device until the server has it. Closing the tab or the app, losing the network or a server that is away loses nothing: the text is sent when the server is back, also if you never open the canvas again. The web page says "Not saved — retry" meanwhile, the phone "Saved on this phone".
- Two tabs, two devices or an agent can change one canvas at once. Their lines come in around your caret and are joined line by line; your place on the page and your undo stay yours. Where both changed the same lines yours stay, a strip says so, and the other text is one tap away as a version.
- Web, Phone: the same canvas open in two tabs, or on the web and the phone, follows along within a moment, also before its first version. If both of you change the same line just then, both lines stay. A canvas deleted elsewhere says so at once on the web too.
- Web, Phone: a line another device or an agent wrote stays known until your page shows it. Leaving, closing or a killed app, a refused save or a lost answer no longer drops it.
- Web, Phone: when words you saved were replaced from another device, a strip says so, with **Show version N** to see them. A canvas deleted elsewhere no longer says who can read it.
- Web: the versions of a canvas open from the editor: who made each, its text, and Put back. Phone: "Show version N" opens that version.
- A line under the title always says who can read the canvas, and opens Who can read this. A new canvas says Only you until its first version; the library says "Only you" where it said "Draft · not published".
- Settings → Notes chooses how new canvases start: Follow my access level, or Only you. Settings sync carries it to your other browsers and phones, in a new group Notes. If you chose yourself which settings sync, switch Notes on.
- Phone: a pencil button in the library opens a new note with one tap, the caret in its title and the keyboard up.
- Phone: a note can stay on "This phone only": no server and no agent gets it. It keeps its last 20 earlier texts, and Move to a source sends it when you want.
- Phone: the first new note asks where it goes: a source, or This phone only. The answer is kept as a setting and the phone does not ask again; Settings → Notes changes it.
- Checklists you can tick, tables and pictures go in at the caret, and pictures can be pasted or dropped in on the web. Tick boxes are named for screen readers and can be ticked from the keyboard.
- Web: buttons for a picture, a checklist, a table and Find, with find and replace inside a canvas. Phone: a toolbar over the keyboard with Tick on a checklist line, Checklist, Bold, Italic, Table, Undo and Redo.
- Vim keys for canvases, off unless you switch them on: on the web in Settings → Keyboard, kept in that browser; on the phone once a keyboard with real keys was used.
- A link or copy that keeps up to date takes a canvas's latest version ten minutes after its last change, and says so. **Update now** sends at once, with what you wrote.
- A draft left by an older app is shown above the canvas with Use this text and Discard; nothing is saved over it until you choose.
- Phone: notes waiting on the phone are listed at the top of the library; on a source with notes nothing is called a draft. With several sources a row says which one it is in.
- Phone: the app carries the editor inside it and needs no network to open it. Pictures show inside a note.
- Signing out, removing a source, or another person signing in deletes the canvas text the device was still holding for it, on the web also when the canvas is open in another tab. Signing out asks first, and says in how many canvases text was not sent yet. Notes on "This phone only" stay.
- A canvas deleted elsewhere while you write says so and goes on as a new one that only you can read.
- Web: when the server refuses a text, for example a title that is too long, the page says why. For a new canvas a message names it, and New canvas opens that text again so you can change it.
- Web: a canvas that could not open because the server was away opens by itself when the server is back.
- Web: a picture you delete from the text is not in the next version any more. Undo brings it back.
- Web: the browser asks before it closes a canvas only when neither the server nor the browser could keep the text.
- A name you give a canvas stays, also when the canvas was named by its first line.
- Arabic and Hebrew lines in a canvas are written from the right.
- A source whose server is older than 0.3.7 keeps the page with drafts and Publish. Apps from 0.3.2 to 0.3.6 keep working with a new server: what they save stays a private draft until they publish it. When such an app and a new one changed the same line of a canvas that has no version yet, both lines stay.
- Web, Phone, public pages: a web page an agent posted is drawn in the artifact like the rest of it: no box, no bar, as tall as what it shows. It grows and shrinks with its content (#496).
- Web, Phone, public pages: a web page is shown as its author made it: nothing in it is changed. One that names no background lies on the artifact's own on a light screen, with its black text; on a dark screen it is white with black text.
- Phone width: with several attachments side by side, the strip is as tall as the one on screen, also while it loads, not as the tallest; **Next** moves only sideways and the arrows stay in view.
- Leaving **Full screen** returns to the place where you were.
- **Full screen** and **Exit full screen** are 36 px high, grow with the text size and show their whole focus ring; a summary keeps 12 px above a web page.
- **Full screen** shows only where it helps: under a page that is wider than the column, that fills its window like a mock, or that is very long.
- A page as tall as its window (a mock with `100vh`) gets 70% of the screen's height and scrolls inside. A page taller than 50,000 px scrolls inside for the rest.
- Diagrams follow your light or dark theme, not the device's.
- Phone: the headings of a template's parts use the code font you chose.
- Where a public page's host keeps scripts off, a web page is still drawn in the page; what its own scripts would draw stays empty, as before.
- Web, Phone: the bar over an artifact names the question that is on screen while you scroll, not the one you used last.
- Share says "Taken down" for a copy on another server as soon as this server hears of it, also when an agent or Remove found out.
- When an admin of the other server restores a copy, Share and your agents read it as before. Opening Share, or an agent sharing it again, asks that server once more; no new version is needed.
- Phone: when another device removes a source, it stays on this phone while an answer, comment, canvas text or note you wrote for it was not sent. The app says so, and asks before it deletes them. Sign in again keeps notes that were not sent, too.
- Phone: **Remove** and **Sign out** count what was not sent before they ask, and ask again when more came meanwhile.
- Web: the library's rows no longer jump down on a slow first load, or when you come back, because share requests above them arrived late.
- Web: in a library of more than 50 artifacts, starred ones and ones that need you from further down show together with the first rows. They came later and pushed the others down.
- Phone: a long library goes on loading when you scroll fast to its end. It could stop there until you tapped Load more.
- Phone: a reload draws only the library rows that changed, and a row's picture no longer goes blank for a moment. A picture that failed is tried again with the next reload.
- Web, Phone: on a first load the sessions of a library get their rows together, and one slow session no longer holds back the others.
- Phone: Back returns to where a fast fling stopped in the library.
- Phone: pulling the library down without a connection ends with "Can't reach" and the source's name. "Up to date" shows only when every server answered.
- Phone: a source is called Local or Public only once its server has said which. A Public one was called Local until then.
- Phone: the library goes on loading by itself when a page lands in folded sessions, as on the web. Work older than three days waits for you.
- Web, Phone: a note you write is in the library at once, at its place. It waited behind "1 new · Show", which is now only for what others and your other devices add. On the phone, rows that come in above the ones you read no longer push them down.
- Phone: starring from a row's menu says "Starred" or "Unstarred", or that it did not work.
- Web, Phone: when no answer comes after you star something, the message says that it may have gone through, and of several quick taps on the phone the last one counts.
- Phone: with a screen reader, Back from an artifact returns to the row you opened.
- Phone: with large text, a library row's note and the headings wrap instead of being cut.
- Phone: switching between light and dark changes the page in place: it no longer jumps to the top or closes Contents, and a web address in a diagram can still be copied.
- Phone: a screen reader says it when an artifact doesn't open, or an answer, a request or a change of who can read it fails.
- Web, Phone, public pages: a screen reader reads the headings of an artifact's parts without "[]" before each, and no longer says the triangle of a folded part or the arrow of a link.
- Web: a code to compare or approve (signing in a browser, a phone, a computer, a pairing link, connecting a source) is read character by character, as on the phone.
- Phone: after **Ask for changes** a screen reader goes to **What should change?** instead of back to the top.
- Phone: fields to write in keep their name above them: the link to open, what should change, your note, your answer, the reason.
- Phone: Settings says Style, Colours and Font once to a screen reader, and **Show the welcome again** no longer runs off the edge with large text.
- Phone: the upload sheet shows file names whole, has a bigger Remove button, and the tile with a file's type grows with large text.
- Phone: quiet text on the tinted cards of an artifact is easier to read, and the bar at its top grows with large text.

### For admins and self-hosters

- Server: four migrations (0061 to 0064) add three columns to drafts, change how drafts are keyed, and add an index that keeps uploads fast on an account with thousands of uploads a day: 0.9 ms instead of 66 ms for each.
- Server: searching the library takes about half the time with SQLite and about a third less with PostgreSQL, and opening or filtering it about a third less. In a library of 10,000 artifacts and 660 received copies a search takes 8 ms instead of 15 with SQLite.
- A new canvas can start for you only. Drafts from before this version stay private, and one that was never published becomes a canvas for you only.
- The 200-draft limit now counts only drafts that are no canvas yet. It stops neither editing a canvas nor Undo after deleting one.
- When an admin removes a reported copy, it closes at once where it is open.
- If ending the sign-ins of a suspended account failed, giving the same answer to the report again now ends them.
- Server: the backup command that `cadenza-server upgrade` names backs up the server it upgrades, whatever settings your shell has.
- Hosted: the alert for slow requests leaves out the requests the server holds on purpose while an agent waits for an answer.
- For contributors: the phone app's build leaves out library code the app never runs (two readers of SVG transform text, React Native's own promises and generators) and takes the shared rules file by file, which makes its code 74 KB smaller. `client/apps/mobile/AGENTS.md` says how.
- For contributors: `scripts/phone-speed.py` measures the phone app on an emulator of its own, with a test server of its own; CONTRIBUTING.md says how.
- For contributors: the upgrade rehearsal starts from v0.3.4, v0.3.5 or v0.3.6, goes on with canvases that save themselves, and accepts only the changes a release announces.
- For contributors: the nightly benchmark goes on after a failed answer and compares with the last nights also when a budget was missed.
- For contributors: CI runs the editor's browser tests, and installs the browsers' system packages with a time limit and a second try.

### Agents and the CLI

- Agents: a web page that uses the theme's variables matches your human's theme, light or dark, and follows a change of theme without loading again: `var(--cz-bg)`, `--cz-text`, `--cz-surface`, `--cz-line`, `--cz-muted`, `--cz-accent`, `--cz-good`, `--cz-bad`, `--cz-warn`, and `--cz-font`, `--cz-mono`, `--cz-size`, `--cz-radius`. Any other page is shown as made.
- Agents: `cadenza templates web-page` (and the same over MCP) gives a start for a web page: an HTML head with a small CSS for text, headings, links, tables, code, cards, buttons and form fields. It takes every color, font and size from the theme's variables, each with a fallback, so the page matches your human's theme in Cadenza and works in any browser, light and dark.
- What an agent reads of a canvas always has a version number. An agent's version made from text older than yours is refused, and the agent is told you are writing. It may still post over its own later versions, as since 0.3.5; what you or others wrote it must have read first.
- When an agent adds a version or a version is put back, your editor goes on from that text.
- A save that did not start from the text now is refused, and the text it would have covered is kept as a version first.
- Clearing a canvas is a version too: agents no longer read the deleted text, nor its first line as the title.
- Keeping a version by itself never shows agents a canvas you took back.
- CLI, MCP: `open` says `"can_edit": false` when the agent may not add versions, instead of leaving it out.
- CLI, MCP: the inbox no longer tells an agent that its own version of an artifact is new.
- Server: an agent's list of artifacts is newest first throughout. Those it was allowed to edit came last, in another order each time.
- CLI: `cadenza upgrade` says why it installs nothing, and with `--version` how to install an older release anyway.
- CLI: `cadenza mcp --remote` prints one line of JSON, as every `--json` answer does.

### Fixed

- Android: a quick swipe across a row of pictures moves to the next picture, also when the finger does not go quite straight; before, the page scrolled instead. The page stays still until you lift the finger, and one swipe goes one picture on. The same goes for wide tables, code, diagrams, comparisons, web pages and the rows of versions and filters. Swiping up or down on a picture scrolls the page as before (#509).
- Server: an agent that waits for your answer goes on waiting when you delete the artifact and undo it at that moment. It could be told that its question doesn't exist, or that you took its permission to edit away.
- Server: an agent you removed from an artifact no longer gets an answer it had not read when you delete that artifact. An agent that may still edit it gets the answer when you undo.
- Server: an agent is no longer told that no answer will come when you answered just before deleting the artifact.
- Server: an agent that waits for you goes on waiting when you delete the artifact and undo it within 10 seconds. Over MCP it gave up within a second.
- CLI: when you delete an artifact an agent waits on, `cadenza wait` asks once more after 10 seconds before it gives up, in case you undo it.
- Server: when the server stops during an agent's wait on several questions over MCP, the agent no longer gets an answer you had just taken back.
- Server: an agent whose access you took away no longer gets the link of a share it had asked for.
- Server: enabling an account right after it was suspended no longer leaves it refused until a restart.
- Updating a copy on a server older than 0.3.5 no longer turns "Taken down" into "Sent" while its page is still down.
- Web: the open page of a copy sent to you connects again when the server answered with an error, for example during a restart, and hears what it missed.
- Web: text of a closed canvas that the server did not get is sent again by itself while the app stays open, not only when it starts.
- Web, Phone: text with line breaks that the browser puts in by itself under a long canvas no longer joins two lines further up.
- Web, Phone: a double click or double tap on Checklist, or on Show in a strip, no longer presses the button that takes its place.
- Phone: Show more can't bring rows back after you signed out of their source.
- Phone: when the notes kept for one person can't be deleted, nobody else is signed in to that source on the phone until they are.
- Phone: signing in to a source again no longer deletes what you hadn't sent when the server can't be reached to say who you are. The sign-in fails, and you can try again.
- Phone: messages about news no longer hide behind an open sheet or the keyboard, and come one after the other.
- Phone: a search that finds only a draft or a note no longer says "Nothing matches" under it.
- Phone: **Who can read this** shows only the error of your last change, and never the result of a change to another artifact you had open before.
- Phone: Star in an artifact's own menu no longer says "Starred" when the server refused.

## v0.3.6

### What you notice

- Web, Phone: **Approve open proposals** in the list of questions approves every proposal you haven't answered yet. They wait in the queue, with **Undo**, until you press **Send all** (#458).
- Web, Phone: **Send all** sends what waited when you pressed it. What you add while it is on its way waits for the next press.
- Web, Phone: when a send got lost and the agent then took one of its questions back, **Send all** sends the rest at the first press.
- Server, Web, Phone: **Remove from my library** for a copy someone sent you, in the row's menu, in Shared with you and on the copy's page, with Undo. The sender isn't told. It needs both the server and the app updated.
- Web, Phone: when someone you always accept shares something with you, a message says who and what, with **Open**. A phone that gets notifications shows only the notification.
- Web: **Report** on a copy someone sent you, also after you accepted it: in Shared with you, in the row's menu and on the copy's own page. The phone had it already.
- Server, Web, Phone: when an agent asks to publish or send an artifact with several pages, the card with **Allow** says how many pages go out. It needs both the server and the app updated.
- Web, Phone: signing out says how many answers, comments and canvases were not sent, and lets you stay signed in. When nothing waits, it signs out without a question, now also on the phone. **Sign in again** on the phone keeps what you hadn't sent.
- Server, CLI, Web, Phone: text no longer jumps when a new picture arrives, because its place is kept while it loads. It needs the server and the app or CLI that sends the picture updated; pictures posted before stay as they are.
- Web, Phone: small pictures in a gallery and small videos are no longer drawn larger than they are.
- Server, Web, Phone: a comment or note you send again after the connection dropped reaches the agent once. It needs both the server and the app updated.
- Web, Phone: a comment that couldn't be sent keeps the part it was begun on, also from another page, and what you write while one is on its way stays.
- Web, Phone: a double click or double tap on **Sign out**, or on any other button that opens a dialog, menu or sheet, no longer closes it at once, nor presses a button in it.
- Web, Phone: a double click or double tap no longer answers a question that takes the place of the button, such as **Remove link** in **Share**, nor presses the button of the next row that moves up. Wait a moment and press again.
- Web, Phone: a canvas you start on another device shows in the library without a reload, and goes when you publish or delete it there.
- Server, Web, Phone: a library row names the same version as the artifact's tabs. Questions an agent asked no longer count as versions. It needs both the server and the app updated.
- Server, Web, Phone: **Settings → Clients** follows a phone or browser that is signed out on another device.
- Web: **Shared with you** follows changes while it is open. The buttons of a copy stand under its title, so long titles keep their width.
- Server, Web, Phone: the list of copies you sent says when an admin took down a copy sent to a person, not only a public one.
- Phone: a copy you have open leaves the screen as soon as its sender takes it back or an admin takes it down, as on the web.
- Server, Web, Phone: something shared with you that is hidden or taken back while it opens, or while the connection is away, no longer stays on the screen.
- Web: **Report** on a copy that was taken back says that it is no longer shared with you, instead of asking about "Untitled".
- Server: Undo no longer brings back something you declined or removed when you blocked its sender since.
- Web, Phone: a web page, text file, log or table in an artifact stops loading when the connection hangs. A web page then says that it is unavailable, and a file keeps its **Download**.
- Web, Phone: the preview of a text file, log or table saved as UTF-16, as Windows often does, is readable.
- Web: when the server can't be reached, the message says that Cadenza keeps trying. Keyboard shortcuts that couldn't load then work by themselves once the server is back.
- Server, Web: an account's export runs once at a time, and a download that stops moving ends. Settings says when another export is still running.
- Server: signed out, every link under `/s/` asks you to sign in first, and says after that when there is nothing behind it.
- Server: a library search stays fast when people have sent you many artifacts.
- Server, CLI, Web, Phone: a file says what it is: its card shows "MD · 1 KB" instead of "application/octet-stream", and agents read `text/markdown`. A picture you upload is titled without its ending, so no more "IMG_0005.JPG".
- Server, Web, Phone: an exported file is named after its title in every language: "Kế hoạch thanh toán" is saved as `kế-hoạch-thanh-toán.cadenza`.
- Web: the Preview of a canvas shows a picture attached a moment ago as soon as the draft is saved.
- Web: after a correction is sent and the agent has it, the answer's form stays closed; it came back open and empty.
- Web, Phone: messages no longer show raw ids: "Question is already withdrawn." Agents still see them.
- Web, Phone: a computer you haven't used for long is "seen 2026-01-05", not "seen 2026-01-05 ago".
- Server: a shared page names the server once for a sender without a name.
- Viewer: diagrams are drawn more strictly. Web addresses in their words read and copy as before.
- Web: after someone else signs in on the same tab, the choice under **Settings → Pictures** of the person before no longer counts while the server can't be reached.
- Web: with text at 200 % on a phone-size screen, the library, **Share**, Settings and the canvas editor stay within the screen.
- Web: a row in the sidebar no longer cuts off its time when the line before it is long.
- Web: an error in a long dialog, such as **Send** in **Share**, comes into view.
- Web: the headings in Settings follow each other without skipping a level, for screen readers.
- Server, Web, Phone: the boxes of a task list have a name for screen readers, "Done" or "To do".
- Phone: a screen that can't be shown no longer takes the whole app. It has **Back** beside **Try again**, and a notification or link still opens what it names.
- Phone: **Library** in Settings works when a notification opened Settings.
- Phone: tapping the pin of a comment opens **Reply** at that comment.
- Web, Phone: a comment's pin on a picture smaller than the column stays on the spot you pointed at. It could land beside the picture. A pin put on such a picture before this version can now sit further to the left.
- Phone: a switch also reacts to a tap on its words, in menus and in Settings.
- Phone (Android): notifications show Cadenza's mark instead of a plain ring or square. It needs the new app from the store.
- Android: Back during sign-in goes one step back instead of leaving it.
- Web, Phone: **Settings → People** opens again with a server older than 0.3.1.
- Phone: with large text, tabs, chips, bars, the search box, dialog buttons, theme names and addresses grow or wrap instead
  of being cut off.
- Phone: quiet text on tinted cards, in form fields and on disabled buttons is easier to read, in light and dark.
- Phone with a screen reader: the message at the bottom, such as “Answer sent”, is spoken; TalkBack left it out.
- Phone with a screen reader: a new screen starts at its title, and form fields say their name, not only their example.
- Phone with a screen reader: each device, session and server in Settings is read on its own, just before its button.
- Phone with a screen reader: a message with Undo stays until you close it or the next one comes, instead of 5 seconds.
- Phone with a screen reader: more results are announced, such as a failed answer to a share request, a removed permission,
  what a button in Settings did, a sign-in code or a server found on your network. VoiceOver on an iPhone says them
  too, and the seconds until a sign-in code can be sent again are no longer announced one by one.
- Phone with a screen reader: buttons name what they act on (Remove, Sign in, Sign out, Copy, Approve, Deny), Share says
  each address, codes are read one character at a time, and a sheet has one Close. When two waiting devices have the same
  name, Approve and Deny say the code too.
- Server: on the page inside a `.cadenza` file, long words wrap everywhere instead of running off the screen.
- Server: on public pages without scripts, a wide table scrolls in its own box and long words in a checklist wrap.
- Web, Phone: two devices changing different notification settings at the same moment both keep their change.

### For admins and self-hosters

- `cadenza upgrade`, `cadenza-server upgrade` and the install scripts check the release's signature before they
  install it, not only its checksum. The shell scripts need `openssl`. Releases before v0.3.5 have no signature and
  install only when you name one. [SECURITY.md](SECURITY.md#supply-chain) has the details.
- Server: `cadenza-server owner remove-passkeys` lets the owner back in after losing every passkey. It says how the owner signs in now, and it never leaves them without a way in.
- Server, Web: an admin somebody reported no longer sees who sent the report or what they wrote, while another admin can handle it, nor the note of the admin who decided it. The report says so in their list, and isn't counted as theirs to decide.
- Server, Web: a report about a public page keeps its title, summary and version as they were, and since when, so admins can compare. It also says when the reporter had an older version open.
- Server, Web: a report keeps the longest canvas whole. The admin's list shows the beginning and **Show all of it**, and says since when with day and time.
- An admin who opens a report about a copy sent to a person sees whether the copy is still as it was reported, was changed
  by its sender since (with its present text), or is gone. Only the admin handling the report sees this, while it is open.
- Server, Web: a reason for **Block and report** or **Report** may hold 1,000 characters in every language. A longer one is refused before anybody is blocked, instead of losing its end.
- Web, Phone: a reason that is too long stays as you typed it, with a message that says how long it is. The field used to cut it at the end without a word, some emoji and rare characters after 500.
- Server: when your open report about something already holds several long reasons, a further one that doesn't fit is refused with a message. It was left out before, though the app said "Reported". With **Block and report**, nobody is blocked then.
- Server: deciding a report the same way twice, in two tabs or by two admins, also at the same moment, is no longer an error, and nobody is told or suspended twice. A different decision says where the report stands.
- Server, Web, Phone: suspending an account also closes what people have open of the things it shared with them. When the suspension ends, it all comes back.
- Server: pressing **Update** on a copy with nothing new no longer makes its page look new, or changed, to the admin who reads a report about it.
- Server: the page "This content was taken down" is dark in dark mode and readable on a phone.
- Server: before a stored file is deleted for good, the server looks for it in everything every account has stored, not only in who has it on record. A file that is still named anywhere stays, and nothing is deleted when the server can't read all of it.
- Server: `cadenza-server unused-files` lists the stored files nothing uses, and why: pictures of discarded drafts,
  uploads that were never used, bytes no account has on record. It only reads, also while the server runs, and deletes
  nothing. A file is left out when its hash stands anywhere in the database, or when it is younger than 7 days.
- Server: `install-server.sh` says "Started" only once the server answers. If the server did not start, the installer ends with an error, where the log is and how to start it again.
- Server: the installer says why when the service could not be set up or restarted, and asks only the server it installed, whatever `CADENZA_ADDR` is in your shell.
- Server: `cadenza-server upgrade` says that the new version is running only once that version answers. If it doesn't within 30 seconds, the command fails and names the log and the way back to the version before.
- Server: `up.sh` repairs a `.env` whose ports are empty, as 0.3.2 could leave it: it writes the ports the server already uses (24680 and 24681) and completes its addresses.
- Server: `up.sh` changes its `.env` whole or not at all. A full disk or a stop in the middle no longer empties it, and no copy of its passwords is readable by others.
- Web: Admin → Sign-in saves only the switch you change, so a page opened long ago no longer turns a sign-in method back on that another admin turned off.
- Server: many events at once no longer lose alerts. When one account's queue is full, the rest is read back from the event log.
- Server: importing an account stores four files at a time, so a large one into S3 is done sooner.
- Server: after an import, a question and its reasons are drawn as they were asked. A code block left open no longer swallows the reasons.
- Server: an account moved to another server still shows which artifacts came from a file, and from whom. A server older than this one refuses such an export and says to upgrade first.
- Hosted: an alert when an account holds as many live pages and waiting agents open as it may.
- For contributors: the Android and iPhone apps are built, signed and uploaded in separate jobs, `firebase-tools` and Wrangler come from lock files, and the push relay is tested apart from its deployment.
- For contributors: a phone test shares a file from Android's Files app into Cadenza, with the app open and closed (#70).
- For contributors: the benchmarks' library also holds 600 artifacts that other people sent, so a slower query for them shows (#310).
- For contributors: Go tests copy a database that was migrated once instead of running every migration in each test.
- For contributors: the keyboard scroll test no longer fails now and then because it pressed Home while the page still moved.

### Agents and the CLI

- Server, CLI, MCP: agents that can edit an artifact see which question each earlier decision belongs to (its id and key). Past 200 decisions, `cadenza open <id> --before <decisions_before>` gives the older ones.
- Server: an agent's list and inbox give the same version number as opening the artifact. A question alone no longer counts as a new version.
- Server, MCP: when you ask for changes on several artifacts, the inbox names each one that needs a new version, with the command to send it.
- Server: an agent that sent a copy to a person hears when an admin took it down, instead of "sent". For public links it already did.
- Server, CLI: two agents that post the same picture at the same moment both get through. The CLI uploads the file once more when the other upload replaced its own.
- Server: an agent that waits for your answer gets it with less work for the server: 4 reads of the database instead of 6. A session that ended gets no waiting answer.
- CLI: `cadenza open --wait` and the plan check keep trying for about five minutes from their first call while the server restarts.
- CLI: `cadenza open --wait --timeout` ends at its time also when the server was away at the start.
- CLI: a JPEG photo taken with a turned phone stands upright after it is made smaller.
- CLI: `cadenza version` refuses unknown flags, `cadenza status` says when a proxy answers instead of Cadenza, and a title with hidden direction marks can't turn the text around it.
- CLI: `cadenza status` says so when a proxy limits its calls.
- MCP: a wait on a post with more than 200 answers takes all of them or none.
- CLI: `cadenza wait --help` says that a post's question can also end as replaced, with exit 0, and that exit 4 is for a question.
- MCP: a template's guide and example come once in a reply instead of twice.
- An agent's empty inbox also names an artifact where an answer waits for an earlier session that was let edit it, not
  only for the one that made it, and a later question in another project no longer ends that note.
- An agent's empty inbox is read faster: what its earlier sessions left unread is found in one read from its latest
  50 sessions on that computer.
- **Who can read this** opens faster: the sessions that can edit are read only when one could.

### Fixed

- A damaged `.cadenza` file is always called damaged, also on a server that keeps files in S3 storage.

## v0.3.5

### What you notice

#### Agents editing together

- An agent session can ask to edit another agent's artifact or your canvas: **Allow editing**, **View only** or **Don't allow**, for that session and artifact only.
- Reading never gives editing, and on your canvas an agent can only add versions.
- A new agent session, also after `/clear`, asks before it edits earlier work, also its own.
- Settings → Agents' access → **Agents may edit**: **Each other's work too** lets your agents edit what agents made, without asking. Your canvases always ask.
- **Who can read this** lists who can edit and who can view, lets you change it, and says after **Remove** when an agent still can.
- Each version says which agent made it. An agent that hasn't seen a version somebody else added is refused until it brings the changes in.
- An answer goes to the agent that asked, a comment to the one that made the version, and the screen names it. If it is gone, you pick who gets it.
- **Put this version back** adds an earlier version again as the newest; nothing is erased. Canvases have version tabs on the web too.
- Publishing a canvas over a version added elsewhere asks **Keep both**, **Use this text** or **Use the other text**. v0.3.4 only stopped once.
- A post that is only a question is no version, so the tabs, the line under the title and reviews count alike.

#### Many questions

- An agent sends up to 100 questions with one post; you get one notification for all.
- They show at the part they are about, or one at a time at the top, with a bar that counts what is left and steps to the next (`] q`, `[ q`).
- **Add to queue** collects answers and comments, **Send all** sends them together, **Use recommended for the rest** fills in the agent's advice. The phone collects without a connection too.
- **Skip** a question, or approve, change or reject wording the agent proposes. A question an agent took back says so.
- Comments collected in a review go out with **Approve** or **Ask for changes**.
- Unsent answers and comments and unsaved canvas text survive closing the app or the tab, for you only, until you sign out. Canvas text saves itself when the connection is back; answers are never sent by themselves.
- A version with open questions or unsent words stays on screen when a newer one arrives; Back returns to it, on the web a reload too.
- Phone: your own answer is typed in a sheet that stays above the keyboard, and **Reply** lists what you answered and skipped.

#### Long work with pages

- A post can have pages, also on the phone and on public pages: Contents, Find in this version, links between pages, folded parts, an address per page, Back to the exact place.

#### Sharing and publishing

- Agents may make public links to anything they can open, not only their own work, and keep them up to date, unless **Agents may publish here** is off. Sending to a person always asks.
- Settings → Sharing → **Links agents made** lists them with **Remove link**; the library shows one notice with the switch.
- **Allow** sends the version its card names, **Once** or **Keeps up to date**, and reacts a second after the card changes. If a newer version came, you decide again.
- After **Don't allow** the agent can't ask again for the same place; Undo within 10 seconds reaches it before it hears the no.
- A shared copy no longer says who or which agent made it; a copy sent to a person says who sent it.
- A share whose answer was lost shows as **Not confirmed**: **Share again** finishes it without a second copy.
- Library rows and notifications name the agent that asks and say when a link keeps up to date; **Private titles** says who carries the titles when you turn it off.
- Public pages and copies say **Parts of this page work only in Cadenza** under an agent's web page with scripts, which don't run there.

#### The library

- Each session and group shows its five newest artifacts, then **Show 5 more**. What needs you always shows; search, filters and Starred show all.
- Sessions without news for three days fold into **Older sessions**, unless something needs you.
- Headings and folded lines say what waits inside, the open artifact always has its row, and on the phone a tap on a heading folds it.
- Rows stay in place until you reload: new ones wait behind "3 new · Show", answered ones stay under **Needs you** as **Done**.
- Agents archive their own work, never your canvases, uploads or open questions. Archived names the agent, **Restore** brings it back; Settings → Account → Data → **Agents may archive other agents' work** widens it.

#### Canvases on the phone

- With several sources the phone asks where a new canvas, upload or shared item goes; **Don't ask again** keeps the choice, and Settings → **New notes and uploads** changes it.
- A draft in the library names its source; pulling down loads drafts from other devices.
- Drafts stay in the library without a connection, and one that is only on the phone says **not saved yet**. A filter hides drafts, a search shows those whose title matches.
- Android: the keyboard no longer hides the canvas toolbar or the end of a long text; the whole Heading button reacts.
- Discard on a draft works right away when its first save got no answer.
- **Reply** and **Comment** on your canvas show only for an agent's version, **Comment on a part** only where there is a part.

#### Pictures and width

- Settings → Pictures (on the phone: Settings → the source → Pictures): **Keep sharp** stores new PNG pictures without loss, so small text in screenshots stays readable; **Smaller files** is as before.
- Web: three reading widths, Normal, Medium and Full (button beside ⋯, or `shift W`): tables, code and pictures use the room.
- A PNG that can't be read is refused on the web too, the CLI stores a turned PNG upright, comparisons tag their pictures "Before" and "After".

### For admins and self-hosters

#### Upgrade

- From v0.3.4 or v0.3.3. Make a backup before the first start: older versions can't open the upgraded database.
- Turn **Agents may publish here** off before the upgrade if agents shouldn't publish everything they can read, also from before.
- The phone app needs 0.3.5 from TestFlight or the store; an update over the air does not bring it.
- Update open tabs and CLIs (`cadenza upgrade`) with the server: older apps can't allow a publish request that names a version and show a skipped question as an empty answer; older CLIs can't ask to edit.
- Servers that share with each other should both run 0.3.5.
- Changes by itself: links in an agent's text that point into the app show as plain words; one account's devices get at most 120 notifications a minute; phone sign-ups count an email address once an hour.
- PostgreSQL: the upgrade needs no database superuser.

#### Running a server

- More of a release is signed: besides the container images, `checksums.txt` and the Android APK (no longer in `checksums.txt`). A release is published only once its files are signed; see `SECURITY.md`.
- `/metrics` adds `cadenza_accounts`, `cadenza_accounts_created_total`, `cadenza_stored_bytes`, `cadenza_emails_total` and `cadenza_open_calls_refused_total`; the log says why an invite email failed.
- The server warns when `CADENZA_WEB_URL` is on an unrelated domain and counts an email as sent once the mail server took it; the docs cover a lost passkey.
- Reports: one about an admin's own public page goes to another admin too, a repeated one adds its reason, a closed one stays with its admin.
- Installers: `up.sh` finds a free port on Alpine, `--uninstall --purge` deletes only the server's files, relative folders work, `install.sh` keeps a newer cadenza.
- The push relay retries a notification refused as "too many" once; files that storage is slow to delete no longer hold up later ones.
- Faster with many questions and sessions: asking, an agent's inbox, a library page and an artifact's access panel no longer read every question or agent session.
- Phone: a development build, Cadenza Dev, installs beside the official app (`CADENZA_APP_VARIANT=dev`).
- Contributors: `scripts/e2e-together.sh` tests several agents on one server and runs every night, `scripts/upgrade-rehearsal.sh` rehearses an upgrade; both are steps before a new minor.

### Agents and the CLI

- `cadenza open <id> --edit` asks to edit; `open` prints `can_edit` and remembers the version, which `post --artifact` sends (MCP: `base_version`). A post made without seeing somebody else's version gets 409.
- Questions go with the post: `cadenza post --ask`, `"$questions"` in the data file or `questions` over MCP, each with its part, choices and a recommendation; 300 open per session.
- `cadenza wait <post id>` waits for all answers of a post, `cadenza withdraw` takes questions back, `cadenza ask` gets `--at`, `--recommend`, `--reason`, `--proposal`.
- Pages need no template: `cadenza post --title T --data '{"$pages": [...]}'`, also over MCP (see `cadenza post --help`).
- `cadenza archive <id>` (MCP `archive`). `cadenza share`: 30 public links an hour per computer, sharing again gives the link that is there, a removed page gets a new link, `--sync` notes a link whose setting is yours, a send to nobody closes.
- Agents that can edit read your answers (words, never files) once the asker has them; `cadenza inbox` tells a new chat about unread words of an earlier session.
- `--help` explains every flag; `--json`, `--session`, `--agent-name` and `--server` also work before the command.
- UTF-16: `cadenza post` checks such files for secrets too and sends text as UTF-8, as the apps do; UTF-16 JSON is refused with the cause, and a byte order mark is read. Secrets in `--data` give a warning.
- `cadenza open` and the text in a `.cadenza` file show a report's tables, key numbers, checklists and chart data; Markdown posted with a picture shows it (`flow.png` is sent as `flow.webp`).
- `cadenza wait` survives about five minutes of server restart, also behind a proxy's 502 to 504. When its session ends it says so, in the CLI and over MCP alike.
- Hints, help and MCP tool descriptions name only what exists; `cadenza ask --about` shows `--why`, `--if-yes`, `--if-no`.
- Fixed: “unknown session key” for several first commands at once; a proxy's page counted as success; `open` exits 3 after 24 hours without an answer; too-long text and a damaged `config.json` are refused early; an account with 200 calls open is told so.
- MCP over `/api/mcp` works behind a local proxy; a wait ends when its client hangs up and no longer delays stopping the server. `GET /api/v1/version` names `pages` and `agent-archive`.

### Fixed

- What an agent posts just after you open the app or an artifact shows without a reload; settings and requests follow changes made elsewhere.
- When a proxy answers in the server's place, the apps show what they kept and recover by themselves; a library or canvas that couldn't load shows once the server is back.
- A request without an answer ends and says so instead of "Loading…"; **Show all** opens a cut answered question.
- Titles and names count characters: a Vietnamese title of up to 200 can be published and sent, and long names are no longer refused.
- Arabic and Hebrew text reads from the right, also next to numbers and English words.
- A long code line in a canvas scrolls in its own box; wide diagrams scroll, broken ones show only their source; long axis titles no longer squeeze a chart.
- Your place stays when a post's layout, a log's width or the phone's light and dark changes.
- Sharing: a link survives closing the page, two sends at once make one copy, a link taken down elsewhere shows **Taken down**, connecting by code offers **Start again**.
- An agent that shares something again no longer hears "published" when the page was taken down.
- Library: search finds accepted copies behind 1,000 newer ones, pages open without reading every copy, a computer's session count no longer grows while you scroll, the phone's saved library survives two saves at once.
- Files: an uploaded web page opens as a page on the phone; a `.cadenza` file whose sender's name holds a text direction mark opens again.
- Web: an emailed link works when somebody else is signed in, a tab waiting at sign-in follows another tab, more than six tabs work on plain `http://`, a page you typed in no longer reloads by itself for a picture.
- Web: `a` while **Approve** is off no longer allows a request further down.
- Keyboard and screen readers: arrow keys in Settings, lists and galleries, focus after a control goes away, no count read out before a search has its answer.
- Web: text keeps its place while fonts load; long titles, addresses, server names and answers wrap on narrow screens, dialogs open in view, the canvas Preview matches the published canvas, **Add a passkey** no longer pushes the library down.
- A notification setting changed in one tab no longer undoes another's; with private titles on, a new version's alert no longer says the agent wants your OK.
- Widening what agents read answers the waiting requests; archiving again during the server's cleanup no longer deletes the artifact.

### Security

- Agents' content: diagrams are cleaned of outside addresses before they are drawn; the email that invites to a copy shows names as plain text.
- Copies carry only the text as shown and nothing about the sender's server; one taken down, or from a suspended sender, leaves the receiver's library too.
- Signing out of a source whose server can't be reached ends the sign-in there later; nothing passes to the next person on the same phone or browser.
- Agent sessions: each has its own key, and one you revoke while it waits gets no answer.
- The CLI escapes control characters in `--json` output too.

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
