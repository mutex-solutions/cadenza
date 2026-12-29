# Words

One vocabulary for the code, the API, the database, the CLI and the screens. When you name a type, a
table, a route, a flag or a label, use the word from this list. Review rejects a new noun that isn't here:
add it in the same PR, with its meaning, if it is really new.

No synonyms. If the code still uses an older word (the right-hand column), the PR that next changes that
area renames it, keeping a deprecated alias at the API edge so old clients and agents keep working.

## Places and people

| Word | Meaning | Older word in the code |
|---|---|---|
| **source** | An account on a server, as the app sees it: your own server, or one where you have an account. Every artifact lives on exactly one source; agents, grants, requests, stars and the level are per source, and nothing crosses a source on its own. Agents never see other sources. | — |
| **mode** | How a server runs: **Local** (no login, your machine or network), **Public** (login, serves links and people) or **Hosted** (Public mode run by us). Same product in all three. | — |
| **account** | A person who can sign in to a Public or Hosted server, with their own workspace. Local mode has no accounts. | — |
| **role** | On Public and Hosted servers: **owner** (the first account), **admin** or **member**. | — |
| **owner** | The person whose workspace it is; on a server, also the first account's role. | — |
| **client** | Anything with access to one source: a **phone**, a **browser** or a **CLI**. Settings lists them under **Devices**: phones and browsers, then CLIs. | `machine`, `device` |
| **Cadenza Hosted** | The hosted service at cadenza.mutex.solutions. Never "Mutex" or "This server" on screen. | — |
| **machine** | Code-only: a computer an agent runs on (vm0, macbook), paired to one server. Screens say **CLI** for the client and **computer** for where it runs. It belongs to the account that approved its pairing code. | — |
| **session** | One run of one agent on a machine (Claude Code on vm0, session 3f2a). A new session starts after `/clear`. Not a sign-in session: that is a **device** sign-in. | — |
| **device** | A browser or phone where a person is signed in. | — |

## What is in the library

| Word | Meaning | Older word in the code |
|---|---|---|
| **artifact** | Anything in the library: from an agent, a **post**; from you, an **upload**, a **note** or a **drawing**. | `thread` |
| **library** | All the artifacts of a source, and the bounded context that owns them. | — (`review` until v0.2) |
| **post** | What an agent publishes with `cadenza post`; one post is one version of its artifact. | — |
| **upload** | One or more files you add in one go; one upload is one artifact. | — |
| **note** | What you write yourself: the word for the thing, and **Notes** in Settings for how new ones start. **This phone only** marks a note no source and no agent gets, and no export holds. | — |
| **canvas** | What code, the API and agents call a note: a Markdown page you write, with files attached inside it. Drafts save on their own; publishing makes a version. Screens always say **note**. | — |
| **draft** | A note you are writing, saved as you type. Private to you: never read by an agent, never copied. Publishing it makes the note's next version. | — |
| **version** | One published state of an artifact. Agents only ever see published versions. | — |
| **published / unpublished** | Whether agents can see an artifact of yours at all. Unpublishing takes it back from every agent, grants included, until you publish it again, and switches off its public pages and share links, links to copies too; publishing it again leaves them off, and **Undo** opens them again. People who are in and sent copies stay. | — |
| **question** | Something an agent asks you on an artifact, answered with a **reply**. | — |
| **reply** | An answer or comment from the owner or someone with **Can edit**. The agent learns who replied. You can **take back** a reply until the agent **picks it up** (acknowledges it, as `cadenza wait` and `cadenza inbox` do once its files are saved). | — |
| **review** | A question that asks for your OK (`cadenza post --review`, `ask --review`, the `plan` template), answered with a **verdict**: approve or request changes. Only a review shows Approve. | — |
| **star** | Your mark on an artifact to find it again. | — |
| **listed / hidden** | Whether agents can see that an artifact exists. A hidden artifact is not listed and not covered by the level; only a grant opens it. | — |

## Who can read what

