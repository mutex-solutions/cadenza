// Sends canvas text that closed editors left in this browser: when the app starts, when an editor closes with text the
// server has not got, when the connection is back, and after pauses that grow while the server stays away.
import { steadyNow } from "@cadenza/app-transport";
import { SaveAgain } from "@cadenza/app-state";
import { onNoteLeft } from "./keptNotes.ts";
import { hasUnsentNotes } from "./unsentWords.ts";

type Connection = ConstructorParameters<typeof SaveAgain>[0];

/** What SaveAgain takes for a save that can go through later. */
const AWAY = { status: 0 };

/** sendAll sends every kept text it can; what is left is tried again, at until by steadyNow() if it says so. Returns how to stop. */
export function sendKeptNotes(connection: Connection, sendAll: () => Promise<void | { until: number; other: boolean }>): () => void {
  let stopped = false;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  let running = false;
  let askedMeanwhile = false;
  // Always: another tab may have left text as it closed, and this one hears nothing of that.
  const again = new SaveAgain(connection, send, true);
  function send(): void {
    if (stopped) return;
    if (running) {
      askedMeanwhile = true;
      return;
    }
    if (!hasUnsentNotes()) return again.saved();
    clearTimeout(deadline);
    running = true;
    void sendAll()
      .catch(() => undefined)
      .then((wait) => {
        if (stopped) return;
        running = false;
        if (askedMeanwhile) {
          askedMeanwhile = false;
          return send();
        }
        // What still waits is an open editor's own, or waits for the server.
        if (wait) deadline = setTimeout(send, Math.max(0, wait.until - steadyNow()));
        if ((!wait || wait.other) && hasUnsentNotes()) again.failed(AWAY);
        else again.saved();
      });
  }
  send();
  window.addEventListener("online", send);
  const off = onNoteLeft(send);
  return () => {
    stopped = true;
    clearTimeout(deadline);
    again.stop();
    off();
    window.removeEventListener("online", send);
  };
}
