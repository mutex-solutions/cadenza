// Like canvas text, a scene belongs to one source and one sign-in. A tab holds its slot until closed.
import { words } from "../../../app/unsentStore.ts";
import { markOf, signInAt, unsavedKept } from "../../../app/unsentWords.ts";
import type { Scene } from "./scene.ts";
export interface Draft {
  scene: Scene;
  title: string;
  version: number;
  retry: string;
  changed?: number;
  id?: string;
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
      const kept = current() && words.keep(source, "drawing", key, JSON.stringify(d), signInAt(mark));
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
