import { useEffect, useState } from "react";
import { agentLabel, isUnread, statusLabel, timeAgo, type ThreadSummary } from "@cadenza/core";
import { Link, threadPath } from "../app/router.tsx";
import { useServices, useSync } from "../app/services.tsx";
import { ErrorText } from "../components/ErrorText.tsx";

export function ThreadRow({ t, unread }: { t: ThreadSummary; unread: boolean }) {
  return (
    <li>
      <Link to={threadPath(t.id)} className="thread-row" data-unread={unread} data-status={t.status}>
        <span className={unread ? "dot unread" : "dot"} aria-hidden="true" />
        <span className="thread-title">
          {unread && <span className="sr-only">Unread: </span>}
          {t.title}
        </span>
        <span className="time">{timeAgo(t.updated_at)}</span>
        <span className="thread-meta">
          <span>
            {agentLabel(t.agent)} · {t.machine}
          </span>
          <span className="pill" data-status={t.status}>
            {statusLabel(t.status)}
          </span>
          {t.open_questions > 0 && (
            <span className="badge">
              {t.open_questions} {t.open_questions === 1 ? "question" : "questions"}
            </span>
          )}
        </span>
      </Link>
    </li>
  );
}

/** A thread needs the owner when the agent asked something or says the work is ready to review. */
export function needsYou(t: ThreadSummary): boolean {
  return t.open_questions > 0 || t.status === "ready";
}

/** Splits the inbox into what needs the owner and everything else, keeping the order. */
export function groupInbox(threads: ThreadSummary[]): { needsYou: ThreadSummary[]; rest: ThreadSummary[] } {
  return { needsYou: threads.filter(needsYou), rest: threads.filter((t) => !needsYou(t)) };
}

function ThreadList({ threads, label, labelledBy }: { threads: ThreadSummary[]; label?: string; labelledBy?: string }) {
  return (
    <ul className="threads" aria-label={label} aria-labelledby={labelledBy}>
      {threads.map((t) => (
        <ThreadRow key={t.id} t={t} unread={isUnread(t)} />
      ))}
    </ul>
  );
}

/** Every thread from every machine, newest change first; the ones that need you on top. */
export function Inbox() {
  const s = useSync();
  const open = s.inbox.reduce((n, t) => n + t.open_questions, 0);
  useEffect(() => {
    document.title = open > 0 ? `(${open}) Cadenza` : "Cadenza";
  }, [open]);

  const groups = groupInbox(s.inbox);
  if (!s.ready) {
    if (s.error) return <ErrorText error={s.error} />;
    return <p className="muted">Loading…</p>;
  }
  return (
    <div className="page-narrow">
      <div className="inbox-head">
        <h1>Inbox</h1>
        {open > 0 && <span className="badge">{open} open</span>}
        <span className="spacer" />
        <Link to="/archived" className="btn ghost small">
          Archived
        </Link>
      </div>
      {s.error && !s.error.unauthorized && <ErrorText error={s.error} />}
      {s.inbox.length === 0 ? (
        <div className="empty">
          <span className="empty-mark" aria-hidden="true" />
          <p className="empty-title">Nothing here yet.</p>
          <p className="small">
            Pair a machine on the <Link to="/machines">Machines</Link> page, then agents there can show you their work.
          </p>
        </div>
      ) : groups.needsYou.length === 0 ? (
        <ThreadList threads={groups.rest} label="Threads" />
      ) : (
        <>
          <section className="inbox-section">
            <h2 className="section-title" id="needs-you">
              Needs you
            </h2>
            <ThreadList threads={groups.needsYou} labelledBy="needs-you" />
          </section>
          {groups.rest.length > 0 && (
            <section className="inbox-section">
              <h2 className="section-title" id="everything-else">
                Everything else
              </h2>
              <ThreadList threads={groups.rest} labelledBy="everything-else" />
            </section>
          )}
        </>
      )}
    </div>
  );
}

/** Archived threads, fetched on demand (they aren't kept offline). */
export function Archived() {
  const { client } = useServices();
  const [threads, setThreads] = useState<ThreadSummary[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  useEffect(() => {
    let live = true;
    client
      .call("threads", { query: { archived: 1 } })
      .then((r) => live && setThreads(r.threads.filter((t) => t.status === "archived")))
      .catch((e: unknown) => live && setError(e));
    return () => {
      live = false;
    };
  }, [client]);
  return (
    <div className="page-narrow">
      <div className="inbox-head">
        <h1>Archived</h1>
        <span className="spacer" />
        <Link to="/" className="small">
          Back to inbox
        </Link>
      </div>
      <ErrorText error={error} />
      {threads === null && !error && <p className="muted">Loading…</p>}
      {threads?.length === 0 && <p className="empty">No archived threads.</p>}
      {threads && threads.length > 0 && (
        <ul className="threads" aria-label="Archived threads">
          {threads.map((t) => (
            <ThreadRow key={t.id} t={t} unread={false} />
          ))}
        </ul>
      )}
    </div>
  );
}
