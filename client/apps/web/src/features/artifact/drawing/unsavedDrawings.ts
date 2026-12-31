// Like canvas text, a scene belongs to one source and one sign-in. A tab holds its slot until closed.
import { words } from "../../../app/unsentStore.ts";
import { markOf, signInAt, unsavedKept } from "../../../app/unsentWords.ts";
import type { Scene } from "./scene.ts";
/** A save as it went out. */
export interface Sent {
  scene: Scene;
  title: string;
  version: number;
  retry: string;
  id?: string;
  /** The drawing in the note this one began from, by its hash. */
  from?: string;
}
export interface Draft extends Sent {
  changed?: number;
  /** The last save was refused only because somebody writes in the note. */
  waits?: boolean;
  /** The last save, for as long as nobody knows whether it arrived. Without a scene it is the draft's own. */
  sent?: Omit<Sent, "scene"> & { scene?: Scene };
  /** The row these strokes were offered from on the stored drawing, as it was then. It ends with the person's choice. */
  row?: { name: string; retry: string };
}
/** What this tab stored last from each place, by the id it has on the server. */
export const storedAs = new Map<string, string>();
export function device(source: string, key: string) {
  const mark = markOf(source);
  const current = () => markOf(source) === mark;
  const name = words.nameOf(source, "drawing", key);
  return {
    current,
    name,
    read() {
      const text = words.read(source, "drawing", key);
      return text && current() ? (JSON.parse(text) as Draft) : undefined;
    },
    keep(d: Draft) {
      const put = (draft: Draft) => words.keep(source, "drawing", key, JSON.stringify(draft), signInAt(mark));
      const alone = d.sent ? { ...d, sent: { ...d.sent, scene: undefined } } : d;
      // Without room for both, the newest strokes go before what was sent.
      const kept = current() && ((!!d.sent && d.sent.retry !== d.retry && put(d)) || put(alone));
      // What is kept here now is another drawing, or more of the same.
      storedAs.delete(name);
      unsavedKept();
      return kept;
    },
    clear() {
      if (current()) words.drop(source, "drawing", key);
      unsavedKept();
    },
  };
}
/**
 * The first row with later strokes of a stored drawing. Without tab locks a new drawing's wait apart from the stored one's
 * place, which may be open elsewhere.
 */
export function laterRow(source: string, id: string): Draft | undefined {
  if (navigator.locks) return undefined;
  for (const [name, text] of words.all(source, "drawing")) {
    if (name !== "new" && !name.startsWith("copy/")) continue;
    try {
      const draft = JSON.parse(text) as Draft;
      if (draft.id === id) return { ...draft, row: { name, retry: draft.retry } };
    } catch {
      // not ours to read
    }
  }
}
/** The places whose save is under way in this tab, also after its editor closed. */
export const underWay = new Set<string>();
/** The places held only to ask once more about a save without an answer: an editor in this tab may take them. */
export const settling = new Set<string>();
export function lock(name: string, take: boolean, enter: (held: boolean) => void) {
  let closed = false,
    release: () => void = () => {};
  if (!navigator.locks) enter(true);
  else
    void navigator.locks
      .request(name, take || settling.has(name) ? { steal: true } : { ifAvailable: true }, (lock) => {
        if (closed) return;
        enter(!!lock);
        if (lock)
          return new Promise<void>((done) => {
            release = done;
          });
      })
      .catch(() => {
        if (!closed) enter(false);
      });
  return () => {
    closed = true;
    release();
  };
}
/** Holds a place that nobody has open: the way to give it back, or nothing while an editor has it. */
export const hold = (name: string) =>
  new Promise<(() => void) | undefined>((got) => {
    if (!navigator.locks) return got(() => undefined);
    const free = lock(name, false, (held) => got(held ? free : undefined));
  });
