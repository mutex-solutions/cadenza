// How both apps word an error: the server's lower-case phrases ("that code isn't right: 4 tries left") as sentences,
// and never the raw text of the phone, the browser or a library.
import { PlainError } from "./apiError.ts";

/**
 * A phrase as a sentence; one that starts with an id, a name, a code or an address ("t_123 not found",
 * "ana@example.com already has a copy") keeps its first word.
 * @internal Exported for its tests.
 */
export function sentence(phrase: string): string {
  let s = phrase.trim();
  if (!s) return s;
  if (/^[a-z][a-z']*(?![\w-]|[@.]\w)/.test(s)) s = s.charAt(0).toUpperCase() + s.slice(1);
  return /[.!?…]$/.test(s) ? s : `${s}.`;
}

/** What went to the log: a screen words the same error each time it is drawn. */
const logged = new WeakSet<object>();

/** The raw text is for support: in the phone's log or the browser's console. */
function log(raw: unknown): void {
  if (typeof raw === "object" && raw) {
    if (logged.has(raw)) return;
    logged.add(raw);
  }
  console.warn("Shown in plain words:", raw);
}

/**
 * The message and fix of any error, each a sentence, as the apps show them. A string is ours. Of an error that is not a
 * PlainError or the server's, people read `couldnt`: what could not be done, and what to do.
 */
export function errorParts(err: unknown, couldnt = "Something went wrong. Try again."): { message: string; fix?: string } {
  if (typeof err === "string") return { message: sentence(err) };
  if (!(err instanceof PlainError)) {
    log(err);
    return { message: couldnt };
  }
  if (err.cause && !(err.cause instanceof PlainError)) log(err.cause);
  const message = sentence(err.message);
  const { fix } = err as { fix?: unknown };
  return typeof fix === "string" && fix.trim() ? { message, fix: sentence(fix) } : { message };
}

/** An error as one line: its message, then its fix. */
export function errorLine(err: unknown, couldnt?: string): string {
  const { message, fix } = errorParts(err, couldnt);
  return fix ? `${message} ${fix}` : message;
}
