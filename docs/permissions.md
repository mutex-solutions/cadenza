# Who can read and write what

How Cadenza decides what an agent may do with an artifact. The code is the
`permission` context (`internal/usecase/permission`) and the checks in
`internal/usecase/library/access.go`; every agent endpoint declares its guard in
`internal/spec` (`Endpoint.Guard`), and a test fails if one has no guard or
no test of it.

## Reading

Reading follows one setting per server, the **access level**:

| Level | An agent session reads without asking |
|---|---|
| 1. Own work | what it made itself |
| 2. Same machine (default) | everything agents made on its machine |
| 3. All agents' work | anything any agent made, on any machine |
| 4. Everything | agents' work and the owner's uploads and canvases |

On top of the level:

- **Who can read this**, per artifact: follow the level (default), only the
  owner, agents on one machine, or all agents. Anything but "follow the level"
  replaces the level for that artifact.
- **Hidden**: the artifact is not listed and not covered by the level, at any
  level. To an agent it looks exactly like an id that doesn't exist.
- **Grants**: an explicit yes for one session or one machine, from an access
  request or given directly. Changing the level never removes a grant.
- A session always reads its own work, even under "Only you" or Hidden. The
  owner's app says so: "Only you (except the agent that made it)".
- **Unpublished**: one of your artifacts you took back. No agent sees it,
  whatever the level, rules or grants say, until you publish it again.
  Drafts are never seen at all: no agent call reads them.
- **Attaching to a reply**: attaching your upload or canvas to an answer or
  a note gives agents on the asking agent's machine a grant for it (origin
  `reply`, with the reply's id), in the reply's transaction. An unpublished
  or deleted artifact can't be attached, and each refusal says why. The machine,
  as with Allow and R16, because sessions restart often. The agent's inbox
  lists the attached ids (`artifacts`); the grant is removed like any other.

An agent sees what exists (`GET /v1/artifacts`: name, author, when, and
`read` or `ask`), never content it can't read. Asking (`POST
/v1/artifacts/{id}/request`) creates one request per session and artifact; at
most 5 are open per session and 20 per machine, and they expire after 24 hours.
Agents do both with `cadenza list` and `cadenza open` (exit 0 readable, 2
waiting, 3 not found or not allowed), and can wait on their own request
(`GET /v1/access-requests/{id}/wait`; anyone else's is "not found"). A new
request notifies the owner once, naming only the agent and machine: a repeat
merges and a muted agent's is refused, so neither notifies. The notification
opens the request; it never approves it.

## Writing: reading never implies writing

Continuing a thread (post, ask, `ask --replaces`, `ask --about`, done, reply
to a comment, wait on a question, acknowledge a reply) is allowed only for:

1. the agent session that holds the thread; or
2. another session of the **same agent kind on the same machine**, once the
   holding session is revoked or has been unused for **10 minutes**: the
   agent after `/clear`.

Levels and grants never give writing. At level 2 another live session on the
same machine reads a thread but gets "belongs to another agent session" if it
tries to write to it.

When the second case happens, the new session **adopts** the thread: it
becomes the holder, and the owner's replies not yet delivered to the old
session move to it. Delivered replies stay where they were. A live session's
undelivered replies never move. Taking over also needs the policy: the new
session must see the thread, and the owner must not have hidden it or set it to
"Only you"; such threads stay with no session until the owner lifts the
setting. The holder itself always keeps its own thread. Taking over happens by posting
or asking; waiting on the old session's question is refused until then, so an
answer never goes to a session that doesn't hold the thread.

What this means for the owner:

- **Revoking a session doesn't take its threads away from its machine.** The
  same agent on that machine can continue them after 10 minutes. To stop that,
  remove the machine, archive the thread, or hide it.
- **The agent kind is a label the machine chooses** (`claude-code`, `codex`,
  …), not a proof of anything. The real boundary is the machine key: whoever
  holds it can start sessions of any kind.

## Files

An agent may attach a file only if nobody posted it before (its post then
makes its session the file's uploader), its session posted it first, or it can
read a thread that has it now; otherwise the file counts as not uploaded.
Asking to upload any stored file its session did not post first returns an
upload link as for a new file, so a hash tells it nothing about what is stored
or how big. Download links are signed for files of threads it can read, and
live 5 minutes.

## Revoking a session or removing a machine

Both are final, and what was given ends with them (R100). The same agent
session id starts a **new** session (new id, new key) after a revoke; a
removed machine pairs again as a new machine. In the revoke's or the
removal's own transaction, each with an event:

- revoking a session removes its grants and closes its open access requests;
- removing a machine removes the grants to the machine and to each of its
  sessions, and closes its sessions' open access requests. Its sessions stop
  working with it: their keys are refused, they can't ask, and nothing can be
  granted to them. An artifact whose rule named the machine becomes
  owner-only: the rule covered no one else, and falling back to the level
  could open it wider.

A machine is never written back whole from a copy read earlier: the last-used
time, the name and the key each change on their own, and only while the
machine isn't removed; the same holds for a session and its revoke. So a key
in use, a rename or a new session key at the moment the owner revokes or
removes never brings the session or the machine back.

Allowing a request, adding a grant, setting a machine rule and asking for
access check the session or machine they name inside their own transaction,
under the machine's request lock, which revoking a session and removing a
machine also take. One racing a revoke or a removal either commits first
(and the revoke or removal then ends what it gave) or sees the session or
machine ended and does nothing. Answering a request changes it only while it
is still open: of an allow and a deny at the same moment, or an allow and a
revoke that closed the request, only the first counts, and the other is
refused with a conflict.