| Word | Meaning | Older word in the code |
|---|---|---|
| **level** | What agents can read without asking, one setting per source: 1 own work, 2 same computer (the default), 3 agents' work, 4 everything. Called "access level" on screen. | — |
| **grant** | An explicit permission: your yes to a request, or access you gave directly. Stored on the server; changing the level never removes one. Called "access" in the app, never "token". | — |
| **request** | An agent asking to read an artifact it can't read yet (`cadenza open … --reason`). Called "access request" on screen. | — |
| **Allow on [computer]**, **Only this session** | The two ways to say yes to a request to read: every agent on that computer, or the one session that asked. Never a bare "Allow": it hides which of the two it is. | — |
| **Can view**, **Can edit** | On a shared artifact, both roles see every version. **Can edit** also lets a person write in a note, comment, answer, approve a plan and put a version back. These are not server roles. | — |

## Copies and sharing

| Word | Meaning | Older word in the code |
|---|---|---|
| **copy** | A frozen version of an artifact saved somewhere else: on a public page, sent to a person, saved to another source, or exported as a `.cadenza` file. Copying is one operation with different destinations. | — |
| **share** | Let people open the same artifact on its own server, with its history and later changes. Also the button above all three choices. The agent command `cadenza share` only sends a copy or publishes a page. | — |
| **share link** | A way to join an artifact. Sign in and press **Accept**. **Only for one person** means the first to accept. Closing the link keeps new people out, not those already in. | — |
| **Who can see it** | People on the artifact and their roles. Its owner can also see invitations and links, change roles and **Remove** people. A person can **Leave**. | — |
| **trace** | The owner's record of who did what and when on one artifact. It records that someone answered, not the words of the answer. | — |
| **send a copy** | Give one version to one or more people. Someone new to you accepts it in their **Shared with you** first. On screen a sent copy is **taken back**, never "removed". | "Send to a person", "Remove copy" |
| **publish** | Put a copy on a **public page**. On screen it is **unpublished**, never "removed". For who may read your own artifact, "published" is the older meaning above, and publishing a note makes its next version: a text that could mean either says "public page". | "Create link", "Remove link" |
| **public page** | A copy at `/p/`, which anyone with its **link** can view without signing in. It is **active**, **off** (its owner switched it off) or **expired** (its end has passed). An artifact can have several. The API still says `public` and `link`. | "public link", "public copy" |
| **Reset link** | Another link for a share link or a public page; the old one stops for good. Nobody who joined is removed. On screen a link is never an "address": that word is for an email or a server. | "new address" |
| **tell** | Let a person know about a public page: an email, and the page in their Shared with you. The page is as public as before. | — |
| **@name** | A person's address in Cadenza, like @mai. | `handle` |
| **invite** | Ask somebody by email to join the server. **Stop all invites to this address** ends them on that server, until the person with the address presses **Allow again** in Settings. | — |
| **origin** | Where a copy came from: source, artifact id, version, author and when. A copy keeps its origin and can open the original. | — |
| **mention** | An `@name` in running text, found by `internal/kernel/mention`. Never one in code, a link, an address or HTML. | — |
| **share host** | A server that holds public pages, and copies for the people who have an account there. Screens show its name. | — |

## What the screens call an action

The web app, the phone app and the server's own pages and emails use the same words for the same action.

| Word | Meaning | Not |
|---|---|---|
| **Pair a CLI** | Connect a computer, so that its agents can post and ask. | "connect a machine" |
| **Sign out** | End a sign-in, here or on another device. | "disconnect" |
| **Request changes** | Send a review back to the agent. What came of it: **Changes requested**. | "Ask for changes" |
| **Restore this version** | Add an earlier version again as the newest. | "Put back" |
| **Suspend / Unsuspend** | Stop somebody's sign-in on this server, and allow it again. | "Disable", "Enable" |
| **Limits** | How much one account may store. | "quota" |
| **Test all devices** | Send a notification to every device that has notifications on. That it was sent says nothing about one device: the phone app says **Arrived** only when the test reached that phone, the web tells people where to look for the alert. | "send a test" |
| **Recent** | The last notifications of every source, and this phone's own tests, with what failed. Only the phone app shows it. | "delivery log" |
| **Open export in browser** | What a phone offers: it opens a page and downloads nothing itself. **Export everything** is the web app's button that starts the download. | "Export everything" on a phone |
