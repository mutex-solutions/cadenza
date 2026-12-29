// Saves canvas text whose editor is closed: when the app starts, when the connection is back, and after pauses. It
// only ever saves a private draft. Text that met another one waits for the person, who chooses in the editor.
import { ApiError, shortened, type Client } from "@cadenza/app-transport";
import { canSaveLater } from "./drafts.ts";
import { DraftConflict } from "./draftTexts.ts";
import { SaveAgain, type Connection } from "./saveAgain.ts";
import { tooLong } from "./tooLong.ts";
import type { UnsavedDrafts } from "./unsavedDrafts.ts";

const LONGEST_NAME = 60;

function named(title: string): string {
  const name = title.trim();
  if (!name) return "Your note";
  return `“${shortened(name, LONGEST_NAME)}”`;
}

/** The server said no to the text itself, and will again. Signed out is not that. */
export function isRefused(e: unknown): boolean {
  const { status = 0 } = e as { status?: number };
  return status >= 400 && status < 500 && status !== 401 && !canSaveLater(e);
}

/** What both apps say about canvas text that is not saved. */
export const unsavedWords = {
  later: (e: unknown) =>
    canSaveLater(e)
      ? "Draft not saved yet. It stays on this device and saves automatically when the connection is back."
      : "Couldn't save the draft. Open the note and try again.",
  saved: (title: string, moved: boolean) => `${named(title)} is saved now${moved ? ", as a new draft" : ""}.`,
  /** A limit of the account, or of the server, doesn't go away by changing the text: the server's own words say more. */
  refused: (title: string, isNew: boolean, e: unknown) => {
    if (e instanceof ApiError && e.status === 403) return `${named(title)} is not saved. ${e.message}`;
    const place = isNew ? "New note" : "it";
    return tooLong(e)
      ? `${named(title)} is not saved. ${tooLong(e)} Open ${place} to change it.`
      : `${named(title)} is not saved: the server refused it. Open ${place} to change it.`;
  },
  choose: (title: string) => `${named(title)} was also changed somewhere else. Open it to choose which text to keep.`,
} as const;

interface Options {
  drafts: UnsavedDrafts;
  /** The source, as drafts knows it. */
  source: string;
  client: Client;
  connection: Connection;
  /** Runs a round while no other page runs one, and knows what those have open. */
  alone?: (round: () => Promise<void>) => Promise<void>;
  say: (message: string) => void;
  /** A draft was saved: lists of drafts are out of date. */
  onSaved: () => void;
}

/** Starts saving; returns how to stop. */
export function saveUnsaved(o: Options): () => void {
  const owner = o.drafts.owner(o.source);
  const asked = new Set<string>();
  let stopped = false;
  let running: Promise<void> | undefined;

  async function saveOne(k: ReturnType<UnsavedDrafts["waiting"]>[number]): Promise<unknown> {
    const { content, hold } = k.draft;
    try {
      const saving = hold.save(content);
      k.saving = saving.catch(() => undefined);
      await saving;
      // Taken by an editor meanwhile: the text is its own now.
      if (!o.drafts.waiting(owner, o.client).includes(k)) return undefined;
      o.drafts.done(owner, k.slot);
      o.say(unsavedWords.saved(content.title, hold.isMoved));
      o.onSaved();
      return undefined;
    } catch (e) {
      if (e instanceof DraftConflict && !asked.has(k.slot)) {
        asked.add(k.slot);
        o.say(unsavedWords.choose(content.title));
      } else if (isRefused(e) && !k.draft.error && !asked.has(k.slot)) {
        // With an error, the editor said it as it closed.
        asked.add(k.slot);
        o.say(unsavedWords.refused(content.title, k.key === "new", e));
      }
      return e;
    } finally {
      k.saving = undefined;
    }
  }

  async function round(): Promise<void> {
    if (stopped) return;
    let last: unknown;
    const tried = new Set<unknown>();
    // Asked anew each time: meanwhile one may have been taken, discarded, written further or added.
    const next = () => o.drafts.waiting(owner, o.client).find((k) => !tried.has(k) && !k.draft.hold.conflict);
    for (let k = next(); k; k = next()) {
      tried.add(k);
      const e = await saveOne(k);
      if (stopped) return;
      if (e && canSaveLater(e)) last = e;
    }
    if (!o.drafts.isHere(owner)) return;
    if (last) again.failed(last);
    else again.saved();
  }

  const run = () => {
    running ??= (o.alone ? o.alone(round) : round()).catch(() => undefined).finally(() => (running = undefined));
  };
  const again = new SaveAgain(o.connection, run);
  // Its editor has just tried, so the next try waits a little.
  const off = o.drafts.onKept(() => again.failed({ status: 0 }));
  run();
  return () => {
    stopped = true;
    off();
    again.stop();
  };
}
