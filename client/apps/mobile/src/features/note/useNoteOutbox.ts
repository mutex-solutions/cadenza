import { useEffect, useRef } from "react";
import { AppState } from "react-native";
import { ApiError, steadyNow } from "@cadenza/app-transport";
import { retryDelay } from "@cadenza/app-state";
import type { SourceConn } from "../../app/connections";
import { sendWaiting } from "../../lib/notes/outbox";
import { notePrefs } from "../../native/notePrefs";
import { notes } from "./notes";
import { openNotes } from "./openNotes";
import { ownerWrites, noteClosed, sourceAway, sourceLink } from "./sourceLink";

/** The longest pause while a server answers with errors of its own: it is there, and more tries don't help it. */
const FAILING_MOST_MS = 5 * 60_000;

/** What the server said, or a proxy in its place; undefined when there was no answer. */
const answerOf = (e: unknown) => (e instanceof ApiError ? (e.answer ?? e) : undefined);
/** The server, or a proxy in front of it, answered with an error of its own: nobody can do anything about it but wait. */
const failing = (e: unknown) => (answerOf(e)?.status ?? 0) >= 500;
/** Whether a note that failed with e can go out later with nobody doing anything. A sign-in that ran out needs the person. */
const goesLater = (e: unknown) => ownerWrites(e) || failing(e) || (sourceAway(e) && !(e instanceof ApiError && e.unauthorized));

/** Sends what waits for one source. Returns how many went out, and why others are to be tried again. */
async function send(id: string, conn: SourceConn, tries: Tries): Promise<{ sent: number; failed?: unknown }> {
  // Only a source known to save canvases by itself is sent notes; an older one would take them for drafts.
  if (!conn.signedIn || !(await notePrefs.hasNotes(id))) return { sent: 0 };
  const store = notes.of(id);
  const still = store.samePerson();
  let failed: unknown;
  const sent = await sendWaiting(store, {
    open: (key) => openNotes.has(id, key),
    link: ({ state }) => (state ? sourceLink({ id, name: conn.source.name, client: conn.client }, { state }, still, true) : undefined),
    away: (e) => sourceAway(e) || failing(e),
    closed: noteClosed,
    after: tries.after,
    refused: (e, key) => {
      if (goesLater(e)) failed = e;
      if (failing(e)) tries.after = key;
    },
  });
  return { sent, failed };
}

/** What outlives a change of the list of sources. */
interface Tries {
  /** The tries in a row that sent nothing. */
  failed: number;
  /** Until when the source takes nothing. */
  until: number;
  /** The note the server failed at last. */
  after?: string;
}

/** Counts a round that failed with e. Returns the pause before the next one; how long the server asks for goes first. */
function pauseAfter(e: unknown, tries: Tries): number {
  const answer = answerOf(e);
  const grows = failing(e) && !answer?.retryAfter;
  const delay = retryDelay(tries.failed, answer, grows ? FAILING_MOST_MS : undefined);
  // Without an answer the pause stays at its longest, and errors that follow go on from there.
  if (grows || retryDelay(tries.failed) < retryDelay(tries.failed + 1)) tries.failed++;
  if (answer?.rateLimited || answer?.retryAfter) tries.until = steadyNow() + delay;
  return delay;
}

/** Sends one source's notes, one pass at a time, and again after longer and longer pauses while some fail. */
function sourceJob(id: string, conn: SourceConn, tries: Tries, inFront: () => boolean) {
  let live = true;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let busy = false;
  let askedMeanwhile = false;
  const rest = () => clearTimeout(timer);
  const later = (ms = retryDelay(tries.failed)) => {
    rest();
    if (live && inFront()) timer = setTimeout(run, ms);
  };
  function run() {
    rest();
    if (!live) return;
    if (busy) {
      askedMeanwhile = true;
      return;
    }
    const left = tries.until - steadyNow();
    if (left > 0) return later(left);
    busy = true;
    void send(id, conn, tries)
      .catch(() => ({ sent: 0, failed: undefined }))
      .then(({ sent, failed }) => {
        busy = false;
        // Also when nothing is left to send: its own page may have sent it.
        if (sent || !failed) tries.failed = 0;
        if (failed) later(pauseAfter(failed, tries));
        if (askedMeanwhile) {
          askedMeanwhile = false;
          run();
        }
      });
  }
  const waiting = openNotes.onWaiting((place) => {
    if (place === id) later();
  });
  let wasOffline = conn.sync.getState().connection === "offline";
  const unsubscribe = conn.sync.subscribe(() => {
    const offline = conn.sync.getState().connection === "offline";
    if (wasOffline && !offline) run();
    wasOffline = offline;
  });
  run();
  return {
    run,
    rest,
    stop() {
      live = false;
      rest();
      waiting();
      unsubscribe();
    },
  };
}

/**
 * Sends the notes written without a connection once their source can be reached: when the app starts or comes
 * back, when a source signs in, when its connection returns, and after pauses while a send gets no answer or an error
 * of the server's own.
 */
export function useNoteOutbox(conns: Record<string, SourceConn>): void {
  const tries = useRef(new WeakMap<SourceConn, Tries>());
  useEffect(() => {
    let front = AppState.currentState !== "background" && AppState.currentState !== "inactive";
    const jobs = Object.entries(conns)
      .filter(([, conn]) => conn.signedIn)
      .map(([id, conn]) => {
        const known = tries.current.get(conn) ?? { failed: 0, until: 0 };
        tries.current.set(conn, known);
        return sourceJob(id, conn, known, () => front);
      });
    const app = AppState.addEventListener("change", (s) => {
      front = s === "active";
      for (const job of jobs) (front ? job.run : job.rest)();
    });
    return () => {
      app.remove();
      for (const job of jobs) job.stop();
    };
  }, [conns]);
}
