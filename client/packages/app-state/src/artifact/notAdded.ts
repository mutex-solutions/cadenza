// A picture or file goes into a note once it is up. Without an answer it isn't in the note, whatever the server got.
import { ApiError, PlainError } from "@cadenza/app-transport";

/** What to say when files for a note didn't go up: for a lost connection that they weren't added, else what went wrong. */
export function notAdded(error: unknown, files: readonly { type: string }[]): unknown {
  if (!(error instanceof ApiError) || !error.offline) return error;
  const kind = files.every((f) => f.type.startsWith("image/")) ? "picture" : "file";
  const [what, it] = files.length === 1 ? [`${kind} wasn't`, "it"] : [`${kind}s weren't`, "them"];
  return new PlainError(`The ${what} added: there was no connection to the server. Add ${it} again once you're connected.`);
}
