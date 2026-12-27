// The notes and canvases on screen now: their page sends them, so nothing else does, and their source stays.
const waiting = new Set<(place: string) => void>();
const open = new Set<string>();
const name = (place: string, key: string) => `${place}/${key}`;

export const openNotes = {
  add: (place: string, key: string) => void open.add(name(place, key)),
  remove(place: string, key: string, unsent = false) {
    open.delete(name(place, key));
    if (unsent) openNotes.waits(place);
  },
  /** A note waits to be sent that nobody has open. */
  waits(place: string) {
    for (const notify of waiting) notify(place);
  },
  onWaiting(notify: (place: string) => void) {
    waiting.add(notify);
    return () => waiting.delete(notify);
  },
  has: (place: string, key: string) => open.has(name(place, key)),
  any: (place: string) => [...open].some((n) => n.startsWith(name(place, ""))),
};
