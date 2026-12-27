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
}
export function device(source: string, key: string) {
  const mark = markOf(source);
  const current = () => markOf(source) === mark;
  return {
    current,
    name: words.nameOf(source, "drawing", key),
    read() {
      const text = words.read(source, "drawing", key);
      return text && current() ? (JSON.parse(text) as Draft) : undefined;
    },
    keep(d: Draft) {
      const put = (draft: Draft) => words.keep(source, "drawing", key, JSON.stringify(draft), signInAt(mark));
      const alone = d.sent ? { ...d, sent: { ...d.sent, scene: undefined } } : d;
      // Without room for both, the newest strokes go before what was sent.
      const kept = current() && ((!!d.sent && d.sent.retry !== d.retry && put(d)) || put(alone));
      unsavedKept();
      return kept;
    },
    clear() {
      if (current()) words.drop(source, "drawing", key);
      unsavedKept();
    },
  };
}
export function lock(name: string, take: boolean, enter: (held: boolean) => void) {
  let closed = false,
    release: () => void = () => {};
  if (!navigator.locks) enter(true);
  else
    void navigator.locks
      .request(name, take ? { steal: true } : { ifAvailable: true }, (lock) => {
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
