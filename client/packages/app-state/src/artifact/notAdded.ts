// A picture or file goes into a note once it is up. Without an answer it isn't in the note, whatever the server got.
import { ApiError, PlainError } from "@cadenza/app-transport";

/** What to say when files for a note didn't go up. offline: the device has no connection, so adding them again has to wait. */
export function notAdded(error: unknown, files: readonly { type: string }[], offline: boolean): unknown {
  if (!(error instanceof ApiError) || !error.offline) return error;
  const kind = files.every((f) => f.type.startsWith("image/")) ? "picture" : "file";
  const [what, it] = files.length === 1 ? [`${kind} wasn't`, "it"] : [`${kind}s weren't`, "them"];
  if (!offline) return new PlainError(`The server didn't respond. Add ${it} again.`);
  return new PlainError(`The ${what} added: there was no connection to the server. Add ${it} again once you're connected.`);
}
