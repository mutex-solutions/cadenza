// Sends canvas text that closed editors left in this browser: when the app starts, when an editor closes with text the
// server has not got, when the connection is back, and after pauses that grow while the server stays away.
import { steadyNow } from "@cadenza/app-transport";
import { SaveAgain } from "@cadenza/app-state";
import { onNoteLeft, unsentNotes } from "./keptNotes.ts";
import { words } from "./unsentStore.ts";
import { hasUnsentNotes, bare } from "./unsentWords.ts";

type Connection = ConstructorParameters<typeof SaveAgain>[0];

/** What SaveAgain takes for a save that can go through later. */
const AWAY = { status: 0 };

type Send = (id: string) => Promise<void | { until: number }>;

/** Find new work even on reconnect: another tab may have closed without telling this one. */
export function sendKeptNotes(connection: Connection, deliver: Send): () => void {
  const jobs = new Map<string, ReturnType<typeof sourceJob>>();
  function scan(onlyNew = false) {
    if (!hasUnsentNotes()) return;
    for (const id of words.sources()) {
      if (bare(id) !== id) continue;
      const job = jobs.get(id);
      if (job) {
        if (!onlyNew) job.send();
      } else if (unsentNotes(id).length) {
        const next = sourceJob(connection, id, deliver, () => jobs.delete(id));
        jobs.set(id, next);
        next.send();
      }
    }
  }
  const reconnect = new SaveAgain(connection, () => scan(true), true);
  const send = () => scan();
  send();
  window.addEventListener("online", send);
  const off = onNoteLeft(send);
  return () => {
    reconnect.stop();
    for (const job of jobs.values()) job.stop();
    off();
    window.removeEventListener("online", send);
  };
}

/** A source has one active pass, a possible follow-up and its own retry clock. */
function sourceJob(connection: Connection, id: string, deliver: Send, done: () => void) {
  let stopped = false;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  let running = false;
  let askedMeanwhile = false;
  const again = new SaveAgain(connection, send, true);
  function stop() {
    stopped = true;
    clearTimeout(deadline);
    again.stop();
    done();
  }
  function send(): void {
    if (stopped) return;
    if (running) {
      askedMeanwhile = true;
      return;
    }
    if (!unsentNotes(id).length) return stop();
    clearTimeout(deadline);
    running = true;
    void deliver(id)
      .catch(() => undefined)
      .then((wait) => {
        if (stopped) return;
        running = false;
        if (askedMeanwhile) {
          askedMeanwhile = false;
          return send();
        }
        if (!unsentNotes(id).length) return stop();
        if (!wait) return again.failed(AWAY);
        again.saved();
        deadline = setTimeout(send, Math.max(0, wait.until - steadyNow()));
      });
  }
  return { send, stop };
}
